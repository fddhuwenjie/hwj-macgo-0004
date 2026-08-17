package domain

import "time"

// Batch 送检批次，锁定后不可再添加继电器。
type Batch struct {
	ID              string    `json:"id"`
	Code            string    `json:"code"`
	StandardVersion string    `json:"standard_version"`
	Locked          bool      `json:"locked"`
	CreatedAt       time.Time `json:"created_at"`
}
