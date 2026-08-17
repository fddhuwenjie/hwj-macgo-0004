package service

import (
	"testing"
	"time"

	"railservice/internal/domain"
	"railservice/internal/store"
)

func TestRevertedSparePartIsNotReportedForFormerWorkOrder(t *testing.T) {
	st := store.NewMemoryStore()
	svc := NewService(st)

	for _, batch := range []*domain.Batch{
		{ID: "batch-revert-1", Code: "BR001", StandardVersion: "v1", CreatedAt: time.Now()},
		{ID: "batch-revert-2", Code: "BR002", StandardVersion: "v1", CreatedAt: time.Now()},
	} {
		if err := st.CreateBatch(batch); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddSparePart(&domain.SparePart{SerialNo: "SP-REUSE", Status: domain.SpareInStock}); err != nil {
		t.Fatal(err)
	}

	former, err := svc.ReceiveRelay("RELAY-OLD", "M1", domain.LineGradeA, "BR001", time.Now().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	current, err := svc.ReceiveRelay("RELAY-NEW", "M1", domain.LineGradeA, "BR002", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, workOrderID := range []string{former.ID, current.ID} {
		if err := svc.Disassemble(workOrderID); err != nil {
			t.Fatal(err)
		}
	}

	if err := svc.ReplacePart(former.ID, "SP-REUSE"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RevertReplacePart(former.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReplacePart(current.ID, "SP-REUSE"); err != nil {
		t.Fatalf("released spare part should be reusable: %v", err)
	}

	pending, err := svc.QueryPendingWorkOrders()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].ID != current.ID {
		t.Fatalf("expected only current work order %s to occupy the spare, got %+v", current.ID, pending)
	}
	formerAfter, err := st.GetWorkOrder(former.ID)
	if err != nil {
		t.Fatal(err)
	}
	if formerAfter.SparePartSerial != "" {
		t.Fatalf("reverted work order retained stale spare serial %q", formerAfter.SparePartSerial)
	}
}
