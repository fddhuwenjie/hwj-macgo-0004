package store

import (
	"fmt"
	"sync"

	"railservice/internal/domain"
)

// MemoryStore 线程安全内存存储。
type MemoryStore struct {
	mu         sync.Mutex
	batches    map[string]*domain.Batch
	relays     map[string]*domain.Relay
	workOrders map[string]*domain.WorkOrder
	spareParts map[string]*domain.SparePart
	readings   map[string][]domain.TestReading // key: workOrderID
	releases   map[string]*domain.ReleaseRecord
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		batches:    make(map[string]*domain.Batch),
		relays:     make(map[string]*domain.Relay),
		workOrders: make(map[string]*domain.WorkOrder),
		spareParts: make(map[string]*domain.SparePart),
		readings:   make(map[string][]domain.TestReading),
		releases:   make(map[string]*domain.ReleaseRecord),
	}
}

func (s *MemoryStore) CreateBatch(b *domain.Batch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.batches[b.ID]; exists {
		return fmt.Errorf("批处理ID已存在")
	}
	s.batches[b.ID] = b
	return nil
}

func (s *MemoryStore) GetBatch(id string) (*domain.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.batches[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return b, nil
}

func (s *MemoryStore) ListBatches() ([]*domain.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]*domain.Batch, 0, len(s.batches))
	for _, batch := range s.batches {
		result = append(result, batch)
	}
	return result, nil
}

func (s *MemoryStore) LockBatch(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.batches[id]
	if !ok {
		return domain.ErrNotFound
	}
	b.Locked = true
	return nil
}

func (s *MemoryStore) CreateRelay(r *domain.Relay) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.relays[r.ID]; exists {
		return fmt.Errorf("继电器ID已存在")
	}
	s.relays[r.ID] = r
	return nil
}

func (s *MemoryStore) GetRelay(id string) (*domain.Relay, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.relays[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return r, nil
}

func (s *MemoryStore) CreateWorkOrder(wo *domain.WorkOrder) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.workOrders[wo.ID]; exists {
		return fmt.Errorf("工单ID已存在")
	}
	s.workOrders[wo.ID] = wo
	return nil
}

func (s *MemoryStore) GetWorkOrder(id string) (*domain.WorkOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	wo, ok := s.workOrders[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return wo, nil
}

func (s *MemoryStore) UpdateWorkOrder(wo *domain.WorkOrder) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.workOrders[wo.ID]; !ok {
		return domain.ErrNotFound
	}
	s.workOrders[wo.ID] = wo
	return nil
}

// AllocateSparePart 原子操作：备件 InStock -> Allocated，并设置工单的 SparePartSerial。
func (s *MemoryStore) AllocateSparePart(spareSerial, workOrderID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	sp, ok := s.spareParts[spareSerial]
	if !ok {
		return domain.ErrNotFound
	}
	if sp.Status != domain.SpareInStock {
		return domain.ErrSpareAlreadyUsed
	}
	wo, ok := s.workOrders[workOrderID]
	if !ok {
		return domain.ErrNotFound
	}

	sp.Status = domain.SpareAllocated
	sp.AllocatedWorkOrder = workOrderID
	wo.SparePartSerial = spareSerial
	s.spareParts[spareSerial] = sp
	s.workOrders[workOrderID] = wo
	return nil
}

// RevertSparePartAllocation 原子操作：备件 Allocated -> InStock，并清空工单的 SparePartSerial。
func (s *MemoryStore) RevertSparePartAllocation(workOrderID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	wo, ok := s.workOrders[workOrderID]
	if !ok {
		return domain.ErrNotFound
	}
	if wo.SparePartSerial == "" {
		return fmt.Errorf("工单未占用备件")
	}
	sp, ok := s.spareParts[wo.SparePartSerial]
	if !ok {
		return domain.ErrNotFound
	}
	if sp.Status != domain.SpareAllocated || sp.AllocatedWorkOrder != workOrderID {
		return fmt.Errorf("备件状态不一致")
	}

	sp.Status = domain.SpareInStock
	sp.AllocatedWorkOrder = ""
	wo.SparePartSerial = ""
	s.spareParts[sp.SerialNo] = sp
	s.workOrders[workOrderID] = wo
	return nil
}

func (s *MemoryStore) ConsumeSparePart(serial string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sp, ok := s.spareParts[serial]
	if !ok {
		return domain.ErrNotFound
	}
	if sp.Status != domain.SpareAllocated {
		return fmt.Errorf("备件未处于已占用状态")
	}
	sp.Status = domain.SpareConsumed
	sp.AllocatedWorkOrder = ""
	s.spareParts[serial] = sp
	return nil
}

func (s *MemoryStore) SaveTestReadings(readings []domain.TestReading) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(readings) == 0 {
		return nil
	}
	key, round := readings[0].WorkOrderID, readings[0].Round
	list := s.readings[key]
	// 保留其他轮次的读数历史，仅替换本轮读数（同一轮次重新提交时覆盖旧值）。
	newList := make([]domain.TestReading, 0, len(list)+len(readings))
	for _, existing := range list {
		if existing.Round != round {
			newList = append(newList, existing)
		}
	}
	newList = append(newList, readings...)
	s.readings[key] = newList
	return nil
}

func (s *MemoryStore) GetTestReadings(workOrderID string, round int) ([]domain.TestReading, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.readings[workOrderID]
	var result []domain.TestReading
	for _, r := range list {
		if r.Round == round {
			result = append(result, r)
		}
	}
	return result, nil
}

func (s *MemoryStore) CreateReleaseRecord(rec *domain.ReleaseRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.releases[rec.ID]; exists {
		return fmt.Errorf("放行记录ID已存在")
	}
	s.releases[rec.ID] = rec
	return nil
}

func (s *MemoryStore) ListWorkOrders(filter func(*domain.WorkOrder) bool) ([]*domain.WorkOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]*domain.WorkOrder, 0, len(s.workOrders))
	for _, wo := range s.workOrders {
		if filter == nil || filter(wo) {
			result = append(result, wo)
		}
	}
	return result, nil
}

func (s *MemoryStore) ListSpareParts() ([]*domain.SparePart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]*domain.SparePart, 0, len(s.spareParts))
	for _, sp := range s.spareParts {
		result = append(result, sp)
	}
	return result, nil
}

// 备件添加方法供测试或初始化使用（可选）
func (s *MemoryStore) AddSparePart(sp *domain.SparePart) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.spareParts[sp.SerialNo]; exists {
		return fmt.Errorf("备件序列号已存在")
	}
	s.spareParts[sp.SerialNo] = sp
	return nil
}
