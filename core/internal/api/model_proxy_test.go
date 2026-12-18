package api_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"aimemory/internal/app"
)

type proxyCapturedRequest struct {
	path          string
	authorization string
	xAPIKey       string
	body          map[string]any
}

type proxyCapture struct {
	mu       sync.Mutex
	requests []proxyCapturedRequest
}

func (c *proxyCapture) add(request *http.Request, body map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requests = append(c.requests, proxyCapturedRequest{
		path: request.URL.Path, authorization: request.Header.Get("Authorization"),
		xAPIKey: request.Header.Get("x-api-key"), body: body,
	})
}

func (c *proxyCapture) all() []proxyCapturedRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]proxyCapturedRequest{}, c.requests...)
}

func createModelProxyProvider(t *testing.T, e *testEnv, name, baseURL string, protocols []string) string {
	t.Helper()
	status, body := e.call(http.MethodPost, "/api/v1/providers", "service", map[string]any{
		"name": name, "base_url": baseURL, "authentication_type": "bearer",
		"enabled": true, "supported_protocols": protocols,
	})
	requireOneOfStatus(t, "create proxy provider", status, body, http.StatusOK, http.StatusCreated)
	out := decode[struct {
		ID string `json:"id"`
	}](t, body, "create proxy provider")
	if out.ID == "" {
		t.Fatalf("provider id missing: %s", body)
	}
	return out.ID
}

func createModelProxyModel(t *testing.T, e *testEnv, providerID, modelName string, protocols []string) string {
	t.Helper()
	status, body := e.call(http.MethodPost, "/api/v1/models", "service", map[string]any{
		"provider_id": providerID, "model_name": modelName, "display_name": modelName,
		"protocols": protocols, "status": "enabled",
	})
	requireOneOfStatus(t, "create proxy model", status, body, http.StatusOK, http.StatusCreated)
	out := decode[struct {
		ID string `json:"id"`
	}](t, body, "create proxy model")
	if out.ID == "" {
		t.Fatalf("model id missing: %s", body)
	}
	return out.ID
}

func proxyCall(t *testing.T, e *testEnv, method, path, auth string, body any, headers map[string]string) (int, http.Header, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal proxy body: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatalf("create proxy request: %v", err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	switch {
	case auth == "service":
		request.Header.Set("X-AIMemory-Token", e.token)
	case strings.HasPrefix(auth, "key:"):
		request.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(auth, "key:"))
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read proxy response: %v", err)
	}
	return response.StatusCode, response.Header, raw
}

func latestProxyRun(t *testing.T, e *testEnv, projectID string) app.ModelRun {
	t.Helper()
	var run app.ModelRun
	if err := e.svc.DB().Get(&run, `SELECT * FROM model_runs WHERE project_id = ? ORDER BY rowid DESC LIMIT 1`, projectID); err != nil {
		t.Fatalf("load latest proxy run: %v", err)
	}
	return run
}

func proxyErrorFields(t *testing.T, body []byte) (string, string) {
	t.Helper()
	var envelope struct {
		Error struct {
			Type string `json:"type"`
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode OpenAI error: %v; body=%s", err, truncate(string(body), 800))
	}
	return envelope.Error.Type, envelope.Error.Code
}

func proxyMessageParts(t *testing.T, e *testEnv, conversationID string) (string, string) {
	t.Helper()
	messages, err := e.svc.ListMessages(context.Background(), conversationID)
	if err != nil {
		t.Fatalf("list proxy conversation messages: %v", err)
	}
	visible := strings.Builder{}
	reasoning := strings.Builder{}
	for _, message := range messages {
		for _, part := range message.Content {
			switch part.Type {
			case "reasoning", "reasoning_summary":
				reasoning.WriteString(part.Text)
			case "text":
				if message.Role == "assistant" {
					visible.WriteString(part.Text)
				}
			}
		}
	}
	return visible.String(), reasoning.String()
}

func proxyCount(t *testing.T, e *testEnv, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.svc.DB().Get(&n, query, args...); err != nil {
		t.Fatalf("count query %q: %v", query, err)
	}
	return n
}

func newNonStreamProxyUpstream(t *testing.T) (*httptest.Server, *proxyCapture) {
	t.Helper()
	capture := &proxyCapture{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid upstream request", http.StatusBadRequest)
			return
		}
		capture.add(r, body)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", "upstream-request-test")
		switch r.URL.Path {
		case "/v1/chat/completions":
			_, _ = io.WriteString(w, `{
				"id":"chatcmpl_proxy","object":"chat.completion","created":1700000000,"model":"proxy-test-model",
				"choices":[{"index":0,"message":{"role":"assistant","content":"hello chat","reasoning_content":"secret chat reasoning"},"finish_reason":"stop"}],
				"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15,"completion_tokens_details":{"reasoning_tokens":2}}
			}`)
		case "/v1/responses":
			_, _ = io.WriteString(w, `{
				"id":"resp_proxy","object":"response","created_at":1700000000,"status":"completed","model":"proxy-test-model",
				"output":[
					{"id":"rs_1","type":"reasoning","summary":[{"type":"summary_text","text":"secret responses reasoning"}]},
					{"id":"msg_1","type":"message","status":"completed","role":"assistant","content":[{"type":"output_text","text":"hello responses","annotations":[]}]}
				],
				"usage":{"input_tokens":12,"output_tokens":6,"total_tokens":18,"output_tokens_details":{"reasoning_tokens":3}}
			}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server, capture
}

func newStreamProxyUpstream(t *testing.T) (*httptest.Server, *proxyCapture) {
	t.Helper()
	capture := &proxyCapture{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid upstream request", http.StatusBadRequest)
			return
		}
		capture.add(r, body)
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		switch r.URL.Path {
		case "/v1/chat/completions":
			chunks := []string{
				`{"id":"chat-stream","object":"chat.completion.chunk","created":1700000001,"model":"stream-test-model","choices":[{"index":0,"delta":{"role":"assistant","reasoning_content":"secret "},"finish_reason":null}]}`,
				`{"id":"chat-stream","object":"chat.completion.chunk","created":1700000001,"model":"stream-test-model","choices":[{"index":0,"delta":{"reasoning_content":"thinking"},"finish_reason":null}]}`,
				`{"id":"chat-stream","object":"chat.completion.chunk","created":1700000001,"model":"stream-test-model","choices":[{"index":0,"delta":{"content":"hello"},"finish_reason":null}]}`,
				`{"id":"chat-stream","object":"chat.completion.chunk","created":1700000001,"model":"stream-test-model","choices":[{"index":0,"delta":{"content":" world"},"finish_reason":"stop"}]}`,
				`{"id":"chat-stream","object":"chat.completion.chunk","created":1700000001,"model":"stream-test-model","choices":[],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10,"completion_tokens_details":{"reasoning_tokens":1}}}`,
			}
			for _, chunk := range chunks {
				_, _ = io.WriteString(w, "data: "+chunk+"\n\n")
				if flusher != nil {
					flusher.Flush()
				}
			}
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		case "/v1/responses":
			events := []string{
				"event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp-stream\",\"object\":\"response\",\"status\":\"in_progress\",\"model\":\"stream-test-model\",\"output\":[]}}\n\n",
				"event: response.reasoning_summary_text.delta\ndata: {\"type\":\"response.reasoning_summary_text.delta\",\"delta\":\"secret-response\"}\n\n",
				"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"hello responses\"}\n\n",
				"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp-stream\",\"object\":\"response\",\"status\":\"completed\",\"model\":\"stream-test-model\",\"output\":[{\"id\":\"msg_1\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"hello responses\"}]},{\"id\":\"rs_1\",\"type\":\"reasoning\",\"summary\":[{\"type\":\"summary_text\",\"text\":\"secret-response reasoning\"}]}],\"usage\":{\"input_tokens\":4,\"output_tokens\":6,\"total_tokens\":10}}}\n\n",
			}
			for _, event := range events {
				_, _ = io.WriteString(w, event)
				if flusher != nil {
					flusher.Flush()
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server, capture
}

func TestModelProxyChatAndResponses(t *testing.T) {
	e := newTestEnv(t)
	projectID := createProject(t, e, "模型代理测试项目")
	upstream, capture := newNonStreamProxyUpstream(t)
	providerID := createModelProxyProvider(t, e, "Test Model Provider", upstream.URL, []string{"openai_chat_completions", "openai_responses"})
	modelID := createModelProxyModel(t, e, providerID, "proxy-test-model", []string{"openai_chat_completions", "openai_responses"})
	noReasoningKey := createAPIKeyWithScopes(t, e, "proxy-no-reasoning", projectID, []string{"model:invoke"})
	reasoningKey := createAPIKeyWithScopes(t, e, "proxy-reasoning", projectID, []string{"model:invoke", "reasoning:read"})

	status, _, modelsBody := proxyCall(t, e, http.MethodGet, "/v1/models", "key:"+noReasoningKey, nil, nil)
	requireStatus(t, "GET /v1/models", status, http.StatusOK, modelsBody)
	models := decode[struct {
		Object string `json:"object"`
		Data   []struct {
			ID         string   `json:"id"`
			Object     string   `json:"object"`
			ProviderID string   `json:"provider_id"`
			Protocols  []string `json:"protocols"`
		} `json:"data"`
	}](t, modelsBody, "GET /v1/models")
	if models.Object != "list" || len(models.Data) != 1 || models.Data[0].ID != "proxy-test-model" || models.Data[0].ProviderID != providerID {
		t.Fatalf("models response = %s", modelsBody)
	}

	status, _, chatBody := proxyCall(t, e, http.MethodPost, "/v1/chat/completions", "key:"+noReasoningKey, map[string]any{
		"model": providerID + "/proxy-test-model",
		"messages": []any{
			map[string]any{"role": "user", "content": "hi"},
		},
	}, nil)
	requireStatus(t, "POST /v1/chat/completions", status, http.StatusOK, chatBody)
	if !strings.Contains(string(chatBody), "hello chat") {
		t.Fatalf("chat response missing content: %s", chatBody)
	}
	if strings.Contains(string(chatBody), "secret chat reasoning") {
		t.Fatalf("chat response leaked reasoning without reasoning:read: %s", chatBody)
	}
	requests := capture.all()
	if len(requests) != 1 || requests[0].path != "/v1/chat/completions" {
		t.Fatalf("upstream requests = %+v", requests)
	}
	if requests[0].authorization != "" || requests[0].xAPIKey != "" {
		t.Fatalf("client API key must not be forwarded to provider: %+v", requests[0])
	}
	if got := requests[0].body["model"]; got != "proxy-test-model" {
		t.Fatalf("upstream chat model = %v, want proxy-test-model", got)
	}
	chatRun := latestProxyRun(t, e, projectID)
	if chatRun.Protocol == nil || *chatRun.Protocol != "openai_chat_completions" ||
		chatRun.ProviderID == nil || *chatRun.ProviderID != providerID ||
		chatRun.ModelID == nil || *chatRun.ModelID != modelID {
		t.Fatalf("recorded chat run = %+v", chatRun)
	}
	if chatRun.InputTokens == nil || *chatRun.InputTokens != 10 || chatRun.OutputTokens == nil || *chatRun.OutputTokens != 5 ||
		chatRun.TotalTokens == nil || *chatRun.TotalTokens != 15 || chatRun.ReasoningTokens == nil || *chatRun.ReasoningTokens != 2 {
		t.Fatalf("recorded chat usage = %+v", chatRun)
	}
	if chatRun.ConversationID == nil {
		t.Fatalf("recorded chat run has no conversation: %+v", chatRun)
	}
	var title string
	if err := e.svc.DB().Get(&title, `SELECT title FROM conversations WHERE id = ?`, *chatRun.ConversationID); err != nil {
		t.Fatalf("load chat conversation title: %v", err)
	}
	if !strings.HasPrefix(title, "模型代理 · ") {
		t.Fatalf("default proxy title = %q", title)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM reasoning_records WHERE run_id = ?`, chatRun.ID); n == 0 {
		t.Fatalf("recorded chat run has no reasoning records")
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM stream_events WHERE run_id = ?`, chatRun.ID); n != 0 {
		t.Fatalf("non-stream chat recorded %d stream events, want 0", n)
	}
	visible, reasoning := proxyMessageParts(t, e, *chatRun.ConversationID)
	if !strings.Contains(visible, "hello chat") || !strings.Contains(reasoning, "secret chat reasoning") {
		t.Fatalf("recorded chat messages visible=%q reasoning=%q", visible, reasoning)
	}

	status, _, responsesBody := proxyCall(t, e, http.MethodPost, "/v1/responses", "key:"+reasoningKey, map[string]any{
		"model": "proxy-test-model", "input": "hello", "stream": false,
	}, map[string]string{
		"X-AIMemory-Project": projectID, "X-AIMemory-Provider": providerID, "X-AIMemory-Title": "Proxy Response Title",
	})
	requireStatus(t, "POST /v1/responses", status, http.StatusOK, responsesBody)
	if !strings.Contains(string(responsesBody), "secret responses reasoning") {
		t.Fatalf("responses call with reasoning:read should see reasoning: %s", responsesBody)
	}
	if !strings.Contains(string(responsesBody), "hello responses") {
		t.Fatalf("responses call missing output text: %s", responsesBody)
	}
	requests = capture.all()
	if len(requests) != 2 || requests[1].path != "/v1/responses" || requests[1].body["model"] != "proxy-test-model" {
		t.Fatalf("responses upstream request = %+v", requests)
	}
	responsesRun := latestProxyRun(t, e, projectID)
	if responsesRun.ID == chatRun.ID || responsesRun.Protocol == nil || *responsesRun.Protocol != "openai_responses" ||
		responsesRun.ProviderID == nil || *responsesRun.ProviderID != providerID {
		t.Fatalf("recorded responses run = %+v", responsesRun)
	}
	if responsesRun.InputTokens == nil || *responsesRun.InputTokens != 12 || responsesRun.OutputTokens == nil || *responsesRun.OutputTokens != 6 ||
		responsesRun.TotalTokens == nil || *responsesRun.TotalTokens != 18 || responsesRun.ReasoningTokens == nil || *responsesRun.ReasoningTokens != 3 {
		t.Fatalf("recorded responses usage = %+v", responsesRun)
	}
	if responsesRun.ConversationID == nil {
		t.Fatalf("recorded responses run has no conversation")
	}
	if err := e.svc.DB().Get(&title, `SELECT title FROM conversations WHERE id = ?`, *responsesRun.ConversationID); err != nil {
		t.Fatalf("load responses conversation title: %v", err)
	}
	if title != "Proxy Response Title" {
		t.Fatalf("explicit proxy title = %q", title)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM reasoning_records WHERE run_id = ?`, responsesRun.ID); n == 0 {
		t.Fatalf("recorded responses run has no reasoning records")
	}

	readOnlyKey := createAPIKeyWithScopes(t, e, "proxy-read-only", projectID, []string{"project:read"})
	status, _, forbiddenBody := proxyCall(t, e, http.MethodGet, "/v1/models", "key:"+readOnlyKey, nil, nil)
	if status != http.StatusForbidden {
		t.Fatalf("missing model:invoke status = %d, want 403; body=%s", status, forbiddenBody)
	}
	if errType, errCode := proxyErrorFields(t, forbiddenBody); errType != "invalid_request_error" || errCode != "missing_scope" {
		t.Fatalf("missing scope error = %s/%s; body=%s", errType, errCode, forbiddenBody)
	}

	status, _, missingModelBody := proxyCall(t, e, http.MethodPost, "/v1/chat/completions", "key:"+noReasoningKey, map[string]any{
		"model": "missing-model", "messages": []any{map[string]any{"role": "user", "content": "hi"}},
	}, nil)
	if status != http.StatusNotFound {
		t.Fatalf("unknown model status = %d, want 404; body=%s", status, missingModelBody)
	}
	if errType, errCode := proxyErrorFields(t, missingModelBody); errType != "invalid_request_error" || errCode != "model_not_found" {
		t.Fatalf("unknown model error = %s/%s; body=%s", errType, errCode, missingModelBody)
	}

	status, _, unauthorizedBody := proxyCall(t, e, http.MethodGet, "/v1/models", "", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /v1/models status = %d, want 401; body=%s", status, unauthorizedBody)
	}
	if errType, errCode := proxyErrorFields(t, unauthorizedBody); errType != "authentication_error" || errCode != "invalid_api_key" {
		t.Fatalf("unauthenticated error = %s/%s; body=%s", errType, errCode, unauthorizedBody)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM model_runs WHERE project_id = ?`, projectID); n != 2 {
		t.Fatalf("recorded proxy runs = %d, want 2", n)
	}
}

func TestModelProxyRequestControls(t *testing.T) {
	e := newTestEnv(t)
	projectID := createProject(t, e, "模型代理参数控制测试")
	upstream, capture := newNonStreamProxyUpstream(t)
	providerID := createModelProxyProvider(t, e, "Control Proxy Provider", upstream.URL, []string{"openai_chat_completions", "openai_responses"})
	modelID := createModelProxyModel(t, e, providerID, "proxy-test-model", []string{"openai_chat_completions", "openai_responses"})
	key := createAPIKeyWithScopes(t, e, "proxy-controls-key", projectID, []string{"model:invoke"})

	status, body := e.call(http.MethodPatch, "/api/v1/models/"+modelID, "service", map[string]any{
		"context_length": 4096, "max_output_tokens": 1024,
		"capabilities": map[string]any{"vision": "supported", "audio_input": "unsupported"},
	})
	requireStatus(t, "set proxy model metadata", status, http.StatusOK, body)
	status, _, modelsBody := proxyCall(t, e, http.MethodGet, "/v1/models", "key:"+key, nil, nil)
	requireStatus(t, "GET /v1/models metadata", status, http.StatusOK, modelsBody)
	models := decode[struct {
		Data []struct {
			ID            string            `json:"id"`
			ContextLength *int              `json:"context_length"`
			MaxOutput     *int              `json:"max_output_tokens"`
			Capabilities  map[string]string `json:"capabilities"`
		} `json:"data"`
	}](t, modelsBody, "GET /v1/models metadata")
	if len(models.Data) != 1 || models.Data[0].ContextLength == nil || *models.Data[0].ContextLength != 4096 ||
		models.Data[0].MaxOutput == nil || *models.Data[0].MaxOutput != 1024 ||
		models.Data[0].Capabilities["vision"] != "supported" {
		t.Fatalf("models metadata = %s", modelsBody)
	}

	large := strings.Repeat("old context ", 200)
	messages := []any{
		map[string]any{"role": "system", "content": "KEEP_SYSTEM"},
		map[string]any{"role": "user", "content": large},
		map[string]any{"role": "assistant", "content": large + " reply"},
		map[string]any{"role": "user", "content": large + " followup"},
		map[string]any{"role": "assistant", "content": large + " followup reply"},
		map[string]any{"role": "user", "content": "LATEST"},
	}
	status, headers, chatBody := proxyCall(t, e, http.MethodPost, "/v1/chat/completions", "key:"+key, map[string]any{
		"model": "proxy-test-model", "messages": messages, "stream": false,
		"thinking": map[string]any{"type": "disabled"}, "reasoning_effort": "none",
	}, map[string]string{
		"X-AIMemory-Context-Length":   "300",
		"X-AIMemory-Reasoning-Effort": "high",
	})
	requireStatus(t, "chat with request controls", status, http.StatusOK, chatBody)
	if headers.Get("X-AIMemory-Context-Length") != "300" ||
		headers.Get("X-AIMemory-Context-Truncated") != "true" ||
		headers.Get("X-AIMemory-Context-Estimated-Tokens") == "" ||
		headers.Get("X-AIMemory-Reasoning-Effort") != "high" {
		t.Fatalf("control response headers = %+v", headers)
	}
	requests := capture.all()
	if len(requests) != 1 {
		t.Fatalf("upstream request count after chat = %d, want 1", len(requests))
	}
	upstreamChat := requests[0].body
	if upstreamChat["reasoning_effort"] != "high" {
		t.Fatalf("upstream reasoning_effort = %v", upstreamChat["reasoning_effort"])
	}
	thinking, _ := upstreamChat["thinking"].(map[string]any)
	if thinking == nil || thinking["type"] != "enabled" {
		t.Fatalf("upstream thinking = %+v", upstreamChat["thinking"])
	}
	upstreamMessages, _ := upstreamChat["messages"].([]any)
	if len(upstreamMessages) != 2 {
		t.Fatalf("trimmed chat messages = %d, want 2: %+v", len(upstreamMessages), upstreamMessages)
	}
	first, _ := upstreamMessages[0].(map[string]any)
	last, _ := upstreamMessages[1].(map[string]any)
	if first["role"] != "system" || first["content"] != "KEEP_SYSTEM" || last["role"] != "user" || last["content"] != "LATEST" {
		t.Fatalf("trimmed chat messages = %+v", upstreamMessages)
	}

	status, headers, responsesBody := proxyCall(t, e, http.MethodPost, "/v1/responses", "key:"+key, map[string]any{
		"model": "proxy-test-model", "input": "hello", "stream": false,
		"reasoning": map[string]any{"effort": "high"},
	}, map[string]string{"X-AIMemory-Reasoning-Effort": "none"})
	requireStatus(t, "responses with reasoning header", status, http.StatusOK, responsesBody)
	if headers.Get("X-AIMemory-Reasoning-Effort") != "none" {
		t.Fatalf("responses control header = %+v", headers)
	}
	requests = capture.all()
	if len(requests) != 2 {
		t.Fatalf("upstream request count after responses = %d, want 2", len(requests))
	}
	responsesReasoning, _ := requests[1].body["reasoning"].(map[string]any)
	if responsesReasoning == nil || responsesReasoning["effort"] != "none" {
		t.Fatalf("upstream responses reasoning = %+v", requests[1].body["reasoning"])
	}

	invalidCases := []struct {
		name    string
		path    string
		body    map[string]any
		headers map[string]string
		code    string
	}{
		{
			name: "invalid effort", path: "/v1/chat/completions",
			body:    map[string]any{"model": "proxy-test-model", "messages": []any{map[string]any{"role": "user", "content": "hi"}}},
			headers: map[string]string{"X-AIMemory-Reasoning-Effort": "turbo"}, code: "invalid_reasoning_effort",
		},
		{
			name: "zero context", path: "/v1/chat/completions",
			body:    map[string]any{"model": "proxy-test-model", "messages": []any{map[string]any{"role": "user", "content": "hi"}}},
			headers: map[string]string{"X-AIMemory-Context-Length": "0"}, code: "invalid_context_length",
		},
		{
			name: "context above model", path: "/v1/chat/completions",
			body:    map[string]any{"model": "proxy-test-model", "messages": []any{map[string]any{"role": "user", "content": "hi"}}},
			headers: map[string]string{"X-AIMemory-Context-Length": "5000"}, code: "context_length_exceeds_model",
		},
		{
			name: "responses cannot trim string input", path: "/v1/responses",
			body:    map[string]any{"model": "proxy-test-model", "input": strings.Repeat("long input ", 600)},
			headers: map[string]string{"X-AIMemory-Context-Length": "100"}, code: "context_too_small",
		},
	}
	for _, tc := range invalidCases {
		status, _, invalidBody := proxyCall(t, e, http.MethodPost, tc.path, "key:"+key, tc.body, tc.headers)
		_, code := proxyErrorFields(t, invalidBody)
		if status != http.StatusBadRequest || code != tc.code {
			t.Fatalf("%s: status=%d code=%q body=%s", tc.name, status, code, invalidBody)
		}
	}
	if requests = capture.all(); len(requests) != 2 {
		t.Fatalf("invalid control requests reached upstream: %d", len(requests))
	}
}

func TestModelProxyConversationClassification(t *testing.T) {
	e := newTestEnv(t)
	projectID := createProject(t, e, "项目对话分类测试")

	status, body := e.call(http.MethodPost, "/api/v1/conversations", "service", map[string]any{
		"title": "项目里的对话", "project_id": projectID, "status": "active", "tags": []string{},
	})
	requireStatus(t, "create standard conversation", status, http.StatusCreated, body)
	standard := decode[struct {
		ID string `json:"id"`
	}](t, body, "create standard conversation")

	upstream, _ := newNonStreamProxyUpstream(t)
	providerID := createModelProxyProvider(t, e, "Classification Proxy Provider", upstream.URL, []string{"openai_chat_completions"})
	createModelProxyModel(t, e, providerID, "proxy-test-model", []string{"openai_chat_completions"})
	key := createAPIKeyWithScopes(t, e, "classification-key", projectID, []string{"model:invoke"})
	createAPIKeyWithScopes(t, e, "unused-key", projectID, []string{"model:invoke"})
	status, _, proxyBody := proxyCall(t, e, http.MethodPost, "/v1/chat/completions", "key:"+key, map[string]any{
		"model": "proxy-test-model", "messages": []any{map[string]any{"role": "user", "content": "hi"}},
	}, nil)
	requireStatus(t, "create proxy conversation", status, http.StatusOK, proxyBody)

	type conversationList struct {
		Total int `json:"total"`
		Items []struct {
			ID       string         `json:"id"`
			Title    string         `json:"title"`
			Metadata map[string]any `json:"metadata"`
		} `json:"items"`
	}
	list := func(origin string) conversationList {
		t.Helper()
		status, body := e.call(http.MethodGet, "/api/v1/conversations?origin="+origin, "service", nil)
		requireStatus(t, "list "+origin+" conversations", status, http.StatusOK, body)
		return decode[conversationList](t, body, "list "+origin+" conversations")
	}
	proxyList := list("model_proxy")
	if proxyList.Total != 1 || len(proxyList.Items) != 1 ||
		proxyList.Items[0].Metadata["origin"] != "model_proxy" ||
		proxyList.Items[0].Metadata["api_key_name"] != "classification-key" ||
		proxyList.Items[0].Metadata["api_key_kind"] != "api_key" ||
		proxyList.Items[0].Metadata["api_key_id"] == "" {
		t.Fatalf("model proxy conversations = %+v", proxyList)
	}
	standardList := list("standard")
	if standardList.Total != 1 || len(standardList.Items) != 1 || standardList.Items[0].ID != standard.ID {
		t.Fatalf("standard conversations = %+v", standardList)
	}

	type apiKeyUsageList struct {
		Items []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Usage struct {
				ConversationCount int64    `json:"conversation_count"`
				RunCount          int64    `json:"run_count"`
				InputTokens       int64    `json:"input_tokens"`
				OutputTokens      int64    `json:"output_tokens"`
				ReasoningTokens   int64    `json:"reasoning_tokens"`
				CachedTokens      int64    `json:"cached_tokens"`
				TotalTokens       int64    `json:"total_tokens"`
				TotalInputTokens  int64    `json:"total_input_tokens"`
				CacheHitRate      *float64 `json:"cache_hit_rate"`
			} `json:"usage"`
		} `json:"items"`
	}
	listKeys := func() apiKeyUsageList {
		t.Helper()
		status, body := e.call(http.MethodGet, "/api/v1/api-keys", "service", nil)
		requireStatus(t, "list API keys with usage", status, http.StatusOK, body)
		return decode[apiKeyUsageList](t, body, "list API keys with usage")
	}
	checkUsage := func(label string) {
		t.Helper()
		keys := listKeys()
		if len(keys.Items) != 2 {
			t.Fatalf("%s: API key count = %d, want 2", label, len(keys.Items))
		}
		for _, item := range keys.Items {
			switch item.Name {
			case "classification-key":
				if item.Usage.ConversationCount != 1 || item.Usage.RunCount != 1 ||
					item.Usage.InputTokens != 10 || item.Usage.OutputTokens != 5 ||
					item.Usage.ReasoningTokens != 2 || item.Usage.CachedTokens != 0 ||
					item.Usage.TotalTokens != 15 || item.Usage.TotalInputTokens != 10 ||
					item.Usage.CacheHitRate == nil || *item.Usage.CacheHitRate != 0 {
					t.Fatalf("%s: classification key usage = %+v", label, item.Usage)
				}
			case "unused-key":
				if item.Usage.TotalTokens != 0 || item.Usage.RunCount != 0 {
					t.Fatalf("%s: unused key usage = %+v", label, item.Usage)
				}
			default:
				t.Fatalf("%s: unexpected API key %q", label, item.Name)
			}
		}
	}
	checkUsage("before deletion")

	var classificationKeyID string
	for _, item := range listKeys().Items {
		if item.Name == "classification-key" {
			classificationKeyID = item.ID
		}
	}
	if classificationKeyID == "" {
		t.Fatal("classification API key id not found")
	}
	status, body = e.call(http.MethodGet, "/api/v1/api-keys/"+classificationKeyID+"/usage?bucket=hour", "service", nil)
	requireStatus(t, "API key usage dashboard", status, http.StatusOK, body)
	usageDashboard := decode[struct {
		Key struct {
			Name string `json:"name"`
		} `json:"key"`
		Summary struct {
			ConversationCount int64    `json:"conversation_count"`
			RunCount          int64    `json:"run_count"`
			CompletedRuns     int64    `json:"completed_runs"`
			FailedRuns        int64    `json:"failed_runs"`
			PendingRuns       int64    `json:"pending_runs"`
			InputTokens       int64    `json:"input_tokens"`
			OutputTokens      int64    `json:"output_tokens"`
			ReasoningTokens   int64    `json:"reasoning_tokens"`
			CachedTokens      int64    `json:"cached_tokens"`
			TotalTokens       int64    `json:"total_tokens"`
			TotalInputTokens  int64    `json:"total_input_tokens"`
			CacheHitRate      *float64 `json:"cache_hit_rate"`
			AvgTokensPerRun   float64  `json:"avg_tokens_per_run"`
		} `json:"summary"`
		Series []struct {
			Bucket      string `json:"bucket"`
			Runs        int64  `json:"runs"`
			TotalTokens int64  `json:"total_tokens"`
		} `json:"series"`
		ByType []struct {
			CallType    string `json:"call_type"`
			Runs        int64  `json:"runs"`
			TotalTokens int64  `json:"total_tokens"`
		} `json:"by_type"`
		ByModel []struct {
			Runs        int64 `json:"runs"`
			TotalTokens int64 `json:"total_tokens"`
		} `json:"by_model"`
		RecentRuns []struct {
			Status      string `json:"status"`
			TotalTokens int64  `json:"total_tokens"`
		} `json:"recent_runs"`
	}](t, body, "API key usage dashboard")
	if usageDashboard.Key.Name != "classification-key" ||
		usageDashboard.Summary.ConversationCount != 1 || usageDashboard.Summary.RunCount != 1 ||
		usageDashboard.Summary.CompletedRuns != 1 || usageDashboard.Summary.FailedRuns != 0 ||
		usageDashboard.Summary.PendingRuns != 0 || usageDashboard.Summary.InputTokens != 10 ||
		usageDashboard.Summary.OutputTokens != 5 || usageDashboard.Summary.ReasoningTokens != 2 ||
		usageDashboard.Summary.CachedTokens != 0 || usageDashboard.Summary.TotalTokens != 15 ||
		usageDashboard.Summary.TotalInputTokens != 10 ||
		usageDashboard.Summary.CacheHitRate == nil || *usageDashboard.Summary.CacheHitRate != 0 ||
		usageDashboard.Summary.AvgTokensPerRun != 15 {
		t.Fatalf("API key usage summary = %+v", usageDashboard.Summary)
	}
	if len(usageDashboard.Series) != 1 || usageDashboard.Series[0].Runs != 1 ||
		usageDashboard.Series[0].TotalTokens != 15 {
		t.Fatalf("API key usage series = %+v", usageDashboard.Series)
	}
	if len(usageDashboard.ByType) != 1 || usageDashboard.ByType[0].CallType != "chat_completions" ||
		usageDashboard.ByType[0].Runs != 1 || usageDashboard.ByType[0].TotalTokens != 15 {
		t.Fatalf("API key usage by type = %+v", usageDashboard.ByType)
	}
	if len(usageDashboard.ByModel) != 1 || usageDashboard.ByModel[0].Runs != 1 ||
		usageDashboard.ByModel[0].TotalTokens != 15 {
		t.Fatalf("API key usage by model = %+v", usageDashboard.ByModel)
	}
	if len(usageDashboard.RecentRuns) != 1 || usageDashboard.RecentRuns[0].Status != "completed" ||
		usageDashboard.RecentRuns[0].TotalTokens != 15 {
		t.Fatalf("API key recent runs = %+v", usageDashboard.RecentRuns)
	}

	status, body = e.call(http.MethodDelete, "/api/v1/conversations/"+proxyList.Items[0].ID, "service", nil)
	requireStatus(t, "soft-delete proxy conversation", status, http.StatusOK, body)
	checkUsage("after deletion")
}

func TestModelProxyStreaming(t *testing.T) {
	e := newTestEnv(t)
	projectID := createProject(t, e, "模型代理流式测试")
	upstream, capture := newStreamProxyUpstream(t)
	providerID := createModelProxyProvider(t, e, "Stream Proxy Provider", upstream.URL, []string{"openai_chat_completions", "openai_responses"})
	createModelProxyModel(t, e, providerID, "stream-test-model", []string{"openai_chat_completions", "openai_responses"})
	noReasoningKey := createAPIKeyWithScopes(t, e, "stream-no-reasoning", projectID, []string{"model:invoke"})
	reasoningKey := createAPIKeyWithScopes(t, e, "stream-reasoning", projectID, []string{"model:invoke", "reasoning:read"})

	status, headers, chatBody := proxyCall(t, e, http.MethodPost, "/v1/chat/completions", "key:"+noReasoningKey, map[string]any{
		"model": "stream-test-model", "messages": []any{map[string]any{"role": "user", "content": "hi"}}, "stream": true,
	}, nil)
	requireStatus(t, "streaming chat", status, http.StatusOK, chatBody)
	if !strings.Contains(strings.ToLower(headers.Get("Content-Type")), "text/event-stream") {
		t.Fatalf("streaming chat content-type = %q", headers.Get("Content-Type"))
	}
	if !strings.Contains(string(chatBody), "hello") || !strings.Contains(string(chatBody), " world") {
		t.Fatalf("streaming chat content missing: %s", chatBody)
	}
	if strings.Contains(string(chatBody), "secret") || strings.Contains(string(chatBody), "reasoning_content") {
		t.Fatalf("streaming chat leaked reasoning without reasoning:read: %s", chatBody)
	}
	if !strings.Contains(string(chatBody), "data: [DONE]") {
		t.Fatalf("streaming chat missing [DONE]: %s", chatBody)
	}
	chatRequests := capture.all()
	if len(chatRequests) != 1 || chatRequests[0].path != "/v1/chat/completions" || chatRequests[0].body["model"] != "stream-test-model" {
		t.Fatalf("streaming chat upstream request = %+v", chatRequests)
	}
	chatRun := latestProxyRun(t, e, projectID)
	if chatRun.Protocol == nil || *chatRun.Protocol != "openai_chat_completions" {
		t.Fatalf("streaming chat recorded run = %+v", chatRun)
	}
	if chatRun.InputTokens == nil || *chatRun.InputTokens != 7 || chatRun.OutputTokens == nil || *chatRun.OutputTokens != 3 ||
		chatRun.ReasoningTokens == nil || *chatRun.ReasoningTokens != 1 {
		t.Fatalf("streaming chat usage = %+v", chatRun)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM stream_events WHERE run_id = ?`, chatRun.ID); n != 5 {
		t.Fatalf("streaming chat recorded %d stream events, want 5", n)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM reasoning_records WHERE run_id = ?`, chatRun.ID); n == 0 {
		t.Fatalf("streaming chat recorded no reasoning")
	}
	if chatRun.ConversationID != nil {
		visible, reasoning := proxyMessageParts(t, e, *chatRun.ConversationID)
		if !strings.Contains(visible, "hello world") || !strings.Contains(reasoning, "secret thinking") {
			t.Fatalf("assembled streaming chat visible=%q reasoning=%q", visible, reasoning)
		}
	}

	status, headers, responsesBody := proxyCall(t, e, http.MethodPost, "/v1/responses", "key:"+reasoningKey, map[string]any{
		"model": "stream-test-model", "input": "hi", "stream": true,
	}, map[string]string{"X-AIMemory-Provider": providerID})
	requireStatus(t, "streaming responses", status, http.StatusOK, responsesBody)
	if !strings.Contains(strings.ToLower(headers.Get("Content-Type")), "text/event-stream") {
		t.Fatalf("streaming responses content-type = %q", headers.Get("Content-Type"))
	}
	if !strings.Contains(string(responsesBody), "secret-response") || !strings.Contains(string(responsesBody), "hello responses") {
		t.Fatalf("streaming responses with reasoning scope unexpected body: %s", responsesBody)
	}
	responsesRun := latestProxyRun(t, e, projectID)
	if responsesRun.Protocol == nil || *responsesRun.Protocol != "openai_responses" ||
		responsesRun.InputTokens == nil || *responsesRun.InputTokens != 4 ||
		responsesRun.OutputTokens == nil || *responsesRun.OutputTokens != 6 {
		t.Fatalf("streaming responses recorded run = %+v", responsesRun)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM stream_events WHERE run_id = ?`, responsesRun.ID); n != 4 {
		t.Fatalf("streaming responses recorded %d stream events, want 4", n)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM reasoning_records WHERE run_id = ?`, responsesRun.ID); n == 0 {
		t.Fatalf("streaming responses recorded no reasoning")
	}

	status, _, redactedBody := proxyCall(t, e, http.MethodPost, "/v1/responses", "key:"+noReasoningKey, map[string]any{
		"model": "stream-test-model", "input": "hi", "stream": true,
	}, map[string]string{"X-AIMemory-Provider": providerID})
	requireStatus(t, "streaming responses without reasoning", status, http.StatusOK, redactedBody)
	if strings.Contains(string(redactedBody), "secret-response") {
		t.Fatalf("streaming responses leaked reasoning without reasoning:read: %s", redactedBody)
	}
	if !strings.Contains(string(redactedBody), "hello responses") {
		t.Fatalf("streaming responses redacted body missing text: %s", redactedBody)
	}
}

func TestModelProxyStreamsBeforeUpstreamCompletes(t *testing.T) {
	e := newTestEnv(t)
	projectID := createProject(t, e, "模型代理流式时延测试")
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid upstream request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"id\":\"flush-chat\",\"object\":\"chat.completion.chunk\",\"created\":1700000002,\"model\":\"flush-model\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"hello\"},\"finish_reason\":null}]}\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		<-release
		_, _ = io.WriteString(w, "data: {\"id\":\"flush-chat\",\"object\":\"chat.completion.chunk\",\"created\":1700000002,\"model\":\"flush-model\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\" world\"},\"finish_reason\":\"stop\"}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
		if flusher != nil {
			flusher.Flush()
		}
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(unblock)

	providerID := createModelProxyProvider(t, e, "Flush Proxy Provider", upstream.URL, []string{"openai_chat_completions"})
	createModelProxyModel(t, e, providerID, "flush-model", []string{"openai_chat_completions"})
	key := createAPIKeyWithScopes(t, e, "flush-proxy-key", projectID, []string{"model:invoke"})

	encoded, err := json.Marshal(map[string]any{
		"model": "flush-model", "messages": []any{map[string]any{"role": "user", "content": "hi"}}, "stream": true,
	})
	if err != nil {
		t.Fatalf("marshal streaming request: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	firstEventTimer := time.AfterFunc(3*time.Second, cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, e.server.URL+"/v1/chat/completions", bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("create streaming request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+key)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("streaming proxy did not return before upstream completion: %v", err)
	}
	defer response.Body.Close()
	reader := bufio.NewReader(response.Body)
	firstLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("proxy did not flush the first SSE event before upstream completion: %v", err)
	}
	firstEventTimer.Stop()
	if !strings.Contains(firstLine, "hello") {
		t.Fatalf("first SSE event = %q", firstLine)
	}
	unblock()
	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read remaining stream: %v", err)
	}
	if !strings.Contains(string(rest), " world") || !strings.Contains(string(rest), "[DONE]") {
		t.Fatalf("remaining stream missing tail or [DONE]: %s", rest)
	}
}
