package app

// APIKeyUsageDetail is the per-key model-proxy usage dashboard payload.
type APIKeyUsageDetail struct {
	Key        *APIKey            `json:"key"`
	Range      APIKeyUsageRange   `json:"range"`
	Summary    APIKeyUsageSummary `json:"summary"`
	Series     []APIKeyUsagePoint `json:"series"`
	ByType     []APIKeyUsageType  `json:"by_type"`
	ByModel    []APIKeyUsageModel `json:"by_model"`
	RecentRuns []APIKeyUsageRun   `json:"recent_runs"`
}

type APIKeyUsageRange struct {
	From   *string `json:"from"`
	To     *string `json:"to"`
	Bucket string  `json:"bucket"`
}

type APIKeyUsageSummary struct {
	ConversationCount int64    `db:"conversation_count" json:"conversation_count"`
	RunCount          int64    `db:"run_count" json:"run_count"`
	CompletedRuns     int64    `db:"completed_runs" json:"completed_runs"`
	FailedRuns        int64    `db:"failed_runs" json:"failed_runs"`
	PendingRuns       int64    `db:"pending_runs" json:"pending_runs"`
	InputTokens       int64    `db:"input_tokens" json:"input_tokens"`
	OutputTokens      int64    `db:"output_tokens" json:"output_tokens"`
	ReasoningTokens   int64    `db:"reasoning_tokens" json:"reasoning_tokens"`
	CachedTokens      int64    `db:"cached_tokens" json:"cached_tokens"`
	TotalTokens       int64    `db:"total_tokens" json:"total_tokens"`
	TotalInputTokens  int64    `db:"total_input_tokens" json:"total_input_tokens"`
	CacheHitRate      *float64 `db:"-" json:"cache_hit_rate"`
	AvgLatencyMS      float64  `db:"avg_latency_ms" json:"avg_latency_ms"`
	AvgTokensPerRun   float64  `db:"-" json:"avg_tokens_per_run"`
	FirstCallAt       *string  `db:"first_call_at" json:"first_call_at"`
	LastCallAt        *string  `db:"last_call_at" json:"last_call_at"`
}

type APIKeyUsagePoint struct {
	Bucket           string   `db:"bucket" json:"bucket"`
	Runs             int64    `db:"runs" json:"runs"`
	Completed        int64    `db:"completed" json:"completed"`
	Failed           int64    `db:"failed" json:"failed"`
	Pending          int64    `db:"pending" json:"pending"`
	InputTokens      int64    `db:"input_tokens" json:"input_tokens"`
	OutputTokens     int64    `db:"output_tokens" json:"output_tokens"`
	ReasoningTokens  int64    `db:"reasoning_tokens" json:"reasoning_tokens"`
	CachedTokens     int64    `db:"cached_tokens" json:"cached_tokens"`
	TotalTokens      int64    `db:"total_tokens" json:"total_tokens"`
	TotalInputTokens int64    `db:"total_input_tokens" json:"total_input_tokens"`
	CacheHitRate     *float64 `db:"-" json:"cache_hit_rate"`
}

type APIKeyUsageType struct {
	CallType         string   `db:"call_type" json:"call_type"`
	Runs             int64    `db:"runs" json:"runs"`
	Completed        int64    `db:"completed" json:"completed"`
	Failed           int64    `db:"failed" json:"failed"`
	Pending          int64    `db:"pending" json:"pending"`
	InputTokens      int64    `db:"input_tokens" json:"input_tokens"`
	OutputTokens     int64    `db:"output_tokens" json:"output_tokens"`
	ReasoningTokens  int64    `db:"reasoning_tokens" json:"reasoning_tokens"`
	CachedTokens     int64    `db:"cached_tokens" json:"cached_tokens"`
	TotalTokens      int64    `db:"total_tokens" json:"total_tokens"`
	TotalInputTokens int64    `db:"total_input_tokens" json:"total_input_tokens"`
	CacheHitRate     *float64 `db:"-" json:"cache_hit_rate"`
	AvgLatencyMS     float64  `db:"avg_latency_ms" json:"avg_latency_ms"`
}

type APIKeyUsageModel struct {
	ModelID          string   `db:"model_id" json:"model_id"`
	ModelName        string   `db:"model_name" json:"model_name"`
	ProviderID       string   `db:"provider_id" json:"provider_id"`
	ProviderName     string   `db:"provider_name" json:"provider_name"`
	Runs             int64    `db:"runs" json:"runs"`
	Completed        int64    `db:"completed" json:"completed"`
	Failed           int64    `db:"failed" json:"failed"`
	Pending          int64    `db:"pending" json:"pending"`
	InputTokens      int64    `db:"input_tokens" json:"input_tokens"`
	OutputTokens     int64    `db:"output_tokens" json:"output_tokens"`
	ReasoningTokens  int64    `db:"reasoning_tokens" json:"reasoning_tokens"`
	CachedTokens     int64    `db:"cached_tokens" json:"cached_tokens"`
	TotalTokens      int64    `db:"total_tokens" json:"total_tokens"`
	TotalInputTokens int64    `db:"total_input_tokens" json:"total_input_tokens"`
	CacheHitRate     *float64 `db:"-" json:"cache_hit_rate"`
	AvgLatencyMS     float64  `db:"avg_latency_ms" json:"avg_latency_ms"`
}

type APIKeyUsageRun struct {
	ID                string  `db:"id" json:"id"`
	ConversationID    string  `db:"conversation_id" json:"conversation_id"`
	ConversationTitle string  `db:"conversation_title" json:"conversation_title"`
	CreatedAt         string  `db:"created_at" json:"created_at"`
	Protocol          string  `db:"protocol" json:"protocol"`
	CallType          string  `db:"call_type" json:"call_type"`
	ModelID           string  `db:"model_id" json:"model_id"`
	ModelName         string  `db:"model_name" json:"model_name"`
	ProviderID        string  `db:"provider_id" json:"provider_id"`
	ProviderName      string  `db:"provider_name" json:"provider_name"`
	Status            string  `db:"status" json:"status"`
	InputTokens       int64   `db:"input_tokens" json:"input_tokens"`
	OutputTokens      int64   `db:"output_tokens" json:"output_tokens"`
	ReasoningTokens   int64   `db:"reasoning_tokens" json:"reasoning_tokens"`
	CachedTokens      int64   `db:"cached_tokens" json:"cached_tokens"`
	TotalTokens       int64   `db:"total_tokens" json:"total_tokens"`
	LatencyMS         *int    `db:"latency_ms" json:"latency_ms"`
	FinishReason      *string `db:"finish_reason" json:"finish_reason"`
	Error             *string `db:"error" json:"error"`
}
