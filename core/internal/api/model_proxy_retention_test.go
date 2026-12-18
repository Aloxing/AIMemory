package api_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setProxyRetention(t *testing.T, e *testEnv, maxMB, maxRecords int64) []byte {
	t.Helper()
	status, body := e.call(http.MethodPut, "/api/v1/system/settings/retention", "service", map[string]any{
		"value": map[string]any{
			"model_proxy_max_mb":      maxMB,
			"model_proxy_max_records": maxRecords,
		},
	})
	requireStatus(t, "update retention settings", status, http.StatusOK, body)
	return body
}

func proxyRetentionKeyID(t *testing.T, e *testEnv, name string) string {
	t.Helper()
	var id string
	if err := e.svc.DB().Get(&id, `SELECT id FROM api_keys WHERE name = ?`, name); err != nil {
		t.Fatalf("load API key id for %s: %v", name, err)
	}
	return id
}

type proxyRetentionUsageSummary struct {
	Summary struct {
		ConversationCount int64 `json:"conversation_count"`
		RunCount          int64 `json:"run_count"`
		TotalTokens       int64 `json:"total_tokens"`
	} `json:"summary"`
	RecentRuns []any `json:"recent_runs"`
}

func proxyRetentionUsage(t *testing.T, e *testEnv, keyID string) proxyRetentionUsageSummary {
	t.Helper()
	status, body := e.call(http.MethodGet, "/api/v1/api-keys/"+keyID+"/usage", "service", nil)
	requireStatus(t, "API key usage", status, http.StatusOK, body)
	return decode[proxyRetentionUsageSummary](t, body, "API key usage")
}

type proxyRetentionCardUsage struct {
	ConversationCount int64 `json:"conversation_count"`
	RunCount          int64 `json:"run_count"`
	TotalTokens       int64 `json:"total_tokens"`
}

func proxyRetentionCardUsageFor(t *testing.T, e *testEnv, name string) proxyRetentionCardUsage {
	t.Helper()
	status, body := e.call(http.MethodGet, "/api/v1/api-keys", "service", nil)
	requireStatus(t, "list API keys", status, http.StatusOK, body)
	list := decode[struct {
		Items []struct {
			Name  string                  `json:"name"`
			Usage proxyRetentionCardUsage `json:"usage"`
		} `json:"items"`
	}](t, body, "list API keys")
	for _, item := range list.Items {
		if item.Name == name {
			return item.Usage
		}
	}
	t.Fatalf("API key %q missing from list", name)
	return proxyRetentionCardUsage{}
}

func proxyActiveConversationCount(t *testing.T, e *testEnv) int {
	t.Helper()
	return proxyCount(t, e, `
		SELECT COUNT(*) FROM conversations
		WHERE deleted_at IS NULL
			AND json_extract(metadata, '$.origin') = 'model_proxy'
			AND COALESCE(json_extract(metadata, '$.retention_archived'), 0) = 0`)
}

type proxyRetentionDashboard struct {
	RunCount        int    `json:"run_count"`
	TotalTokens     *int64 `json:"total_tokens"`
	InputTokens     *int64 `json:"input_tokens"`
	OutputTokens    *int64 `json:"output_tokens"`
	ReasoningTokens *int64 `json:"reasoning_tokens"`
	Daily           []struct {
		TotalTokens int64 `json:"total_tokens"`
	} `json:"daily"`
	ModelUsage []struct {
		TotalTokens *int64 `json:"total_tokens"`
	} `json:"model_usage"`
}

func proxyRetentionDashboardStats(t *testing.T, e *testEnv) proxyRetentionDashboard {
	t.Helper()
	status, body := e.call(http.MethodGet, "/api/v1/dashboard", "service", nil)
	requireStatus(t, "dashboard", status, http.StatusOK, body)
	return decode[proxyRetentionDashboard](t, body, "dashboard")
}

func assertCumulativeTokenStats(t *testing.T, stats proxyRetentionDashboard, wantRuns int, wantTokens int64) {
	t.Helper()
	if stats.RunCount != wantRuns {
		t.Fatalf("dashboard run_count = %d, want %d", stats.RunCount, wantRuns)
	}
	if stats.TotalTokens == nil || *stats.TotalTokens != wantTokens {
		t.Fatalf("dashboard total_tokens = %v, want %d", stats.TotalTokens, wantTokens)
	}
	if stats.InputTokens == nil || *stats.InputTokens != 40 ||
		stats.OutputTokens == nil || *stats.OutputTokens != 20 ||
		stats.ReasoningTokens == nil || *stats.ReasoningTokens != 8 {
		t.Fatalf("dashboard token breakdown = input=%v output=%v reasoning=%v", stats.InputTokens, stats.OutputTokens, stats.ReasoningTokens)
	}
	var daily, perModel int64
	for _, point := range stats.Daily {
		daily += point.TotalTokens
	}
	for _, item := range stats.ModelUsage {
		if item.TotalTokens != nil {
			perModel += *item.TotalTokens
		}
	}
	if daily != wantTokens || perModel != wantTokens {
		t.Fatalf("dashboard daily/model usage totals = %d/%d, want %d", daily, perModel, wantTokens)
	}
}

func TestModelProxyRetentionEvictsOldestProxyConversations(t *testing.T) {
	e := newTestEnv(t)
	upstream, _ := newNonStreamProxyUpstream(t)
	defer upstream.Close()
	projectID := createProject(t, e, "Retention Project")
	providerID := createModelProxyProvider(t, e, "Retention Provider", upstream.URL, []string{"openai_chat_completions"})
	createModelProxyModel(t, e, providerID, "retention-test-model", []string{"openai_chat_completions"})
	key := createAPIKeyWithScopes(t, e, "retention-key", projectID, []string{"model:invoke"})
	keyID := proxyRetentionKeyID(t, e, "retention-key")
	setProxyRetention(t, e, 1024, 2)

	for i := 0; i < 4; i++ {
		status, _, body := proxyCall(t, e, http.MethodPost, "/v1/chat/completions", "key:"+key, map[string]any{
			"model":    "retention-test-model",
			"stream":   false,
			"messages": []any{map[string]any{"role": "user", "content": strings.Repeat("retention ", i+1)}},
		}, nil)
		requireStatus(t, "proxy call", status, http.StatusOK, body)
	}

	// Four calls are recorded, but only two are active; the older two are
	// compacted tombstones kept for usage statistics.
	if n := proxyActiveConversationCount(t, e); n != 2 {
		t.Fatalf("active proxy conversations = %d, want 2", n)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM conversations`); n != 4 {
		t.Fatalf("all proxy conversations = %d, want 4", n)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM model_runs`); n != 4 {
		t.Fatalf("model runs = %d, want 4", n)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM model_runs WHERE deleted_at IS NULL`); n != 2 {
		t.Fatalf("active model runs = %d, want 2", n)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM model_requests`); n != 2 {
		t.Fatalf("model requests = %d, want 2", n)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM usage_records`); n != 4 {
		t.Fatalf("usage records = %d, want 4", n)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM messages`); n == 0 {
		t.Fatalf("messages for retained conversations are missing")
	}
	// One request/response raw file pair remains for each active run.
	for _, kind := range []string{"requests", "responses"} {
		entries, err := os.ReadDir(filepath.Join(e.store.DataDir, "raw", kind))
		if err != nil {
			t.Fatalf("read raw %s dir: %v", kind, err)
		}
		if len(entries) != 2 {
			t.Fatalf("raw %s files = %d, want 2", kind, len(entries))
		}
	}

	// API key totals cover every call, including compacted history.
	usage := proxyRetentionUsage(t, e, keyID)
	if usage.Summary.RunCount != 4 || usage.Summary.ConversationCount != 4 ||
		usage.Summary.TotalTokens != 60 || len(usage.RecentRuns) != 4 {
		t.Fatalf("API key usage after retention = %+v, want 4 runs and 60 tokens", usage.Summary)
	}
	card := proxyRetentionCardUsageFor(t, e, "retention-key")
	if card.RunCount != 4 || card.ConversationCount != 4 || card.TotalTokens != 60 {
		t.Fatalf("API key card usage after retention = %+v, want 4 runs and 60 tokens", card)
	}
	assertCumulativeTokenStats(t, proxyRetentionDashboardStats(t, e), 4, 60)

	// Sidebar/status usage is reported from the active recorded byte metadata.
	status, body := e.call(http.MethodGet, "/api/v1/system/status", "service", nil)
	requireStatus(t, "system status", status, http.StatusOK, body)
	statusUsage := decode[struct {
		ModelProxyRecords       int   `json:"model_proxy_records"`
		ModelProxyRecordedBytes int64 `json:"model_proxy_recorded_bytes"`
	}](t, body, "system status")
	if statusUsage.ModelProxyRecords != 2 || statusUsage.ModelProxyRecordedBytes <= 0 {
		t.Fatalf("proxy usage status = %+v", statusUsage)
	}

	// Lowering the policy is applied immediately by UpdateSetting.
	setProxyRetention(t, e, 1024, 1)
	if n := proxyActiveConversationCount(t, e); n != 1 {
		t.Fatalf("active proxy conversations after lowering limit = %d, want 1", n)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM conversations`); n != 4 {
		t.Fatalf("historical conversations after lowering limit = %d, want 4", n)
	}
	usage = proxyRetentionUsage(t, e, keyID)
	if usage.Summary.RunCount != 4 || usage.Summary.TotalTokens != 60 {
		t.Fatalf("API key usage must survive lowering the limit: %+v", usage.Summary)
	}
	card = proxyRetentionCardUsageFor(t, e, "retention-key")
	if card.RunCount != 4 || card.TotalTokens != 60 {
		t.Fatalf("API key card totals must survive lowering the limit: %+v", card)
	}
	assertCumulativeTokenStats(t, proxyRetentionDashboardStats(t, e), 4, 60)

	// Soft-deleting the last active proxy conversation must not erase token
	// statistics from the dashboard either.
	var activeConvID string
	if err := e.svc.DB().Get(&activeConvID, `
		SELECT id FROM conversations
		WHERE deleted_at IS NULL AND json_extract(metadata, '$.origin') = 'model_proxy'
		LIMIT 1`); err != nil {
		t.Fatalf("load active proxy conversation: %v", err)
	}
	status, body = e.call(http.MethodDelete, "/api/v1/conversations/"+activeConvID, "service", nil)
	requireStatus(t, "soft-delete remaining proxy conversation", status, http.StatusOK, body)
	if n := proxyActiveConversationCount(t, e); n != 0 {
		t.Fatalf("active proxy conversations after soft delete = %d, want 0", n)
	}
	assertCumulativeTokenStats(t, proxyRetentionDashboardStats(t, e), 4, 60)
	usage = proxyRetentionUsage(t, e, keyID)
	if usage.Summary.RunCount != 4 || usage.Summary.TotalTokens != 60 {
		t.Fatalf("API key usage must survive soft deletion: %+v", usage.Summary)
	}
}

func TestModelProxyRetentionMaintenanceEndpoint(t *testing.T) {
	e := newTestEnv(t)
	upstream, _ := newNonStreamProxyUpstream(t)
	defer upstream.Close()
	projectID := createProject(t, e, "Retention Maintenance Project")
	providerID := createModelProxyProvider(t, e, "Retention Maintenance Provider", upstream.URL, []string{"openai_chat_completions"})
	createModelProxyModel(t, e, providerID, "retention-maintenance-model", []string{"openai_chat_completions"})
	key := createAPIKeyWithScopes(t, e, "retention-maintenance-key", projectID, []string{"model:invoke"})
	keyID := proxyRetentionKeyID(t, e, "retention-maintenance-key")
	setProxyRetention(t, e, 1024, 0)
	for i := 0; i < 2; i++ {
		status, _, body := proxyCall(t, e, http.MethodPost, "/v1/chat/completions", "key:"+key, map[string]any{
			"model":    "retention-maintenance-model",
			"stream":   false,
			"messages": []any{map[string]any{"role": "user", "content": "maintenance retention"}},
		}, nil)
		requireStatus(t, "proxy call", status, http.StatusOK, body)
	}

	// Bypass UpdateSetting's immediate enforcement so the maintenance endpoint
	// has excess records to clean up.
	if _, err := e.svc.DB().Exec(`UPDATE app_settings SET value = ? WHERE key = 'retention'`,
		`{"model_proxy_max_mb":1024,"model_proxy_max_records":1}`); err != nil {
		t.Fatalf("lower retention setting: %v", err)
	}
	status, body := e.call(http.MethodPost, "/api/v1/system/maintenance/prune-model-proxy", "service", nil)
	requireStatus(t, "prune model proxy", status, http.StatusOK, body)
	result := decode[struct {
		Action                           string `json:"action"`
		ModelProxyConversationsCompacted int64  `json:"model_proxy_conversations_compacted"`
		Vacuumed                         bool   `json:"vacuumed"`
	}](t, body, "prune model proxy")
	if result.Action != "prune_model_proxy" || result.ModelProxyConversationsCompacted != 1 || !result.Vacuumed {
		t.Fatalf("prune result = %+v", result)
	}
	if n := proxyActiveConversationCount(t, e); n != 1 {
		t.Fatalf("active proxy conversations after prune = %d, want 1", n)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM usage_records`); n != 2 {
		t.Fatalf("usage records after prune = %d, want 2", n)
	}
	usage := proxyRetentionUsage(t, e, keyID)
	if usage.Summary.RunCount != 2 || usage.Summary.TotalTokens != 30 {
		t.Fatalf("API key usage after maintenance prune = %+v, want 2 runs and 30 tokens", usage.Summary)
	}
}

func TestModelProxyRetentionRejectsNegativeSettings(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.call(http.MethodPut, "/api/v1/system/settings/retention", "service", map[string]any{
		"value": map[string]any{"model_proxy_max_mb": -1},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("negative retention settings status = %d, want 400; body=%s", status, body)
	}
}
