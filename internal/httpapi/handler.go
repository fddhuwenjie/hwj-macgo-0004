package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"railservice/internal/domain"
	"railservice/internal/service"
)

type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/batches", h.createBatch)
	mux.HandleFunc("/relays", h.receiveRelay)
	mux.HandleFunc("/workorders/", h.workOrderAction)
	mux.HandleFunc("/workorders/pending", h.queryPending)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (h *Handler) createBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	var req struct {
		Code            string `json:"code"`
		StandardVersion string `json:"standard_version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "无效请求体")
		return
	}
	batch, err := h.svc.CreateBatch(req.Code, req.StandardVersion)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, batch)
}

func (h *Handler) receiveRelay(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	var req struct {
		Serial        string           `json:"serial"`
		Model         string           `json:"model"`
		LineGrade     domain.LineGrade `json:"line_grade"`
		BatchCode     string           `json:"batch_code"`
		CommittedDate string           `json:"committed_date"` // RFC3339
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "无效请求体")
		return
	}
	committed, err := time.Parse(time.RFC3339, req.CommittedDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, "承诺日期格式错误")
		return
	}
	wo, err := h.svc.ReceiveRelay(req.Serial, req.Model, req.LineGrade, req.BatchCode, committed)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, wo)
}

func (h *Handler) workOrderAction(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/workorders/")
	parts := strings.Split(path, "/")
	if len(parts) < 1 || parts[0] == "" {
		writeError(w, http.StatusBadRequest, "缺少工单ID")
		return
	}
	workOrderID := parts[0]
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	switch {
	case action == "disassemble" && r.Method == http.MethodPost:
		if err := h.svc.Disassemble(workOrderID); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	case action == "replace-part" && r.Method == http.MethodPost:
		var req struct {
			SpareSerial string `json:"spare_serial"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "无效请求体")
			return
		}
		if err := h.svc.ReplacePart(workOrderID, req.SpareSerial); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	case action == "revert-replace" && r.Method == http.MethodPost:
		if err := h.svc.RevertReplacePart(workOrderID); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	case action == "tests" && r.Method == http.MethodPost:
		var req struct {
			Readings []service.TestReadingInput `json:"readings"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "无效请求体")
			return
		}
		if err := h.svc.RecordTests(workOrderID, req.Readings); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	case action == "review" && r.Method == http.MethodPost:
		var req struct {
			Pass bool `json:"pass"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "无效请求体")
			return
		}
		if err := h.svc.Review(workOrderID, req.Pass); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	case action == "release" && r.Method == http.MethodPost:
		if err := h.svc.Release(workOrderID); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	default:
		writeError(w, http.StatusNotFound, "未知操作")
	}
}

func (h *Handler) queryPending(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	pending, err := h.svc.QueryPendingWorkOrders()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pending)
}
