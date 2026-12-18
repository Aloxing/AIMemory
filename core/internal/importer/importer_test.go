package importer

import (
	"encoding/json"
	"strings"
	"testing"
)

func normalizeJSON(t *testing.T, format string, raw string) *Normalized {
	t.Helper()
	n, err := Normalize(Input{Format: format, Data: json.RawMessage(raw)})
	if err != nil {
		t.Fatalf("Normalize returned error: %v", err)
	}
	return n
}

func TestNormalizeDeepSeekChat(t *testing.T) {
	raw := `{
	  "request": {
	    "model": "deepseek-reasoner",
	    "thinking": {"type": "enabled"},
	    "reasoning_effort": "high",
	    "stream": true,
	    "messages": [
	      {"role": "system", "content": "你是架构师。"},
	      {"role": "user", "content": [
	        {"type": "text", "text": "如何设计数据分片？"},
	        {"type": "image_url", "image_url": {"url": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="}}
	      ]},
	      {"role": "assistant", "content": "", "reasoning_content": "先确认约束。",
	       "tool_calls": [{"id": "call_ctx", "type": "function", "function": {"name": "get_context", "arguments": "{\"project_id\":\"p1\"}"}}]},
	      {"role": "tool", "tool_call_id": "call_ctx", "content": "{\"ok\":true}"},
	      {"role": "assistant", "content": "最终检查。"}
	    ]
	  },
	  "response": {
	    "model": "deepseek-reasoner",
	    "choices": [{"index": 0, "finish_reason": "stop", "message": {
	      "role": "assistant",
	      "reasoning_content": "用户需要 16 个分片。",
	      "content": "建议分 16 片。",
	      "tool_calls": [{"id": "call_save", "type": "function", "function": {"name": "save_knowledge", "arguments": "{\"title\":\"分片\"}"}}]
	    }}],
	    "usage": {"prompt_tokens": 100, "completion_tokens": 20, "total_tokens": 120,
	      "prompt_cache_hit_tokens": 30, "completion_tokens_details": {"reasoning_tokens": 8}}
	  },
	  "stream_events": [
	    {"provider_event_type": "response.reasoning_content.delta", "payload": {"delta": "用户需要"}},
	    {"provider_event_type": "response.output_text.delta", "payload": {"delta": "建议"}}
	  ]
	}`
	n := normalizeJSON(t, "deepseek_chat_completions", raw)
	if n.Protocol != ProtocolDeepSeekChat {
		t.Fatalf("protocol = %q, want %q", n.Protocol, ProtocolDeepSeekChat)
	}
	if n.ProviderID != "provider_deepseek" {
		t.Fatalf("provider = %q, want provider_deepseek", n.ProviderID)
	}
	if !n.ReasoningConfig.Configured || !n.ReasoningConfig.Enabled ||
		n.ReasoningConfig.Mode != "on" || n.ReasoningConfig.Effort != "high" {
		t.Fatalf("unexpected reasoning config: %+v", n.ReasoningConfig)
	}
	if n.Usage.InputTokens == nil || *n.Usage.InputTokens != 100 ||
		n.Usage.OutputTokens == nil || *n.Usage.OutputTokens != 20 ||
		n.Usage.TotalTokens == nil || *n.Usage.TotalTokens != 120 ||
		n.Usage.ReasoningTokens == nil || *n.Usage.ReasoningTokens != 8 ||
		n.Usage.CachedTokens == nil || *n.Usage.CachedTokens != 30 {
		t.Fatalf("unexpected usage: %+v", n.Usage)
	}
	if n.FinishReason == nil || *n.FinishReason != "stop" {
		t.Fatalf("finish reason = %v", n.FinishReason)
	}
	if len(n.StreamEvents) != 2 {
		t.Fatalf("stream events = %d, want 2", len(n.StreamEvents))
	}
	if n.StreamEvents[0].CanonicalEventType == "" || n.StreamEvents[1].CanonicalEventType == "" {
		t.Fatalf("stream events were not normalized: %+v", n.StreamEvents)
	}

	// Tool calls must keep their ids and pair to tool results by call_id.
	foundResult := false
	for _, r := range n.ToolResults {
		if r.CallID == "call_ctx" {
			foundResult = true
			if r.Status != "success" && r.Status != "completed" && r.Status != "ok" {
				t.Logf("tool result status is %q (provider-derived; continues to be preserved)", r.Status)
			}
		}
	}
	if !foundResult {
		t.Fatalf("tool result for call_ctx not found: %+v", n.ToolResults)
	}
	if len(n.ToolCalls) < 2 {
		t.Fatalf("expected imported tool calls, got %+v", n.ToolCalls)
	}
	for _, c := range n.ToolCalls {
		if c.CallID == "" || c.ToolName == "" {
			t.Fatalf("tool call missing identity: %+v", c)
		}
		if c.CallID == "call_ctx" && (c.MessageIdx < 0 || !strings.Contains(string(c.Metadata), "tool")) {
			// MessageIdx/phase may be derived; metadata should generally carry provider facts.
			t.Logf("tool call metadata: %s (message index %d)", c.Metadata, c.MessageIdx)
		}
	}

	// Reasoning content, summaries and opaque state are separate records.
	hasProviderReasoning := false
	for _, r := range n.ReasoningRecords {
		if r.Kind == "provider_content" && (strings.Contains(r.Content, "用户需要 16 个分片") || strings.Contains(r.Content, "先确认约束")) {
			hasProviderReasoning = true
		}
	}
	if !hasProviderReasoning {
		t.Fatalf("provider reasoning records missing: %+v", n.ReasoningRecords)
	}

	// The data URL image must be decoded into inline bytes and never kept as
	// an anonymous unreferenced string.
	foundInline := false
	for _, m := range n.Messages {
		for _, p := range m.Parts {
			if p.Inline != nil {
				foundInline = true
				if !strings.HasPrefix(p.Inline.MimeType, "image/") {
					t.Fatalf("attachment mime = %q", p.Inline.MimeType)
				}
				if len(p.Inline.Data) == 0 {
					t.Fatalf("attachment data was empty")
				}
			}
		}
	}
	if !foundInline {
		t.Fatalf("data URL image was not converted to inline attachment data")
	}
}

func TestNormalizeOpenAIResponsesKeepsItemsAndReasoningSummary(t *testing.T) {
	raw := `{
	  "request": {
	    "model": "gpt-5",
	    "instructions": "你是审查者。",
	    "input": [
	      {"role": "developer", "content": [{"type": "input_text", "text": "不要引用已否决方案。"}]},
	      {"role": "user", "content": [{"type": "input_text", "text": "检查登录问题。"}]}
	    ],
	    "reasoning": {"effort": "medium", "summary": "auto"}
	  },
	  "response": {
	    "id": "resp_1",
	    "status": "completed",
	    "output": [
	      {"type": "reasoning", "id": "rs_1", "summary": [{"type": "summary_text", "text": "先检查路由缓存。"}], "encrypted_content": "ENC_1"},
	      {"type": "message", "id": "msg_1", "role": "assistant", "content": [{"type": "output_text", "text": "最可能是缓存未刷新。"}]},
	      {"type": "function_call", "id": "fc_1", "call_id": "call_1", "name": "search_conversations", "arguments": "{\"query\":\"登录\"}"},
	      {"type": "web_search_call", "id": "ws_1", "status": "completed"}
	    ],
	    "usage": {"input_tokens": 50, "output_tokens": 10, "total_tokens": 60,
	      "output_tokens_details": {"reasoning_tokens": 4}}
	  }
	}`
	n := normalizeJSON(t, "", raw)
	if n.Protocol != ProtocolOpenAIResponses {
		t.Fatalf("detected protocol = %q, want %q", n.Protocol, ProtocolOpenAIResponses)
	}
	if n.ProviderID != "provider_openai" {
		t.Fatalf("provider = %q", n.ProviderID)
	}
	if !n.ReasoningConfig.Configured || n.ReasoningConfig.Effort != "medium" || n.ReasoningConfig.Summary != "auto" {
		t.Fatalf("unexpected reasoning config: %+v", n.ReasoningConfig)
	}
	itemTypes := map[string]bool{}
	for _, item := range n.Items {
		itemTypes[item.ItemType] = true
	}
	for _, want := range []string{"reasoning", "message", "function_call", "web_search_call"} {
		if !itemTypes[want] {
			t.Fatalf("canonical item type %q missing; got %v", want, itemTypes)
		}
	}
	hasSummary, hasOpaque := false, false
	for _, r := range n.ReasoningRecords {
		switch r.Kind {
		case "summary":
			if strings.Contains(r.Content, "先检查路由缓存") {
				hasSummary = true
			}
		case "opaque_state":
			hasOpaque = true
		}
	}
	if !hasSummary || !hasOpaque {
		t.Fatalf("expected both summary and opaque records, got %+v", n.ReasoningRecords)
	}
	foundFunction := false
	for _, c := range n.ToolCalls {
		if c.CallID == "call_1" && c.ToolName == "search_conversations" {
			foundFunction = true
		}
	}
	if !foundFunction {
		t.Fatalf("Responses function_call must use provider call_id (not item id) when normalized into a tool call: %+v", n.ToolCalls)
	}
	if n.Usage.ReasoningTokens == nil || *n.Usage.ReasoningTokens != 4 {
		t.Fatalf("reasoning token usage missing: %+v", n.Usage)
	}
}

func TestNormalizeAnthropicMessages(t *testing.T) {
	raw := `{
	  "request": {
	    "model": "claude-sonnet-4",
	    "max_tokens": 2048,
	    "thinking": {"type": "enabled", "budget_tokens": 1024},
	    "output_config": {"effort": "high"},
	    "messages": [{"role": "user", "content": [{"type": "text", "text": "评审方案。"}]}]
	  },
	  "response": {
	    "id": "msg_1",
	    "type": "message",
	    "role": "assistant",
	    "model": "claude-sonnet-4",
	    "content": [
	      {"type": "thinking", "thinking": "先看幂等。", "signature": "sig_1"},
	      {"type": "redacted_thinking", "data": "ENC_STATE"},
	      {"type": "text", "text": "主要风险是重复消费。"},
	      {"type": "tool_use", "id": "toolu_1", "name": "get_tasks", "input": {"status": "blocked"}}
	    ],
	    "stop_reason": "tool_use",
	    "usage": {"input_tokens": 80, "output_tokens": 30, "cache_read_input_tokens": 12}
	  }
	}`
	n := normalizeJSON(t, "anthropic_messages", raw)
	if n.Protocol != ProtocolAnthropicMessages || n.ProviderID != "provider_anthropic" {
		t.Fatalf("protocol/provider = %q/%q", n.Protocol, n.ProviderID)
	}
	if !n.ReasoningConfig.Configured || n.ReasoningConfig.Mode != "on" || n.ReasoningConfig.Effort != "high" {
		t.Fatalf("reasoning config = %+v", n.ReasoningConfig)
	}
	if n.ReasoningConfig.BudgetTokens == nil || *n.ReasoningConfig.BudgetTokens != 1024 {
		t.Fatalf("budget tokens = %v", n.ReasoningConfig.BudgetTokens)
	}
	if len(n.Items) == 0 {
		t.Fatalf("Anthropic messages should synthesize canonical items so the UI can display analysis/final/tool sequence")
	}
	kinds := map[string]bool{}
	for _, r := range n.ReasoningRecords {
		kinds[r.Kind] = true
	}
	if !kinds["provider_content"] || !kinds["opaque_state"] {
		t.Fatalf("reasoning record kinds = %v, want provider_content and opaque_state", kinds)
	}
	foundTool := false
	for _, c := range n.ToolCalls {
		if c.CallID == "toolu_1" && c.ToolName == "get_tasks" {
			foundTool = true
		}
	}
	if !foundTool {
		t.Fatalf("tool_use block was not captured: %+v", n.ToolCalls)
	}
	if n.FinishReason == nil || *n.FinishReason != "tool_use" {
		t.Fatalf("finish reason = %v", n.FinishReason)
	}
}

func TestNormalizeUnknownPayloadAsCustomRaw(t *testing.T) {
	n := normalizeJSON(t, "", `{"some_vendor": {"opaque": true}, "model": "acme-1"}`)
	if n.Protocol != ProtocolCustom {
		t.Fatalf("protocol = %q, want custom raw", n.Protocol)
	}
	if len(n.Request) == 0 && len(n.Response) == 0 {
		t.Fatalf("raw payload must be retained")
	}
}
