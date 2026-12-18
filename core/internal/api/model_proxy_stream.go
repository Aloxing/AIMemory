package api

import (
	"bufio"
	"encoding/json"
	"io"
	"log"
	"mime"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"aimemory/internal/redact"
)

type modelProxySSEEvent struct {
	rawLines   []string
	otherLines []string
	dataLines  []string
	eventName  string
	terminated bool
}

func readModelProxySSEEvent(reader *bufio.Reader) (*modelProxySSEEvent, error) {
	event := &modelProxySSEEvent{}
	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			event.rawLines = append(event.rawLines, line)
			trimmed := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
			if trimmed == "" {
				event.terminated = true
				return event, nil
			}
			switch {
			case strings.HasPrefix(trimmed, "data:"):
				value := strings.TrimPrefix(trimmed, "data:")
				if strings.HasPrefix(value, " ") {
					value = value[1:]
				}
				event.dataLines = append(event.dataLines, value)
			case strings.HasPrefix(trimmed, "event:"):
				event.eventName = strings.TrimSpace(strings.TrimPrefix(trimmed, "event:"))
				event.otherLines = append(event.otherLines, line)
			default:
				event.otherLines = append(event.otherLines, line)
			}
		}
		if err != nil {
			if err == io.EOF {
				if len(event.rawLines) == 0 {
					return nil, io.EOF
				}
				return event, nil
			}
			return nil, err
		}
	}
}

func writeModelProxySSEEventRaw(w http.ResponseWriter, event *modelProxySSEEvent) {
	for _, line := range event.rawLines {
		_, _ = io.WriteString(w, line)
	}
	if !event.terminated {
		if len(event.rawLines) > 0 && strings.HasSuffix(event.rawLines[len(event.rawLines)-1], "\n") {
			_, _ = io.WriteString(w, "\n")
		} else {
			_, _ = io.WriteString(w, "\n\n")
		}
	}
}

func writeModelProxySSEEventModified(w http.ResponseWriter, event *modelProxySSEEvent, data string) {
	for _, line := range event.otherLines {
		_, _ = io.WriteString(w, line)
		if !strings.HasSuffix(line, "\n") {
			_, _ = io.WriteString(w, "\n")
		}
	}
	_, _ = io.WriteString(w, "data: ")
	_, _ = io.WriteString(w, data)
	_, _ = io.WriteString(w, "\n\n")
}

func parseModelProxySSEJSON(data string) (map[string]any, bool) {
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil || object == nil {
		return nil, false
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, false
	}
	return object, true
}

func modelProxyMap(value any) map[string]any {
	m, _ := value.(map[string]any)
	return m
}

func modelProxyString(value any) string {
	s, _ := value.(string)
	return s
}

func modelProxyInt(value any) (int, bool) {
	switch typed := value.(type) {
	case json.Number:
		number, err := strconv.Atoi(typed.String())
		return number, err == nil
	case float64:
		return int(typed), true
	case int:
		return typed, true
	case string:
		number, err := strconv.Atoi(typed)
		return number, err == nil
	}
	return 0, false
}

func modelProxyEventIsReasoning(eventName string, object map[string]any) bool {
	for _, label := range []string{eventName, modelProxyString(object["type"]), modelProxyString(object["object"])} {
		lower := strings.ToLower(label)
		if strings.Contains(lower, "reasoning") || strings.Contains(lower, "thinking") {
			return true
		}
	}
	return false
}

func modelProxyContentText(value any) (string, bool) {
	switch typed := value.(type) {
	case nil:
		return "", false
	case string:
		return typed, true
	case []any:
		var out strings.Builder
		found := false
		for _, item := range typed {
			switch part := item.(type) {
			case string:
				out.WriteString(part)
				found = true
			case map[string]any:
				if text := modelProxyString(part["text"]); text != "" {
					out.WriteString(text)
					found = true
				}
			}
		}
		return out.String(), found
	default:
		return "", false
	}
}

type modelProxyChatToolCall struct {
	id        string
	kind      string
	name      string
	arguments strings.Builder
}

type modelProxyChatChoice struct {
	index            int
	role             string
	content          strings.Builder
	reasoningContent strings.Builder
	reasoning        strings.Builder
	refusal          strings.Builder
	functionName     string
	functionArgs     strings.Builder
	toolCalls        map[int]*modelProxyChatToolCall
	finishReason     string
	logprobs         any
	hasContent       bool
}

type modelProxyChatAssembler struct {
	id                string
	created           any
	model             string
	systemFingerprint any
	usage             any
	choices           map[int]*modelProxyChatChoice
}

func newModelProxyChatAssembler() *modelProxyChatAssembler {
	return &modelProxyChatAssembler{choices: map[int]*modelProxyChatChoice{}}
}

func (a *modelProxyChatAssembler) add(chunk map[string]any) {
	if value := modelProxyString(chunk["id"]); value != "" {
		a.id = value
	}
	if value, ok := chunk["created"]; ok && value != nil {
		a.created = value
	}
	if value := modelProxyString(chunk["model"]); value != "" {
		a.model = value
	}
	if value, ok := chunk["system_fingerprint"]; ok && value != nil {
		a.systemFingerprint = value
	}
	if value, ok := chunk["usage"]; ok && value != nil {
		a.usage = value
	}
	rawChoices, _ := chunk["choices"].([]any)
	for _, rawChoice := range rawChoices {
		choiceMap := modelProxyMap(rawChoice)
		if len(choiceMap) == 0 {
			continue
		}
		index, _ := modelProxyInt(choiceMap["index"])
		choice := a.choices[index]
		if choice == nil {
			choice = &modelProxyChatChoice{index: index, toolCalls: map[int]*modelProxyChatToolCall{}}
			a.choices[index] = choice
		}
		delta := modelProxyMap(choiceMap["delta"])
		if len(delta) == 0 {
			delta = modelProxyMap(choiceMap["message"])
		}
		if len(delta) > 0 {
			if role := modelProxyString(delta["role"]); role != "" {
				choice.role = role
			}
			if text, ok := modelProxyContentText(delta["content"]); ok {
				choice.content.WriteString(text)
				choice.hasContent = true
			}
			if text := modelProxyString(delta["reasoning_content"]); text != "" {
				choice.reasoningContent.WriteString(text)
			}
			if text := modelProxyString(delta["reasoning"]); text != "" {
				choice.reasoning.WriteString(text)
			}
			if text := modelProxyString(delta["refusal"]); text != "" {
				choice.refusal.WriteString(text)
			}
			if calls, ok := delta["tool_calls"].([]any); ok {
				for _, rawCall := range calls {
					callMap := modelProxyMap(rawCall)
					if len(callMap) == 0 {
						continue
					}
					callIndex, _ := modelProxyInt(callMap["index"])
					call := choice.toolCalls[callIndex]
					if call == nil {
						call = &modelProxyChatToolCall{kind: "function"}
						choice.toolCalls[callIndex] = call
					}
					if value := modelProxyString(callMap["id"]); value != "" {
						call.id = value
					}
					if value := modelProxyString(callMap["type"]); value != "" {
						call.kind = value
					}
					if function := modelProxyMap(callMap["function"]); len(function) > 0 {
						if value := modelProxyString(function["name"]); value != "" {
							call.name += value
						}
						if value := modelProxyString(function["arguments"]); value != "" {
							call.arguments.WriteString(value)
						}
					}
				}
			}
			if function := modelProxyMap(delta["function_call"]); len(function) > 0 {
				if value := modelProxyString(function["name"]); value != "" {
					choice.functionName += value
				}
				if value := modelProxyString(function["arguments"]); value != "" {
					choice.functionArgs.WriteString(value)
				}
			}
		}
		if value := modelProxyString(choiceMap["finish_reason"]); value != "" {
			choice.finishReason = value
		}
		if value, ok := choiceMap["logprobs"]; ok && value != nil {
			choice.logprobs = value
		}
	}
}

func (a *modelProxyChatAssembler) finalize() map[string]any {
	if len(a.choices) == 0 {
		return nil
	}
	indices := make([]int, 0, len(a.choices))
	for index := range a.choices {
		indices = append(indices, index)
	}
	sort.Ints(indices)
	choices := make([]any, 0, len(indices))
	for _, index := range indices {
		choice := a.choices[index]
		role := choice.role
		if role == "" {
			role = "assistant"
		}
		message := map[string]any{"role": role}
		if choice.hasContent {
			message["content"] = choice.content.String()
		}
		if choice.reasoningContent.Len() > 0 {
			message["reasoning_content"] = choice.reasoningContent.String()
		}
		if choice.reasoning.Len() > 0 {
			message["reasoning"] = choice.reasoning.String()
		}
		if choice.refusal.Len() > 0 {
			message["refusal"] = choice.refusal.String()
		}
		if len(choice.toolCalls) > 0 {
			toolIndices := make([]int, 0, len(choice.toolCalls))
			for toolIndex := range choice.toolCalls {
				toolIndices = append(toolIndices, toolIndex)
			}
			sort.Ints(toolIndices)
			toolCalls := make([]any, 0, len(toolIndices))
			for _, toolIndex := range toolIndices {
				call := choice.toolCalls[toolIndex]
				kind := call.kind
				if kind == "" {
					kind = "function"
				}
				toolCalls = append(toolCalls, map[string]any{
					"id": call.id, "type": kind,
					"function": map[string]any{"name": call.name, "arguments": call.arguments.String()},
				})
			}
			message["tool_calls"] = toolCalls
		}
		if choice.functionName != "" || choice.functionArgs.Len() > 0 {
			message["function_call"] = map[string]any{"name": choice.functionName, "arguments": choice.functionArgs.String()}
		}
		choiceOut := map[string]any{"index": index, "message": message}
		if choice.finishReason != "" {
			choiceOut["finish_reason"] = choice.finishReason
		}
		if choice.logprobs != nil {
			choiceOut["logprobs"] = choice.logprobs
		}
		choices = append(choices, choiceOut)
	}
	response := map[string]any{
		"object": "chat.completion", "choices": choices,
	}
	if a.id != "" {
		response["id"] = a.id
	}
	if a.created != nil {
		response["created"] = a.created
	} else {
		response["created"] = time.Now().Unix()
	}
	if a.model != "" {
		response["model"] = a.model
	}
	if a.usage != nil {
		response["usage"] = a.usage
	}
	if a.systemFingerprint != nil {
		response["system_fingerprint"] = a.systemFingerprint
	}
	return response
}

func modelProxyErrorFromPayload(object map[string]any) map[string]any {
	switch value := object["error"].(type) {
	case map[string]any:
		return value
	case string:
		if strings.TrimSpace(value) != "" {
			return map[string]any{"message": value}
		}
	}
	return nil
}

func (a *Server) handleModelProxyStream(w http.ResponseWriter, r *http.Request, upstreamResp *http.Response, kind string, target *modelProxyTarget,
	upstreamFields map[string]any, projectID, title string, started time.Time, hasReasoningScope bool) {
	copyModelProxyResponseHeaders(w.Header(), upstreamResp.Header)
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(upstreamResp.StatusCode)
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}
	reader := bufio.NewReaderSize(upstreamResp.Body, 64*1024)
	streamEvents := []any{}
	var finalResponse map[string]any
	var lastError map[string]any
	assembler := newModelProxyChatAssembler()
	readFailed := false

	for {
		event, err := readModelProxySSEEvent(reader)
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Printf("[model-proxy] read upstream stream for provider %s: %v", target.Provider.ID, err)
			readFailed = true
			break
		}
		forward := true
		modified := false
		modifiedData := ""
		data := strings.TrimSpace(strings.Join(event.dataLines, "\n"))
		if len(event.dataLines) > 0 && data != "" && data != "[DONE]" {
			if object, ok := parseModelProxySSEJSON(data); ok {
				eventType := event.eventName
				if eventType == "" {
					eventType = modelProxyString(object["type"])
				}
				if eventType == "" {
					eventType = modelProxyString(object["object"])
				}
				if eventType == "" {
					eventType = "message_delta"
				}
				streamEvents = append(streamEvents, map[string]any{"provider_event_type": eventType, "payload": object})
				if errObject := modelProxyErrorFromPayload(object); errObject != nil {
					lastError = errObject
				}
				switch kind {
				case modelProxyKindChat:
					assembler.add(object)
				case modelProxyKindResponses:
					switch eventType {
					case "response.completed", "response.failed", "response.incomplete":
						if response := modelProxyMap(object["response"]); len(response) > 0 {
							finalResponse = response
						}
					default:
						if modelProxyString(object["object"]) == "response" && object["status"] != nil {
							finalResponse = object
						}
					}
				}
				if !hasReasoningScope {
					if modelProxyEventIsReasoning(event.eventName, object) {
						forward = false
					} else if cleaned := redact.Value(object); cleaned == nil {
						forward = false
					} else if encoded, err := json.Marshal(cleaned); err == nil {
						modifiedData = string(encoded)
						modified = true
					}
				}
			}
		}
		if !forward {
			continue
		}
		if modified {
			writeModelProxySSEEventModified(w, event, modifiedData)
		} else {
			writeModelProxySSEEventRaw(w, event)
		}
		if flusher != nil {
			flusher.Flush()
		}
	}

	if !readFailed {
		switch kind {
		case modelProxyKindChat:
			finalResponse = assembler.finalize()
		}
	}
	if finalResponse == nil && lastError != nil {
		finalResponse = map[string]any{"error": lastError}
	}
	if finalResponse != nil {
		a.recordModelProxyCall(r.Context(), target, upstreamFields, finalResponse, streamEvents, projectID, title, started)
	}
	if flusher != nil {
		flusher.Flush()
	}
}

func modelProxyMediaType(contentType string) string {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	}
	return strings.ToLower(mediaType)
}
