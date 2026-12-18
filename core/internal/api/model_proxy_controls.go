package api

import (
	"net/http"
	"strconv"
	"strings"

	"aimemory/internal/contextbuild"
)

const (
	modelProxyContextLengthHeader    = "X-AIMemory-Context-Length"
	modelProxyReasoningEffortHeader  = "X-AIMemory-Reasoning-Effort"
	modelProxyContextTruncatedHeader = "X-AIMemory-Context-Truncated"
	modelProxyContextEstimatedHeader = "X-AIMemory-Context-Estimated-Tokens"
	modelProxyMediaTokenEstimate     = 1024
)

type modelProxyRequestControls struct {
	contextLength    int
	contextEstimate  int
	contextTruncated bool
	reasoningEffort  string
}

// applyModelProxyRequestControls implements AIMemory-specific per-request
// controls without changing the upstream protocol. The context control caps the
// estimated input context and trims oldest complete history; the reasoning
// control is translated into DeepSeek/OpenAI-compatible effort fields.
func applyModelProxyRequestControls(kind string, fields map[string]any, r *http.Request, target *modelProxyTarget) (*modelProxyRequestControls, *modelProxyError) {
	controls := &modelProxyRequestControls{}

	if raw := strings.TrimSpace(r.Header.Get(modelProxyContextLengthHeader)); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit <= 0 {
			return nil, newModelProxyError(http.StatusBadRequest, "invalid_context_length", "X-AIMemory-Context-Length 必须是正整数", modelProxyContextLengthHeader, "invalid_request_error")
		}
		if target.Model != nil && target.Model.ContextLength != nil && limit > *target.Model.ContextLength {
			return nil, newModelProxyError(http.StatusBadRequest, "context_length_exceeds_model", "请求的上下文上限超过该模型登记的上下文长度", modelProxyContextLengthHeader, "invalid_request_error")
		}
		truncated, estimate, ok := modelProxyFitContext(kind, fields, limit)
		if !ok {
			return nil, newModelProxyError(http.StatusBadRequest, "context_too_small", "在该上下文上限下无法保留系统指令和最新一轮输入", modelProxyContextLengthHeader, "invalid_request_error")
		}
		controls.contextLength = limit
		controls.contextEstimate = estimate
		controls.contextTruncated = truncated
	}

	if raw := strings.TrimSpace(r.Header.Get(modelProxyReasoningEffortHeader)); raw != "" {
		effort, ok := normalizeModelProxyReasoningEffort(raw)
		if !ok {
			return nil, newModelProxyError(http.StatusBadRequest, "invalid_reasoning_effort", "X-AIMemory-Reasoning-Effort 仅支持 none/low/high/max（兼容 minimal/medium/xhigh/ultra）", modelProxyReasoningEffortHeader, "invalid_request_error")
		}
		applyModelProxyReasoningEffort(kind, fields, effort)
		controls.reasoningEffort = effort
	}

	return controls, nil
}

func normalizeModelProxyReasoningEffort(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "none":
		return "none", true
	case "minimal", "low":
		return "low", true
	case "medium", "high", "xhigh":
		return "high", true
	case "max", "ultra":
		return "max", true
	default:
		return "", false
	}
}

func applyModelProxyReasoningEffort(kind string, fields map[string]any, effort string) {
	if kind == modelProxyKindChat {
		thinkingType := "enabled"
		if effort == "none" {
			thinkingType = "disabled"
		}
		fields["thinking"] = map[string]any{"type": thinkingType}
		fields["reasoning_effort"] = effort
		return
	}
	reasoning := map[string]any{}
	if existing, ok := fields["reasoning"].(map[string]any); ok {
		for key, value := range existing {
			reasoning[key] = value
		}
	}
	reasoning["effort"] = effort
	fields["reasoning"] = reasoning
}

func modelProxyContextTokens(kind string, payload map[string]any) int {
	var names []string
	if kind == modelProxyKindChat {
		names = []string{"messages", "tools", "tool_choice", "functions", "function_call", "response_format"}
	} else {
		names = []string{"instructions", "input", "tools", "tool_choice", "text"}
	}
	total := 0
	for _, name := range names {
		if value, ok := payload[name]; ok {
			total += modelProxyValueTokens(value)
		}
	}
	return total
}

// modelProxyValueTokens is a local, deterministic estimate. Images and other
// media content blocks are counted as a fixed conservative allowance instead of
// charging their inline base64 bytes as text.
func modelProxyValueTokens(value any) int {
	switch typed := value.(type) {
	case nil:
		return 1
	case string:
		trimmed := strings.ToLower(strings.TrimSpace(typed))
		if strings.HasPrefix(trimmed, "data:") {
			return modelProxyMediaTokenEstimate
		}
		return contextbuild.EstimateTokens(typed) + 2
	case []any:
		total := 2
		for _, item := range typed {
			total += modelProxyValueTokens(item)
		}
		return total
	case map[string]any:
		contentType := strings.ToLower(modelProxyString(typed["type"]))
		switch contentType {
		case "image_url", "input_image", "file", "input_file", "audio", "input_audio", "video", "input_video":
			return modelProxyMediaTokenEstimate
		}
		total := 2
		for key, item := range typed {
			total += contextbuild.EstimateTokens(key) + modelProxyValueTokens(item)
		}
		return total
	default:
		return 1
	}
}

// modelProxyFitContext returns whether the payload was trimmed, the final
// estimated input size, and whether a valid trimmed payload remains.
func modelProxyFitContext(kind string, payload map[string]any, maxTokens int) (bool, int, bool) {
	estimate := modelProxyContextTokens(kind, payload)
	if estimate <= maxTokens {
		return false, estimate, true
	}
	if kind == modelProxyKindChat {
		return modelProxyTrimChatMessages(payload, maxTokens)
	}
	return modelProxyTrimResponsesInput(payload, maxTokens)
}

func modelProxyTrimChatMessages(payload map[string]any, maxTokens int) (bool, int, bool) {
	original, ok := payload["messages"].([]any)
	if !ok || len(original) == 0 {
		return false, modelProxyContextTokens(modelProxyKindChat, payload), false
	}
	protected := modelProxyProtectedRolePrefix(original)
	for cut := protected + 1; cut < len(original); cut++ {
		if modelProxyMessageRole(original[cut]) != "user" {
			continue
		}
		candidate := make([]any, 0, protected+len(original)-cut)
		candidate = append(candidate, original[:protected]...)
		candidate = append(candidate, original[cut:]...)
		payload["messages"] = candidate
		estimate := modelProxyContextTokens(modelProxyKindChat, payload)
		if estimate <= maxTokens {
			return true, estimate, true
		}
	}
	payload["messages"] = original
	return false, modelProxyContextTokens(modelProxyKindChat, payload), false
}

func modelProxyTrimResponsesInput(payload map[string]any, maxTokens int) (bool, int, bool) {
	original, ok := payload["input"].([]any)
	if !ok || len(original) == 0 {
		return false, modelProxyContextTokens(modelProxyKindResponses, payload), false
	}
	protected := modelProxyProtectedRolePrefix(original)
	for cut := protected + 1; cut < len(original); cut++ {
		if modelProxyMessageRole(original[cut]) != "user" {
			continue
		}
		candidate := make([]any, 0, protected+len(original)-cut)
		candidate = append(candidate, original[:protected]...)
		candidate = append(candidate, original[cut:]...)
		payload["input"] = candidate
		estimate := modelProxyContextTokens(modelProxyKindResponses, payload)
		if estimate <= maxTokens {
			return true, estimate, true
		}
	}
	payload["input"] = original
	return false, modelProxyContextTokens(modelProxyKindResponses, payload), false
}

func modelProxyProtectedRolePrefix(messages []any) int {
	protected := 0
	for protected < len(messages) {
		role := modelProxyMessageRole(messages[protected])
		if role != "system" && role != "developer" {
			break
		}
		protected++
	}
	return protected
}

func modelProxyMessageRole(value any) string {
	message, _ := value.(map[string]any)
	return strings.ToLower(strings.TrimSpace(modelProxyString(message["role"])))
}
