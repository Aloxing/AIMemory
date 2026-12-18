// Package importer normalizes raw provider requests/responses into AIMemory's
// canonical message, item, tool and reasoning structures. Original payloads
// are always retained alongside the normalized form.
package importer

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"aimemory/internal/app"
)

const (
	ProtocolOpenAIChat        = "openai_chat_completions"
	ProtocolOpenAIResponses   = "openai_responses"
	ProtocolAnthropicMessages = "anthropic_messages"
	ProtocolDeepSeekChat      = "deepseek_chat_completions"
	ProtocolDeepSeekResponses = "deepseek_responses"
	ProtocolOpenAICompatible  = "openai_compatible"
	ProtocolCustom            = "custom"
)

type Input struct {
	Title  string          `json:"title"`
	Format string          `json:"format"`
	Data   json.RawMessage `json:"data"`
}

type InlineData struct {
	Filename string
	MimeType string
	Data     []byte
}

type NormalizedPart struct {
	Type         string
	Text         string
	MimeType     string
	ProviderType string
	RawPayload   app.RawJSON
	Metadata     app.RawJSON
	Inline       *InlineData
}

type NormalizedMessage struct {
	Role        string
	Channel     string
	Visibility  string
	Parts       []NormalizedPart
	RawPayload  app.RawJSON
	Metadata    app.RawJSON
	ToolCallIDs []string
	Phase       string
}

type NormalizedItem struct {
	ItemType     string
	Payload      app.RawJSON
	ProviderType string
	RawPayload   app.RawJSON
	Metadata     app.RawJSON
	Phase        string
}

type NormalizedToolCall struct {
	CallID     string
	ToolName   string
	Arguments  app.RawJSON
	MessageIdx int
	Metadata   app.RawJSON
	Phase      string
}

type NormalizedToolResult struct {
	CallID     string
	Status     string
	Output     app.RawJSON
	Error      string
	MessageIdx int
	Metadata   app.RawJSON
	Phase      string
}

type NormalizedReasoning struct {
	Kind       string
	Content    string
	MessageIdx int
	RawPayload app.RawJSON
	Metadata   app.RawJSON
	Phase      string
}

type NormalizedStreamEvent struct {
	ProviderEventType  string
	CanonicalEventType string
	Payload            app.RawJSON
}

type UsageInfo struct {
	InputTokens     *int
	OutputTokens    *int
	ReasoningTokens *int
	CachedTokens    *int
	TotalTokens     *int
	Raw             app.RawJSON
}

type Normalized struct {
	Title            string
	Protocol         string
	ProviderID       string
	ModelName        string
	Request          app.RawJSON
	Response         app.RawJSON
	ReasoningConfig  app.ReasoningConfig
	Messages         []NormalizedMessage
	Items            []NormalizedItem
	ToolCalls        []NormalizedToolCall
	ToolResults      []NormalizedToolResult
	ReasoningRecords []NormalizedReasoning
	StreamEvents     []NormalizedStreamEvent
	Usage            UsageInfo
	FinishReason     *string
	Status           string
	Error            string
	LatencyMS        *int
	Warnings         []string
}

type builder struct {
	out             *Normalized
	syntheticItems  bool
	connectionPhase string
}

func (b *builder) warn(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	for _, w := range b.out.Warnings {
		if w == msg {
			return
		}
	}
	b.out.Warnings = append(b.out.Warnings, msg)
}

// Normalize turns a raw provider payload into the canonical structures that
// the service layer persists. A raw payload may be wrapped as
// {"request": {...}, "response": {...}} or be a single request/response shape.
func Normalize(in Input) (*Normalized, error) {
	if len(bytes.TrimSpace(in.Data)) == 0 {
		return nil, fmt.Errorf("import data is empty")
	}
	var decoded any
	dec := json.NewDecoder(bytes.NewReader(in.Data))
	dec.UseNumber()
	if err := dec.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("invalid JSON payload: %w", err)
	}
	root, isMap := decoded.(map[string]any)
	if !isMap {
		if arr, ok := decoded.([]any); ok {
			root = map[string]any{"messages": arr}
		} else {
			return nil, fmt.Errorf("import data must be a JSON object or an array of messages")
		}
	}

	req := map[string]any{}
	resp := map[string]any{}
	envelope := false
	if v, ok := root["request"]; ok {
		req = asMap(v)
		envelope = true
	}
	if v, ok := root["response"]; ok {
		resp = asMap(v)
		envelope = true
	}
	if !envelope {
		switch {
		case hasMessageShape(root) && !hasResponseShape(root):
			req = root
		case hasResponseShape(root) && !hasMessageShape(root):
			resp = root
		case hasMessageShape(root) && hasResponseShape(root):
			// Flat request/response records are ambiguous; preserve everything
			// as raw request and expose it in the protocol explorer. Explicit
			// request/response envelopes are recommended.
			req = root
			b := &builder{out: &Normalized{Protocol: ProtocolCustom, ProviderID: "provider_custom"}}
			b.warn("payload contains both request and response fields without an envelope; treating it as a custom raw request")
			return finishRaw(in, root, root, map[string]any{}, b)
		default:
			// Unknown shape: preserve raw as a custom protocol payload rather
			// than guessing and silently dropping fields.
			b := &builder{out: &Normalized{Protocol: ProtocolCustom, ProviderID: "provider_custom"}}
			return finishRaw(in, root, root, map[string]any{}, b)
		}
	}
	if len(req) == 0 && len(resp) == 0 {
		return nil, fmt.Errorf("import data has no request or response payload")
	}

	format := strings.TrimSpace(in.Format)
	if format == "" || strings.EqualFold(format, "auto") {
		if f, ok := root["format"].(string); ok {
			format = f
		}
	}
	protocol := normalizeFormat(format)
	if protocol == "" {
		protocol = detectProtocol(req, resp, root)
	}
	if !knownProtocol(protocol) {
		return nil, fmt.Errorf("unsupported import format %q", format)
	}

	providerInput := str(root["provider_id"])
	if providerInput == "" {
		providerInput = str(root["provider"])
	}
	modelName := str(req["model"])
	if modelName == "" {
		modelName = str(resp["model"])
	}
	if modelName == "" {
		modelName = str(root["model"])
	}
	providerID := providerForName(providerInput)
	if providerID == "" {
		providerID = providerForProtocol(protocol)
	}
	if providerID == "" {
		providerID = "provider_custom"
	}

	out := &Normalized{
		Protocol:        protocol,
		ProviderID:      providerID,
		ModelName:       modelName,
		Request:         app.JSONOf(req),
		Response:        app.JSONOf(resp),
		ReasoningConfig: parseReasoningConfig(protocol, req),
		Status:          "completed",
	}
	if len(resp) == 0 {
		out.Status = "pending"
	}
	out.Title = strings.TrimSpace(in.Title)
	if out.Title == "" {
		out.Title = str(root["title"])
	}
	out.LatencyMS = intPtr(root["latency_ms"])

	if errObj := asMap(resp["error"]); len(errObj) > 0 {
		out.Status = "failed"
		out.Error = firstNonEmpty(str(errObj["message"]), str(resp["error"]))
	}
	if status := str(resp["status"]); status == "failed" || status == "cancelled" {
		out.Status = status
	}

	b := &builder{out: out}
	switch protocol {
	case ProtocolOpenAIChat, ProtocolDeepSeekChat, ProtocolOpenAICompatible:
		b.parseChat(req, resp)
	case ProtocolOpenAIResponses, ProtocolDeepSeekResponses:
		b.syntheticItems = false
		b.parseResponses(req, resp)
	case ProtocolAnthropicMessages:
		b.parseAnthropic(req, resp)
	default:
		// Custom protocol: raw is preserved, no structure is invented.
	}
	b.parseStreamEvents(root["stream_events"])

	if out.Title == "" {
		out.Title = deriveTitle(out)
	}
	if out.Error == "" {
		if e := str(resp["error"]); e != "" {
			out.Error = e
		}
	}
	if out.FinishReason == nil {
		out.FinishReason = finishReason(protocol, resp)
	}
	return out, nil
}

// finishRaw produces a custom-protocol result that keeps unknown JSON intact.
func finishRaw(in Input, req, resp map[string]any, meta map[string]any, b *builder) (*Normalized, error) {
	out := b.out
	out.Request = app.JSONOf(req)
	out.Response = app.JSONOf(resp)
	out.ReasoningConfig = app.DefaultReasoningConfig()
	out.Status = "completed"
	if out.Title == "" {
		out.Title = in.Title
		if out.Title == "" {
			out.Title = "Custom payload import"
		}
	}
	if len(resp) == 0 {
		out.Status = "pending"
	}
	if len(meta) > 0 {
		out.Warnings = append(out.Warnings, "import metadata was not normalized for custom protocol")
	}
	return out, nil
}

func knownProtocol(p string) bool {
	switch p {
	case ProtocolOpenAIChat, ProtocolOpenAIResponses, ProtocolAnthropicMessages,
		ProtocolDeepSeekChat, ProtocolDeepSeekResponses, ProtocolOpenAICompatible, ProtocolCustom:
		return true
	}
	return false
}

func normalizeFormat(f string) string {
	switch strings.ToLower(strings.TrimSpace(f)) {
	case "":
		return ""
	case "auto", "detect":
		return ""
	case ProtocolOpenAIChat, "openai_chat":
		return ProtocolOpenAIChat
	case "chat_completions":
		return ProtocolOpenAIChat
	case ProtocolOpenAIResponses, "responses_openai":
		return ProtocolOpenAIResponses
	case ProtocolAnthropicMessages, "anthropic":
		return ProtocolAnthropicMessages
	case ProtocolDeepSeekChat, "deepseek_chat":
		return ProtocolDeepSeekChat
	case ProtocolDeepSeekResponses:
		return ProtocolDeepSeekResponses
	case ProtocolOpenAICompatible:
		return ProtocolOpenAICompatible
	case ProtocolCustom:
		return ProtocolCustom
	}
	return ""
}

func detectProtocol(req, resp map[string]any, root map[string]any) string {
	providerHint := strings.ToLower(str(root["provider"]) + " " + str(root["provider_id"]))
	model := strings.ToLower(str(req["model"]) + " " + str(resp["model"]) + " " + str(root["model"]))
	deepseek := strings.Contains(providerHint, "deepseek") || strings.Contains(model, "deepseek")
	anthropic := strings.Contains(providerHint, "anthropic") || strings.Contains(providerHint, "claude") || strings.Contains(model, "claude")
	compatible := strings.Contains(providerHint, "compatible")

	// Explicit structural markers for Anthropic.
	if resp["type"] == "message" || resp["stop_reason"] != nil || req["system"] != nil {
		return ProtocolAnthropicMessages
	}
	if blocks, ok := resp["content"].([]any); ok {
		for _, raw := range blocks {
			block := asMap(raw)
			switch str(block["type"]) {
			case "tool_use", "thinking", "redacted_thinking", "tool_result":
				return ProtocolAnthropicMessages
			}
		}
	}
	if anthropic && req["messages"] != nil {
		return ProtocolAnthropicMessages
	}
	if req["input"] != nil || resp["output"] != nil || req["instructions"] != nil {
		if deepseek {
			return ProtocolDeepSeekResponses
		}
		return ProtocolOpenAIResponses
	}
	if req["messages"] != nil || resp["choices"] != nil {
		if compatible {
			return ProtocolOpenAICompatible
		}
		if deepseek {
			return ProtocolDeepSeekChat
		}
		return ProtocolOpenAIChat
	}
	if resp["content"] != nil {
		return ProtocolAnthropicMessages
	}
	if deepseek {
		if req["input"] != nil {
			return ProtocolDeepSeekResponses
		}
		return ProtocolDeepSeekChat
	}
	return ProtocolCustom
}

func providerForProtocol(p string) string {
	switch p {
	case ProtocolOpenAIChat, ProtocolOpenAIResponses:
		return "provider_openai"
	case ProtocolAnthropicMessages:
		return "provider_anthropic"
	case ProtocolDeepSeekChat, ProtocolDeepSeekResponses:
		return "provider_deepseek"
	case ProtocolOpenAICompatible:
		return "provider_openai_compatible"
	case ProtocolCustom:
		return "provider_custom"
	}
	return ""
}

func providerForName(name string) string {
	raw := strings.TrimSpace(name)
	name = strings.ToLower(raw)
	if name == "" {
		return ""
	}
	if strings.HasPrefix(name, "provider_") || strings.HasPrefix(name, "prov_") {
		return raw
	}
	switch {
	case strings.Contains(name, "openai compatible") || strings.Contains(name, "openai-compatible") || strings.Contains(name, "openai_compatible"):
		return "provider_openai_compatible"
	case strings.Contains(name, "anthropic") || strings.Contains(name, "claude"):
		return "provider_anthropic"
	case strings.Contains(name, "deepseek"):
		return "provider_deepseek"
	case strings.Contains(name, "google") || strings.Contains(name, "gemini"):
		return "provider_google"
	case strings.Contains(name, "openai"):
		return "provider_openai"
	case strings.Contains(name, "custom"):
		return "provider_custom"
	}
	return ""
}

func hasMessageShape(m map[string]any) bool {
	_, messages := m["messages"]
	_, input := m["input"]
	_, instructions := m["instructions"]
	_, system := m["system"]
	return messages || input || instructions || system
}

func hasResponseShape(m map[string]any) bool {
	_, choices := m["choices"]
	_, output := m["output"]
	_, stop := m["stop_reason"]
	if choices || output || stop {
		return true
	}
	if _, ok := m["content"].([]any); ok && (m["type"] == "message" || m["role"] == "assistant") {
		return true
	}
	return false
}

func deriveTitle(n *Normalized) string {
	for _, m := range n.Messages {
		if m.Role == "user" {
			for _, p := range m.Parts {
				if p.Type == "text" && strings.TrimSpace(p.Text) != "" {
					title := strings.Join(strings.Fields(p.Text), " ")
					if utf8.RuneCountInString(title) > 56 {
						title = string([]rune(title)[:56]) + "…"
					}
					return title
				}
			}
		}
	}
	if n.ModelName != "" {
		return n.ModelName + " 对话"
	}
	if n.ProviderID != "" {
		return n.ProviderID + " 导入对话"
	}
	return "导入对话"
}

// ---------------------------------------------------------------------------
// Builder: messages, items, tool calls, reasoning
// ---------------------------------------------------------------------------

func (b *builder) addItem(itemType string, payload any, providerType string, raw any, meta map[string]any, phase string) {
	m := cloneMap(meta)
	if phase != "" {
		m["phase"] = phase
	}
	if providerType != "" {
		m["provider_type"] = providerType
	}
	b.out.Items = append(b.out.Items, NormalizedItem{
		ItemType: itemType, Payload: app.JSONOf(payload), ProviderType: providerType,
		RawPayload: rawJSON(raw), Metadata: app.JSONOf(m), Phase: phase,
	})
}

func (b *builder) addMessage(role, channel string, parts []NormalizedPart, raw any, meta map[string]any, phase string) int {
	m := cloneMap(meta)
	if phase != "" {
		m["phase"] = phase
	}
	if channel == "" {
		channel = "final"
	}
	msg := NormalizedMessage{
		Role: role, Channel: channel, Visibility: "normal", Parts: parts,
		RawPayload: rawJSON(raw), Metadata: app.JSONOf(m), Phase: phase,
	}
	for _, p := range parts {
		if p.Type == "tool_call" {
			md := p.Metadata.JSON()
			if id, _ := md["call_id"].(string); id != "" {
				msg.ToolCallIDs = append(msg.ToolCallIDs, id)
			}
		}
	}
	idx := len(b.out.Messages)
	b.out.Messages = append(b.out.Messages, msg)
	if b.syntheticItems {
		payload := map[string]any{
			"role": msg.Role, "channel": msg.Channel, "content": partsPayload(parts), "tool_call_ids": msg.ToolCallIDs,
		}
		im := cloneMap(m)
		im["synthetic"] = true
		b.addItem("message", payload, "message", raw, im, phase)
	}
	return idx
}

func partsPayload(parts []NormalizedPart) []map[string]any {
	out := make([]map[string]any, 0, len(parts))
	for _, p := range parts {
		out = append(out, map[string]any{
			"type": p.Type, "text": p.Text, "mime_type": p.MimeType, "provider_type": p.ProviderType,
			"metadata": p.Metadata.JSON(), "raw_payload": p.RawPayload.JSON(),
		})
	}
	return out
}

// addProviderMessage splits one provider message into canonical messages:
// reasoning goes to assistant/analysis, tool results go to a separate role=tool
// message, and remaining content stays in the provider role. Original payloads
// are attached to every resulting message.
func (b *builder) addProviderMessage(rawRole string, parts []NormalizedPart, raw any, meta map[string]any, phase string, isResponse bool) {
	role := canonicalRole(rawRole)
	if len(parts) == 0 {
		return
	}
	base := cloneMap(meta)
	if rawRole != "" {
		base["provider_role"] = rawRole
	}
	channel := channelFromMeta(base)
	base["channel"] = channel

	if role == "tool" || role == "function_legacy" {
		idx := b.addMessage(role, "final", parts, raw, base, phase)
		b.collect(parts, idx, phase, false)
		return
	}

	var reasoningParts, mainParts, resultParts []NormalizedPart
	firstOther, firstResult := -1, -1
	for i, p := range parts {
		switch {
		case (p.Type == "reasoning" || p.Type == "reasoning_summary") && role == "assistant":
			reasoningParts = append(reasoningParts, p)
		case p.Type == "tool_result":
			resultParts = append(resultParts, p)
			if firstResult == -1 {
				firstResult = i
			}
		default:
			mainParts = append(mainParts, p)
			if firstOther == -1 {
				firstOther = i
			}
		}
	}

	if role == "assistant" {
		if len(reasoningParts) > 0 {
			am := cloneMap(base)
			am["split"] = "reasoning"
			idx := b.addMessage("assistant", "analysis", reasoningParts, raw, am, phase)
			b.collect(reasoningParts, idx, phase, isResponse)
		}
		if len(mainParts) > 0 {
			idx := b.addMessage("assistant", channel, mainParts, raw, base, phase)
			b.collect(mainParts, idx, phase, isResponse)
		}
		if len(resultParts) > 0 {
			rm := cloneMap(base)
			rm["split"] = "tool_result"
			idx := b.addMessage("tool", "final", resultParts, raw, rm, phase)
			b.collect(resultParts, idx, phase, isResponse)
		}
		return
	}

	// Non-tool roles can carry tool results (Anthropic places them in user
	// messages, other providers may do the same). Preserve the approximate
	// order using the first appearance of each group.
	addOther := func() {
		if len(mainParts) == 0 {
			return
		}
		idx := b.addMessage(role, channel, mainParts, raw, base, phase)
		b.collect(mainParts, idx, phase, isResponse)
	}
	addResults := func() {
		if len(resultParts) == 0 {
			return
		}
		rm := cloneMap(base)
		rm["split"] = "tool_result"
		idx := b.addMessage("tool", "final", resultParts, raw, rm, phase)
		b.collect(resultParts, idx, phase, isResponse)
	}
	if firstResult != -1 && (firstOther == -1 || firstResult < firstOther) {
		addResults()
		addOther()
	} else {
		addOther()
		addResults()
	}
}

func channelFromMeta(meta map[string]any) string {
	if channel, ok := meta["channel"].(string); ok && channel != "" {
		return canonicalChannel(channel)
	}
	raw, _ := meta["provider_channel"].(string)
	if raw == "" {
		return "final"
	}
	return canonicalChannel(raw)
}

func canonicalRole(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "system":
		return "system"
	case "developer":
		return "developer"
	case "user":
		return "user"
	case "assistant":
		return "assistant"
	case "tool":
		return "tool"
	case "function":
		return "function_legacy"
	default:
		if strings.TrimSpace(raw) == "" {
			return "custom"
		}
		return "custom"
	}
}

func canonicalChannel(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	raw = strings.ReplaceAll(raw, "-", "_")
	switch raw {
	case "analysis", "reasoning", "thinking":
		return "analysis"
	case "final", "answer", "final_answer":
		return "final"
	case "commentary":
		return "commentary"
	case "summary":
		return "summary"
	case "justify":
		return "justify"
	case "confidence":
		return "confidence"
	case "complete":
		return "complete"
	case "notification":
		return "notification"
	case "delegate_summary":
		return "delegate_summary"
	case "juicepred":
		return "juicepred"
	case "custom":
		return "custom"
	default:
		return "custom"
	}
}

func (b *builder) collect(parts []NormalizedPart, messageIdx int, phase string, isResponse bool) {
	for _, p := range parts {
		md := p.Metadata.JSON()
		switch p.Type {
		case "tool_call":
			callID := str(md["call_id"])
			name := str(md["tool_name"])
			args := md["arguments"]
			if args == nil {
				args = map[string]any{}
			}
			b.out.ToolCalls = append(b.out.ToolCalls, NormalizedToolCall{
				CallID: callID, ToolName: name, Arguments: app.JSONOf(args), MessageIdx: messageIdx, Metadata: p.Metadata, Phase: phase,
			})
		case "tool_result":
			callID := str(md["call_id"])
			output := md["output"]
			if output == nil {
				output = p.Text
			}
			status := "success"
			errText := ""
			if isErr, _ := md["is_error"].(bool); isErr {
				status = "failed"
				errText = p.Text
				if errText == "" {
					errText = "tool returned an error"
				}
			}
			b.out.ToolResults = append(b.out.ToolResults, NormalizedToolResult{
				CallID: callID, Status: status, Output: app.JSONOf(output), Error: errText,
				MessageIdx: messageIdx, Metadata: p.Metadata, Phase: phase,
			})
		case "reasoning", "reasoning_summary":
			if !isResponse {
				continue
			}
			kind := str(md["reasoning_kind"])
			content := p.Text
			switch kind {
			case "summary":
				kind = "summary"
			case "opaque":
				kind = "opaque_state"
				if content == "" {
					content = str(md["opaque_data"])
				}
			case "", "provider_content":
				kind = "provider_content"
			default:
				continue
			}
			b.out.ReasoningRecords = append(b.out.ReasoningRecords, NormalizedReasoning{
				Kind: kind, Content: content, MessageIdx: messageIdx, RawPayload: p.RawPayload, Metadata: p.Metadata, Phase: phase,
			})
		}
	}
}

// ---------------------------------------------------------------------------
// Content blocks
// ---------------------------------------------------------------------------

func (b *builder) partsFromContent(content any) []NormalizedPart {
	switch v := content.(type) {
	case nil:
		return nil
	case string:
		return []NormalizedPart{{Type: "text", Text: v, ProviderType: "text", RawPayload: app.JSONOf(v), Metadata: app.EmptyObject()}}
	case []any:
		var out []NormalizedPart
		for _, raw := range v {
			switch item := raw.(type) {
			case string:
				out = append(out, NormalizedPart{Type: "text", Text: item, ProviderType: "text", RawPayload: app.JSONOf(item), Metadata: app.EmptyObject()})
			case map[string]any:
				out = append(out, b.partsFromBlock(item)...)
			default:
				out = append(out, NormalizedPart{Type: "custom", ProviderType: "unknown", RawPayload: rawJSON(item), Metadata: app.JSONOf(map[string]any{"preserved": true})})
				b.warn("non-object content block preserved as custom")
			}
		}
		return out
	case map[string]any:
		if _, hasType := v["type"]; hasType {
			return b.partsFromBlock(v)
		}
		return []NormalizedPart{{Type: "json", Text: jsonText(v), ProviderType: "object", RawPayload: app.JSONOf(v), Metadata: app.EmptyObject()}}
	default:
		return []NormalizedPart{{Type: "custom", Text: fmt.Sprint(v), ProviderType: "unknown", RawPayload: rawJSON(v), Metadata: app.EmptyObject()}}
	}
}

func (b *builder) partsFromBlock(block map[string]any) []NormalizedPart {
	typ := strings.ToLower(str(block["type"]))
	baseMeta := map[string]any{}
	if typ != "" {
		baseMeta["provider_type"] = typ
	}
	raw := app.JSONOf(block)
	mkPart := func(canonical string, meta map[string]any) NormalizedPart {
		return NormalizedPart{Type: canonical, ProviderType: typ, RawPayload: raw, Metadata: app.JSONOf(mergeMaps(baseMeta, meta))}
	}
	switch typ {
	case "text", "input_text", "output_text":
		p := mkPart("text", nil)
		p.Text = str(block["text"])
		var out []NormalizedPart
		out = append(out, p)
		// Responses annotations are citation content parts.
		if annotations, ok := block["annotations"].([]any); ok {
			for _, a := range annotations {
				am := asMap(a)
				cp := mkPart("citation", map[string]any{
					"annotation_type": str(am["type"]), "url": str(am["url"]), "title": str(am["title"]),
					"start_index": am["start_index"], "end_index": am["end_index"],
				})
				cp.RawPayload = app.JSONOf(am)
				cp.Text = firstNonEmpty(str(am["title"]), str(am["url"]))
				cp.ProviderType = str(am["type"])
				out = append(out, cp)
			}
		}
		return out
	case "refusal":
		p := mkPart("refusal", nil)
		p.Text = str(block["refusal"])
		if p.Text == "" {
			p.Text = str(block["text"])
		}
		return []NormalizedPart{p}
	case "reasoning_text", "reasoning":
		return []NormalizedPart{reasoningPart(mkPart, "provider_content", str(block["text"]), block, "", false)}
	case "summary_text":
		return []NormalizedPart{reasoningPart(mkPart, "summary", str(block["text"]), block, "", false)}
	case "thinking":
		return []NormalizedPart{reasoningPart(mkPart, "provider_content", str(block["thinking"]), block, str(block["signature"]), false)}
	case "redacted_thinking":
		return []NormalizedPart{reasoningPart(mkPart, "opaque", "", block, "", true)}
	case "image_url":
		urlVal := block["image_url"]
		url := ""
		detail := ""
		if m, ok := urlVal.(map[string]any); ok {
			url = str(m["url"])
			detail = str(m["detail"])
		} else {
			url = str(urlVal)
		}
		return []NormalizedPart{b.imagePart(mkPart, "image_url", url, detail)}
	case "input_image", "image":
		src := asMap(block["source"])
		url := firstNonEmpty(str(block["image_url"]), str(block["url"]))
		if len(src) > 0 {
			url = firstNonEmpty(str(src["url"]), url)
			if strings.EqualFold(str(src["type"]), "base64") && str(src["data"]) != "" {
				inline := decodeBase64(str(src["data"]), firstNonEmpty(str(src["media_type"]), "image/png"), "image")
				p := mkPart("image", map[string]any{"source": "base64", "media_type": str(src["media_type"])})
				p.MimeType = str(src["media_type"])
				p.Inline = inline
				return []NormalizedPart{p}
			}
		}
		if strings.HasPrefix(url, "data:") {
			p := mkPart("image", map[string]any{"source": "data_url"})
			p.Inline = dataURL(url, "image")
			if p.Inline != nil {
				p.MimeType = p.Inline.MimeType
			}
			return []NormalizedPart{p}
		}
		p := mkPart("image", map[string]any{"url": url})
		return []NormalizedPart{p}
	case "input_audio", "audio":
		src := block
		data := ""
		format := ""
		if inner, ok := block["input_audio"].(map[string]any); ok {
			data = str(inner["data"])
			format = str(inner["format"])
		}
		if src["data"] != nil {
			data = firstNonEmpty(data, str(src["data"]))
		}
		format = firstNonEmpty(format, str(src["format"]))
		mime := "audio/" + strings.TrimPrefix(format, ".")
		if format == "" {
			mime = "audio/mpeg"
		}
		p := mkPart("audio", map[string]any{"format": format})
		p.MimeType = mime
		if data != "" {
			p.Inline = decodeBase64(data, mime, "audio")
		}
		return []NormalizedPart{p}
	case "file", "input_file", "document":
		inline, mime, filename, url, id := extractFile(block)
		p := mkPart("file", map[string]any{"filename": filename, "source_url": url, "file_id": id})
		p.MimeType = mime
		p.Inline = inline
		return []NormalizedPart{p}
	case "video":
		p := mkPart("video", map[string]any{"url": str(block["url"])})
		if strings.HasPrefix(str(block["url"]), "data:") {
			p.Inline = dataURL(str(block["url"]), "video")
		}
		return []NormalizedPart{p}
	case "tool_use", "tool_call", "function_call":
		return []NormalizedPart{b.toolCallPart(block, mkPart)}
	case "tool_result", "function_call_output":
		return []NormalizedPart{b.toolResultPart(block, mkPart)}
	case "json":
		p := mkPart("json", nil)
		if v, ok := block["json"]; ok {
			p.Text = jsonText(v)
		} else {
			p.Text = str(block["text"])
		}
		return []NormalizedPart{p}
	case "citation":
		p := mkPart("citation", map[string]any{"url": str(block["url"]), "title": str(block["title"])})
		p.Text = firstNonEmpty(str(block["title"]), str(block["url"]))
		return []NormalizedPart{p}
	case "untrusted_text":
		p := mkPart("untrusted_text", nil)
		p.Text = str(block["text"])
		return []NormalizedPart{p}
	case "computer_call", "web_search_call", "image_generation_call":
		p := mkPart("custom", map[string]any{"item_type": typ})
		p.Text = ""
		return []NormalizedPart{p}
	case "":
		p := mkPart("custom", map[string]any{"untyped": true})
		p.Text = jsonText(block)
		return []NormalizedPart{p}
	default:
		p := mkPart("custom", map[string]any{"unknown_type": typ})
		p.Text = firstNonEmpty(str(block["text"]), str(block["content"]))
		b.warn("unknown content block type %q preserved as custom", typ)
		return []NormalizedPart{p}
	}
}

func reasoningPart(mk func(string, map[string]any) NormalizedPart, kind, text string, block map[string]any, signature string, opaque bool) NormalizedPart {
	meta := map[string]any{"reasoning_kind": kind}
	if signature != "" {
		meta["signature"] = signature
	}
	if opaque {
		meta["opaque"] = true
		if d, ok := block["data"].(string); ok {
			meta["opaque_data"] = d
		}
		if d, ok := block["encrypted_content"].(string); ok {
			meta["opaque_data"] = d
			meta["encrypted"] = true
		}
	}
	p := mk("reasoning", meta)
	p.Text = text
	return p
}

func (b *builder) imagePart(mk func(string, map[string]any) NormalizedPart, typ, url, detail string) NormalizedPart {
	meta := map[string]any{"detail": detail}
	var inline *InlineData
	if strings.HasPrefix(url, "data:") {
		inline = dataURL(url, "image")
		meta["source"] = "data_url"
	} else if url != "" {
		meta["url"] = url
	}
	if inline != nil {
		meta["mime_type"] = inline.MimeType
	}
	p := mk("image", meta)
	p.MimeType = inlineMime(inline)
	p.Inline = inline
	_ = typ
	return p
}

func inlineMime(i *InlineData) string {
	if i == nil {
		return ""
	}
	return i.MimeType
}

func extractFile(block map[string]any) (*InlineData, string, string, string, string) {
	filename := firstNonEmpty(str(block["filename"]), str(block["name"]), "document")
	url := firstNonEmpty(str(block["file_url"]), str(block["url"]))
	id := str(block["file_id"])
	mime := str(block["mime_type"])
	// Responses input_file uses file_data. Anthropic document uses source.
	if data := str(block["file_data"]); data != "" {
		if decoded, err := base64.StdEncoding.DecodeString(data); err == nil {
			return &InlineData{Filename: filename, MimeType: mime, Data: decoded}, mime, filename, url, id
		}
	}
	if src := asMap(block["source"]); len(src) > 0 {
		mime = firstNonEmpty(str(src["media_type"]), mime)
		if strings.EqualFold(str(src["type"]), "base64") && str(src["data"]) != "" {
			if decoded, err := base64.StdEncoding.DecodeString(str(src["data"])); err == nil {
				return &InlineData{Filename: filename, MimeType: mime, Data: decoded}, mime, filename, url, id
			}
		}
		if u := str(src["url"]); u != "" {
			url = u
		}
	}
	if strings.HasPrefix(url, "data:") {
		inline := dataURL(url, "document")
		if inline != nil {
			inline.Filename = filename
			return inline, inline.MimeType, filename, "", id
		}
	}
	return nil, mime, filename, url, id
}

func (b *builder) toolCallPart(block map[string]any, mk func(string, map[string]any) NormalizedPart) NormalizedPart {
	typ := strings.ToLower(str(block["type"]))
	// Responses-style function_call/web_search_call items carry an item id and
	// a separate call_id. The call_id is the provider's pairing key for
	// function_call_output items, so it must win over the item id. Chat and
	// Anthropic tool-call blocks only expose `id`, which remains the fallback.
	providerItemID := str(block["id"])
	callID := firstNonEmpty(str(block["call_id"]), str(block["tool_call_id"]), str(block["tool_use_id"]), providerItemID)
	name := str(block["name"])
	args := any(nil)
	if fn := asMap(block["function"]); len(fn) > 0 {
		name = firstNonEmpty(str(fn["name"]), name)
		callID = firstNonEmpty(callID, str(fn["id"]))
		if v, ok := fn["arguments"]; ok {
			args = v
		}
	}
	if v, ok := block["arguments"]; ok && args == nil {
		args = v
	}
	if v, ok := block["input"]; ok && args == nil {
		args = v
	}
	synth := false
	if callID == "" {
		callID = app.NewID("call")
		synth = true
	}
	parsedArgs, valid := parseArguments(args)
	meta := map[string]any{"call_id": callID, "tool_name": name, "arguments": parsedArgs}
	if providerItemID != "" && providerItemID != callID {
		meta["provider_item_id"] = providerItemID
	}
	if synth {
		meta["call_id_synthesized"] = true
	}
	if !valid {
		meta["arguments_valid_json"] = false
	}
	if typ == "function_call" || typ == "function" {
		meta["legacy_function_call"] = true
	}
	p := mk("tool_call", meta)
	p.Text = jsonText(parsedArgs)
	return p
}

func (b *builder) toolResultPart(block map[string]any, mk func(string, map[string]any) NormalizedPart) NormalizedPart {
	callID := firstNonEmpty(str(block["tool_use_id"]), str(block["call_id"]), str(block["tool_call_id"]))
	if callID == "" {
		callID = app.NewID("call")
	}
	output, hasOutput := any(nil), false
	if v, ok := block["content"]; ok {
		output = v
		hasOutput = true
	}
	if v, ok := block["output"]; ok {
		output = v
		hasOutput = true
	}
	if !hasOutput {
		output = map[string]any{}
	}
	isErr := false
	if v, ok := block["is_error"].(bool); ok {
		isErr = v
	}
	meta := map[string]any{"call_id": callID, "output": output, "is_error": isErr}
	p := mk("tool_result", meta)
	p.Text = textFromValue(output)
	return p
}

// parseArguments returns parsed JSON arguments when possible. If the provider
// sends invalid JSON, the raw string is preserved rather than discarded.
func parseArguments(v any) (any, bool) {
	switch t := v.(type) {
	case nil:
		return map[string]any{}, true
	case string:
		trim := strings.TrimSpace(t)
		if trim == "" {
			return map[string]any{}, true
		}
		var out any
		if err := json.Unmarshal([]byte(trim), &out); err == nil {
			return out, true
		}
		return map[string]any{"_raw": t}, false
	case map[string]any:
		return t, true
	default:
		return t, true
	}
}

func textFromValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []any:
		var parts []string
		for _, item := range t {
			if m, ok := item.(map[string]any); ok {
				if txt, ok := m["text"].(string); ok {
					parts = append(parts, txt)
					continue
				}
			}
			if s, ok := item.(string); ok {
				parts = append(parts, s)
				continue
			}
			parts = append(parts, jsonText(item))
		}
		return strings.Join(parts, "\n")
	default:
		return jsonText(v)
	}
}

func (b *builder) parseStreamEvents(v any) {
	list, ok := v.([]any)
	if !ok {
		return
	}
	for _, raw := range list {
		m := asMap(raw)
		if len(m) == 0 {
			continue
		}
		payload := any(m)
		if p, ok := m["payload"]; ok {
			payload = p
		}
		ev := NormalizedStreamEvent{
			ProviderEventType:  firstNonEmpty(str(m["provider_event_type"]), str(m["type"])),
			CanonicalEventType: firstNonEmpty(str(m["canonical_event_type"]), str(m["event"])),
			Payload:            app.JSONOf(payload),
		}
		if ev.CanonicalEventType == "" {
			ev.CanonicalEventType = inferCanonicalEvent(ev.ProviderEventType)
		}
		b.out.StreamEvents = append(b.out.StreamEvents, ev)
	}
}

func inferCanonicalEvent(providerType string) string {
	p := strings.ToLower(providerType)
	switch {
	case strings.Contains(p, "response.output_text.delta"), strings.Contains(p, "content_block_delta"):
		return "content_block_delta"
	case strings.Contains(p, "reasoning"), strings.Contains(p, "thinking"):
		return "reasoning_delta"
	case strings.Contains(p, "function_call"), strings.Contains(p, "tool"):
		return "tool_call_delta"
	case strings.Contains(p, "message_start"):
		return "message_start"
	case strings.Contains(p, "message_stop"), strings.Contains(p, "message_delta"):
		return "message_end"
	case strings.Contains(p, "error"), strings.Contains(p, "failed"):
		return "run_failed"
	case strings.Contains(p, "completed"):
		return "run_completed"
	}
	return "message_delta"
}

// ---------------------------------------------------------------------------
// Chat Completions / DeepSeek Chat
// ---------------------------------------------------------------------------

func (b *builder) parseChat(req, resp map[string]any) {
	b.syntheticItems = true
	if msgs, ok := req["messages"].([]any); ok {
		for i, raw := range msgs {
			m := asMap(raw)
			if len(m) == 0 {
				continue
			}
			b.chatMessage(m, i, "request", false)
		}
	}
	b.out.Usage = parseChatUsage(resp["usage"])
	if choices, ok := resp["choices"].([]any); ok && len(choices) > 0 {
		for i, raw := range choices {
			choice := asMap(raw)
			msg := asMap(choice["message"])
			if len(msg) == 0 {
				continue
			}
			b.chatMessage(msg, i, "response", true)
			if i == 0 {
				b.out.FinishReason = strPtr(str(choice["finish_reason"]))
			}
		}
	}
	// Some gateways return a top-level message instead of choices.
	if len(asMap(resp["choices"])) == 0 {
		if msg := asMap(resp["message"]); len(msg) > 0 {
			b.chatMessage(msg, 0, "response", true)
		}
	}
}

func (b *builder) chatMessage(m map[string]any, index int, phase string, isResponse bool) {
	rawRole := str(m["role"])
	if rawRole == "" {
		if phase == "response" {
			rawRole = "assistant"
		} else {
			rawRole = "user"
		}
	}
	role := canonicalRole(rawRole)
	meta := map[string]any{"provider_message_index": index, "message_shape": "chat"}
	if ch := firstNonEmpty(str(m["channel"]), str(m["phase"])); ch != "" {
		meta["provider_channel"] = ch
		meta["raw_provider_channel"] = ch
	}
	parts := []NormalizedPart{}
	if rc := str(m["reasoning_content"]); rc != "" {
		parts = append(parts, b.textPart("reasoning", rc, m, map[string]any{"field": "reasoning_content", "reasoning_kind": "provider_content"}))
	}
	if r := str(m["reasoning"]); r != "" {
		parts = append(parts, b.textPart("reasoning", r, m, map[string]any{"field": "reasoning", "reasoning_kind": "provider_content"}))
	}
	parts = append(parts, b.partsFromContent(m["content"])...)
	if r := str(m["refusal"]); r != "" {
		p := NormalizedPart{Type: "refusal", Text: r, ProviderType: "refusal", RawPayload: app.JSONOf(map[string]any{"refusal": r}), Metadata: app.EmptyObject()}
		parts = append(parts, p)
	}
	if calls, ok := m["tool_calls"].([]any); ok {
		for _, c := range calls {
			cm := asMap(c)
			if len(cm) == 0 {
				continue
			}
			if str(cm["type"]) == "" {
				cm["type"] = "function"
			}
			block := cloneMap(cm)
			block["type"] = "tool_call"
			parts = append(parts, b.partsFromBlock(block)...)
		}
	}
	if fc := asMap(m["function_call"]); len(fc) > 0 {
		block := map[string]any{"type": "tool_call", "function": fc, "legacy": true}
		parts = append(parts, b.partsFromBlock(block)...)
	}
	if role == "tool" || role == "function_legacy" {
		// Chat Completions carries tool results as messages with role=tool and
		// a tool_call_id. Wrap it as a canonical tool_result so the lifecycle
		// can be linked to the originating tool call.
		block := map[string]any{"type": "tool_result", "call_id": m["tool_call_id"], "content": m["content"]}
		p := b.toolResultPart(block, func(c string, md map[string]any) NormalizedPart {
			if role == "tool" {
				md["provider_type"] = "tool"
			} else {
				md["legacy_function_response"] = true
				if n := str(m["name"]); n != "" {
					md["function_name"] = n
				}
			}
			return NormalizedPart{Type: c, ProviderType: rawRole, RawPayload: app.JSONOf(m), Metadata: app.JSONOf(md)}
		})
		parts = []NormalizedPart{p}
	}
	b.addProviderMessage(rawRole, parts, m, meta, phase, isResponse)
}

func (b *builder) textPart(typ, text string, raw any, meta map[string]any) NormalizedPart {
	return NormalizedPart{Type: typ, Text: text, ProviderType: typ, RawPayload: app.JSONOf(raw), Metadata: app.JSONOf(meta)}
}

func parseChatUsage(v any) UsageInfo {
	u := asMap(v)
	if len(u) == 0 {
		return UsageInfo{}
	}
	out := UsageInfo{
		InputTokens:  intPtr(firstNonNil(u["prompt_tokens"], u["input_tokens"])),
		OutputTokens: intPtr(firstNonNil(u["completion_tokens"], u["output_tokens"])),
		TotalTokens:  intPtr(u["total_tokens"]),
		Raw:          app.JSONOf(u),
	}
	out.CachedTokens = intPtr(firstNonNil(
		dig(u, "prompt_tokens_details", "cached_tokens"),
		u["prompt_cache_hit_tokens"],
		u["cache_read_input_tokens"],
		u["cached_tokens"],
	))
	out.ReasoningTokens = intPtr(firstNonNil(
		dig(u, "completion_tokens_details", "reasoning_tokens"),
		dig(u, "output_tokens_details", "reasoning_tokens"),
		u["reasoning_tokens"],
	))
	return out
}

func dig(m map[string]any, path ...string) any {
	var cur any = m
	for _, p := range path {
		next, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = next[p]
	}
	return cur
}

// ---------------------------------------------------------------------------
// Responses
// ---------------------------------------------------------------------------

func (b *builder) parseResponses(req, resp map[string]any) {
	if instructions := req["instructions"]; instructions != nil {
		if s, ok := instructions.(string); ok && s != "" {
			meta := map[string]any{"provider_message_index": -1, "message_shape": "responses", "provider_field": "instructions"}
			parts := []NormalizedPart{{Type: "text", Text: s, ProviderType: "instructions", RawPayload: app.JSONOf(s), Metadata: app.EmptyObject()}}
			b.addMessage("system", "final", parts, map[string]any{"instructions": s}, meta, "request")
			b.addItem("message", map[string]any{"role": "system", "channel": "final", "content": partsPayload(parts)}, "instructions", instructions, meta, "request")
		} else {
			b.addResponsesInput(instructions, true)
		}
	}
	if input, ok := req["input"]; ok {
		b.addResponsesInput(input, false)
	}
	b.out.Usage = parseChatUsage(resp["usage"])
	if output, ok := resp["output"].([]any); ok {
		for i, raw := range output {
			item := asMap(raw)
			if len(item) == 0 {
				continue
			}
			b.responsesItem(item, i, "response", true)
		}
	}
	if status := str(resp["status"]); status != "" {
		b.out.FinishReason = strPtr(status)
	}
	if details := asMap(resp["incomplete_details"]); len(details) > 0 {
		if reason := str(details["reason"]); reason != "" {
			b.out.FinishReason = strPtr(reason)
		}
	}
}

func (b *builder) addResponsesInput(input any, fromInstructions bool) {
	switch v := input.(type) {
	case string:
		parts := []NormalizedPart{{Type: "text", Text: v, ProviderType: "text", RawPayload: app.JSONOf(v), Metadata: app.EmptyObject()}}
		meta := map[string]any{"provider_message_index": 0, "message_shape": "responses", "provider_field": "input"}
		if fromInstructions {
			meta["provider_field"] = "instructions"
		}
		b.addMessage("user", "final", parts, v, meta, "request")
		b.addItem("message", map[string]any{"role": "user", "channel": "final", "content": partsPayload(parts)}, "text", v, meta, "request")
	case []any:
		for i, raw := range v {
			if s, ok := raw.(string); ok {
				parts := []NormalizedPart{{Type: "text", Text: s, ProviderType: "text", RawPayload: app.JSONOf(s), Metadata: app.EmptyObject()}}
				meta := map[string]any{"provider_message_index": i, "message_shape": "responses", "provider_field": "input"}
				b.addMessage("user", "final", parts, s, meta, "request")
				b.addItem("message", map[string]any{"role": "user", "channel": "final", "content": partsPayload(parts)}, "text", s, meta, "request")
				continue
			}
			item := asMap(raw)
			if len(item) == 0 {
				continue
			}
			b.responsesItem(item, i, "request", false)
		}
	case map[string]any:
		b.responsesItem(v, 0, "request", false)
	}
}

// responsesItem handles one Responses input/output item. Actual item structure
// is recorded in canonical_items; message, function call, tool output and
// reasoning items additionally produce conversation messages.
func (b *builder) responsesItem(item map[string]any, index int, phase string, isResponse bool) {
	providerType := str(item["type"])
	if providerType == "" {
		if role := str(item["role"]); role != "" {
			providerType = "message"
		}
	}
	meta := map[string]any{"provider_message_index": index, "message_shape": "responses"}
	raw := app.JSONOf(item)
	canonicalItemType := canonicalItemType(providerType)
	id := str(item["id"])
	basePayload := map[string]any{"id": id}
	if role := str(item["role"]); role != "" {
		basePayload["role"] = role
	}

	switch providerType {
	case "message":
		role := str(item["role"])
		if role == "" {
			role = "assistant"
		}
		channel := "final"
		if rawChannel := firstNonEmpty(str(item["phase"]), str(item["channel"])); rawChannel != "" {
			channel = canonicalChannel(rawChannel)
			meta["provider_channel"] = rawChannel
			meta["raw_provider_channel"] = rawChannel
		}
		parts := b.partsFromContent(item["content"])
		if len(parts) == 0 && item["content"] == nil {
			// Keep empty messages only as canonical items; the item payload
			// still records their shape without fabricating content.
			parts = nil
		}
		payload := map[string]any{"id": id, "role": role, "channel": channel, "content": partsPayload(parts)}
		if len(parts) > 0 {
			b.addProviderMessage(role, parts, item, mergeMaps(meta, map[string]any{"channel": channel}), phase, isResponse)
		}
		b.addItem(canonicalItemType, payload, providerType, item, meta, phase)
	case "function_call", "function_call_output", "reasoning":
		parts := b.partsFromItem(item, canonicalItemType, meta)
		if len(parts) > 0 {
			b.addProviderMessage("assistant", parts, item, meta, phase, isResponse)
		}
		payload := responsesItemPayload(providerType, item, parts)
		b.addItem(canonicalItemType, payload, providerType, raw, meta, phase)
	case "web_search_call", "computer_call", "image_generation_call":
		parts := []NormalizedPart{{
			Type: "custom", ProviderType: providerType, RawPayload: raw,
			Metadata: app.JSONOf(map[string]any{"item_type": providerType}),
		}}
		b.addProviderMessage("assistant", parts, item, meta, phase, isResponse)
		payload := map[string]any{"id": id, "type": providerType}
		b.addItem(canonicalItemType, payload, providerType, raw, meta, phase)
	default:
		// Unknown or custom items: preserve raw and show a non-textual marker
		// in the timeline rather than dropping the interaction.
		if role := str(item["role"]); role != "" {
			parts := b.partsFromContent(item["content"])
			if len(parts) > 0 {
				b.addProviderMessage(role, parts, item, meta, phase, isResponse)
			}
		}
		if providerType != "" {
			parts := []NormalizedPart{{
				Type: "custom", ProviderType: providerType, RawPayload: raw,
				Metadata: app.JSONOf(map[string]any{"unknown_item_type": providerType}),
			}}
			if len(asMap(item)) > 0 && str(item["role"]) == "" {
				b.addProviderMessage("assistant", parts, item, mergeMaps(meta, map[string]any{"provider_channel": "commentary"}), phase, isResponse)
			}
		}
		b.addItem(canonicalItemType, basePayload, providerType, raw, meta, phase)
		if providerType != "" && canonicalItemType == "custom_item" && providerType != "custom_item" {
			b.warn("unknown Responses item type %q preserved as custom_item", providerType)
		}
	}
}

func canonicalItemType(providerType string) string {
	switch providerType {
	case "message", "function_call", "function_call_output", "reasoning", "web_search_call", "computer_call", "image_generation_call", "custom_item":
		return providerType
	case "custom_tool_call", "custom_tool_call_output":
		return "custom_item"
	default:
		return "custom_item"
	}
}

func (b *builder) partsFromItem(item map[string]any, itemType string, meta map[string]any) []NormalizedPart {
	switch itemType {
	case "function_call":
		block := cloneMap(item)
		block["type"] = "function_call"
		return b.partsFromBlock(block)
	case "function_call_output":
		block := cloneMap(item)
		block["type"] = "function_call_output"
		return b.partsFromBlock(block)
	case "reasoning":
		var parts []NormalizedPart
		raw := app.JSONOf(item)
		base := map[string]any{"provider_type": "reasoning"}
		mk := func(c string, md map[string]any) NormalizedPart {
			return NormalizedPart{Type: c, ProviderType: "reasoning", RawPayload: raw, Metadata: app.JSONOf(mergeMaps(base, md))}
		}
		if summaries, ok := item["summary"].([]any); ok {
			for _, s := range summaries {
				sm := asMap(s)
				p := mk("reasoning_summary", map[string]any{"reasoning_kind": "summary"})
				p.Text = firstNonEmpty(str(sm["text"]), str(sm))
				p.RawPayload = app.JSONOf(sm)
				parts = append(parts, p)
			}
		}
		if contents, ok := item["content"].([]any); ok {
			for _, c := range contents {
				cm := asMap(c)
				p := mk("reasoning", map[string]any{"reasoning_kind": "provider_content"})
				p.Text = firstNonEmpty(str(cm["text"]), str(cm))
				p.RawPayload = app.JSONOf(cm)
				parts = append(parts, p)
			}
		}
		if enc := rawStr(item["encrypted_content"]); enc != "" {
			p := mk("reasoning", map[string]any{"reasoning_kind": "opaque", "opaque": true, "opaque_data": enc, "encrypted": true})
			p.Text = ""
			parts = append(parts, p)
		}
		if len(parts) == 0 && rawStr(item["text"]) != "" {
			p := mk("reasoning", map[string]any{"reasoning_kind": "provider_content"})
			p.Text = rawStr(item["text"])
			parts = append(parts, p)
		}
		if len(parts) == 0 {
			// A reasoning item with neither summary nor content but with an id
			// is still an opaque provider state.
			p := mk("reasoning", map[string]any{"reasoning_kind": "opaque", "opaque": true, "opaque_data": ""})
			parts = append(parts, p)
		}
		return parts
	}
	return nil
}

func responsesItemPayload(itemType string, item map[string]any, normalized []NormalizedPart) map[string]any {
	payload := map[string]any{}
	for _, k := range []string{"id", "call_id", "name", "arguments", "status", "role"} {
		if v, ok := item[k]; ok {
			payload[k] = v
		}
	}
	if itemType == "function_call_output" {
		if v, ok := item["output"]; ok {
			payload["output"] = v
		}
	}
	if itemType == "reasoning" {
		if v, ok := item["summary"]; ok {
			payload["summary"] = v
		}
		if v, ok := item["encrypted_content"]; ok {
			payload["encrypted_content"] = v
		}
	}
	payload["content"] = partsPayload(normalized)
	return payload
}

// ---------------------------------------------------------------------------
// Anthropic Messages
// ---------------------------------------------------------------------------

func (b *builder) parseAnthropic(req, resp map[string]any) {
	b.syntheticItems = true
	if system, ok := req["system"]; ok && system != nil {
		raw := system
		meta := map[string]any{"provider_field": "system", "message_shape": "anthropic"}
		var parts []NormalizedPart
		if s, ok := system.(string); ok {
			parts = []NormalizedPart{{Type: "text", Text: s, ProviderType: "text", RawPayload: app.JSONOf(s), Metadata: app.EmptyObject()}}
		} else {
			parts = b.partsFromContent(system)
		}
		if len(parts) > 0 {
			b.addProviderMessage("system", parts, raw, meta, "request", false)
		} else {
			b.addItem("message", map[string]any{"role": "system", "content": partsPayload(parts)}, "system", raw, meta, "request")
		}
	}
	if msgs, ok := req["messages"].([]any); ok {
		for i, raw := range msgs {
			m := asMap(raw)
			if len(m) == 0 {
				continue
			}
			meta := map[string]any{"provider_message_index": i, "message_shape": "anthropic"}
			parts := b.partsFromContent(m["content"])
			b.addProviderMessage(str(m["role"]), parts, m, meta, "request", false)
		}
	}
	b.out.Usage = parseAnthropicUsage(resp["usage"])
	if content, ok := resp["content"]; ok {
		meta := map[string]any{"provider_message_index": 0, "message_shape": "anthropic"}
		parts := b.partsFromContent(content)
		b.addProviderMessage("assistant", parts, resp, meta, "response", true)
	}
	b.out.FinishReason = strPtr(str(resp["stop_reason"]))
}

func parseAnthropicUsage(v any) UsageInfo {
	u := asMap(v)
	if len(u) == 0 {
		return UsageInfo{}
	}
	out := UsageInfo{
		InputTokens:  intPtr(u["input_tokens"]),
		OutputTokens: intPtr(u["output_tokens"]),
		CachedTokens: intPtr(firstNonNil(u["cache_read_input_tokens"], asMap(u["input_tokens_details"])["cached_tokens"])),
		Raw:          app.JSONOf(u),
	}
	if out.ReasoningTokens == nil {
		out.ReasoningTokens = intPtr(firstNonNil(asMap(u["output_tokens_details"])["reasoning_tokens"], u["reasoning_tokens"]))
	}
	return out
}

// ---------------------------------------------------------------------------
// Reasoning configuration: internal canonical values from provider requests
// ---------------------------------------------------------------------------

func parseReasoningConfig(protocol string, req map[string]any) app.ReasoningConfig {
	cfg := app.DefaultReasoningConfig()
	providerState := map[string]any{}
	markConfigured := func() { cfg.Configured = true }

	switch protocol {
	case ProtocolOpenAIChat, ProtocolDeepSeekChat, ProtocolOpenAICompatible:
		thinking := asMap(req["thinking"])
		if len(thinking) > 0 {
			providerState["thinking"] = thinking
		}
		if effortRaw, ok := req["reasoning_effort"]; ok {
			providerState["reasoning_effort"] = effortRaw
		}
		if len(providerState) == 0 {
			if reasoning := asMap(req["reasoning"]); len(reasoning) > 0 {
				providerState["reasoning"] = reasoning
			}
		}
		if len(providerState) == 0 {
			return cfg
		}
		markConfigured()
		thinkType := strings.ToLower(str(thinking["type"]))
		effort := mapEffort(str(req["reasoning_effort"]))
		if effort == "" {
			effort = mapEffort(str(asMap(req["reasoning"])["effort"]))
		}
		switch thinkType {
		case "disabled":
			cfg.Enabled, cfg.Mode, cfg.Effort = false, "off", "none"
		case "enabled":
			cfg.Enabled, cfg.Mode = true, "on"
			if effort != "" {
				cfg.Effort = effort
			} else {
				cfg.Effort = "provider_default"
			}
		case "adaptive":
			cfg.Enabled, cfg.Mode = true, "adaptive"
			if effort != "" {
				cfg.Effort = effort
			} else {
				cfg.Effort = "provider_default"
			}
		default:
			if effort == "none" {
				cfg.Enabled, cfg.Mode, cfg.Effort = false, "off", "none"
			} else if effort != "" {
				cfg.Enabled, cfg.Mode, cfg.Effort = true, "on", effort
			} else {
				cfg.Mode, cfg.Effort = "provider_default", "provider_default"
			}
		}
		if summary := str(asMap(req["reasoning"])["summary"]); summary != "" {
			cfg.Summary = summary
		}
	case ProtocolOpenAIResponses, ProtocolDeepSeekResponses:
		reasoning := asMap(req["reasoning"])
		if len(reasoning) == 0 {
			return cfg
		}
		providerState["reasoning"] = reasoning
		markConfigured()
		effort := mapEffort(str(reasoning["effort"]))
		switch effort {
		case "none":
			cfg.Enabled, cfg.Mode, cfg.Effort = false, "off", "none"
		case "":
			cfg.Mode, cfg.Effort = "provider_default", "provider_default"
		default:
			cfg.Enabled, cfg.Mode, cfg.Effort = true, "on", effort
		}
		if s := str(reasoning["summary"]); s != "" {
			cfg.Summary = s
		}
	case ProtocolAnthropicMessages:
		thinking := asMap(req["thinking"])
		outputConfig := asMap(req["output_config"])
		if len(thinking) > 0 {
			providerState["thinking"] = thinking
		}
		if len(outputConfig) > 0 {
			providerState["output_config"] = outputConfig
		}
		if len(providerState) == 0 {
			return cfg
		}
		markConfigured()
		typ := strings.ToLower(str(thinking["type"]))
		effort := mapEffort(str(outputConfig["effort"]))
		switch typ {
		case "disabled":
			cfg.Enabled, cfg.Mode, cfg.Effort = false, "off", "none"
		case "enabled":
			cfg.Enabled, cfg.Mode = true, "on"
			cfg.BudgetTokens = intPtr(thinking["budget_tokens"])
			if effort != "" {
				cfg.Effort = effort
			} else {
				cfg.Effort = "provider_default"
			}
		case "adaptive":
			cfg.Enabled, cfg.Mode = true, "adaptive"
			if effort != "" {
				cfg.Effort = effort
			} else {
				cfg.Effort = "provider_default"
			}
		default:
			if effort != "" {
				cfg.Enabled = true
				cfg.Effort = effort
			}
		}
	}
	if len(providerState) > 0 {
		cfg.ProviderState = jsonText(providerState)
	}
	return cfg
}

func mapEffort(e string) string {
	switch strings.ToLower(strings.TrimSpace(e)) {
	case "":
		return ""
	case "none":
		return "none"
	case "minimal":
		return "minimal"
	case "low":
		return "low"
	case "medium":
		return "medium"
	case "high":
		return "high"
	case "xhigh", "x-high":
		return "xhigh"
	case "max":
		return "max"
	case "provider_default", "default":
		return "provider_default"
	}
	return e
}

func finishReason(protocol string, resp map[string]any) *string {
	switch protocol {
	case ProtocolOpenAIChat, ProtocolDeepSeekChat, ProtocolOpenAICompatible:
		if choices, ok := resp["choices"].([]any); ok && len(choices) > 0 {
			if reason := str(asMap(choices[0])["finish_reason"]); reason != "" {
				return strPtr(reason)
			}
		}
	case ProtocolAnthropicMessages:
		if stop := str(resp["stop_reason"]); stop != "" {
			return strPtr(stop)
		}
	case ProtocolOpenAIResponses, ProtocolDeepSeekResponses:
		if status := str(resp["status"]); status != "" {
			return strPtr(status)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Generic helpers
// ---------------------------------------------------------------------------

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	default:
		return fmt.Sprint(t)
	}
}

func rawStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func firstNonNil(values ...any) any {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}

func intPtr(v any) *int {
	switch t := v.(type) {
	case nil:
		return nil
	case int:
		x := t
		return &x
	case int64:
		x := int(t)
		return &x
	case json.Number:
		if i, err := t.Int64(); err == nil {
			x := int(i)
			return &x
		}
		return nil
	case float64:
		x := int(t)
		return &x
	default:
		return nil
	}
}

func mergeMaps(base, overlay map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(overlay))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range overlay {
		out[k] = v
	}
	return out
}

func cloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func rawJSON(v any) app.RawJSON {
	if r, ok := v.(app.RawJSON); ok {
		return r
	}
	return app.JSONOf(v)
}

func jsonText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func dataURL(url, defaultKind string) *InlineData {
	if !strings.HasPrefix(url, "data:") {
		return nil
	}
	rest := strings.TrimPrefix(url, "data:")
	comma := strings.Index(rest, ",")
	if comma < 0 {
		return nil
	}
	header := rest[:comma]
	payload := rest[comma+1:]
	mime := firstNonEmpty(strings.Split(header, ";")[0], kindMime(defaultKind))
	if strings.Contains(header, ";base64") {
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return nil
		}
		return &InlineData{Filename: defaultKind + "-" + app.NewID("att")[:12], MimeType: mime, Data: decoded}
	}
	// Percent-encoded (rare) data URLs.
	return &InlineData{Filename: defaultKind + "-" + app.NewID("att")[:12], MimeType: mime, Data: []byte(payload)}
}

func kindMime(kind string) string {
	switch kind {
	case "image":
		return "image/png"
	case "audio":
		return "audio/mpeg"
	case "video":
		return "video/mp4"
	}
	return "application/octet-stream"
}

func decodeBase64(data, mime, kind string) *InlineData {
	if data == "" {
		return nil
	}
	clean := data
	if strings.HasPrefix(clean, "data:") {
		return dataURL(clean, kind)
	}
	decoded, err := base64.StdEncoding.DecodeString(clean)
	if err != nil {
		// Tolerate raw (unpadded) base64 variants.
		decoded, err = base64.RawStdEncoding.DecodeString(clean)
		if err != nil {
			return nil
		}
	}
	return &InlineData{Filename: kind + "-" + app.NewID("att")[:12], MimeType: mime, Data: decoded}
}
