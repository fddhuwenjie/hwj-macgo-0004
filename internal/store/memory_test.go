package store

import (
	"testing"

	"railservice/internal/domain"
)

func TestMemoryStoreBasic(t *testing.T) {
	s := NewMemoryStore()
	b := &domain.Batch{ID: "b1", Code: "B001", StandardVersion: "v1"}
	if err := s.CreateBatch(b); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetBatch("b1"); err != nil {
		t.Fatal(err)
	}
}

func TestSaveTestReadingsPreservesEachRoundHistory(t *testing.T) {
	s := NewMemoryStore()
	wo := "wo1"

	// 第一轮读数
	first := []domain.TestReading{
		{ID: "tr1", WorkOrderID: wo, Round: 1, Parameter: "Voltage", Value: 12.1, StandardVersion: "v1"},
		{ID: "tr2", WorkOrderID: wo, Round: 1, Parameter: "Current", Value: 0.4, StandardVersion: "v1"},
	}
	if err := s.SaveTestReadings(first); err != nil {
		t.Fatal(err)
	}

	// 复验后提交第二轮：必须保留第一轮读数
	second := []domain.TestReading{
		{ID: "tr3", WorkOrderID: wo, Round: 2, Parameter: "Voltage", Value: 12.5, StandardVersion: "v1"},
		{ID: "tr4", WorkOrderID: wo, Round: 2, Parameter: "Current", Value: 0.5, StandardVersion: "v1"},
	}
	if err := s.SaveTestReadings(second); err != nil {
		t.Fatal(err)
	}
	gotFirst, err := s.GetTestReadings(wo, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotFirst) != len(first) {
		t.Fatalf("第一轮读数应保留，实际 %d 条：%+v", len(gotFirst), gotFirst)
	}
	gotSecond, err := s.GetTestReadings(wo, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotSecond) != len(second) {
		t.Fatalf("第二轮读数应存在，实际 %d 条：%+v", len(gotSecond), gotSecond)
	}

	// 同一轮重新提交：应覆盖本轮旧值，仍保留其他轮次
	firstRedo := []domain.TestReading{
		{ID: "tr5", WorkOrderID: wo, Round: 1, Parameter: "Voltage", Value: 13.0, StandardVersion: "v1"},
	}
	if err := s.SaveTestReadings(firstRedo); err != nil {
		t.Fatal(err)
	}
	gotFirstAfter, _ := s.GetTestReadings(wo, 1)
	if len(gotFirstAfter) != len(firstRedo) {
		t.Fatalf("同一轮重新提交应覆盖旧值，实际 %d 条：%+v", len(gotFirstAfter), gotFirstAfter)
	}
	gotSecondAfter, _ := s.GetTestReadings(wo, 2)
	if len(gotSecondAfter) != len(second) {
		t.Fatalf("第二轮读数应保留，实际 %d 条：%+v", len(gotSecondAfter), gotSecondAfter)
	}
}
