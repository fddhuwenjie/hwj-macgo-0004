package domain

import "time"

// LineGrade 线路等级，用于待办排序。
type LineGrade string

const (
	LineGradeA LineGrade = "A"
	LineGradeB LineGrade = "B"
	LineGradeC LineGrade = "C"
)

var lineGradePriority = map[LineGrade]int{
	LineGradeA: 3,
	LineGradeB: 2,
	LineGradeC: 1,
}

func (l LineGrade) Priority() int {
	if p, ok := lineGradePriority[l]; ok {
		return p
	}
	return 0
}

// Relay 继电器设备。
type Relay struct {
	ID         string    `json:"id"`
	Serial     string    `json:"serial"`
	Model      string    `json:"model"`
	LineGrade  LineGrade `json:"line_grade"`
	BatchID    string    `json:"batch_id"`
	CreatedAt  time.Time `json:"created_at"`
}
