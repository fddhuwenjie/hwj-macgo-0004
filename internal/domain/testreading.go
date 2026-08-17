package domain

import "time"

// TestReading 试验读数。
type TestReading struct {
	ID              string    `json:"id"`
	WorkOrderID     string    `json:"work_order_id"`
	Round           int       `json:"round"`
	Parameter       string    `json:"parameter"`
	Value           float64   `json:"value"`
	StandardVersion string    `json:"standard_version"`
	RecordedAt      time.Time `json:"recorded_at"`
}

// RequiredParameters 各标准版本必测参数。
var RequiredParameters = map[string][]string{
	"v1": {"Voltage", "Current", "Resistance"},
	"v2": {"Voltage", "Current", "Insulation"},
	"v3": {"Voltage", "Current", "Resistance", "Insulation"},
}
