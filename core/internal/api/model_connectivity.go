package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"aimemory/internal/app"
)

var modelConnectionProtocols = []string{
	"openai_chat_completions",
	"deepseek_chat_completions",
	"openai_compatible",
	"openai_responses",
	"deepseek_responses",
	"anthropic_messages",
}

func modelConnectionProtocolSupported(protocol string) bool {
	for _, candidate := range modelConnectionProtocols {
		if candidate == protocol {
			return true
		}
	}
	return false
}

func modelConnectionCandidates(model app.Model, provider app.Provider) []string {
	providerProtocols := map[string]bool{}
	for _, protocol := range proxyStringList(provider.SupportedProtocols) {
		providerProtocols[protocol] = true
	}
	out := []string{}
	for _, protocol := range proxyStringList(model.Protocols) {
		if providerProtocols[protocol] && modelConnectionProtocolSupported(protocol) {
			out = append(out, protocol)
		}
	}
	return out
}

func modelConnectionPayload(protocol, modelName string) (map[string]any, error) {
	switch protocol {
	case "openai_chat_completions", "deepseek_chat_completions", "openai_compatible":
		return map[string]any{
			"model":      modelName,
			"messages":   []any{map[string]any{"role": "user", "content": "ping"}},
			"max_tokens": 1,
			"stream":     false,
		}, nil
	case "openai_responses", "deepseek_responses":
		return map[string]any{
			"model":             modelName,
			"input":             "ping",
			"max_output_tokens": 1,
			"stream":            false,
		}, nil
	case "anthropic_messages":
		return map[string]any{
			"model":      modelName,
			"max_tokens": 1,
			"messages":   []any{map[string]any{"role": "user", "content": "ping"}},
		}, nil
	default:
		return nil, fmt.Errorf("协议 %s 暂不支持在线连接测试", protocol)
	}
}

func modelConnectionErrorMessage(parsed map[string]any, body []byte) string {
	if parsed != nil {
		if value, ok := parsed["error"]; ok && value != nil {
			switch item := value.(type) {
			case map[string]any:
				message := strings.TrimSpace(stringValue(item["message"]))
				code := strings.TrimSpace(stringValue(item["code"]))
				if message != "" && code != "" {
					return message + " (" + code + ")"
				}
				if message != "" {
					return message
				}
			case string:
				if strings.TrimSpace(item) != "" {
					return strings.TrimSpace(item)
				}
			}
		}
		for _, key := range []string{"message", "detail", "error_description"} {
			if message := strings.TrimSpace(stringValue(parsed[key])); message != "" {
				return message
			}
		}
	}
	text := strings.TrimSpace(string(body))
	text = strings.Join(strings.Fields(text), " ")
	if len([]rune(text)) > 320 {
		text = string([]rune(text)[:320]) + "…"
	}
	if text == "" {
		return "供应商返回了空响应"
	}
	return text
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

func modelConnectionResponseError(parsed map[string]any, body []byte, statusCode int) string {
	if statusCode < 200 || statusCode >= 300 {
		return modelConnectionErrorMessage(parsed, body)
	}
	if parsed == nil {
		return ""
	}
	if status := strings.ToLower(strings.TrimSpace(stringValue(parsed["status"]))); status == "failed" || status == "error" {
		if message := modelConnectionErrorMessage(parsed, body); message != "" {
			return message
		}
		return "响应状态为 " + status
	}
	if value, ok := parsed["error"]; ok && value != nil {
		switch item := value.(type) {
		case map[string]any:
			if len(item) > 0 {
				return modelConnectionErrorMessage(parsed, body)
			}
		case string:
			if strings.TrimSpace(item) != "" {
				return modelConnectionErrorMessage(parsed, body)
			}
		default:
			return modelConnectionErrorMessage(parsed, body)
		}
	}
	return ""
}

func modelConnectionUsage(parsed map[string]any) *app.ModelConnectionTestUsage {
	if parsed == nil {
		return nil
	}
	usage, ok := parsed["usage"].(map[string]any)
	if !ok {
		return nil
	}
	input := firstUsageInt(usage, "input_tokens", "prompt_tokens")
	output := firstUsageInt(usage, "output_tokens", "completion_tokens")
	total := firstUsageInt(usage, "total_tokens")
	reasoning := firstNestedUsageInt(usage, "output_tokens_details", "reasoning_tokens")
	if reasoning == nil {
		reasoning = firstNestedUsageInt(usage, "completion_tokens_details", "reasoning_tokens")
	}
	cached := firstUsageInt(usage, "prompt_cache_hit_tokens", "cache_read_input_tokens")
	if cached == nil {
		cached = firstNestedUsageInt(usage, "input_tokens_details", "cached_tokens")
	}
	if cached == nil {
		cached = firstNestedUsageInt(usage, "prompt_tokens_details", "cached_tokens")
	}
	if total == nil && input != nil && output != nil {
		value := *input + *output
		total = &value
	}
	if input == nil && output == nil && total == nil && reasoning == nil && cached == nil {
		return nil
	}
	return &app.ModelConnectionTestUsage{
		InputTokens:     input,
		OutputTokens:    output,
		ReasoningTokens: reasoning,
		CachedTokens:    cached,
		TotalTokens:     total,
	}
}

func firstUsageInt(values map[string]any, keys ...string) *int64 {
	for _, key := range keys {
		if value, ok := values[key]; ok {
			if parsed, ok := numericInt64(value); ok {
				return &parsed
			}
		}
	}
	return nil
}

func firstNestedUsageInt(values map[string]any, objectKey, field string) *int64 {
	object, ok := values[objectKey].(map[string]any)
	if !ok {
		return nil
	}
	return firstUsageInt(object, field)
}

func numericInt64(value any) (int64, bool) {
	switch number := value.(type) {
	case json.Number:
		if parsed, err := number.Int64(); err == nil {
			return parsed, true
		}
		if parsed, err := number.Float64(); err == nil {
			return int64(parsed), true
		}
	case float64:
		return int64(number), true
	case int:
		return int64(number), true
	case int64:
		return number, true
	case string:
		if parsed, err := strconv.ParseInt(strings.TrimSpace(number), 10, 64); err == nil {
			return parsed, true
		}
	}
	return 0, false
}

func modelConnectionRequestID(header http.Header) string {
	for _, name := range []string{"X-Request-Id", "Request-Id", "X-Amzn-Requestid", "X-Trace-Id"} {
		if value := strings.TrimSpace(header.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

func (a *Server) handleTestModelConnection(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "model:write"); !ok {
		return
	}
	var in struct {
		Protocol string `json:"protocol"`
	}
	if !decodeJSON(w, r, &in, 1<<20) {
		return
	}
	model, err := a.svc.GetModel(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	provider, err := a.svc.GetProvider(r.Context(), model.ProviderID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !provider.Enabled {
		writeError(w, http.StatusBadRequest, "provider_disabled", "供应商已停用: "+provider.Name, nil)
		return
	}
	if model.Status == "disabled" {
		writeError(w, http.StatusBadRequest, "model_disabled", "模型已停用: "+model.DisplayName, nil)
		return
	}
	candidates := modelConnectionCandidates(*model, *provider)
	protocol := strings.TrimSpace(in.Protocol)
	if protocol == "" {
		if len(candidates) == 0 {
			writeError(w, http.StatusBadRequest, "no_testable_protocol", "模型与供应商没有共同的在线可测试协议", nil)
			return
		}
		protocol = candidates[0]
	} else if !containsString(candidates, protocol) {
		writeError(w, http.StatusBadRequest, "unsupported_protocol", "该协议未同时被模型与供应商支持，或暂不支持在线测试", nil)
		return
	}
	target, perr := a.buildModelProxyTarget(r.Context(), *provider, model, protocol, model.ModelName)
	if perr != nil {
		writeError(w, perr.status, perr.code, perr.message, nil)
		return
	}
	secret, perr := a.modelProxyCredential(*provider)
	if perr != nil {
		writeError(w, perr.status, perr.code, perr.message, nil)
		return
	}
	protocolInfo, err := a.svc.GetProtocol(r.Context(), protocol)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	payload, err := modelConnectionPayload(protocol, model.ModelName)
	if err != nil {
		writeError(w, http.StatusBadRequest, "unsupported_protocol", err.Error(), nil)
		return
	}
	body, err := json.Marshal(payload)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "无法编码测试请求", nil)
		return
	}
	requestCtx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, target.UpstreamURL, bytes.NewReader(body))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "无法创建测试请求", nil)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "AIMemory-ModelTest/1.0")
	applyModelProxyProviderAuth(req, *provider, secret)
	if protocol == "anthropic_messages" {
		version := "2023-06-01"
		if protocolInfo.APIVersion != nil && strings.TrimSpace(*protocolInfo.APIVersion) != "" {
			version = strings.TrimSpace(*protocolInfo.APIVersion)
		}
		req.Header.Set("anthropic-version", version)
	}
	result := app.ModelConnectionTestResult{
		ModelID:      model.ID,
		ModelName:    model.ModelName,
		ProviderID:   provider.ID,
		ProviderName: provider.Name,
		Protocol:     protocol,
		Endpoint:     target.UpstreamURL,
		TestedAt:     app.Now(),
	}
	started := time.Now()
	resp, err := modelProxyHTTPClient.Do(req)
	if err != nil {
		result.LatencyMS = time.Since(started).Milliseconds()
		result.TestedAt = app.Now()
		result.Message = "连接失败"
		if errors.Is(err, context.DeadlineExceeded) {
			result.Error = "请求超时（30 秒）"
		} else {
			result.Error = err.Error()
		}
		writeJSON(w, http.StatusOK, result)
		return
	}
	defer resp.Body.Close()
	result.HTTPStatus = resp.StatusCode
	result.RequestID = modelConnectionRequestID(resp.Header)
	responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	result.LatencyMS = time.Since(started).Milliseconds()
	result.TestedAt = app.Now()
	if readErr != nil {
		result.Message = "连接失败"
		result.Error = "读取供应商响应失败: " + readErr.Error()
		writeJSON(w, http.StatusOK, result)
		return
	}
	var parsed map[string]any
	if len(bytes.TrimSpace(responseBody)) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(responseBody))
		decoder.UseNumber()
		if err := decoder.Decode(&parsed); err != nil {
			parsed = nil
		}
	}
	errorText := modelConnectionResponseError(parsed, responseBody, resp.StatusCode)
	result.OK = errorText == ""
	if result.OK {
		result.Message = "连接成功"
	} else {
		result.Message = "连接失败"
		result.Error = errorText
	}
	result.Usage = modelConnectionUsage(parsed)
	writeJSON(w, http.StatusOK, result)
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
