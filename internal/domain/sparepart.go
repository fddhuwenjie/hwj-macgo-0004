package domain

// SparePartStatus 备件状态。
type SparePartStatus string

const (
	SpareInStock   SparePartStatus = "InStock"
	SpareAllocated SparePartStatus = "Allocated"
	SpareConsumed  SparePartStatus = "Consumed"
)

// SparePart 备件库存项。
type SparePart struct {
	SerialNo           string          `json:"serial_no"`
	Status             SparePartStatus `json:"status"`
	AllocatedWorkOrder string          `json:"allocated_work_order,omitempty"`
}
