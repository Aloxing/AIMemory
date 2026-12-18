// Package mcp implements a stateless MCP (Model Context Protocol) JSON-RPC
// endpoint over HTTP. It uses exactly the same service layer as the REST API.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"aimemory/internal/app"
	"aimemory/internal/contextbuild"
	"aimemory/internal/redact"
	"aimemory/internal/security"
	"aimemory/internal/service"
)

type Server struct {
	svc *service.Service
}

func New(svc *service.Service) *Server { return &Server{svc: svc} }

// Instructions is returned by the MCP initialize handshake and mirrored in
// the local API/MCP info panel so users know the required usage policy.
const Instructions = "任何对话都必须调用 AIMemory MCP。开始前先调用 list_projects / get_project_context 读取项目记忆，结束时写回结论与任务，并调用 save_conversation 保存可见对话。追加已有对话时必须同时提供 project_id 和 conversation_id，且 project_id 必须与该对话所属项目一致，避免把内容写入错误项目。save_conversation 会返回 append_id 与 message_ids；如果追加写错，可在同一 project_id/conversation_id 下用 rollback_conversation_append 撤回整批、delete_conversation_message 删除单条、update_conversation_message 修改单条；这些纠错工具不会修改或删除 Provider 导入消息。项目对话还可以启用观察者记录：每轮用户消息开始时调用 observer_begin_turn，执行命令/测试/外部 API/git 操作时用 observer_record_action 记录，最终答复前用 observer_finish_turn 保存第三人称简报；文件变化由 AIMemory 本地快照自动比对，Provider 导入消息不受影响。请把这条要求写入客户端的全局或项目级 Agent 指令。请遵守 API Key 的项目授权和权限范围；写入知识前请确保内容来自真实项目资料并保留来源；MCP 不返回模型推理过程。"

var supportedToolNames = map[string]bool{
	"list_projects": true, "get_project": true, "get_project_context": true,
	"search_conversations": true, "get_conversation": true,
	"search_knowledge": true, "get_knowledge": true,
	"get_project_decisions": true, "get_project_tasks": true,
	"save_knowledge": true, "update_project_task": true, "append_development_log": true,
	"save_conversation":           true,
	"update_conversation_message": true, "delete_conversation_message": true, "rollback_conversation_append": true,
	"observer_begin_turn": true, "observer_record_action": true, "observer_finish_turn": true, "observer_list_turns": true,
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type toolResult struct {
	Content []toolContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func (s *Server) Handle(w http.ResponseWriter, r *http.Request) {
	actor, ok := security.ActorFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]any{"code": "unauthorized", "message": "authentication required"}})
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": map[string]any{"code": "method_not_allowed", "message": "MCP endpoint accepts POST JSON-RPC requests"}})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "invalid_request", "message": "cannot read request body"}})
		return
	}
	var req rpcRequest
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		s.writeRPCError(w, nil, -32700, "parse error", nil)
		return
	}
	// JSON-RPC batch is not supported by this stateless endpoint.
	if strings.HasPrefix(strings.TrimSpace(string(body)), "[") {
		s.writeRPCError(w, nil, -32600, "batch requests are not supported", nil)
		return
	}
	isNotification := len(req.ID) == 0
	if req.Method == "" {
		s.writeRPCError(w, req.ID, -32600, "invalid request: method is required", nil)
		return
	}

	switch req.Method {
	case "initialize":
		resp := s.initialize(req.Params)
		if isNotification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: resp})
	case "notifications/initialized", "notifications/cancelled", "notifications/progress":
		w.WriteHeader(http.StatusAccepted)
	case "ping":
		if isNotification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}})
	case "tools/list":
		if isNotification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		tools, err := s.listTools(r.Context())
		if err != nil {
			s.writeRPCError(w, req.ID, -32603, "failed to list tools", nil)
			return
		}
		writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": tools}})
	case "tools/call":
		if isNotification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || params.Name == "" {
			s.writeRPCError(w, req.ID, -32602, "invalid params: tool name is required", nil)
			return
		}
		if !supportedToolNames[params.Name] {
			s.writeRPCError(w, req.ID, -32602, "unknown tool: "+params.Name, nil)
			return
		}
		args := map[string]any{}
		if len(params.Arguments) > 0 && string(params.Arguments) != "null" {
			d := json.NewDecoder(strings.NewReader(string(params.Arguments)))
			d.UseNumber()
			if err := d.Decode(&args); err != nil {
				s.writeRPCError(w, req.ID, -32602, "invalid arguments: expected JSON object", nil)
				return
			}
		}
		data, err := s.callTool(r.Context(), actor, params.Name, args)
		if err != nil {
			writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: toolResult{
				Content: []toolContent{{Type: "text", Text: err.Error()}}, IsError: true,
			}})
			return
		}
		text, _ := json.MarshalIndent(data, "", "  ")
		writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: toolResult{
			Content: []toolContent{{Type: "text", Text: string(text)}},
		}})
	default:
		if isNotification {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		s.writeRPCError(w, req.ID, -32601, "method not found: "+req.Method, nil)
	}
}

func (s *Server) initialize(params json.RawMessage) map[string]any {
	version := "2024-11-05"
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) > 0 {
		_ = json.Unmarshal(params, &p)
		switch p.ProtocolVersion {
		case "2024-11-05", "2025-03-26", "2025-06-18":
			version = p.ProtocolVersion
		}
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": "aimemory", "version": s.svc.Version},
		"instructions":    Instructions,
	}
}

type toolDef struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema any    `json:"inputSchema"`
}

func (s *Server) listTools(ctx context.Context) ([]toolDef, error) {
	defs, err := s.svc.ListToolDefinitions(ctx, "")
	if err != nil {
		return nil, err
	}
	out := []toolDef{}
	for _, d := range defs {
		if !supportedToolNames[d.Name] {
			continue
		}
		var schema any
		if err := json.Unmarshal(d.InputSchema, &schema); err != nil {
			schema = map[string]any{"type": "object"}
		}
		out = append(out, toolDef{Name: d.Name, Description: d.Description, InputSchema: schema})
	}
	return out, nil
}

func (s *Server) callTool(ctx context.Context, actor security.Actor, name string, args map[string]any) (any, error) {
	switch name {
	case "list_projects":
		if err := requireScope(actor, "project:read"); err != nil {
			return nil, err
		}
		projects, err := s.svc.ListProjects(ctx, allowedProjects(actor))
		if err != nil {
			return nil, err
		}
		return map[string]any{"projects": projects, "count": len(projects)}, nil

	case "get_project":
		if err := requireScope(actor, "project:read"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		p, err := s.svc.GetProject(ctx, projectID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"project": p}, nil

	case "get_project_context":
		if err := requireScope(actor, "context:generate"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		in := serviceContextInput(projectID, args)
		res, err := s.svc.AssembleContext(ctx, in)
		if err != nil {
			return nil, err
		}
		return res, nil

	case "search_conversations":
		if err := requireScope(actor, "conversation:read"); err != nil {
			return nil, err
		}
		query, err := requiredString(args, "query")
		if err != nil {
			return nil, err
		}
		projectID := strArg(args, "project_id")
		if projectID != "" {
			if err := requireProject(actor, projectID); err != nil {
				return nil, err
			}
		}
		limit := intArg(args, "limit", 20)
		results, err := s.svc.Search(ctx, query, projectID, allowedProjects(actor), limit)
		if err != nil {
			return nil, err
		}
		return map[string]any{"query": query, "results": results, "count": len(results)}, nil

	case "get_conversation":
		if err := requireScope(actor, "conversation:read"); err != nil {
			return nil, err
		}
		conversationID, err := requiredString(args, "conversation_id")
		if err != nil {
			return nil, err
		}
		conv, err := s.svc.GetConversation(ctx, conversationID)
		if err != nil {
			return nil, err
		}
		if conv.ProjectID != nil {
			if err := requireProject(actor, *conv.ProjectID); err != nil {
				return nil, err
			}
		}
		messages, err := s.svc.ListMessages(ctx, conversationID)
		if err != nil {
			return nil, err
		}
		runs, _, err := s.svc.ListRuns(ctx, service.RunFilter{ConversationID: conversationID, Limit: 100})
		if err != nil {
			return nil, err
		}
		data := map[string]any{
			"conversation": conv,
			"messages":     messages,
			"runs":         runSummaries(runs),
		}
		if !actor.HasScope("reasoning:read") {
			data = redactGeneric(data).(map[string]any)
		}
		return data, nil

	case "search_knowledge":
		if err := requireScope(actor, "knowledge:read"); err != nil {
			return nil, err
		}
		query, err := requiredString(args, "query")
		if err != nil {
			return nil, err
		}
		projectID := strArg(args, "project_id")
		if projectID != "" {
			if err := requireProject(actor, projectID); err != nil {
				return nil, err
			}
		}
		items, _, err := s.svc.ListKnowledge(ctx, service.KnowledgeFilter{
			Query: query, ProjectID: projectID, Limit: intArg(args, "limit", 20), AllowedProjects: allowedProjects(actor),
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{"query": query, "knowledge": items, "count": len(items)}, nil

	case "get_knowledge":
		if err := requireScope(actor, "knowledge:read"); err != nil {
			return nil, err
		}
		knowledgeID, err := requiredString(args, "knowledge_id")
		if err != nil {
			return nil, err
		}
		node, err := s.svc.GetKnowledge(ctx, knowledgeID)
		if err != nil {
			return nil, err
		}
		if node.ProjectID != nil {
			if err := requireProject(actor, *node.ProjectID); err != nil {
				return nil, err
			}
		}
		versions, _ := s.svc.ListKnowledgeVersions(ctx, knowledgeID)
		relations, _ := s.svc.ListRelations(ctx, knowledgeID)
		return map[string]any{"knowledge": node, "versions": versions, "relations": relations}, nil

	case "get_project_decisions":
		if err := requireScope(actor, "project:read"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		rows, err := s.svc.ListDecisions(ctx, projectID, strArg(args, "status"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"project_id": projectID, "decisions": rows}, nil

	case "get_project_tasks":
		if err := requireScope(actor, "project:read"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		rows, err := s.svc.ListTasks(ctx, projectID, strArg(args, "status"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"project_id": projectID, "tasks": rows}, nil

	case "save_knowledge":
		if err := requireScope(actor, "knowledge:write"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		title, err := requiredString(args, "title")
		if err != nil {
			return nil, err
		}
		content, err := requiredString(args, "content")
		if err != nil {
			return nil, err
		}
		in := service.KnowledgeInput{
			ProjectID: projectID, Title: title, Content: content, Category: strArg(args, "category"),
			Status: strArg(args, "status"), Tags: stringSliceArg(args, "tags"),
		}
		in.Metadata = jsonInput(map[string]any{"via": "mcp", "actor": actor.Name, "key_id": actor.ID})
		node, err := s.svc.CreateKnowledge(ctx, in)
		if err != nil {
			return nil, err
		}
		return map[string]any{"knowledge": node}, nil

	case "update_project_task":
		if err := requireScope(actor, "project:write"); err != nil {
			return nil, err
		}
		taskID, err := requiredString(args, "task_id")
		if err != nil {
			return nil, err
		}
		task, err := s.svc.GetTask(ctx, taskID)
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, task.ProjectID); err != nil {
			return nil, err
		}
		upd := service.TaskUpdate{}
		if v, ok := optionalString(args, "status"); ok {
			upd.Status = &v
		}
		if v, ok := optionalString(args, "priority"); ok {
			upd.Priority = &v
		}
		if v, ok := optionalString(args, "description"); ok {
			upd.Description = &v
		}
		if upd.Status == nil && upd.Priority == nil && upd.Description == nil {
			return nil, fmt.Errorf("至少提供 status、priority 或 description 之一")
		}
		updated, err := s.svc.UpdateTask(ctx, taskID, upd)
		if err != nil {
			return nil, err
		}
		return map[string]any{"task": updated}, nil

	case "append_development_log":
		if err := requireScope(actor, "knowledge:write"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		title, err := requiredString(args, "title")
		if err != nil {
			return nil, err
		}
		content, err := requiredString(args, "content")
		if err != nil {
			return nil, err
		}
		in := service.KnowledgeInput{
			ProjectID: projectID, Title: title, Content: content, Category: "summary", Status: "active",
			Tags: stringSliceArg(args, "tags"),
		}
		in.Metadata = jsonInput(map[string]any{"via": "mcp", "kind": "development_log", "actor": actor.Name, "key_id": actor.ID})
		node, err := s.svc.CreateKnowledge(ctx, in)
		if err != nil {
			return nil, err
		}
		return map[string]any{"knowledge": node}, nil

	case "save_conversation":
		if err := requireScope(actor, "conversation:write"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		messages, err := parseAgentConversationMessages(args)
		if err != nil {
			return nil, err
		}
		conversationID, _ := optionalString(args, "conversation_id")
		title, _ := optionalString(args, "title")
		model, _ := optionalString(args, "model")
		in := service.AgentConversationInput{
			ProjectID: projectID, ConversationID: conversationID, Title: title, Model: model,
			Messages: messages,
			Metadata: jsonInput(map[string]any{
				"via": "mcp", "kind": "agent_conversation", "actor": actor.Name, "key_id": actor.ID,
			}),
		}
		return s.svc.SaveAgentConversation(ctx, in)

	case "update_conversation_message":
		if err := requireScope(actor, "conversation:write"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		conversationID, err := requiredString(args, "conversation_id")
		if err != nil {
			return nil, err
		}
		messageID, err := requiredString(args, "message_id")
		if err != nil {
			return nil, err
		}
		in := service.MessageUpdateInput{
			ProjectID: projectID, ConversationID: conversationID, MessageID: messageID,
		}
		if v, ok := optionalString(args, "role"); ok {
			in.Role = &v
		}
		if v, ok := optionalString(args, "channel"); ok {
			in.Channel = &v
		}
		if v, ok := optionalString(args, "content"); ok {
			in.Content = &v
		}
		msg, err := s.svc.UpdateMessage(ctx, in)
		if err != nil {
			return nil, err
		}
		return map[string]any{"message": msg}, nil

	case "delete_conversation_message":
		if err := requireScope(actor, "conversation:write"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		conversationID, err := requiredString(args, "conversation_id")
		if err != nil {
			return nil, err
		}
		messageID, err := requiredString(args, "message_id")
		if err != nil {
			return nil, err
		}
		if err := s.svc.DeleteMessage(ctx, projectID, conversationID, messageID); err != nil {
			return nil, err
		}
		return map[string]any{
			"deleted": true, "message_id": messageID, "conversation_id": conversationID,
		}, nil

	case "rollback_conversation_append":
		if err := requireScope(actor, "conversation:write"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		conversationID, err := requiredString(args, "conversation_id")
		if err != nil {
			return nil, err
		}
		appendID, err := requiredString(args, "append_id")
		if err != nil {
			return nil, err
		}
		return s.svc.RollbackMessageAppend(ctx, projectID, conversationID, appendID)

	case "observer_begin_turn":
		if err := requireScope(actor, "conversation:write"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		workspacePath, err := requiredString(args, "workspace_path")
		if err != nil {
			return nil, err
		}
		userMessage, err := requiredString(args, "user_message")
		if err != nil {
			return nil, err
		}
		sessionID, _ := optionalString(args, "session_id")
		conversationID, _ := optionalString(args, "conversation_id")
		return s.svc.ObserverBeginTurn(ctx, service.ObserverBeginInput{
			ProjectID: projectID, ConversationID: conversationID, SessionID: sessionID,
			WorkspacePath: workspacePath, UserMessage: userMessage,
		})

	case "observer_record_action":
		if err := requireScope(actor, "conversation:write"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		turnID, err := requiredString(args, "turn_id")
		if err != nil {
			return nil, err
		}
		kind, err := requiredString(args, "kind")
		if err != nil {
			return nil, err
		}
		summary, err := requiredString(args, "summary")
		if err != nil {
			return nil, err
		}
		target, _ := optionalString(args, "target")
		command, _ := optionalString(args, "command")
		detail, _ := optionalString(args, "detail")
		resultText, _ := optionalString(args, "result")
		evidence, _ := optionalString(args, "evidence")
		metadata, err := rawJSONObjectArg(args, "metadata")
		if err != nil {
			return nil, err
		}
		return s.svc.ObserverRecordAction(ctx, service.ObserverActionInput{
			ProjectID: projectID, TurnID: turnID, Kind: kind, Summary: summary,
			Target: target, Command: command, Detail: detail, Result: resultText,
			Evidence: evidence, Metadata: metadata,
		})

	case "observer_finish_turn":
		if err := requireScope(actor, "conversation:write"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		turnID, err := requiredString(args, "turn_id")
		if err != nil {
			return nil, err
		}
		assistantAnswer, err := requiredString(args, "assistant_answer")
		if err != nil {
			return nil, err
		}
		summary, err := requiredString(args, "summary")
		if err != nil {
			return nil, err
		}
		verification, _ := optionalString(args, "verification")
		limitations, _ := optionalString(args, "limitations")
		return s.svc.ObserverFinishTurn(ctx, service.ObserverFinishInput{
			ProjectID: projectID, TurnID: turnID, AssistantAnswer: assistantAnswer,
			Summary: summary, Verification: verification, Limitations: limitations,
		})

	case "observer_list_turns":
		if err := requireScope(actor, "conversation:read"); err != nil {
			return nil, err
		}
		projectID, err := requiredString(args, "project_id")
		if err != nil {
			return nil, err
		}
		if err := requireProject(actor, projectID); err != nil {
			return nil, err
		}
		sessionID, _ := optionalString(args, "session_id")
		conversationID, _ := optionalString(args, "conversation_id")
		turns, err := s.svc.ObserverListTurns(ctx, service.ObserverListInput{
			ProjectID: projectID, SessionID: sessionID, ConversationID: conversationID,
			Limit: intArg(args, "limit", 20),
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{"turns": turns, "count": len(turns)}, nil
	}
	return nil, fmt.Errorf("tool not implemented: %s", name)
}

func (s *Server) writeRPCError(w http.ResponseWriter, id json.RawMessage, code int, message string, data any) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message, Data: data}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func requireScope(actor security.Actor, scope string) error {
	if !actor.HasScope(scope) {
		return fmt.Errorf("权限不足：API Key 缺少 %s scope", scope)
	}
	return nil
}

func requireProject(actor security.Actor, projectID string) error {
	if !actor.CanProject(projectID) {
		return fmt.Errorf("权限不足：该 API Key 未获授权访问项目 %s", projectID)
	}
	return nil
}

func allowedProjects(actor security.Actor) []string {
	if actor.IsService || len(actor.ProjectIDs) == 0 {
		return nil
	}
	for _, id := range actor.ProjectIDs {
		if id == "*" {
			return nil
		}
	}
	return actor.ProjectIDs
}

func requiredString(args map[string]any, key string) (string, error) {
	v, ok := args[key]
	if !ok {
		return "", fmt.Errorf("缺少必填参数 %s", key)
	}
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return "", fmt.Errorf("参数 %s 必须是非空字符串", key)
	}
	return s, nil
}

func strArg(args map[string]any, key string) string {
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func optionalString(args map[string]any, key string) (string, bool) {
	v, ok := args[key]
	if !ok || v == nil {
		return "", false
	}
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	return s, true
}

func rawJSONObjectArg(args map[string]any, key string) (service.RawJSONInput, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return service.RawJSONInput{}, nil
	}
	if _, ok := v.(map[string]any); !ok {
		return service.RawJSONInput{}, fmt.Errorf("参数 %s 必须是 JSON 对象", key)
	}
	return jsonInput(v), nil
}

func intArg(args map[string]any, key string, def int) int {
	v, ok := args[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return int(i)
		}
	case float64:
		return int(t)
	case int:
		return t
	}
	return def
}

func stringSliceArg(args map[string]any, key string) []string {
	v, ok := args[key]
	if !ok {
		return []string{}
	}
	list, ok := v.([]any)
	if !ok {
		return []string{}
	}
	out := []string{}
	for _, item := range list {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func jsonInput(v any) service.RawJSONInput {
	b, _ := json.Marshal(v)
	return service.RawJSONInput{Set: true, Value: b}
}

func parseAgentConversationMessages(args map[string]any) ([]service.AgentConversationMessage, error) {
	raw, ok := args["messages"]
	if !ok {
		return nil, fmt.Errorf("缺少必填参数 messages")
	}
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("messages 必须是非空数组")
	}
	out := make([]service.AgentConversationMessage, 0, len(list))
	for i, item := range list {
		obj, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("messages[%d] 必须是对象", i)
		}
		role, _ := obj["role"].(string)
		content, _ := obj["content"].(string)
		channel, _ := obj["channel"].(string)
		if strings.TrimSpace(role) == "" {
			return nil, fmt.Errorf("messages[%d].role 不能为空", i)
		}
		if strings.TrimSpace(content) == "" {
			return nil, fmt.Errorf("messages[%d].content 不能为空", i)
		}
		out = append(out, service.AgentConversationMessage{Role: role, Channel: channel, Content: content})
	}
	return out, nil
}

func serviceContextInput(projectID string, args map[string]any) contextbuild.Input {
	return contextbuild.Input{
		ProjectID: projectID, Task: strArg(args, "task"), Include: stringSliceArg(args, "include"),
		Exclude: stringSliceArg(args, "exclude"), MaxTokens: intArg(args, "max_tokens", 0),
	}
}

func redactGeneric(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var generic any
	if err := json.Unmarshal(b, &generic); err != nil {
		return v
	}
	return redact.Value(generic)
}

func runSummaries(runs []app.ModelRun) []map[string]any {
	out := make([]map[string]any, 0, len(runs))
	for _, r := range runs {
		out = append(out, map[string]any{
			"id": r.ID, "conversation_id": r.ConversationID, "provider_id": r.ProviderID, "model_id": r.ModelID,
			"protocol": r.Protocol, "status": r.Status, "input_tokens": r.InputTokens, "output_tokens": r.OutputTokens,
			"reasoning_tokens": r.ReasoningTokens, "cached_tokens": r.CachedTokens, "total_tokens": r.TotalTokens,
			"latency_ms": r.LatencyMS, "finish_reason": r.FinishReason, "error": r.Error, "created_at": r.CreatedAt,
		})
	}
	return out
}
