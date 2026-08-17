package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
