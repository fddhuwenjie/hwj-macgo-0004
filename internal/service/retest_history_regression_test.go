package service

import (
	"testing"
	"time"

	"railservice/internal/domain"
)

func TestRetestPreservesReadingsFromEveryRound(t *testing.T) {
	svc, st := newTestService()
	if err := st.CreateBatch(&domain.Batch{
		ID:              "batch-retest",
		Code:            "RETEST-001",
		StandardVersion: "v1",
		CreatedAt:       time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSparePart(&domain.SparePart{SerialNo: "SP-RETEST", Status: domain.SpareInStock}); err != nil {
		t.Fatal(err)
	}

	wo, err := svc.ReceiveRelay("R-RETEST", "M1", domain.LineGradeA, "RETEST-001", time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Disassemble(wo.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReplacePart(wo.ID, "SP-RETEST"); err != nil {
		t.Fatal(err)
	}

	firstRound := []TestReadingInput{
		{Parameter: "Voltage", Value: 12.1, StandardVersion: "v1"},
		{Parameter: "Current", Value: 0.4, StandardVersion: "v1"},
		{Parameter: "Resistance", Value: 9.8, StandardVersion: "v1"},
	}
	if err := svc.RecordTests(wo.ID, firstRound); err != nil {
		t.Fatal(err)
	}
	if err := svc.Review(wo.ID, false); err != nil {
		t.Fatal(err)
	}

	secondRound := []TestReadingInput{
		{Parameter: "Voltage", Value: 12.5, StandardVersion: "v1"},
		{Parameter: "Current", Value: 0.5, StandardVersion: "v1"},
		{Parameter: "Resistance", Value: 10.2, StandardVersion: "v1"},
	}
	if err := svc.RecordTests(wo.ID, secondRound); err != nil {
		t.Fatal(err)
	}

	storedFirst, err := st.GetTestReadings(wo.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(storedFirst) != len(firstRound) {
		t.Fatalf("expected %d first-round readings after retest, got %+v", len(firstRound), storedFirst)
	}
	storedSecond, err := st.GetTestReadings(wo.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(storedSecond) != len(secondRound) {
		t.Fatalf("expected %d second-round readings, got %+v", len(secondRound), storedSecond)
	}
	if storedFirst[0].Round != 1 || storedSecond[0].Round != 2 {
		t.Fatalf("unexpected round history: first=%+v second=%+v", storedFirst, storedSecond)
	}
}
