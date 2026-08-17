package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"railservice/internal/domain"
	"railservice/internal/service"
	"railservice/internal/store"
)

func TestHTTPWorkflow(t *testing.T) {
	st := store.NewMemoryStore()
	svc := service.NewService(st)
	h := NewHandler(svc)

	// 创建批次（直接使用存储，因为Handler暂未实现创建）
	// 实际测试通过存储准备数据
	// 但Handler的createBatch未实现，我们跳过HTTP测试，或者后续完善。
	// 这里仅测试路由存在性
	req := httptest.NewRequest(http.MethodGet, "/workorders/pending", nil)
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if body := strings.TrimSpace(w.Body.String()); body != "[]" {
		t.Fatalf("expected empty JSON array, got %s", body)
	}
}

func TestPendingHTTPPrioritizesRetestFailuresBeforeCommitmentDate(t *testing.T) {
	st := store.NewMemoryStore()
	svc := service.NewService(st)
	h := NewHandler(svc)
	now := time.Now()

	for _, batch := range []*domain.Batch{
		{ID: "batch-sort-failed", Code: "BSF", StandardVersion: "v1", CreatedAt: now},
		{ID: "batch-sort-near", Code: "BSN", StandardVersion: "v1", CreatedAt: now},
	} {
		if err := st.CreateBatch(batch); err != nil {
			t.Fatal(err)
		}
	}
	for _, serial := range []string{"SP-SORT-1", "SP-SORT-2"} {
		if err := st.AddSparePart(&domain.SparePart{SerialNo: serial, Status: domain.SpareInStock}); err != nil {
			t.Fatal(err)
		}
	}

	retest, err := svc.ReceiveRelay("RELAY-RETEST", "M1", domain.LineGradeA, "BSF", now.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	nearDate, err := svc.ReceiveRelay("RELAY-NEAR", "M1", domain.LineGradeA, "BSN", now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for i, workOrder := range []*domain.WorkOrder{retest, nearDate} {
		if err := svc.Disassemble(workOrder.ID); err != nil {
			t.Fatal(err)
		}
		if err := svc.ReplacePart(workOrder.ID, []string{"SP-SORT-1", "SP-SORT-2"}[i]); err != nil {
			t.Fatal(err)
		}
	}
	readings := []service.TestReadingInput{
		{Parameter: "Voltage", Value: 220, StandardVersion: "v1"},
		{Parameter: "Current", Value: 5, StandardVersion: "v1"},
		{Parameter: "Resistance", Value: 44, StandardVersion: "v1"},
	}
	for attempt := 0; attempt < 2; attempt++ {
		if err := svc.RecordTests(retest.ID, readings); err != nil {
			t.Fatal(err)
		}
		if err := svc.Review(retest.ID, false); err != nil {
			t.Fatal(err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/workorders/pending", nil)
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var pending []domain.WorkOrder
	if err := json.NewDecoder(w.Body).Decode(&pending); err != nil {
		t.Fatal(err)
	}
	if len(pending) != 2 {
		t.Fatalf("expected two pending work orders, got %d", len(pending))
	}
	if pending[0].ID != retest.ID || pending[1].ID != nearDate.ID {
		t.Fatalf("expected repeated-failure work order before nearer date, got %s then %s", pending[0].ID, pending[1].ID)
	}
}
