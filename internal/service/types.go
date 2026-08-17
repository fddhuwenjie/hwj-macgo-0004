package service

// TestReadingInput 试验读数输入。
type TestReadingInput struct {
	Parameter       string  `json:"parameter"`
	Value           float64 `json:"value"`
	StandardVersion string  `json:"standard_version"`
}
