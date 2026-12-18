package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aimemory/internal/api"
	"aimemory/internal/service"
	"aimemory/internal/storage"
)

type testEnv struct {
	t       *testing.T
	server  *httptest.Server
	handler http.Handler
	token   string
	store   *storage.Store
	svc     *service.Service
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	svc := service.New(store)
	token := "test-service-token-local"
	h := api.New(svc, token).Handler()
	ts := httptest.NewServer(h)
	t.Cleanup(func() {
		ts.Close()
		_ = store.Close()
	})
	return &testEnv{t: t, server: ts, handler: h, token: token, store: store, svc: svc}
}

func (e *testEnv) call(method, path, auth string, body any) (int, []byte) {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		e.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch {
	case auth == "service":
		req.Header.Set("X-AIMemory-Token", e.token)
	case strings.HasPrefix(auth, "key:"):
		req.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(auth, "key:"))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read response: %v", err)
	}
	return resp.StatusCode, raw
}

func requireStatus(t *testing.T, label string, got int, want int, body []byte) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: status = %d, want %d; body=%s", label, got, want, truncate(string(body), 1200))
	}
}

func requireOneOfStatus(t *testing.T, label string, got int, body []byte, want ...int) {
	t.Helper()
	for _, w := range want {
		if got == w {
			return
		}
	}
	t.Fatalf("%s: status = %d, want one of %v; body=%s", label, got, want, truncate(string(body), 1200))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func decode[T any](t *testing.T, body []byte, label string) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("%s: decode JSON: %v; body=%s", label, err, truncate(string(body), 800))
	}
	return out
}

const anthropicEnvelope = `{
  "request": {
    "model": "claude-sonnet-4",
    "max_tokens": 4096,
    "thinking": {"type": "enabled", "budget_tokens": 2048},
    "output_config": {"effort": "high"},
    "messages": [
      {"role": "user", "content": [{"type": "text", "text": "评审匹配服务的重复消费风险。"}]}
    ]
  },
  "response": {
    "id": "msg_test_1",
    "type": "message",
    "role": "assistant",
    "model": "claude-sonnet-4",
    "content": [
      {"type": "thinking", "thinking": "先看幂等键和消费者组。", "signature": "sig_test"},
      {"type": "redacted_thinking", "data": "OPAQUE_STATE_TEST"},
      {"type": "text", "text": "主要风险是重复消费，需要为匹配结果增加幂等键。"},
      {"type": "tool_use", "id": "toolu_test_1", "name": "get_project_tasks", "input": {"status": "blocked"}}
    ],
    "stop_reason": "tool_use",
    "usage": {"input_tokens": 80, "output_tokens": 30, "cache_read_input_tokens": 12}
  },
  "stream_events": [
    {"provider_event_type": "content_block_delta", "payload": {"delta": "主要风险"}}
  ]
}`

func createProject(t *testing.T, e *testEnv, name string) string {
	t.Helper()
	status, body := e.call(http.MethodPost, "/api/v1/projects", "service", map[string]any{
		"name": name, "description": "集成测试项目", "status": "active",
		"tech_stack": []string{"Go", "SQLite"}, "tags": []string{"test"},
	})
	requireOneOfStatus(t, "create project", status, body, http.StatusOK, http.StatusCreated)
	out := decode[struct {
		ID string `json:"id"`
	}](t, body, "create project")
	if out.ID == "" {
		t.Fatalf("create project returned empty id: %s", body)
	}
	return out.ID
}

func importConversation(t *testing.T, e *testEnv, projectID, title string) (string, string) {
	t.Helper()
	var envelope any
	if err := json.Unmarshal([]byte(anthropicEnvelope), &envelope); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	status, body := e.call(http.MethodPost, "/api/v1/conversations/import", "service", map[string]any{
		"project_id": projectID, "title": title, "format": "anthropic_messages", "data": envelope,
	})
	requireStatus(t, "import conversation", status, http.StatusCreated, body)
	out := decode[struct {
		Conversation struct {
			ID string `json:"id"`
		} `json:"conversation"`
		Run struct {
			ID string `json:"id"`
		} `json:"run"`
	}](t, body, "import conversation")
	if out.Conversation.ID == "" || out.Run.ID == "" {
		t.Fatalf("import did not return conversation/run ids: %s", body)
	}
	return out.Conversation.ID, out.Run.ID
}

func createAPIKey(t *testing.T, e *testEnv, projectID string) string {
	t.Helper()
	scopes := []string{
		"project:read", "project:write", "conversation:read", "conversation:write",
		"knowledge:read", "knowledge:write", "context:read", "context:generate", "tool:read",
	}
	return createAPIKeyWithScopes(t, e, "integration-test", projectID, scopes)
}

func createAPIKeyWithScopes(t *testing.T, e *testEnv, name, projectID string, scopes []string) string {
	t.Helper()
	status, body := e.call(http.MethodPost, "/api/v1/api-keys", "service", map[string]any{
		"name": name, "scopes": scopes, "project_ids": []string{projectID},
	})
	requireStatus(t, "create API key", status, http.StatusCreated, body)
	out := decode[struct {
		Plaintext string `json:"plaintext"`
		Key       struct {
			ID string `json:"id"`
		} `json:"key"`
	}](t, body, "create API key")
	if !strings.HasPrefix(out.Plaintext, "amk_") || out.Key.ID == "" {
		t.Fatalf("API key response missing plaintext/hash record: %s", body)
	}
	return out.Plaintext
}

func TestImportReasoningIsolationAndContext(t *testing.T) {
	e := newTestEnv(t)
	projectA := createProject(t, e, "项目 A · 分片迁移")
	projectB := createProject(t, e, "项目 B · 其他")
	convID, runID := importConversation(t, e, projectA, "重复消费风险评审")
	apiKey := createAPIKey(t, e, projectA)

	// Service token continues to see provider reasoning.
	status, body := e.call(http.MethodGet, "/api/v1/conversations/"+convID+"/messages", "service", nil)
	requireStatus(t, "service messages", status, http.StatusOK, body)
	messages := decode[struct {
		Items []struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"items"`
	}](t, body, "service messages")
	serviceReasoning := false
	for _, m := range messages.Items {
		for _, p := range m.Content {
			if p.Type == "reasoning" {
				serviceReasoning = true
			}
		}
	}
	if !serviceReasoning {
		t.Fatalf("service token should see reasoning content parts; body=%s", truncate(string(body), 800))
	}

	// A project-scoped key without reasoning:read never receives provider
	// reasoning content, and is confined to project A.
	status, body = e.call(http.MethodGet, "/api/v1/conversations/"+convID+"/messages", "key:"+apiKey, nil)
	requireStatus(t, "key messages", status, http.StatusOK, body)
	keyMessages := string(body)
	if strings.Contains(keyMessages, "先看幂等键和消费者组") || strings.Contains(keyMessages, "OPAQUE_STATE_TEST") {
		t.Fatalf("API key message response leaked reasoning/opaque state: %s", truncate(keyMessages, 800))
	}
	if strings.Contains(keyMessages, `"type":"reasoning"`) || strings.Contains(keyMessages, `"type":"reasoning_summary"`) {
		t.Fatalf("API key message response still contains a reasoning content part: %s", truncate(keyMessages, 800))
	}
	if !strings.Contains(keyMessages, "主要风险是重复消费") {
		t.Fatalf("final answer should remain visible to the API key: %s", truncate(keyMessages, 800))
	}
	status, body = e.call(http.MethodGet, "/api/v1/runs/"+runID+"/reasoning", "service", nil)
	requireStatus(t, "service reasoning endpoint", status, http.StatusOK, body)
	reasoning := decode[struct {
		Items []struct {
			Kind    string `json:"kind"`
			Content string `json:"content"`
		} `json:"items"`
	}](t, body, "service reasoning records")
	kinds := map[string]bool{}
	for _, r := range reasoning.Items {
		kinds[r.Kind] = true
	}
	if !kinds["provider_content"] || !kinds["opaque_state"] {
		t.Fatalf("expected provider_content + opaque_state reasoning records, got %v", kinds)
	}
	status, body = e.call(http.MethodGet, "/api/v1/runs/"+runID+"/reasoning", "key:"+apiKey, nil)
	requireStatus(t, "key reasoning endpoint", status, http.StatusForbidden, body)

	// Raw run payload and exports go through the same redaction policy.
	status, body = e.call(http.MethodGet, "/api/v1/runs/"+runID, "key:"+apiKey, nil)
	requireStatus(t, "key run", status, http.StatusOK, body)
	if strings.Contains(string(body), "先看幂等键和消费者组") || strings.Contains(string(body), "OPAQUE_STATE_TEST") {
		t.Fatalf("API key run detail leaked reasoning: %s", truncate(string(body), 800))
	}
	status, body = e.call(http.MethodGet, "/api/v1/conversations/"+convID+"/export?format=json&include_reasoning=true", "key:"+apiKey, nil)
	requireStatus(t, "key export with reasoning", status, http.StatusForbidden, body)
	status, body = e.call(http.MethodGet, "/api/v1/conversations/"+convID+"/export?format=markdown", "key:"+apiKey, nil)
	requireStatus(t, "key markdown export", status, http.StatusOK, body)
	if strings.Contains(string(body), "先看幂等键和消费者组") {
		t.Fatalf("markdown export leaked reasoning: %s", truncate(string(body), 500))
	}

	// Project scope must be enforced on details and writes.
	status, body = e.call(http.MethodGet, "/api/v1/projects/"+projectB, "key:"+apiKey, nil)
	requireStatus(t, "key cannot read project B", status, http.StatusForbidden, body)
	status, body = e.call(http.MethodPost, "/api/v1/knowledge", "key:"+apiKey, map[string]any{
		"project_id": projectB, "title": "越权知识", "content": "should not be written",
	})
	requireStatus(t, "key cannot write project B", status, http.StatusForbidden, body)
	status, body = e.call(http.MethodGet, "/api/v1/system/status", "key:"+apiKey, nil)
	requireStatus(t, "key cannot read admin status", status, http.StatusForbidden, body)

	// Create accepted/rejected project knowledge, then assemble context through
	// the same restricted API key.
	status, body = e.call(http.MethodPost, "/api/v1/knowledge", "service", map[string]any{
		"project_id": projectA, "title": "会话分片架构", "content": "采用一致性哈希把用户数据分到 16 个逻辑分片，查询必须携带 user_id。",
		"category": "architecture", "status": "active", "confidence": 0.9, "tags": []string{"sharding"},
	})
	requireOneOfStatus(t, "create active knowledge", status, body, http.StatusOK, http.StatusCreated)
	status, body = e.call(http.MethodPost, "/api/v1/knowledge", "service", map[string]any{
		"project_id": projectA, "title": "旧区服分库方案", "content": "旧区服分库方案已否决，跨区好友系统无法低延迟聚合。",
		"category": "architecture", "status": "deprecated", "confidence": 0.3, "tags": []string{"legacy"},
	})
	requireOneOfStatus(t, "create deprecated knowledge", status, body, http.StatusOK, http.StatusCreated)
	status, body = e.call(http.MethodPost, "/api/v1/projects/"+projectA+"/decisions", "service", map[string]any{
		"title": "采用一致性哈希分片", "status": "accepted", "content": "接受 16 分片一致性哈希方案，保留双写校验。",
	})
	requireOneOfStatus(t, "create accepted decision", status, body, http.StatusOK, http.StatusCreated)
	status, body = e.call(http.MethodPost, "/api/v1/projects/"+projectA+"/decisions", "service", map[string]any{
		"title": "改为按区服分库", "status": "rejected", "content": "拒绝按区服分库，因为跨区活动聚合代价过高。",
	})
	requireOneOfStatus(t, "create rejected decision", status, body, http.StatusOK, http.StatusCreated)

	status, body = e.call(http.MethodPost, "/api/v1/context/assemble", "key:"+apiKey, map[string]any{
		"project_id": projectA, "task": "优化分片迁移与重复消费风险",
		"include": []string{"decisions", "architecture", "database", "related_knowledge", "related_conversations", "documents"},
		"exclude": []string{"restricted_reasoning"}, "max_tokens": 6000,
	})
	requireStatus(t, "key context assemble", status, http.StatusOK, body)
	ctx := decode[struct {
		Markdown      string         `json:"markdown"`
		Context       map[string]any `json:"context"`
		Sources       []any          `json:"sources"`
		TokenEstimate int            `json:"token_estimate"`
		MaxTokens     int            `json:"max_tokens"`
		Warnings      []string       `json:"warnings"`
	}](t, body, "key context assemble")
	if !strings.Contains(ctx.Markdown, "一致性哈希") {
		t.Fatalf("context missing accepted decision: %s", truncate(ctx.Markdown, 800))
	}
	if strings.Contains(ctx.Markdown, "先看幂等键和消费者组") {
		t.Fatalf("context included provider reasoning content: %s", truncate(ctx.Markdown, 800))
	}
	if strings.Contains(ctx.Markdown, "旧区服分库方案已否决") {
		t.Fatalf("context included deprecated knowledge content: %s", truncate(ctx.Markdown, 800))
	}
	if len(ctx.Sources) == 0 {
		t.Fatalf("context sources must be populated")
	}
	if ctx.TokenEstimate <= 0 || ctx.TokenEstimate > ctx.MaxTokens {
		t.Fatalf("context token estimate %d outside budget %d", ctx.TokenEstimate, ctx.MaxTokens)
	}

	// FTS5 trigram (>=3 runes) Chinese search should find the imported message.
	status, body = e.call(http.MethodGet, "/api/v1/search?q="+url.QueryEscape("重复消费"), "service", nil)
	requireStatus(t, "search messages", status, http.StatusOK, body)
	search := decode[struct {
		Conversations []any `json:"conversations"`
	}](t, body, "search messages")
	if len(search.Conversations) == 0 {
		t.Fatalf("FTS search did not find imported Chinese message: %s", truncate(string(body), 800))
	}
}

func TestMCPProjectScopeAndOpenAPI(t *testing.T) {
	e := newTestEnv(t)
	projectA := createProject(t, e, "项目 A · MCP")
	projectB := createProject(t, e, "项目 B · 其他")
	convA, _ := importConversation(t, e, projectA, "A 项目对话")
	convB, _ := importConversation(t, e, projectB, "B 项目对话")
	apiKey := createAPIKey(t, e, projectA)

	initialize := map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-03-26", "capabilities": map[string]any{},
			"clientInfo": map[string]any{"name": "test-client", "version": "1.0"},
		},
	}
	status, body := e.call(http.MethodPost, "/mcp", "key:"+apiKey, initialize)
	requireStatus(t, "MCP initialize", status, http.StatusOK, body)
	initResp := decode[struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
			Instructions    string `json:"instructions"`
		} `json:"result"`
		Error map[string]any `json:"error"`
	}](t, body, "MCP initialize")
	if initResp.Error != nil || initResp.Result.ProtocolVersion == "" {
		t.Fatalf("MCP initialize failed: %s", body)
	}
	if !strings.Contains(initResp.Result.Instructions, "任何对话都必须调用") {
		t.Fatalf("MCP initialize missing universal usage instruction: %s", body)
	}
	status, body = e.call(http.MethodGet, "/api/v1/mcp/info", "service", nil)
	requireStatus(t, "MCP info", status, http.StatusOK, body)
	info := decode[struct {
		Instructions string `json:"instructions"`
	}](t, body, "MCP info")
	if !strings.Contains(info.Instructions, "任何对话都必须调用") {
		t.Fatalf("MCP info missing universal usage instruction: %s", truncate(string(body), 500))
	}

	mcpCallWithKey := func(key, name string, args map[string]any) (map[string]any, string, bool) {
		t.Helper()
		if args == nil {
			args = map[string]any{}
		}
		status, body := e.call(http.MethodPost, "/mcp", "key:"+key, map[string]any{
			"jsonrpc": "2.0", "id": name, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		})
		requireStatus(t, "MCP tools/call "+name, status, http.StatusOK, body)
		resp := decode[map[string]any](t, body, "MCP "+name)
		if rpcErr, ok := resp["error"]; ok && rpcErr != nil {
			t.Fatalf("MCP %s returned JSON-RPC error: %s", name, body)
		}
		result, _ := resp["result"].(map[string]any)
		if result == nil {
			t.Fatalf("MCP %s returned no result: %s", name, body)
		}
		isError, _ := result["isError"].(bool)
		text := ""
		if content, ok := result["content"].([]any); ok && len(content) > 0 {
			if first, ok := content[0].(map[string]any); ok {
				text, _ = first["text"].(string)
			}
		}
		return result, text, isError
	}
	mcpCall := func(name string, args map[string]any) (map[string]any, string, bool) {
		t.Helper()
		return mcpCallWithKey(apiKey, name, args)
	}

	// tools/list
	status, body = e.call(http.MethodPost, "/mcp", "key:"+apiKey, map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{},
	})
	requireStatus(t, "MCP tools/list", status, http.StatusOK, body)
	toolsResp := decode[struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}](t, body, "MCP tools/list")
	if len(toolsResp.Result.Tools) != 20 {
		t.Fatalf("MCP tools count = %d, want 20", len(toolsResp.Result.Tools))
	}
	foundTools := map[string]bool{}
	for _, tool := range toolsResp.Result.Tools {
		foundTools[tool.Name] = true
	}
	for _, name := range []string{
		"save_conversation", "update_conversation_message", "delete_conversation_message", "rollback_conversation_append",
		"observer_begin_turn", "observer_record_action", "observer_finish_turn", "observer_list_turns",
	} {
		if !foundTools[name] {
			t.Fatalf("MCP tools/list missing %s", name)
		}
	}

	// list_projects must be restricted to the key's project grant.
	_, text, isError := mcpCall("list_projects", nil)
	if isError {
		t.Fatalf("list_projects returned isError: %s", text)
	}
	if !strings.Contains(text, "项目 A · MCP") || strings.Contains(text, "项目 B · 其他") {
		t.Fatalf("MCP list_projects was not project-scoped: %s", truncate(text, 500))
	}
	// get_conversation for another project must fail without exposing data.
	_, text, isError = mcpCall("get_conversation", map[string]any{"conversation_id": convB})
	if !isError {
		t.Fatalf("get_conversation for unauthorized project should be an error, got: %s", truncate(text, 400))
	}
	// get_conversation for the granted project must not expose reasoning.
	_, text, isError = mcpCall("get_conversation", map[string]any{"conversation_id": convA})
	if isError {
		t.Fatalf("get_conversation returned error: %s", text)
	}
	if strings.Contains(text, "先看幂等键和消费者组") || strings.Contains(text, "OPAQUE_STATE_TEST") {
		t.Fatalf("MCP get_conversation leaked reasoning: %s", truncate(text, 500))
	}
	if !strings.Contains(text, "主要风险是重复消费") {
		t.Fatalf("MCP get_conversation missing final answer: %s", truncate(text, 400))
	}

	// save_conversation persists canonical text messages for the project.
	_, text, isError = mcpCall("save_conversation", map[string]any{
		"project_id": projectA,
		"title":      "MCP 对话写入测试",
		"model":      "test-mcp-model",
		"messages": []any{
			map[string]any{"role": "user", "content": "MCP 写入测试：请记住会话标记。"},
			map[string]any{"role": "assistant", "content": "MCP 写入测试：已记录会话标记。"},
		},
	})
	if isError {
		t.Fatalf("save_conversation returned isError: %s", text)
	}
	var savedConversation struct {
		Conversation struct {
			ID             string `json:"id"`
			Title          string `json:"title"`
			SourceProvider string `json:"source_provider"`
			SourceProtocol string `json:"source_protocol"`
			SourceModel    string `json:"source_model"`
			MessageCount   int    `json:"message_count"`
		} `json:"conversation"`
		SavedMessageCount int      `json:"saved_message_count"`
		Appended          bool     `json:"appended"`
		AppendID          string   `json:"append_id"`
		MessageIDs        []string `json:"message_ids"`
	}
	if err := json.Unmarshal([]byte(text), &savedConversation); err != nil {
		t.Fatalf("save_conversation returned invalid JSON: %v; body=%s", err, truncate(text, 800))
	}
	if savedConversation.Conversation.ID == "" || savedConversation.Conversation.Title != "MCP 对话写入测试" {
		t.Fatalf("save_conversation returned an incomplete conversation: %s", truncate(text, 800))
	}
	if savedConversation.Conversation.SourceProvider != "mcp" || savedConversation.Conversation.SourceProtocol != "mcp" || savedConversation.Conversation.SourceModel != "test-mcp-model" {
		t.Fatalf("save_conversation source metadata = %s", truncate(text, 800))
	}
	if savedConversation.Conversation.MessageCount != 2 || savedConversation.SavedMessageCount != 2 || savedConversation.Appended {
		t.Fatalf("save_conversation counts = %s", truncate(text, 800))
	}
	if savedConversation.AppendID == "" || len(savedConversation.MessageIDs) != 2 {
		t.Fatalf("save_conversation did not return append_id/message_ids: %s", truncate(text, 800))
	}
	status, body = e.call(http.MethodGet, "/api/v1/conversations/"+savedConversation.Conversation.ID+"/messages", "service", nil)
	requireStatus(t, "saved conversation messages", status, http.StatusOK, body)
	storedMessages := decode[struct {
		Items []struct {
			Sequence int    `json:"sequence"`
			Role     string `json:"role"`
			Channel  string `json:"channel"`
			Content  []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"items"`
	}](t, body, "saved conversation messages")
	if len(storedMessages.Items) != 2 {
		t.Fatalf("saved conversation message count = %d, want 2; body=%s", len(storedMessages.Items), truncate(string(body), 800))
	}
	if storedMessages.Items[0].Role != "user" || storedMessages.Items[0].Channel != "final" || storedMessages.Items[1].Role != "assistant" {
		t.Fatalf("saved conversation roles/channels = %+v", storedMessages.Items)
	}
	if len(storedMessages.Items[0].Content) != 1 || storedMessages.Items[0].Content[0].Type != "text" || !strings.Contains(storedMessages.Items[0].Content[0].Text, "MCP 写入测试") {
		t.Fatalf("saved conversation content = %+v", storedMessages.Items[0].Content)
	}

	// New messages must be searchable through the normal FTS path.
	status, body = e.call(http.MethodGet, "/api/v1/search?q="+url.QueryEscape("会话标记"), "service", nil)
	requireStatus(t, "saved conversation search", status, http.StatusOK, body)
	if !strings.Contains(string(body), savedConversation.Conversation.ID) {
		t.Fatalf("saved conversation was not indexed for global search: %s", truncate(string(body), 800))
	}

	// Appending updates the conversation and does not duplicate existing messages.
	_, text, isError = mcpCall("save_conversation", map[string]any{
		"project_id":      projectA,
		"conversation_id": savedConversation.Conversation.ID,
		"title":           "MCP 对话写入测试（追加）",
		"messages": []any{
			map[string]any{"role": "assistant", "channel": "commentary", "content": "追加的会话标记。"},
		},
	})
	if isError {
		t.Fatalf("save_conversation append returned isError: %s", text)
	}
	var appendedConversation struct {
		Conversation struct {
			ID           string `json:"id"`
			Title        string `json:"title"`
			MessageCount int    `json:"message_count"`
		} `json:"conversation"`
		SavedMessageCount int      `json:"saved_message_count"`
		Appended          bool     `json:"appended"`
		AppendID          string   `json:"append_id"`
		MessageIDs        []string `json:"message_ids"`
	}
	if err := json.Unmarshal([]byte(text), &appendedConversation); err != nil {
		t.Fatalf("save_conversation append returned invalid JSON: %v; body=%s", err, truncate(text, 800))
	}
	if !appendedConversation.Appended || appendedConversation.SavedMessageCount != 1 || appendedConversation.Conversation.ID != savedConversation.Conversation.ID || appendedConversation.Conversation.Title != "MCP 对话写入测试（追加）" || appendedConversation.Conversation.MessageCount != 3 {
		t.Fatalf("save_conversation append result = %s", truncate(text, 800))
	}
	if appendedConversation.AppendID == "" || len(appendedConversation.MessageIDs) != 1 {
		t.Fatalf("save_conversation append missing append_id/message_ids: %s", truncate(text, 800))
	}

	// Appending through MCP also requires an explicit project_id, and a
	// conversation from another project must not accept writes.
	_, text, isError = mcpCall("save_conversation", map[string]any{
		"conversation_id": savedConversation.Conversation.ID,
		"messages":        []any{map[string]any{"role": "user", "content": "缺少项目 ID 的追加"}},
	})
	if !isError || !strings.Contains(text, "project_id") {
		t.Fatalf("save_conversation append without project_id should fail, got isError=%v body=%s", isError, truncate(text, 400))
	}
	_, text, isError = mcpCall("save_conversation", map[string]any{
		"project_id":      projectA,
		"conversation_id": convB,
		"messages":        []any{map[string]any{"role": "user", "content": "跨项目追加"}},
	})
	if !isError {
		t.Fatalf("save_conversation append to another project's conversation should fail, got: %s", truncate(text, 400))
	}

	// One append batch can be rolled back as a unit, leaving earlier messages.
	_, text, isError = mcpCall("rollback_conversation_append", map[string]any{
		"project_id":      projectA,
		"conversation_id": savedConversation.Conversation.ID,
		"append_id":       appendedConversation.AppendID,
	})
	if isError {
		t.Fatalf("rollback_conversation_append returned isError: %s", text)
	}
	var rollback struct {
		AppendID          string   `json:"append_id"`
		DeletedMessageIDs []string `json:"deleted_message_ids"`
		DeletedCount      int      `json:"deleted_message_count"`
	}
	if err := json.Unmarshal([]byte(text), &rollback); err != nil {
		t.Fatalf("rollback_conversation_append invalid JSON: %v; body=%s", err, truncate(text, 800))
	}
	if rollback.AppendID != appendedConversation.AppendID || rollback.DeletedCount != 1 || len(rollback.DeletedMessageIDs) != 1 {
		t.Fatalf("rollback_conversation_append result = %s", truncate(text, 800))
	}
	status, body = e.call(http.MethodGet, "/api/v1/conversations/"+savedConversation.Conversation.ID+"/messages", "service", nil)
	requireStatus(t, "messages after rollback", status, http.StatusOK, body)
	afterRollback := decode[struct {
		Items []any `json:"items"`
	}](t, body, "messages after rollback")
	if len(afterRollback.Items) != 2 {
		t.Fatalf("rollback left %d messages, want 2; body=%s", len(afterRollback.Items), truncate(string(body), 800))
	}

	// A single message can be edited and soft-deleted. The previous text is
	// retained in metadata.revisions.
	messageID := savedConversation.MessageIDs[0]
	_, text, isError = mcpCall("update_conversation_message", map[string]any{
		"project_id":      projectA,
		"conversation_id": savedConversation.Conversation.ID,
		"message_id":      messageID,
		"content":         "MCP 修订后的用户消息",
	})
	if isError {
		t.Fatalf("update_conversation_message returned isError: %s", text)
	}
	var updatedMessage struct {
		Message struct {
			ID      string `json:"id"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			Metadata map[string]any `json:"metadata"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(text), &updatedMessage); err != nil {
		t.Fatalf("update_conversation_message invalid JSON: %v; body=%s", err, truncate(text, 800))
	}
	if updatedMessage.Message.ID != messageID || len(updatedMessage.Message.Content) != 1 || updatedMessage.Message.Content[0].Text != "MCP 修订后的用户消息" {
		t.Fatalf("update_conversation_message result = %s", truncate(text, 800))
	}
	revisions, _ := updatedMessage.Message.Metadata["revisions"].([]any)
	if len(revisions) != 1 {
		t.Fatalf("update_conversation_message did not retain a revision: %s", truncate(text, 800))
	}

	_, text, isError = mcpCall("delete_conversation_message", map[string]any{
		"project_id":      projectA,
		"conversation_id": savedConversation.Conversation.ID,
		"message_id":      messageID,
	})
	if isError {
		t.Fatalf("delete_conversation_message returned isError: %s", text)
	}
	var deletedMessage struct {
		Deleted        bool   `json:"deleted"`
		MessageID      string `json:"message_id"`
		ConversationID string `json:"conversation_id"`
	}
	if err := json.Unmarshal([]byte(text), &deletedMessage); err != nil {
		t.Fatalf("delete_conversation_message invalid JSON: %v; body=%s", err, truncate(text, 800))
	}
	if !deletedMessage.Deleted || deletedMessage.MessageID != messageID || deletedMessage.ConversationID != savedConversation.Conversation.ID {
		t.Fatalf("delete_conversation_message result = %s", truncate(text, 800))
	}
	status, body = e.call(http.MethodGet, "/api/v1/conversations/"+savedConversation.Conversation.ID+"/messages", "service", nil)
	requireStatus(t, "messages after delete", status, http.StatusOK, body)
	afterDelete := decode[struct {
		Items []any `json:"items"`
	}](t, body, "messages after delete")
	if len(afterDelete.Items) != 1 {
		t.Fatalf("delete left %d messages, want 1; body=%s", len(afterDelete.Items), truncate(string(body), 800))
	}

	// Invalid roles fail and do not create a conversation.
	_, text, isError = mcpCall("save_conversation", map[string]any{
		"project_id": projectA,
		"messages":   []any{map[string]any{"role": "not-a-role", "content": "invalid"}},
	})
	if !isError {
		t.Fatalf("save_conversation with an invalid role should fail, got: %s", truncate(text, 400))
	}

	// The key must be granted the target project and conversation:write scope.
	_, text, isError = mcpCall("save_conversation", map[string]any{
		"project_id": projectB,
		"messages":   []any{map[string]any{"role": "user", "content": "unauthorized"}},
	})
	if !isError {
		t.Fatalf("save_conversation for an unauthorized project should fail, got: %s", truncate(text, 400))
	}
	readOnlyKey := createAPIKeyWithScopes(t, e, "mcp-read-only", projectA, []string{"project:read", "conversation:read"})
	_, text, isError = mcpCallWithKey(readOnlyKey, "save_conversation", map[string]any{
		"project_id": projectA,
		"messages":   []any{map[string]any{"role": "user", "content": "no write scope"}},
	})
	if !isError || !strings.Contains(text, "conversation:write") {
		t.Fatalf("save_conversation should require conversation:write, got isError=%v body=%s", isError, truncate(text, 400))
	}

	// MCP requires authentication.
	status, body = e.call(http.MethodPost, "/mcp", "", map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/list"})
	if status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated MCP status = %d, want 401; body=%s", status, truncate(string(body), 300))
	}

	// OpenAPI is public and exposes operations with scope metadata.
	status, body = e.call(http.MethodGet, "/openapi.json", "", nil)
	requireStatus(t, "OpenAPI", status, http.StatusOK, body)
	var spec map[string]any
	if err := json.Unmarshal(body, &spec); err != nil {
		t.Fatalf("OpenAPI JSON invalid: %v", err)
	}
	if spec["openapi"] != "3.1.0" {
		t.Fatalf("OpenAPI version = %v", spec["openapi"])
	}
	paths, _ := spec["paths"].(map[string]any)
	if len(paths) == 0 {
		t.Fatalf("OpenAPI has no paths")
	}
	projectPath, ok := paths["/api/v1/projects"].(map[string]any)
	if !ok {
		t.Fatalf("OpenAPI missing /api/v1/projects")
	}
	projectOp, _ := projectPath["get"].(map[string]any)
	if projectOp == nil || projectOp["x-required-scope"] != "project:read" {
		t.Fatalf("OpenAPI operation scope metadata missing: %v", projectOp)
	}
	for _, proxyEndpoint := range []struct {
		path, method string
	}{
		{"/v1/models", "get"},
		{"/v1/chat/completions", "post"},
		{"/v1/responses", "post"},
	} {
		proxyPath, ok := paths[proxyEndpoint.path].(map[string]any)
		if !ok {
			t.Fatalf("OpenAPI missing %s", proxyEndpoint.path)
		}
		proxyOp, _ := proxyPath[proxyEndpoint.method].(map[string]any)
		if proxyOp == nil || proxyOp["x-required-scope"] != "model:invoke" {
			t.Fatalf("OpenAPI proxy scope metadata missing for %s: %v", proxyEndpoint.path, proxyOp)
		}
	}
	components, _ := spec["components"].(map[string]any)
	schemas, _ := components["schemas"].(map[string]any)
	requiredFields := func(name string) map[string]bool {
		t.Helper()
		schema, _ := schemas[name].(map[string]any)
		out := map[string]bool{}
		if list, ok := schema["required"].([]any); ok {
			for _, item := range list {
				if field, ok := item.(string); ok {
					out[field] = true
				}
			}
		}
		return out
	}
	if !requiredFields("ConversationMessageAppendRequest")["project_id"] {
		t.Fatalf("OpenAPI message append schema must require project_id")
	}
	createRequired := requiredFields("ConversationMessageCreateRequest")
	if !createRequired["project_id"] || !createRequired["conversation_id"] {
		t.Fatalf("OpenAPI /messages schema must require project_id and conversation_id")
	}

	// Revoking a key must immediately turn authentication into a clean 401
	// (not a 500 "internal error") and it must no longer be accepted.
	status, body = e.call(http.MethodGet, "/api/v1/api-keys", "service", nil)
	requireStatus(t, "list API keys", status, http.StatusOK, body)
	keyList := decode[struct {
		Items []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	}](t, body, "list API keys")
	keyID := ""
	for _, key := range keyList.Items {
		if key.Name == "integration-test" {
			keyID = key.ID
		}
	}
	if keyID == "" {
		t.Fatalf("created API key was not listed: %s", truncate(string(body), 500))
	}
	// Active keys must be revoked before they can be permanently purged.
	status, body = e.call(http.MethodDelete, "/api/v1/api-keys/"+keyID+"/purge", "service", nil)
	requireStatus(t, "purge active API key rejected", status, http.StatusBadRequest, body)
	status, body = e.call(http.MethodDelete, "/api/v1/api-keys/"+keyID, "service", nil)
	requireStatus(t, "revoke API key", status, http.StatusOK, body)
	status, body = e.call(http.MethodGet, "/api/v1/projects", "key:"+apiKey, nil)
	requireStatus(t, "revoked key rejected", status, http.StatusUnauthorized, body)
	status, body = e.call(http.MethodDelete, "/api/v1/api-keys/"+keyID+"/purge", "service", nil)
	requireStatus(t, "purge revoked API key", status, http.StatusOK, body)
	status, body = e.call(http.MethodGet, "/api/v1/api-keys", "service", nil)
	requireStatus(t, "list API keys after purge", status, http.StatusOK, body)
	if strings.Contains(string(body), keyID) {
		t.Fatalf("purged API key still listed: %s", truncate(string(body), 500))
	}
}

func TestDataVersionTracksMutations(t *testing.T) {
	e := newTestEnv(t)
	version := func() uint64 {
		t.Helper()
		status, body := e.call(http.MethodGet, "/api/v1/system/version", "service", nil)
		requireStatus(t, "data version", status, http.StatusOK, body)
		return decode[struct {
			Version uint64 `json:"version"`
		}](t, body, "data version").Version
	}

	before := version()
	status, body := e.call(http.MethodGet, "/api/v1/projects", "service", nil)
	requireStatus(t, "list projects before version check", status, http.StatusOK, body)
	if got := version(); got != before {
		t.Fatalf("read-only request changed data version: before=%d after=%d", before, got)
	}

	projectID := createProject(t, e, "数据版本测试项目")
	afterMutation := version()
	if afterMutation <= before {
		t.Fatalf("mutation did not advance data version: before=%d after=%d", before, afterMutation)
	}

	apiKey := createAPIKey(t, e, projectID)
	beforeKeyUse := version()
	status, body = e.call(http.MethodGet, "/api/v1/projects", "key:"+apiKey, nil)
	requireStatus(t, "API key use before version check", status, http.StatusOK, body)
	if got := version(); got <= beforeKeyUse {
		t.Fatalf("API key use did not advance data version: before=%d after=%d", beforeKeyUse, got)
	}

	status, body = e.call(http.MethodGet, "/api/v1/logs/access?limit=100", "service", nil)
	requireStatus(t, "access logs after version polling", status, http.StatusOK, body)
	if strings.Contains(string(body), "/system/version") {
		t.Fatalf("data-version polling polluted access logs: %s", truncate(string(body), 500))
	}
}

func TestRESTConversationAppendRequiresProject(t *testing.T) {
	e := newTestEnv(t)
	projectA := createProject(t, e, "追加校验项目 A")
	projectB := createProject(t, e, "追加校验项目 B")
	convID, _ := importConversation(t, e, projectA, "追加校验对话")
	content := []any{map[string]any{"type": "text", "text": "REST 追加消息"}}

	// The path-scoped append endpoint must reject a missing project_id.
	status, body := e.call(http.MethodPost, "/api/v1/conversations/"+convID+"/messages", "service", map[string]any{
		"role": "user", "content": content,
	})
	requireStatus(t, "append without project_id", status, http.StatusBadRequest, body)
	if !strings.Contains(string(body), "project_id") {
		t.Fatalf("missing project_id error should name the field: %s", truncate(string(body), 500))
	}

	// A project_id that does not own the conversation must also fail.
	status, body = e.call(http.MethodPost, "/api/v1/conversations/"+convID+"/messages", "service", map[string]any{
		"project_id": projectB, "role": "user", "content": content,
	})
	requireStatus(t, "append with mismatched project_id", status, http.StatusBadRequest, body)
	if !strings.Contains(string(body), "不一致") {
		t.Fatalf("mismatched project_id error should explain the mismatch: %s", truncate(string(body), 500))
	}

	// Correct ownership allows the append.
	status, body = e.call(http.MethodPost, "/api/v1/conversations/"+convID+"/messages", "service", map[string]any{
		"project_id": projectA, "role": "user", "content": content,
	})
	requireStatus(t, "append with matching project_id", status, http.StatusCreated, body)

	// The /messages endpoint has the same project guard.
	status, body = e.call(http.MethodPost, "/api/v1/messages", "service", map[string]any{
		"conversation_id": convID, "role": "assistant", "content": content,
	})
	requireStatus(t, "/messages without project_id", status, http.StatusBadRequest, body)
	status, body = e.call(http.MethodPost, "/api/v1/messages", "service", map[string]any{
		"conversation_id": convID, "project_id": projectA, "role": "assistant", "content": content,
	})
	requireStatus(t, "/messages with matching project_id", status, http.StatusCreated, body)

	// Conversations without a project cannot receive agent appends until a
	// project is assigned.
	status, body = e.call(http.MethodPost, "/api/v1/conversations", "service", map[string]any{"title": "未归属项目对话"})
	requireOneOfStatus(t, "create unassigned conversation", status, body, http.StatusOK, http.StatusCreated)
	unassigned := decode[struct {
		ID string `json:"id"`
	}](t, body, "create unassigned conversation")
	status, body = e.call(http.MethodPost, "/api/v1/conversations/"+unassigned.ID+"/messages", "service", map[string]any{
		"project_id": projectA, "role": "user", "content": content,
	})
	requireStatus(t, "append to unassigned conversation", status, http.StatusBadRequest, body)
}

func TestRESTConversationMessageCorrections(t *testing.T) {
	e := newTestEnv(t)
	projectA := createProject(t, e, "消息纠错项目 A")
	projectB := createProject(t, e, "消息纠错项目 B")
	convID, _ := importConversation(t, e, projectA, "消息纠错对话")

	status, body := e.call(http.MethodGet, "/api/v1/conversations/"+convID+"/messages", "service", nil)
	requireStatus(t, "provider messages", status, http.StatusOK, body)
	providerMessages := decode[struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}](t, body, "provider messages")
	if len(providerMessages.Items) == 0 {
		t.Fatalf("imported conversation has no provider messages")
	}
	providerMessageID := providerMessages.Items[0].ID

	// Append one agent message through REST, then correct it.
	status, body = e.call(http.MethodPost, "/api/v1/conversations/"+convID+"/messages", "service", map[string]any{
		"project_id": projectA,
		"role":       "user",
		"content":    []any{map[string]any{"type": "text", "text": "OLD-CORRECTION-TOKEN"}},
	})
	requireStatus(t, "append for correction", status, http.StatusCreated, body)
	agentMessage := decode[struct {
		ID string `json:"id"`
	}](t, body, "append for correction")
	if agentMessage.ID == "" {
		t.Fatalf("append did not return a message id: %s", body)
	}

	// Missing and mismatched project_id are rejected for update.
	status, body = e.call(http.MethodPatch, "/api/v1/conversations/"+convID+"/messages/"+agentMessage.ID, "service", map[string]any{
		"content": "NEW-CORRECTION-TOKEN",
	})
	requireStatus(t, "update without project_id", status, http.StatusBadRequest, body)
	status, body = e.call(http.MethodPatch, "/api/v1/conversations/"+convID+"/messages/"+agentMessage.ID, "service", map[string]any{
		"project_id": projectB, "content": "NEW-CORRECTION-TOKEN",
	})
	requireStatus(t, "update with wrong project_id", status, http.StatusBadRequest, body)

	// Correct update rewrites the visible text, keeps a revision and updates FTS.
	status, body = e.call(http.MethodPatch, "/api/v1/conversations/"+convID+"/messages/"+agentMessage.ID, "service", map[string]any{
		"project_id": projectA, "role": "assistant", "channel": "commentary", "content": "NEW-CORRECTION-TOKEN",
	})
	requireStatus(t, "update agent message", status, http.StatusOK, body)
	updated := decode[struct {
		ID      string `json:"id"`
		Role    string `json:"role"`
		Channel string `json:"channel"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		Metadata map[string]any `json:"metadata"`
	}](t, body, "update agent message")
	if updated.ID != agentMessage.ID || updated.Role != "assistant" || updated.Channel != "commentary" || len(updated.Content) != 1 || updated.Content[0].Text != "NEW-CORRECTION-TOKEN" {
		t.Fatalf("update agent message response = %s", truncate(string(body), 800))
	}
	if revisions, _ := updated.Metadata["revisions"].([]any); len(revisions) != 1 {
		t.Fatalf("update did not retain a revision: %s", truncate(string(body), 800))
	}
	status, body = e.call(http.MethodGet, "/api/v1/search?q="+url.QueryEscape("NEW-CORRECTION-TOKEN"), "service", nil)
	requireStatus(t, "search updated message", status, http.StatusOK, body)
	if !strings.Contains(string(body), convID) {
		t.Fatalf("updated text is not searchable: %s", truncate(string(body), 800))
	}
	status, body = e.call(http.MethodGet, "/api/v1/search?q="+url.QueryEscape("OLD-CORRECTION-TOKEN"), "service", nil)
	requireStatus(t, "search replaced message text", status, http.StatusOK, body)
	if strings.Contains(string(body), convID) {
		t.Fatalf("replaced text remained searchable: %s", truncate(string(body), 800))
	}

	// Provider-imported messages are immutable through correction endpoints.
	status, body = e.call(http.MethodPatch, "/api/v1/conversations/"+convID+"/messages/"+providerMessageID, "service", map[string]any{
		"project_id": projectA, "content": "must not replace provider text",
	})
	requireStatus(t, "update provider message", status, http.StatusBadRequest, body)
	status, body = e.call(http.MethodDelete, "/api/v1/conversations/"+convID+"/messages/"+providerMessageID, "service", map[string]any{
		"project_id": projectA,
	})
	requireStatus(t, "delete provider message", status, http.StatusBadRequest, body)

	// Delete requires the project id and removes only the targeted agent message.
	status, body = e.call(http.MethodDelete, "/api/v1/conversations/"+convID+"/messages/"+agentMessage.ID, "service", map[string]any{})
	requireStatus(t, "delete without project_id", status, http.StatusBadRequest, body)
	status, body = e.call(http.MethodDelete, "/api/v1/conversations/"+convID+"/messages/"+agentMessage.ID, "service", map[string]any{
		"project_id": projectB,
	})
	requireStatus(t, "delete with wrong project_id", status, http.StatusBadRequest, body)
	status, body = e.call(http.MethodDelete, "/api/v1/conversations/"+convID+"/messages/"+agentMessage.ID, "service", map[string]any{
		"project_id": projectA,
	})
	requireStatus(t, "delete agent message", status, http.StatusOK, body)
	status, body = e.call(http.MethodGet, "/api/v1/conversations/"+convID+"/messages", "service", nil)
	requireStatus(t, "messages after agent delete", status, http.StatusOK, body)
	afterDelete := decode[struct {
		Items []any `json:"items"`
	}](t, body, "messages after agent delete")
	if len(afterDelete.Items) != len(providerMessages.Items) {
		t.Fatalf("delete left %d messages, want %d provider messages", len(afterDelete.Items), len(providerMessages.Items))
	}

	// Create an append batch through MCP with the service token, then roll it
	// back through the REST rollback endpoint.
	callMCP := func(name string, args map[string]any) (string, bool) {
		t.Helper()
		status, body := e.call(http.MethodPost, "/mcp", "service", map[string]any{
			"jsonrpc": "2.0", "id": "test", "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		})
		requireStatus(t, "MCP "+name, status, http.StatusOK, body)
		resp := decode[struct {
			Result struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
				IsError bool `json:"isError"`
			} `json:"result"`
		}](t, body, "MCP "+name)
		text := ""
		if len(resp.Result.Content) > 0 {
			text = resp.Result.Content[0].Text
		}
		return text, resp.Result.IsError
	}
	text, isError := callMCP("save_conversation", map[string]any{
		"project_id":      projectA,
		"conversation_id": convID,
		"messages": []any{
			map[string]any{"role": "user", "content": "ROLLBACK-BATCH-ONE"},
			map[string]any{"role": "assistant", "content": "ROLLBACK-BATCH-TWO"},
		},
	})
	if isError {
		t.Fatalf("save_conversation append for rollback returned isError: %s", text)
	}
	saved := decode[struct {
		AppendID string `json:"append_id"`
	}](t, []byte(text), "save_conversation append for rollback")
	if saved.AppendID == "" {
		t.Fatalf("save_conversation did not return append_id: %s", truncate(text, 800))
	}
	status, body = e.call(http.MethodPost, "/api/v1/conversations/"+convID+"/messages/rollback", "service", map[string]any{
		"project_id": projectA, "append_id": saved.AppendID,
	})
	requireStatus(t, "rollback append batch", status, http.StatusOK, body)
	rollback := decode[struct {
		DeletedCount      int      `json:"deleted_message_count"`
		DeletedMessageIDs []string `json:"deleted_message_ids"`
	}](t, body, "rollback append batch")
	if rollback.DeletedCount != 2 || len(rollback.DeletedMessageIDs) != 2 {
		t.Fatalf("rollback result = %s", truncate(string(body), 800))
	}
	status, body = e.call(http.MethodGet, "/api/v1/conversations/"+convID+"/messages", "service", nil)
	requireStatus(t, "messages after batch rollback", status, http.StatusOK, body)
	afterRollback := decode[struct {
		Items []any `json:"items"`
	}](t, body, "messages after batch rollback")
	if len(afterRollback.Items) != len(providerMessages.Items) {
		t.Fatalf("rollback left %d messages, want %d provider messages", len(afterRollback.Items), len(providerMessages.Items))
	}
	// A second rollback of the same batch is a no-op success.
	status, body = e.call(http.MethodPost, "/api/v1/conversations/"+convID+"/messages/rollback", "service", map[string]any{
		"project_id": projectA, "append_id": saved.AppendID,
	})
	requireStatus(t, "idempotent rollback", status, http.StatusOK, body)
	secondRollback := decode[struct {
		DeletedCount int `json:"deleted_message_count"`
	}](t, body, "idempotent rollback")
	if secondRollback.DeletedCount != 0 {
		t.Fatalf("second rollback should delete 0 messages, got %d", secondRollback.DeletedCount)
	}
}

func TestObserverTurnsAndSnapshots(t *testing.T) {
	e := newTestEnv(t)
	projectID := createProject(t, e, "观察者测试项目")
	status, body := e.call(http.MethodPost, "/api/v1/conversations", "service", map[string]any{
		"project_id": projectID, "title": "观察者测试对话",
	})
	requireOneOfStatus(t, "create observer conversation", status, body, http.StatusOK, http.StatusCreated)
	conv := decode[struct {
		ID string `json:"id"`
	}](t, body, "create observer conversation")

	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, "src"), 0o755); err != nil {
		t.Fatalf("mkdir src: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(workspace, "docs"), 0o755); err != nil {
		t.Fatalf("mkdir docs: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(workspace, "node_modules", "pkg"), 0o755); err != nil {
		t.Fatalf("mkdir node_modules: %v", err)
	}
	write := func(rel, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(workspace, filepath.FromSlash(rel)), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	write("src/app.txt", "old login\n")
	write("docs/notes.md", "notes\n")
	write("old.txt", "keep\n")
	write(".env", "SECRET=old\n")
	write("node_modules/pkg/index.js", "ignored dependency\n")

	callMCPWithAuth := func(auth, name string, args map[string]any) (string, bool) {
		t.Helper()
		status, body := e.call(http.MethodPost, "/mcp", auth, map[string]any{
			"jsonrpc": "2.0", "id": name, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		})
		requireStatus(t, "MCP "+name, status, http.StatusOK, body)
		resp := decode[struct {
			Result struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
				IsError bool `json:"isError"`
			} `json:"result"`
		}](t, body, "MCP "+name)
		text := ""
		if len(resp.Result.Content) > 0 {
			text = resp.Result.Content[0].Text
		}
		return text, resp.Result.IsError
	}
	callMCP := func(name string, args map[string]any) (string, bool) {
		t.Helper()
		return callMCPWithAuth("service", name, args)
	}

	text, isError := callMCP("observer_begin_turn", map[string]any{
		"project_id": projectID, "workspace_path": workspace,
		"conversation_id": conv.ID, "user_message": "请给登录页添加记住我",
	})
	if isError {
		t.Fatalf("observer_begin_turn returned isError: %s", text)
	}
	begin := decode[struct {
		SessionID        string `json:"session_id"`
		TurnID           string `json:"turn_id"`
		TurnIndex        int    `json:"turn_index"`
		BeforeSnapshotID string `json:"before_snapshot_id"`
		FileCount        int    `json:"file_count"`
	}](t, []byte(text), "observer_begin_turn")
	if begin.SessionID == "" || begin.TurnID == "" || begin.TurnIndex != 1 || begin.BeforeSnapshotID == "" {
		t.Fatalf("observer_begin_turn result = %s", truncate(text, 1000))
	}
	if begin.FileCount != 3 {
		t.Fatalf("before snapshot captured %d files, want 3 (ignored .env/node_modules must be excluded): %s", begin.FileCount, truncate(text, 1000))
	}
	beforeManifest := filepath.Join(e.store.DataDir, "observer", "sessions", begin.SessionID, "turns", begin.TurnID, "before", "manifest.json")
	if _, err := os.Stat(beforeManifest); err != nil {
		t.Fatalf("before manifest was not stored in AIMemory data dir: %v", err)
	}

	// An open turn blocks another begin on the same session.
	_, isError = callMCP("observer_begin_turn", map[string]any{
		"project_id": projectID, "workspace_path": workspace, "session_id": begin.SessionID,
		"user_message": "重复开始",
	})
	if !isError {
		t.Fatalf("observer_begin_turn should reject a second open turn")
	}

	// File changes are detected automatically by the before/after snapshots.
	write("src/app.txt", "old login\nremember me\n")
	write("src/feature.txt", "remember me\n")
	if err := os.Remove(filepath.Join(workspace, "docs", "notes.md")); err != nil {
		t.Fatalf("remove notes: %v", err)
	}
	write(".env", "SECRET=new\n")
	write("node_modules/pkg/index.js", "changed dependency\n")

	// Non-file actions are explicitly reported by the current AI.
	text, isError = callMCP("observer_record_action", map[string]any{
		"project_id": projectID, "turn_id": begin.TurnID, "kind": "test",
		"summary": "运行登录页相关单元测试", "command": "npm test -- login",
		"result": "通过", "metadata": map[string]any{"exit_code": 0},
	})
	if isError {
		t.Fatalf("observer_record_action test returned isError: %s", text)
	}
	text, isError = callMCP("observer_record_action", map[string]any{
		"project_id": projectID, "turn_id": begin.TurnID, "kind": "api",
		"summary": "调用登录服务验证记住我参数", "target": "/api/login",
		"result": "200 OK", "metadata": map[string]any{"method": "POST", "status_code": 200},
	})
	if isError {
		t.Fatalf("observer_record_action api returned isError: %s", text)
	}

	text, isError = callMCP("observer_finish_turn", map[string]any{
		"project_id": projectID, "turn_id": begin.TurnID,
		"assistant_answer": "已新增记住我复选框并通过单元测试。",
		"summary":          "用户要求为登录页增加记住我；AI 修改 src/app.txt，新增 src/feature.txt，并删除 docs/notes.md。",
		"verification":     "单元测试通过",
		"limitations":      "未做端到端浏览器验证",
	})
	if isError {
		t.Fatalf("observer_finish_turn returned isError: %s", text)
	}
	finished := decode[struct {
		ID              string `json:"id"`
		Status          string `json:"status"`
		AssistantAnswer string `json:"assistant_answer"`
		Summary         string `json:"summary"`
		Verification    string `json:"verification"`
		Limitations     string `json:"limitations"`
		AfterSnapshotID string `json:"after_snapshot_id"`
		FileChanges     []struct {
			Path          string `json:"path"`
			Status        string `json:"status"`
			AddedLines    int    `json:"added_lines"`
			RemovedLines  int    `json:"removed_lines"`
			DiffAvailable bool   `json:"diff_available"`
		} `json:"file_changes"`
		Actions []struct {
			Kind     string         `json:"kind"`
			Summary  string         `json:"summary"`
			Sequence int            `json:"sequence"`
			Metadata map[string]any `json:"metadata"`
		} `json:"actions"`
	}](t, []byte(text), "observer_finish_turn")
	if finished.ID != begin.TurnID || finished.Status != "finished" || finished.AfterSnapshotID == "" || finished.AssistantAnswer != "已新增记住我复选框并通过单元测试。" {
		t.Fatalf("observer_finish_turn result = %s", truncate(text, 1200))
	}
	if len(finished.Actions) != 2 || finished.Actions[0].Kind != "test" || finished.Actions[1].Kind != "api" || finished.Actions[0].Sequence != 1 || finished.Actions[1].Sequence != 2 {
		t.Fatalf("observer actions = %s", truncate(text, 1200))
	}
	if exitCode, _ := finished.Actions[0].Metadata["exit_code"].(float64); exitCode != 0 {
		t.Fatalf("observer action metadata was not preserved: %s", truncate(text, 1200))
	}
	paths := map[string]string{}
	for _, change := range finished.FileChanges {
		paths[change.Path] = change.Status
	}
	if len(paths) != 3 || paths["src/app.txt"] != "modified" || paths["src/feature.txt"] != "added" || paths["docs/notes.md"] != "deleted" {
		t.Fatalf("unexpected observer file changes: %s", truncate(text, 1200))
	}
	if paths[".env"] != "" || paths["node_modules/pkg/index.js"] != "" {
		t.Fatalf("ignored files leaked into observer changes: %s", truncate(text, 1200))
	}
	for _, change := range finished.FileChanges {
		if !change.DiffAvailable {
			t.Fatalf("text file change should have a diff: %+v", change)
		}
	}
	afterManifest := filepath.Join(e.store.DataDir, "observer", "sessions", begin.SessionID, "turns", begin.TurnID, "after", "manifest.json")
	if _, err := os.Stat(afterManifest); err != nil {
		t.Fatalf("after manifest was not stored in AIMemory data dir: %v", err)
	}
	diffPatch := filepath.Join(e.store.DataDir, "observer", "sessions", begin.SessionID, "turns", begin.TurnID, "diff.patch")
	patchBytes, err := os.ReadFile(diffPatch)
	if err != nil || !strings.Contains(string(patchBytes), "remember me") {
		t.Fatalf("diff.patch missing or incomplete: %v", err)
	}

	text, isError = callMCP("observer_list_turns", map[string]any{
		"project_id": projectID, "conversation_id": conv.ID,
	})
	if isError {
		t.Fatalf("observer_list_turns returned isError: %s", text)
	}
	listed := decode[struct {
		Turns []struct {
			ID              string `json:"id"`
			Summary         string `json:"summary"`
			AssistantAnswer string `json:"assistant_answer"`
			BeforeSnapshot  string `json:"before_snapshot_id"`
			AfterSnapshot   string `json:"after_snapshot_id"`
		} `json:"turns"`
		Count int `json:"count"`
	}](t, []byte(text), "observer_list_turns")
	if listed.Count != 1 || len(listed.Turns) != 1 || listed.Turns[0].ID != begin.TurnID || !strings.Contains(listed.Turns[0].Summary, "src/feature.txt") {
		t.Fatalf("observer_list_turns result = %s", truncate(text, 1200))
	}

	// A finished turn no longer accepts action records.
	_, isError = callMCP("observer_record_action", map[string]any{
		"project_id": projectID, "turn_id": begin.TurnID, "kind": "command", "summary": "late action",
	})
	if !isError {
		t.Fatalf("observer_record_action should reject a finished turn")
	}

	// Observer tools use conversation scopes and project authorization.
	projectB := createProject(t, e, "观察者无权项目")
	keyB := createAPIKey(t, e, projectB)
	_, isError = callMCPWithAuth("key:"+keyB, "observer_list_turns", map[string]any{"project_id": projectID})
	if !isError {
		t.Fatalf("observer_list_turns should reject a key without access to project %s", projectID)
	}
	readOnlyKey := createAPIKeyWithScopes(t, e, "observer-read-only", projectID, []string{"conversation:read"})
	_, isError = callMCPWithAuth("key:"+readOnlyKey, "observer_begin_turn", map[string]any{
		"project_id": projectID, "workspace_path": workspace, "user_message": "无写入权限",
	})
	if !isError {
		t.Fatalf("observer_begin_turn should require conversation:write")
	}
	text, isError = callMCPWithAuth("key:"+readOnlyKey, "observer_list_turns", map[string]any{
		"project_id": projectID, "limit": 1,
	})
	if isError {
		t.Fatalf("observer_list_turns should work with conversation:read: %s", text)
	}

	// Continuing the same session increments the turn index; no changes means
	// the record has an empty file-change list.
	text, isError = callMCP("observer_begin_turn", map[string]any{
		"project_id": projectID, "workspace_path": workspace, "session_id": begin.SessionID,
		"user_message": "第二轮确认",
	})
	if isError {
		t.Fatalf("second observer_begin_turn returned isError: %s", text)
	}
	second := decode[struct {
		SessionID string `json:"session_id"`
		TurnID    string `json:"turn_id"`
		TurnIndex int    `json:"turn_index"`
	}](t, []byte(text), "observer_begin_turn second turn")
	if second.SessionID != begin.SessionID || second.TurnIndex != 2 || second.TurnID == "" {
		t.Fatalf("second observer_begin_turn result = %s", truncate(text, 800))
	}
	text, isError = callMCP("observer_finish_turn", map[string]any{
		"project_id": projectID, "turn_id": second.TurnID,
		"assistant_answer": "第二轮没有文件变更。",
		"summary":          "第二轮仅确认状态，没有文件变化。",
	})
	if isError {
		t.Fatalf("second observer_finish_turn returned isError: %s", text)
	}
	secondFinish := decode[struct {
		FileChanges []any `json:"file_changes"`
	}](t, []byte(text), "observer_finish_turn second turn")
	if len(secondFinish.FileChanges) != 0 {
		t.Fatalf("second turn should have no file changes: %s", truncate(text, 800))
	}
}
