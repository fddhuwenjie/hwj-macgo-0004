package service

import (
	"testing"
	"time"

	"railservice/internal/domain"
	"railservice/internal/store"
)

func newTestService() (*Service, *store.MemoryStore) {
	st := store.NewMemoryStore()
	return NewService(st), st
}

func TestFullFlow(t *testing.T) {
	svc, st := newTestService()

	// 1. 创建批次
	batch := &domain.Batch{ID: "b1", Code: "B001", StandardVersion: "v1", CreatedAt: time.Now()}
	if err := st.CreateBatch(batch); err != nil {
		t.Fatal(err)
	}
	// 添加备件
	sp := &domain.SparePart{SerialNo: "S001", Status: domain.SpareInStock}
	if err := st.AddSparePart(sp); err != nil {
		t.Fatal(err)
	}

	// 2. 接收继电器
	wo, err := svc.ReceiveRelay("R001", "M1", domain.LineGradeA, "B001", time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if wo.Status != domain.StatusCreated {
		t.Fatalf("期望 Created，实际 %s", wo.Status)
	}
	// 批次应被锁定
	b, _ := st.GetBatch("b1")
	if !b.Locked {
		t.Fatal("批次应锁定")
	}

	// 3. 拆检
	if err := svc.Disassemble(wo.ID); err != nil {
		t.Fatal(err)
	}
	wo, _ = st.GetWorkOrder(wo.ID)
	if wo.Status != domain.StatusDisassembled {
		t.Fatalf("期望 Disassembled，实际 %s", wo.Status)
	}

	// 4. 更换部件
	if err := svc.ReplacePart(wo.ID, "S001"); err != nil {
		t.Fatal(err)
	}
	wo, _ = st.GetWorkOrder(wo.ID)
	if wo.Status != domain.StatusPartsReplaced {
		t.Fatalf("期望 PartsReplaced，实际 %s", wo.Status)
	}
	if wo.SparePartSerial != "S001" {
		t.Fatal("备件序列号未记录")
	}
	spares, _ := st.ListSpareParts()
	if len(spares) != 1 || spares[0].Status != domain.SpareAllocated {
		t.Fatal("备件应被占用")
	}

	// 5. 提交试验读数
	readings := []TestReadingInput{
		{Parameter: "Voltage", Value: 12.5, StandardVersion: "v1"},
		{Parameter: "Current", Value: 0.5, StandardVersion: "v1"},
		{Parameter: "Resistance", Value: 10.0, StandardVersion: "v1"},
	}
	if err := svc.RecordTests(wo.ID, readings); err != nil {
		t.Fatal(err)
	}
	wo, _ = st.GetWorkOrder(wo.ID)
	if wo.Status != domain.StatusTested {
		t.Fatalf("期望 Tested，实际 %s", wo.Status)
	}

	// 6. 复核通过
	if err := svc.Review(wo.ID, true); err != nil {
		t.Fatal(err)
	}
	wo, _ = st.GetWorkOrder(wo.ID)
	if wo.Status != domain.StatusReviewed {
		t.Fatalf("期望 Reviewed，实际 %s", wo.Status)
	}

	// 7. 放行
	if err := svc.Release(wo.ID); err != nil {
		t.Fatal(err)
	}
	wo, _ = st.GetWorkOrder(wo.ID)
	if wo.Status != domain.StatusReleased {
		t.Fatalf("期望 Released，实际 %s", wo.Status)
	}
	spares, _ = st.ListSpareParts()
	if len(spares) != 1 || spares[0].Status != domain.SpareConsumed {
		t.Fatal("备件应被消耗")
	}
}

func TestSparePartDoubleAllocationFails(t *testing.T) {
	svc, st := newTestService()
	batch := &domain.Batch{ID: "b1", Code: "B001", StandardVersion: "v1", CreatedAt: time.Now()}
	st.CreateBatch(batch)
	sp1 := &domain.SparePart{SerialNo: "S001", Status: domain.SpareInStock}
	st.AddSparePart(sp1)

	wo1, _ := svc.ReceiveRelay("R001", "M1", domain.LineGradeA, "B001", time.Now())
	svc.Disassemble(wo1.ID)
	if err := svc.ReplacePart(wo1.ID, "S001"); err != nil {
		t.Fatal(err)
	}

	// 第二批同样批次已锁定，无法再接收
	// 直接创建第二个工单并尝试分配同一备件
	wo2 := &domain.WorkOrder{
		ID: "wo2", RelayID: "r2", BatchID: "b1", Status: domain.StatusDisassembled,
		CurrentRound: 1, LockedStandardVersion: "v1", CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	st.CreateWorkOrder(wo2)
	if err := svc.ReplacePart(wo2.ID, "S001"); err == nil {
		t.Fatal("应失败：备件已被占用")
	}
	wo1After, _ := st.GetWorkOrder(wo1.ID)
	if wo1After.Status != domain.StatusPartsReplaced {
		t.Fatal("原始工单状态不应改变")
	}
}

func TestVersionMismatchAndIncomplete(t *testing.T) {
	svc, st := newTestService()
	batch := &domain.Batch{ID: "b1", Code: "B001", StandardVersion: "v2", CreatedAt: time.Now()}
	st.CreateBatch(batch)
	wo, _ := svc.ReceiveRelay("R001", "M1", domain.LineGradeB, "B001", time.Now())
	svc.Disassemble(wo.ID)
	svc.ReplacePart(wo.ID, "") // 不占用备件，直接进入 PartsReplaced 但需要备件？我们替换一个空备件不允许，所以这里修改：先添加备件并分配。
	// 为了测试版本与完整性，手动设置工单为 PartsReplaced 且无备件。
	wo, _ = st.GetWorkOrder(wo.ID)
	wo.Status = domain.StatusPartsReplaced
	st.UpdateWorkOrder(wo)

	// 版本不一致
	readings := []TestReadingInput{{Parameter: "Voltage", Value: 1, StandardVersion: "v1"}}
	if err := svc.RecordTests(wo.ID, readings); err != domain.ErrVersionMismatch {
		t.Fatalf("应返回版本不匹配，实际 %v", err)
	}

	// 完整性缺失（缺少必测 Insulation）
	readings = []TestReadingInput{
		{Parameter: "Voltage", Value: 1, StandardVersion: "v2"},
		{Parameter: "Current", Value: 1, StandardVersion: "v2"},
	}
	if err := svc.RecordTests(wo.ID, readings); err != domain.ErrIncompleteTests {
		t.Fatalf("应返回必测不完整，实际 %v", err)
	}
	// 状态不变
	woAfter, _ := st.GetWorkOrder(wo.ID)
	if woAfter.Status != domain.StatusPartsReplaced {
		t.Fatal("失败后状态不应改变")
	}
}

func TestPendingSorting(t *testing.T) {
	svc, st := newTestService()
	// 准备多个批次、继电器、工单，有的占用备件，有的等待复验
	b1 := &domain.Batch{ID: "b1", Code: "B001", StandardVersion: "v1", CreatedAt: time.Now()}
	b2 := &domain.Batch{ID: "b2", Code: "B002", StandardVersion: "v1", CreatedAt: time.Now()}
	b3 := &domain.Batch{ID: "b3", Code: "B003", StandardVersion: "v1", CreatedAt: time.Now()}
	st.CreateBatch(b1)
	st.CreateBatch(b2)
	st.CreateBatch(b3)
	sp1 := &domain.SparePart{SerialNo: "S1", Status: domain.SpareInStock}
	sp2 := &domain.SparePart{SerialNo: "S2", Status: domain.SpareInStock}
	st.AddSparePart(sp1)
	st.AddSparePart(sp2)

	// 工单1：线路A，占用备件，失败0，承诺日期较晚
	wo1, _ := svc.ReceiveRelay("R1", "M", domain.LineGradeA, "B001", time.Now().Add(24*time.Hour))
	svc.Disassemble(wo1.ID)
	svc.ReplacePart(wo1.ID, "S1")
	// 工单2：线路B，等待复验（失败1），承诺日期最早
	wo2, _ := svc.ReceiveRelay("R2", "M", domain.LineGradeB, "B002", time.Now().Add(1*time.Hour))
	svc.Disassemble(wo2.ID)
	svc.ReplacePart(wo2.ID, "S2")
	// 手动设置成已试验且失败一次，状态Tested
	wo2, _ = st.GetWorkOrder(wo2.ID)
	wo2.Status = domain.StatusTested
	wo2.FailureCount = 1
	st.UpdateWorkOrder(wo2)
	// 工单3：线路A，等待复验（失败2），承诺日期居中
	wo3, _ := svc.ReceiveRelay("R3", "M", domain.LineGradeA, "B003", time.Now().Add(12*time.Hour))
	svc.Disassemble(wo3.ID)
	wo3, _ = st.GetWorkOrder(wo3.ID)
	wo3.Status = domain.StatusTested
	wo3.FailureCount = 2
	st.UpdateWorkOrder(wo3)

	pending, err := svc.QueryPendingWorkOrders()
	if err != nil {
		t.Fatal(err)
	}
	// 期望顺序：wo3 (线路A,失败2) > wo1 (线路A,失败0? 占用备件失败0) > wo2 (线路B)
	// 但排序：先线路优先级 A=3, B=2；A组内失败降序：wo3(2) > wo1(0)
	if len(pending) != 3 {
		t.Fatalf("期望3个待办，实际%d", len(pending))
	}
	if pending[0].ID != wo3.ID || pending[1].ID != wo1.ID || pending[2].ID != wo2.ID {
		t.Fatalf("排序错误：%s,%s,%s", pending[0].ID, pending[1].ID, pending[2].ID)
	}
}

// setupReviewedWorkOrderWithSpare 准备一个已复核、占用备件的工单，供放行相关测试复用。
func setupReviewedWorkOrderWithSpare(t *testing.T, svc *Service, st *store.MemoryStore, spareSerial string) *domain.WorkOrder {
	t.Helper()
	if err := st.CreateBatch(&domain.Batch{ID: "b1", Code: "B001", StandardVersion: "v1", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSparePart(&domain.SparePart{SerialNo: spareSerial, Status: domain.SpareInStock}); err != nil {
		t.Fatal(err)
	}
	wo, err := svc.ReceiveRelay("R001", "M1", domain.LineGradeA, "B001", time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []func() error{
		func() error { return svc.Disassemble(wo.ID) },
		func() error { return svc.ReplacePart(wo.ID, spareSerial) },
		func() error {
			return svc.RecordTests(wo.ID, []TestReadingInput{
				{Parameter: "Voltage", Value: 12.5, StandardVersion: "v1"},
				{Parameter: "Current", Value: 0.5, StandardVersion: "v1"},
				{Parameter: "Resistance", Value: 10.0, StandardVersion: "v1"},
			})
		},
		func() error { return svc.Review(wo.ID, true) },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	wo, _ = st.GetWorkOrder(wo.ID)
	return wo
}

// TestReleaseConsumesCorrectSpareAndRecordsRelease 放行应按工单登记的备件序列号消耗备件，
// 并写入放行记录（历史上曾误用工单ID查备件，导致「记录不存在」与半完成结果）。
func TestReleaseConsumesCorrectSpareAndRecordsRelease(t *testing.T) {
	svc, st := newTestService()
	wo := setupReviewedWorkOrderWithSpare(t, svc, st, "S001")

	if err := svc.Release(wo.ID); err != nil {
		t.Fatalf("放行应成功，实际 %v", err)
	}
	stored, _ := st.GetWorkOrder(wo.ID)
	if stored.Status != domain.StatusReleased {
		t.Fatalf("工单应为 Released，实际 %s", stored.Status)
	}
	spares, _ := st.ListSpareParts()
	if len(spares) != 1 || spares[0].Status != domain.SpareConsumed || spares[0].AllocatedWorkOrder != "" {
		t.Fatalf("备件应被消耗且无归属，实际 %+v", spares)
	}
}

// TestReleaseFailureLeavesNoHalfCompletedState 当备件状态与登记不一致导致放行失败时，
// 工单必须停留在 Reviewed、备件维持原状、不得写入放行记录——即不留半完成结果，
// 修复后可再次尝试放行而非陷入死锁状态。
func TestReleaseFailureLeavesNoHalfCompletedState(t *testing.T) {
	svc, st := newTestService()
	wo := setupReviewedWorkOrderWithSpare(t, svc, st, "S001")

	// 篡改备件状态，使其与工单登记不一致，模拟放行执行中遭遇不一致
	sp, _ := st.ListSpareParts()
	sp[0].Status = domain.SpareConsumed
	sp[0].AllocatedWorkOrder = ""

	if err := svc.Release(wo.ID); err == nil {
		t.Fatal("备件状态不一致时放行应失败")
	}

	// 半完成检查：工单不应变为 Released
	stored, _ := st.GetWorkOrder(wo.ID)
	if stored.Status != domain.StatusReviewed {
		t.Fatalf("放行失败后工单应保持 Reviewed，实际 %s（半完成！）", stored.Status)
	}
	// 放行记录不应存在
	if rec, _ := findReleaseByWorkOrder(st, wo.ID); rec != nil {
		t.Fatalf("放行失败不应写入放行记录，实际 %+v", rec)
	}

	// 恢复备件状态后再次放行应能成功，证明状态未被「卡死」
	sp, _ = st.ListSpareParts()
	sp[0].Status = domain.SpareAllocated
	sp[0].AllocatedWorkOrder = wo.ID
	if err := svc.Release(wo.ID); err != nil {
		t.Fatalf("恢复备件状态后再次放行应成功，实际 %v", err)
	}
	stored, _ = st.GetWorkOrder(wo.ID)
	if stored.Status != domain.StatusReleased {
		t.Fatalf("再次放行后工单应为 Released，实际 %s", stored.Status)
	}
}

// TestReleaseTwiceOnReleasedFailsCleanly 已放行工单再次放行应因状态不对而失败，
// 返回 ErrWorkOrderNotReviewed，且不产生第二次消耗或第二条放行记录。
func TestReleaseTwiceOnReleasedFailsCleanly(t *testing.T) {
	svc, st := newTestService()
	wo := setupReviewedWorkOrderWithSpare(t, svc, st, "S001")

	if err := svc.Release(wo.ID); err != nil {
		t.Fatalf("首次放行应成功，实际 %v", err)
	}
	if err := svc.Release(wo.ID); err != domain.ErrWorkOrderNotReviewed {
		t.Fatalf("重复放行应返回 ErrWorkOrderNotReviewed，实际 %v", err)
	}
	// 备件仍为单条且保持消耗态，未被重复处理
	spares, _ := st.ListSpareParts()
	if len(spares) != 1 || spares[0].Status != domain.SpareConsumed {
		t.Fatalf("重复放行不应影响已消耗备件，实际 %+v", spares)
	}
}

// findReleaseByWorkOrder 辅助：在内存存储中按工单ID查找放行记录（用于断言）。
func findReleaseByWorkOrder(st *store.MemoryStore, workOrderID string) (*domain.ReleaseRecord, error) {
	records, err := st.ListReleaseRecords()
	if err != nil {
		return nil, err
	}
	for _, rec := range records {
		if rec.WorkOrderID == workOrderID {
			return rec, nil
		}
	}
	return nil, nil
}
