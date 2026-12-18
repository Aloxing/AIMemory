package app

// ModelConnectionTestResult is returned by the live model endpoint test. The
// test sends a minimal real request but does not create conversation or usage
// records.
type ModelConnectionTestResult struct {
	OK           bool                      `json:"ok"`
	ModelID      string                    `json:"model_id"`
	ModelName    string                    `json:"model_name"`
	ProviderID   string                    `json:"provider_id"`
	ProviderName string                    `json:"provider_name"`
	Protocol     string                    `json:"protocol"`
	Endpoint     string                    `json:"endpoint"`
	HTTPStatus   int                       `json:"http_status"`
	LatencyMS    int64                     `json:"latency_ms"`
	Message      string                    `json:"message"`
	Error        string                    `json:"error,omitempty"`
	TestedAt     string                    `json:"tested_at"`
	RequestID    string                    `json:"request_id,omitempty"`
	Usage        *ModelConnectionTestUsage `json:"usage,omitempty"`
}

type ModelConnectionTestUsage struct {
	InputTokens     *int64 `json:"input_tokens,omitempty"`
	OutputTokens    *int64 `json:"output_tokens,omitempty"`
	ReasoningTokens *int64 `json:"reasoning_tokens,omitempty"`
	CachedTokens    *int64 `json:"cached_tokens,omitempty"`
	TotalTokens     *int64 `json:"total_tokens,omitempty"`
}
