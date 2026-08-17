package service

import (
	"testing"
	"time"

	"railservice/internal/domain"
	"railservice/internal/store"
)

func TestRetestCannotChangeLockedStandardVersion(t *testing.T) {
	st := store.NewMemoryStore()
	svc := NewService(st)
	if err := st.CreateBatch(&domain.Batch{
		ID:              "batch-version-lock",
		Code:            "BVL",
		StandardVersion: "v1",
		CreatedAt:       time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSparePart(&domain.SparePart{SerialNo: "SP-VERSION", Status: domain.SpareInStock}); err != nil {
		t.Fatal(err)
	}

	workOrder, err := svc.ReceiveRelay("RELAY-VERSION", "M1", domain.LineGradeA, "BVL", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Disassemble(workOrder.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReplacePart(workOrder.ID, "SP-VERSION"); err != nil {
		t.Fatal(err)
	}
	v1 := []TestReadingInput{
		{Parameter: "Voltage", Value: 220, StandardVersion: "v1"},
		{Parameter: "Current", Value: 5, StandardVersion: "v1"},
		{Parameter: "Resistance", Value: 44, StandardVersion: "v1"},
	}
	if err := svc.RecordTests(workOrder.ID, v1); err != nil {
		t.Fatal(err)
	}
	if err := svc.Review(workOrder.ID, false); err != nil {
		t.Fatal(err)
	}

	v2 := []TestReadingInput{
		{Parameter: "Voltage", Value: 220, StandardVersion: "v2"},
		{Parameter: "Current", Value: 5, StandardVersion: "v2"},
		{Parameter: "Insulation", Value: 100, StandardVersion: "v2"},
	}
	if err := svc.RecordTests(workOrder.ID, v2); err != domain.ErrVersionMismatch {
		t.Fatalf("expected version mismatch for v2 retest on v1 work order, got %v", err)
	}
	stored, err := st.GetWorkOrder(workOrder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.LockedStandardVersion != "v1" {
		t.Fatalf("locked standard changed to %q", stored.LockedStandardVersion)
	}
}
