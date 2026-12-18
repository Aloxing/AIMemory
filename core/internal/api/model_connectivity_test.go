package api_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelConnectionTest(t *testing.T) {
	e := newTestEnv(t)
	upstream, capture := newNonStreamProxyUpstream(t)
	providerID := createModelProxyProvider(t, e, "Connection Test Provider", upstream.URL, []string{"openai_chat_completions", "openai_responses"})
	modelID := createModelProxyModel(t, e, providerID, "proxy-test-model", []string{"openai_chat_completions", "openai_responses"})

	type connectionTestResult struct {
		OK         bool   `json:"ok"`
		ModelID    string `json:"model_id"`
		ProviderID string `json:"provider_id"`
		Protocol   string `json:"protocol"`
		Endpoint   string `json:"endpoint"`
		HTTPStatus int    `json:"http_status"`
		LatencyMS  int64  `json:"latency_ms"`
		Message    string `json:"message"`
		Error      string `json:"error"`
		TestedAt   string `json:"tested_at"`
		RequestID  string `json:"request_id"`
		Usage      *struct {
			InputTokens     *int64 `json:"input_tokens"`
			OutputTokens    *int64 `json:"output_tokens"`
			ReasoningTokens *int64 `json:"reasoning_tokens"`
			CachedTokens    *int64 `json:"cached_tokens"`
			TotalTokens     *int64 `json:"total_tokens"`
		} `json:"usage"`
	}

	status, body := e.call(http.MethodPost, "/api/v1/models/"+modelID+"/test", "service", map[string]any{
		"protocol": "openai_chat_completions",
	})
	requireStatus(t, "test model chat connection", status, http.StatusOK, body)
	chat := decode[connectionTestResult](t, body, "test model chat connection")
	if !chat.OK || chat.ModelID != modelID || chat.ProviderID != providerID ||
		chat.Protocol != "openai_chat_completions" || chat.HTTPStatus != http.StatusOK ||
		!strings.HasSuffix(chat.Endpoint, "/v1/chat/completions") || chat.Message != "连接成功" ||
		chat.Error != "" || chat.TestedAt == "" || chat.Usage == nil ||
		chat.Usage.InputTokens == nil || *chat.Usage.InputTokens != 10 ||
		chat.Usage.OutputTokens == nil || *chat.Usage.OutputTokens != 5 ||
		chat.Usage.ReasoningTokens == nil || *chat.Usage.ReasoningTokens != 2 ||
		chat.Usage.TotalTokens == nil || *chat.Usage.TotalTokens != 15 {
		t.Fatalf("chat connection test = %+v", chat)
	}
	requests := capture.all()
	if len(requests) != 1 || requests[0].path != "/v1/chat/completions" ||
		requests[0].body["max_tokens"] != float64(1) || requests[0].body["stream"] != false {
		t.Fatalf("connection test upstream request = %+v", requests)
	}

	status, body = e.call(http.MethodPost, "/api/v1/models/"+modelID+"/test", "service", map[string]any{
		"protocol": "openai_responses",
	})
	requireStatus(t, "test model responses connection", status, http.StatusOK, body)
	responses := decode[connectionTestResult](t, body, "test model responses connection")
	if !responses.OK || responses.Protocol != "openai_responses" || responses.HTTPStatus != http.StatusOK ||
		!strings.HasSuffix(responses.Endpoint, "/v1/responses") || responses.Usage == nil ||
		responses.Usage.TotalTokens == nil || *responses.Usage.TotalTokens != 18 {
		t.Fatalf("responses connection test = %+v", responses)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM conversations`); n != 0 {
		t.Fatalf("connection tests created %d conversations, want 0", n)
	}

	status, body = e.call(http.MethodPost, "/api/v1/models/"+modelID+"/test", "service", map[string]any{
		"protocol": "custom",
	})
	requireStatus(t, "reject unsupported test protocol", status, http.StatusBadRequest, body)
}

func TestModelConnectionTestProviderError(t *testing.T) {
	e := newTestEnv(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"invalid api key","code":"invalid_api_key"}}`)
	}))
	t.Cleanup(upstream.Close)
	providerID := createModelProxyProvider(t, e, "Failing Connection Provider", upstream.URL, []string{"openai_chat_completions"})
	modelID := createModelProxyModel(t, e, providerID, "proxy-test-model", []string{"openai_chat_completions"})

	status, body := e.call(http.MethodPost, "/api/v1/models/"+modelID+"/test", "service", map[string]any{
		"protocol": "openai_chat_completions",
	})
	requireStatus(t, "test model failed connection", status, http.StatusOK, body)
	result := decode[struct {
		OK         bool   `json:"ok"`
		HTTPStatus int    `json:"http_status"`
		Message    string `json:"message"`
		Error      string `json:"error"`
	}](t, body, "test model failed connection")
	if result.OK || result.HTTPStatus != http.StatusUnauthorized || result.Message != "连接失败" ||
		!strings.Contains(result.Error, "invalid api key") || !strings.Contains(result.Error, "invalid_api_key") {
		t.Fatalf("failed connection test = %+v", result)
	}
}
