package domain

import "time"

// ReleaseRecord 放行记录。
type ReleaseRecord struct {
	ID         string    `json:"id"`
	WorkOrderID string   `json:"work_order_id"`
	ReleasedAt time.Time `json:"released_at"`
}
