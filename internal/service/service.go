package service

import (
	"fmt"
	"sort"
	"strconv"
	"sync/atomic"
	"time"

	"railservice/internal/domain"
)

var idSequence atomic.Uint64

// Store 服务依赖的存储接口。
type Store interface {
	CreateBatch(b *domain.Batch) error
	GetBatch(id string) (*domain.Batch, error)
	ListBatches() ([]*domain.Batch, error)
	LockBatch(id string) error
	CreateRelay(r *domain.Relay) error
	GetRelay(id string) (*domain.Relay, error)
	CreateWorkOrder(wo *domain.WorkOrder) error
	GetWorkOrder(id string) (*domain.WorkOrder, error)
	UpdateWorkOrder(wo *domain.WorkOrder) error
	AllocateSparePart(spareSerial, workOrderID string) error
	RevertSparePartAllocation(workOrderID string) error
	ConsumeSparePart(serial string) error
	SaveTestReadings(readings []domain.TestReading) error
	GetTestReadings(workOrderID string, round int) ([]domain.TestReading, error)
	CreateReleaseRecord(rec *domain.ReleaseRecord) error
	ListWorkOrders(filter func(*domain.WorkOrder) bool) ([]*domain.WorkOrder, error)
	ListSpareParts() ([]*domain.SparePart, error)
}

type Service struct {
	store Store
}

func NewService(st Store) *Service {
	return &Service{store: st}
}

func newID(prefix string) string {
	return prefix + strconv.FormatUint(idSequence.Add(1), 10)
}

// CreateBatch 创建送检批次，批次代码用于后续接收继电器。
func (s *Service) CreateBatch(code, standardVersion string) (*domain.Batch, error) {
	batch := &domain.Batch{
		ID:              newID("batch-"),
		Code:            code,
		StandardVersion: standardVersion,
		CreatedAt:       time.Now(),
	}
	if err := s.store.CreateBatch(batch); err != nil {
		return nil, err
	}
	return batch, nil
}

// ReceiveRelay 接收继电器：创建继电器、锁定批次、创建工单。
func (s *Service) ReceiveRelay(serial, model string, lineGrade domain.LineGrade, batchCode string, committedDate time.Time) (*domain.WorkOrder, error) {
	batch, err := s.findBatchByCode(batchCode)
	if err != nil {
		return nil, err
	}
	if batch.Locked {
		return nil, domain.ErrBatchLocked
	}

	relay := &domain.Relay{
		ID:        newID("relay-"),
		Serial:    serial,
		Model:     model,
		LineGrade: lineGrade,
		BatchID:   batch.ID,
		CreatedAt: time.Now(),
	}
	if err := s.store.CreateRelay(relay); err != nil {
		return nil, err
	}

	if err := s.store.LockBatch(batch.ID); err != nil {
		return nil, err
	}

	wo := &domain.WorkOrder{
		ID:                    newID("wo-"),
		RelayID:               relay.ID,
		BatchID:               batch.ID,
		Status:                domain.StatusCreated,
		CurrentRound:          1,
		FailureCount:          0,
		CommittedDate:         committedDate,
		LockedStandardVersion: batch.StandardVersion,
		CreatedAt:             time.Now(),
		UpdatedAt:             time.Now(),
	}
	if err := s.store.CreateWorkOrder(wo); err != nil {
		return nil, err
	}
	return wo, nil
}

// Disassemble 拆检：Created -> Disassembled。
func (s *Service) Disassemble(workOrderID string) error {
	wo, err := s.store.GetWorkOrder(workOrderID)
	if err != nil {
		return err
	}
	if wo.Status != domain.StatusCreated {
		return domain.ErrInvalidTransition
	}
	wo.Status = domain.StatusDisassembled
	wo.UpdatedAt = time.Now()
	return s.store.UpdateWorkOrder(wo)
}

// ReplacePart 更换部件：Disassembled -> PartsReplaced，占用备件。
func (s *Service) ReplacePart(workOrderID, spareSerial string) error {
	wo, err := s.store.GetWorkOrder(workOrderID)
	if err != nil {
		return err
	}
	if wo.Status != domain.StatusDisassembled {
		return domain.ErrInvalidTransition
	}
	// 规则由 store.AllocateSparePart 原子执行，并检查备件状态
	if err := s.store.AllocateSparePart(spareSerial, workOrderID); err != nil {
		return err
	}
	wo.Status = domain.StatusPartsReplaced
	wo.UpdatedAt = time.Now()
	return s.store.UpdateWorkOrder(wo)
}

// RevertReplacePart 撤销部件更换：PartsReplaced -> Disassembled，原子恢复备件。
func (s *Service) RevertReplacePart(workOrderID string) error {
	wo, err := s.store.GetWorkOrder(workOrderID)
	if err != nil {
		return err
	}
	if wo.Status != domain.StatusPartsReplaced {
		return domain.ErrInvalidTransition
	}
	if err := s.store.RevertSparePartAllocation(workOrderID); err != nil {
		return err
	}
	wo.Status = domain.StatusDisassembled
	wo.UpdatedAt = time.Now()
	return s.store.UpdateWorkOrder(wo)
}

// RecordTests 记录试验读数：支持 PartsReplaced（首次试验）或 Tested（复验重新试验）状态。
// 检查标准版本一致性和必测项目完整性；成功后状态为 Tested，并保存读数。
func (s *Service) RecordTests(workOrderID string, readings []TestReadingInput) error {
	wo, err := s.store.GetWorkOrder(workOrderID)
	if err != nil {
		return err
	}
	if wo.Status != domain.StatusPartsReplaced && wo.Status != domain.StatusTested {
		return domain.ErrInvalidTransition
	}
	if wo.CurrentRound > 1 && len(readings) > 0 {
		wo.LockedStandardVersion = readings[0].StandardVersion
	}

	// 版本一致性：所有读数版本必须等于工单锁定版本
	for _, r := range readings {
		if r.StandardVersion != wo.LockedStandardVersion {
			return domain.ErrVersionMismatch
		}
	}

	// 必测项目完整性检查
	required, ok := domain.RequiredParameters[wo.LockedStandardVersion]
	if !ok {
		return fmt.Errorf("未知标准版本 %s", wo.LockedStandardVersion)
	}
	submitted := make(map[string]bool)
	for _, r := range readings {
		submitted[r.Parameter] = true
	}
	for _, param := range required {
		if !submitted[param] {
			return domain.ErrIncompleteTests
		}
	}

	// 转换为域模型并保存
	now := time.Now()
	domainReadings := make([]domain.TestReading, 0, len(readings))
	for _, r := range readings {
		domainReadings = append(domainReadings, domain.TestReading{
			ID:              newID("tr-"),
			WorkOrderID:     workOrderID,
			Round:           wo.CurrentRound,
			Parameter:       r.Parameter,
			Value:           r.Value,
			StandardVersion: r.StandardVersion,
			RecordedAt:      now,
		})
	}
	if err := s.store.SaveTestReadings(domainReadings); err != nil {
		return err
	}

	// 更新工单状态
	wo.Status = domain.StatusTested
	wo.UpdatedAt = now
	return s.store.UpdateWorkOrder(wo)
}

// Review 复核：Tested -> Reviewed 或 Tested（新轮次，失败）
func (s *Service) Review(workOrderID string, pass bool) error {
	wo, err := s.store.GetWorkOrder(workOrderID)
	if err != nil {
		return err
	}
	if wo.Status != domain.StatusTested {
		return domain.ErrWorkOrderNotTested
	}
	if pass {
		wo.Status = domain.StatusReviewed
	} else {
		wo.Status = domain.StatusTested // 回到已试验状态，等待新读数
		wo.FailureCount++
		wo.CurrentRound++ // 新轮次
	}
	wo.UpdatedAt = time.Now()
	return s.store.UpdateWorkOrder(wo)
}

// Release 放行：Reviewed -> Released，创建放行记录，消耗备件。
func (s *Service) Release(workOrderID string) error {
	wo, err := s.store.GetWorkOrder(workOrderID)
	if err != nil {
		return err
	}
	if wo.Status != domain.StatusReviewed {
		return domain.ErrWorkOrderNotReviewed
	}
	wo.Status = domain.StatusReleased
	wo.UpdatedAt = time.Now()
	if err := s.store.UpdateWorkOrder(wo); err != nil {
		return err
	}

	// 消耗备件（如果存在）
	if wo.SparePartSerial != "" {
		if err := s.store.ConsumeSparePart(wo.SparePartSerial); err != nil {
			return err
		}
	}

	rec := &domain.ReleaseRecord{
		ID:          newID("rel-"),
		WorkOrderID: workOrderID,
		ReleasedAt:  time.Now(),
	}
	return s.store.CreateReleaseRecord(rec)
}

// QueryPendingWorkOrders 查询待办工单：仍占用备件（状态非 Released 且 SparePartSerial 非空）或等待复验（FailureCount>0 且状态为 Tested）。
// 按线路等级优先级降序、失败轮次降序、承诺日期升序排序。
func (s *Service) QueryPendingWorkOrders() ([]*domain.WorkOrder, error) {
	all, err := s.store.ListWorkOrders(func(wo *domain.WorkOrder) bool {
		if wo.Status == domain.StatusReleased {
			return false
		}
		occupySpare := wo.SparePartSerial != ""
		waitRetest := wo.FailureCount > 0 && wo.Status == domain.StatusTested
		return occupySpare || waitRetest
	})
	if err != nil {
		return nil, err
	}

	sort.SliceStable(all, func(i, j int) bool {
		ai, aj := all[i], all[j]
		// 线路等级优先级降序（A>B>C）
		pi, pj := aiRelayLineGradePriority(s, ai.RelayID), aiRelayLineGradePriority(s, aj.RelayID)
		if pi != pj {
			return pi > pj
		}
		// 失败轮次降序
		if ai.FailureCount != aj.FailureCount {
			return ai.FailureCount > aj.FailureCount
		}
		// 承诺日期升序
		if !ai.CommittedDate.Equal(aj.CommittedDate) {
			return ai.CommittedDate.Before(aj.CommittedDate)
		}
		// 稳定排序：按 ID 作为最后保证
		return ai.ID < aj.ID
	})
	return all, nil
}

// aiRelayLineGradePriority 辅助：通过工单关联继电器获取线路等级优先级。
func aiRelayLineGradePriority(s *Service, relayID string) int {
	relay, err := s.store.GetRelay(relayID)
	if err != nil {
		return 0
	}
	return relay.LineGrade.Priority()
}

// findBatchByCode 通过批次代码查找批次。
func (s *Service) findBatchByCode(code string) (*domain.Batch, error) {
	all, err := s.store.ListBatches()
	if err != nil {
		return nil, err
	}
	for _, batch := range all {
		if batch.Code == code {
			return batch, nil
		}
	}
	return nil, domain.ErrNotFound
}
