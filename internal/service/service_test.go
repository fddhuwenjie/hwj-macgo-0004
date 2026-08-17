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

// TestPendingSortingFailureBeforeDate 验证：同线路等级下，复验失败次数多的工单必须排在
// 承诺日期更早但无失败的工单之前。失败次数优先于承诺日期，否则会出现
// "反复失败却排在仅承诺日期更近的工单之后"的错误排序。
func TestPendingSortingFailureBeforeDate(t *testing.T) {
	svc, st := newTestService()
	b1 := &domain.Batch{ID: "b1", Code: "B001", StandardVersion: "v1", CreatedAt: time.Now()}
	b2 := &domain.Batch{ID: "b2", Code: "B002", StandardVersion: "v1", CreatedAt: time.Now()}
	st.CreateBatch(b1)
	st.CreateBatch(b2)

	// 重复失败的工单：线路A，连续两次复验失败，但承诺日期更晚
	woFail, _ := svc.ReceiveRelay("R1", "M", domain.LineGradeA, "B001", time.Now().Add(48*time.Hour))
	woFail, _ = st.GetWorkOrder(woFail.ID)
	woFail.Status = domain.StatusTested
	woFail.FailureCount = 2
	st.UpdateWorkOrder(woFail)

	// 未失败的工单：同为线路A，无失败，但承诺日期更早（更近）
	woSoon, _ := svc.ReceiveRelay("R2", "M", domain.LineGradeA, "B002", time.Now().Add(1*time.Hour))
	woSoon, _ = st.GetWorkOrder(woSoon.ID)
	woSoon.Status = domain.StatusTested
	woSoon.FailureCount = 0
	// 占用状态以进入待办（需等待复验条件已满足 FailureCount>0 ，此处用占用备件兜底）
	woSoon.SparePartSerial = "S1"
	sp := &domain.SparePart{SerialNo: "S1", Status: domain.SpareInStock}
	st.AddSparePart(sp)
	st.UpdateWorkOrder(woSoon)

	pending, err := svc.QueryPendingWorkOrders()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 2 {
		t.Fatalf("期望2个待办，实际%d", len(pending))
	}
	// 失败2次的工单必须排在承诺日期更早但无失败的工单之前
	if pending[0].ID != woFail.ID || pending[1].ID != woSoon.ID {
		t.Fatalf("排序错误：期望 %s 在 %s 之前，实际 %s,%s",
			woFail.ID, woSoon.ID, pending[0].ID, pending[1].ID)
	}
}
