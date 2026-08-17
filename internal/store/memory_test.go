package store

import (
	"testing"
	"time"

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

// TestReleaseWorkOrderConsumesAllocatedSpare 放行成功时，工单、备件、放行记录三者一并落库。
func TestReleaseWorkOrderConsumesAllocatedSpare(t *testing.T) {
	s := NewMemoryStore()
	now := time.Now()
	s.CreateWorkOrder(&domain.WorkOrder{
		ID: "wo1", Status: domain.StatusReviewed, CurrentRound: 1,
		SparePartSerial: "SP1", LockedStandardVersion: "v1", UpdatedAt: now,
	})
	s.AddSparePart(&domain.SparePart{SerialNo: "SP1", Status: domain.SpareAllocated, AllocatedWorkOrder: "wo1"})

	rec := &domain.ReleaseRecord{ID: "rel-1", WorkOrderID: "wo1", ReleasedAt: now}
	if err := s.ReleaseWorkOrder("wo1", rec); err != nil {
		t.Fatalf("放行应成功，实际 %v", err)
	}
	wo, _ := s.GetWorkOrder("wo1")
	if wo.Status != domain.StatusReleased {
		t.Fatalf("工单应为 Released，实际 %s", wo.Status)
	}
	if !wo.UpdatedAt.Equal(now) {
		t.Fatalf("工单 UpdatedAt 应对齐放行时间")
	}
	parts, _ := s.ListSpareParts()
	if len(parts) != 1 || parts[0].Status != domain.SpareConsumed || parts[0].AllocatedWorkOrder != "" {
		t.Fatalf("备件应被消耗且无归属，实际 %+v", parts)
	}
}

// TestReleaseWorkOrderRejectedKeepsStateAtomic 放行因备件状态不一致被拒绝时，
// 工单必须保持 Reviewed、备件保持 Allocated、不得写入放行记录（不留半完成结果）。
func TestReleaseWorkOrderRejectedKeepsStateAtomic(t *testing.T) {
	s := NewMemoryStore()
	now := time.Now()
	// 工单已复核并登记占用 SP1，但备件实际状态与登记不符（被外部置为已消耗）
	s.CreateWorkOrder(&domain.WorkOrder{
		ID: "wo1", Status: domain.StatusReviewed, CurrentRound: 1,
		SparePartSerial: "SP1", LockedStandardVersion: "v1", UpdatedAt: now,
	})
	s.AddSparePart(&domain.SparePart{SerialNo: "SP1", Status: domain.SpareConsumed, AllocatedWorkOrder: ""})

	rec := &domain.ReleaseRecord{ID: "rel-1", WorkOrderID: "wo1", ReleasedAt: now}
	err := s.ReleaseWorkOrder("wo1", rec)
	if err == nil {
		t.Fatal("备件状态不一致时放行应失败")
	}

	wo, _ := s.GetWorkOrder("wo1")
	if wo.Status != domain.StatusReviewed {
		t.Fatalf("失败后工单状态不应改变，实际 %s", wo.Status)
	}
	parts, _ := s.ListSpareParts()
	if len(parts) != 1 || parts[0].Status != domain.SpareConsumed {
		// 备件维持失败前的状态（不被消耗/恢复），关键是未被进一步篡改
		t.Fatalf("失败后备件状态应保持原状，实际 %+v", parts)
	}
	// 放行记录不得写入
	if _, exists := s.releases["rel-1"]; exists {
		t.Fatal("放行失败时不应写入放行记录")
	}
}

// TestReleaseWorkOrderRejectsNotReviewed 工单非 Reviewed（含已 Released）一律拒绝放行。
func TestReleaseWorkOrderRejectsNotReviewed(t *testing.T) {
	s := NewMemoryStore()
	now := time.Now()
	s.CreateWorkOrder(&domain.WorkOrder{
		ID: "wo1", Status: domain.StatusReleased, CurrentRound: 1,
		LockedStandardVersion: "v1", UpdatedAt: now,
	})
	rec := &domain.ReleaseRecord{ID: "rel-1", WorkOrderID: "wo1", ReleasedAt: now}
	if err := s.ReleaseWorkOrder("wo1", rec); err != domain.ErrWorkOrderNotReviewed {
		t.Fatalf("已放行工单再次放行应返回 ErrWorkOrderNotReviewed，实际 %v", err)
	}
}

// TestReleaseWorkOrderRejectsUnknownWorkOrder 工单不存在时返回 ErrNotFound，且不写入放行记录。
func TestReleaseWorkOrderRejectsUnknownWorkOrder(t *testing.T) {
	s := NewMemoryStore()
	rec := &domain.ReleaseRecord{ID: "rel-1", WorkOrderID: "ghost", ReleasedAt: time.Now()}
	if err := s.ReleaseWorkOrder("ghost", rec); err != domain.ErrNotFound {
		t.Fatalf("工单不存在应返回 ErrNotFound，实际 %v", err)
	}
	if _, exists := s.releases["rel-1"]; exists {
		t.Fatal("工单不存在时不应写入放行记录")
	}
}
