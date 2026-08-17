package domain

import "time"

// WorkOrderStatus 工单状态。
type WorkOrderStatus string

const (
	StatusCreated        WorkOrderStatus = "Created"
	StatusDisassembled   WorkOrderStatus = "Disassembled"
	StatusPartsReplaced  WorkOrderStatus = "PartsReplaced"
	StatusTested         WorkOrderStatus = "Tested"
	StatusReviewed       WorkOrderStatus = "Reviewed"
	StatusReleased       WorkOrderStatus = "Released"
)

// WorkOrder 检修工单。
type WorkOrder struct {
	ID                   string          `json:"id"`
	RelayID              string          `json:"relay_id"`
	BatchID              string          `json:"batch_id"`
	Status               WorkOrderStatus `json:"status"`
	CurrentRound         int             `json:"current_round"` // 初始为1
	FailureCount         int             `json:"failure_count"`
	CommittedDate        time.Time       `json:"committed_date"`
	SparePartSerial      string          `json:"spare_part_serial,omitempty"`
	LockedStandardVersion string         `json:"locked_standard_version"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}
