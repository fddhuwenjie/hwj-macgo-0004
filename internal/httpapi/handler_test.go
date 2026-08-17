package httpapi

import (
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

func TestReleaseConsumesAllocatedSpareAndReturnsSuccess(t *testing.T) {
	st := store.NewMemoryStore()
	svc := service.NewService(st)
	h := NewHandler(svc)
	if err := st.CreateBatch(&domain.Batch{
		ID:              "batch-release",
		Code:            "BREL",
		StandardVersion: "v1",
		CreatedAt:       time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSparePart(&domain.SparePart{SerialNo: "SP-RELEASE", Status: domain.SpareInStock}); err != nil {
		t.Fatal(err)
	}
	workOrder, err := svc.ReceiveRelay("RELAY-RELEASE", "M1", domain.LineGradeA, "BREL", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Disassemble(workOrder.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReplacePart(workOrder.ID, "SP-RELEASE"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordTests(workOrder.ID, []service.TestReadingInput{
		{Parameter: "Voltage", Value: 220, StandardVersion: "v1"},
		{Parameter: "Current", Value: 5, StandardVersion: "v1"},
		{Parameter: "Resistance", Value: 44, StandardVersion: "v1"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Review(workOrder.ID, true); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/workorders/"+workOrder.ID+"/release", nil)
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, req)
	stored, getErr := st.GetWorkOrder(workOrder.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	spares, listErr := st.ListSpareParts()
	if listErr != nil {
		t.Fatal(listErr)
	}
	if w.Code != http.StatusOK {
		t.Fatalf("expected successful release, got %d %s; work order status=%s spare status=%s", w.Code, strings.TrimSpace(w.Body.String()), stored.Status, spares[0].Status)
	}
	if stored.Status != domain.StatusReleased {
		t.Fatalf("expected released work order, got %s", stored.Status)
	}
	if len(spares) != 1 || spares[0].Status != domain.SpareConsumed || spares[0].AllocatedWorkOrder != "" {
		t.Fatalf("expected consumed spare without owner, got %+v", spares)
	}
}
