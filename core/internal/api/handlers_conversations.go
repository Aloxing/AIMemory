package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"aimemory/internal/service"
)

func (a *Server) registerConversationRoutes() {
	a.mux.HandleFunc("GET /api/v1/conversations", a.handleListConversations)
	a.mux.HandleFunc("POST /api/v1/conversations", a.handleCreateConversation)
	a.mux.HandleFunc("POST /api/v1/conversations/import", a.handleImportConversation)
	a.mux.HandleFunc("GET /api/v1/conversations/{id}", a.handleGetConversation)
	a.mux.HandleFunc("PATCH /api/v1/conversations/{id}", a.handleUpdateConversation)
	a.mux.HandleFunc("DELETE /api/v1/conversations/{id}", a.handleDeleteConversation)
	a.mux.HandleFunc("GET /api/v1/conversations/{id}/messages", a.handleListMessages)
	a.mux.HandleFunc("POST /api/v1/conversations/{id}/messages", a.handleAddMessage)
	a.mux.HandleFunc("PATCH /api/v1/conversations/{id}/messages/{message_id}", a.handleUpdateMessage)
	a.mux.HandleFunc("DELETE /api/v1/conversations/{id}/messages/{message_id}", a.handleDeleteMessage)
	a.mux.HandleFunc("POST /api/v1/conversations/{id}/messages/rollback", a.handleRollbackMessages)
	a.mux.HandleFunc("GET /api/v1/conversations/{id}/export", a.handleExportConversation)
	a.mux.HandleFunc("GET /api/v1/messages/{id}", a.handleGetMessage)
	a.mux.HandleFunc("POST /api/v1/messages", a.handleCreateMessage)
}

func (a *Server) handleListConversations(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "conversation:read")
	if !ok {
		return
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("project_id"))
	if projectID != "" && !a.allowProject(w, r, projectID) {
		return
	}
	items, total, err := a.svc.ListConversations(r.Context(), service.ConversationFilter{
		ProjectID: projectID, Origin: strings.TrimSpace(r.URL.Query().Get("origin")), Search: strings.TrimSpace(r.URL.Query().Get("q")),
		Status: r.URL.Query().Get("status"), Limit: intQuery(r, "limit", 50), Offset: intQuery(r, "offset", 0),
		Order:           r.URL.Query().Get("order"),
		AllowedProjects: allowedProjects(actor),
	})
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (a *Server) handleCreateConversation(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "conversation:write")
	if !ok {
		return
	}
	var in service.ConversationInput
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	if in.ProjectID != "" {
		if !a.allowProject(w, r, in.ProjectID) {
			return
		}
	} else if !actor.IsService && len(actor.ProjectIDs) > 0 && !containsStar(actor.ProjectIDs) {
		writeError(w, http.StatusForbidden, "forbidden", "项目级 API Key 创建对话时必须指定已授权的项目", nil)
		return
	}
	conv, err := a.svc.CreateConversation(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, conv)
}

func (a *Server) handleGetConversation(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:read"); !ok {
		return
	}
	conv, err := a.svc.GetConversation(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
		return
	}
	writeJSON(w, http.StatusOK, conv)
}

func (a *Server) handleUpdateConversation(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:write"); !ok {
		return
	}
	conv, err := a.svc.GetConversation(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
		return
	}
	var in service.ConversationUpdate
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	if in.ProjectID != nil && *in.ProjectID != "" {
		if !a.allowProject(w, r, *in.ProjectID) {
			return
		}
	}
	updated, err := a.svc.UpdateConversation(r.Context(), conv.ID, in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *Server) handleDeleteConversation(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:write"); !ok {
		return
	}
	conv, err := a.svc.GetConversation(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
		return
	}
	if err := a.svc.DeleteConversation(r.Context(), conv.ID); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": conv.ID})
}

func (a *Server) handleListMessages(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:read"); !ok {
		return
	}
	conv, err := a.svc.GetConversation(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
		return
	}
	if limit := intQuery(r, "limit", 0); limit > 0 {
		items, total, err := a.svc.ListMessagesPage(r.Context(), conv.ID, limit, intQuery(r, "offset", 0), r.URL.Query().Get("order"))
		if err != nil {
			a.mapError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
		return
	}
	items, err := a.svc.ListMessages(r.Context(), conv.ID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleAddMessage(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:write"); !ok {
		return
	}
	conv, err := a.svc.GetConversation(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
		return
	}
	var in service.MessageInput
	if !decodeJSON(w, r, &in, 20<<20) {
		return
	}
	in.ConversationID = conv.ID
	msg, err := a.svc.AddMessage(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (a *Server) handleUpdateMessage(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:write"); !ok {
		return
	}
	conv, err := a.svc.GetConversation(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
		return
	}
	var in struct {
		ProjectID string  `json:"project_id"`
		Role      *string `json:"role"`
		Channel   *string `json:"channel"`
		Content   *string `json:"content"`
	}
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	msg, err := a.svc.UpdateMessage(r.Context(), service.MessageUpdateInput{
		ProjectID:      in.ProjectID,
		ConversationID: conv.ID,
		MessageID:      r.PathValue("message_id"),
		Role:           in.Role,
		Channel:        in.Channel,
		Content:        in.Content,
	})
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, msg)
}

func (a *Server) handleDeleteMessage(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:write"); !ok {
		return
	}
	conv, err := a.svc.GetConversation(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
		return
	}
	var in struct {
		ProjectID string `json:"project_id"`
	}
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	messageID := r.PathValue("message_id")
	if err := a.svc.DeleteMessage(r.Context(), in.ProjectID, conv.ID, messageID); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted": true, "message_id": messageID, "conversation_id": conv.ID,
	})
}

func (a *Server) handleRollbackMessages(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:write"); !ok {
		return
	}
	conv, err := a.svc.GetConversation(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
		return
	}
	var in struct {
		ProjectID string `json:"project_id"`
		AppendID  string `json:"append_id"`
	}
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	result, err := a.svc.RollbackMessageAppend(r.Context(), in.ProjectID, conv.ID, in.AppendID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *Server) handleCreateMessage(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:write"); !ok {
		return
	}
	var in service.MessageInput
	if !decodeJSON(w, r, &in, 20<<20) {
		return
	}
	conv, err := a.svc.GetConversation(r.Context(), in.ConversationID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
		return
	}
	msg, err := a.svc.AddMessage(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (a *Server) handleImportConversation(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "conversation:write")
	if !ok {
		return
	}
	var in struct {
		ProjectID string          `json:"project_id"`
		Title     string          `json:"title"`
		Format    string          `json:"format"`
		Data      json.RawMessage `json:"data"`
	}
	if !decodeJSON(w, r, &in, 48<<20) {
		return
	}
	if len(in.Data) == 0 || string(in.Data) == "null" {
		writeError(w, http.StatusBadRequest, "validation_error", "data 不能为空", map[string]any{"field": "data"})
		return
	}
	if in.ProjectID != "" {
		if !a.allowProject(w, r, in.ProjectID) {
			return
		}
	} else if !actor.IsService && len(actor.ProjectIDs) > 0 && !containsStar(actor.ProjectIDs) {
		writeError(w, http.StatusForbidden, "forbidden", "项目级 API Key 导入对话时必须指定已授权的项目", nil)
		return
	}
	conv, run, err := a.svc.ImportConversation(r.Context(), in.ProjectID, in.Title, in.Format, in.Data)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	warnings := []string{}
	if run != nil {
		if md := run.Metadata.JSON(); md != nil {
			if wl, ok := md["warnings"].([]any); ok {
				for _, v := range wl {
					if s, ok := v.(string); ok {
						warnings = append(warnings, s)
					}
				}
			}
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"conversation": conv, "run": run, "warnings": warnings})
}

func (a *Server) handleExportConversation(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "conversation:read")
	if !ok {
		return
	}
	conv, err := a.svc.GetConversation(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
		return
	}
	includeReasoning := boolQuery(r, "include_reasoning")
	if includeReasoning && !actor.HasScope("reasoning:read") {
		writeError(w, http.StatusForbidden, "forbidden", "导出推理内容需要 reasoning:read 权限", nil)
		return
	}
	format := strings.ToLower(r.URL.Query().Get("format"))
	if format == "markdown" || format == "md" {
		md, err := a.svc.ConversationMarkdown(r.Context(), conv.ID, includeReasoning)
		if err != nil {
			a.mapError(w, r, err)
			return
		}
		filename := "aimemory-conversation-" + conv.ID + ".md"
		writeDownload(w, "text/markdown; charset=utf-8", filename, []byte(md))
		return
	}
	data, err := a.svc.ExportConversation(r.Context(), conv.ID, includeReasoning)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	b, err := service.ExportJSONBytes(data)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeDownload(w, "application/json; charset=utf-8", "aimemory-conversation-"+conv.ID+".json", b)
}

func (a *Server) handleGetMessage(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:read"); !ok {
		return
	}
	msg, err := a.svc.GetMessage(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	conv, err := a.svc.GetConversation(r.Context(), msg.ConversationID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
		return
	}
	writeJSON(w, http.StatusOK, msg)
}
