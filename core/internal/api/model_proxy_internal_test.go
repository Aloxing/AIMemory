package api

import (
	"net/http"
	"strings"
	"testing"

	"aimemory/internal/app"
)

func TestJoinModelProxyURL(t *testing.T) {
	cases := []struct {
		base, endpoint, want string
	}{
		{"https://api.openai.com", "/v1/chat/completions", "https://api.openai.com/v1/chat/completions"},
		{"https://api.deepseek.com", "/chat/completions", "https://api.deepseek.com/chat/completions"},
		{"http://127.0.0.1:8000/v1", "/chat/completions", "http://127.0.0.1:8000/v1/chat/completions"},
		{"http://127.0.0.1:8000/v1", "/v1/chat/completions", "http://127.0.0.1:8000/v1/chat/completions"},
		{"https://example.com/gateway", "/v1/chat/completions", "https://example.com/gateway/v1/chat/completions"},
		{"https://example.com/v1/chat/completions", "/v1/chat/completions", "https://example.com/v1/chat/completions"},
	}
	for _, tc := range cases {
		got, err := joinModelProxyURL(tc.base, tc.endpoint)
		if err != nil {
			t.Fatalf("joinModelProxyURL(%q, %q): %v", tc.base, tc.endpoint, err)
		}
		if got != tc.want {
			t.Fatalf("joinModelProxyURL(%q, %q) = %q, want %q", tc.base, tc.endpoint, got, tc.want)
		}
	}
	if _, err := joinModelProxyURL("", "/v1/chat/completions"); err == nil {
		t.Fatalf("empty provider base URL should fail")
	}
}

func TestModelProxyProviderAuthHeaders(t *testing.T) {
	cases := []struct {
		auth, header, want string
	}{
		{"bearer", "Authorization", "Bearer secret-value"},
		{"x-api-key", "x-api-key", "secret-value"},
		{"x-goog-api-key", "x-goog-api-key", "secret-value"},
		{"custom", "Authorization", "Bearer secret-value"},
	}
	for _, tc := range cases {
		request, _ := http.NewRequest(http.MethodPost, "https://provider.test/v1/chat/completions", nil)
		applyModelProxyProviderAuth(request, app.Provider{AuthenticationType: tc.auth}, "secret-value")
		if got := request.Header.Get(tc.header); got != tc.want {
			t.Fatalf("auth %s header %s = %q, want %q", tc.auth, tc.header, got, tc.want)
		}
	}
	request, _ := http.NewRequest(http.MethodPost, "https://provider.test/v1/chat/completions", nil)
	applyModelProxyProviderAuth(request, app.Provider{AuthenticationType: "bearer"}, "")
	if got := request.Header.Get("Authorization"); got != "" {
		t.Fatalf("empty credential should not set Authorization, got %q", got)
	}
}

func TestModelProxyMediaTokenEstimate(t *testing.T) {
	image := map[string]any{
		"type": "image_url",
		"image_url": map[string]any{
			"url": "data:image/png;base64," + strings.Repeat("A", 100000),
		},
	}
	if got := modelProxyValueTokens(image); got != modelProxyMediaTokenEstimate {
		t.Fatalf("image token estimate = %d, want %d", got, modelProxyMediaTokenEstimate)
	}
	if got, ok := normalizeModelProxyReasoningEffort("medium"); !ok || got != "high" {
		t.Fatalf("medium effort = %q, ok=%v; want high", got, ok)
	}
}

func TestModelProxyFitContextPreservesSystemAndLatestTurn(t *testing.T) {
	large := strings.Repeat("old context ", 200)
	payload := map[string]any{
		"input": []any{
			map[string]any{"role": "system", "content": "KEEP_SYSTEM"},
			map[string]any{"role": "user", "content": large},
			map[string]any{"role": "assistant", "content": large + " reply"},
			map[string]any{"role": "user", "content": "LATEST"},
		},
	}
	truncated, estimate, ok := modelProxyFitContext(modelProxyKindResponses, payload, 200)
	if !truncated || !ok || estimate > 200 {
		t.Fatalf("trim result truncated=%v estimate=%d ok=%v", truncated, estimate, ok)
	}
	items, _ := payload["input"].([]any)
	if len(items) != 2 {
		t.Fatalf("trimmed responses input len = %d, want 2: %+v", len(items), items)
	}
	first, _ := items[0].(map[string]any)
	last, _ := items[1].(map[string]any)
	if first["role"] != "system" || first["content"] != "KEEP_SYSTEM" || last["role"] != "user" || last["content"] != "LATEST" {
		t.Fatalf("trimmed responses input = %+v", items)
	}
}
