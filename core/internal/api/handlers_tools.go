package api

import (
	"net/http"

	"aimemory/internal/app"
	"aimemory/internal/service"
)

func (a *Server) registerToolRoutes() {
	a.mux.HandleFunc("GET /api/v1/tools", a.handleListTools)
	a.mux.HandleFunc("POST /api/v1/tools", a.handleCreateTool)
	a.mux.HandleFunc("GET /api/v1/tools/{id}", a.handleGetTool)
	a.mux.HandleFunc("PATCH /api/v1/tools/{id}", a.handleUpdateTool)
	a.mux.HandleFunc("DELETE /api/v1/tools/{id}", a.handleDeleteTool)
	a.mux.HandleFunc("GET /api/v1/tool-calls", a.handleListToolCalls)
	a.mux.HandleFunc("GET /api/v1/tool-calls/{id}", a.handleGetToolCall)
}

func (a *Server) handleListTools(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "tool:read")
	if !ok {
		return
	}
	projectID := r.URL.Query().Get("project_id")
	if projectID != "" && !a.allowProject(w, r, projectID) {
		return
	}
	items, err := a.svc.ListToolDefinitions(r.Context(), projectID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !actor.IsService && len(actor.ProjectIDs) > 0 && !containsStar(actor.ProjectIDs) {
		filtered := make([]app.ToolDefinition, 0, len(items))
		for _, t := range items {
			if t.ProjectID == nil || actor.CanProject(*t.ProjectID) {
				filtered = append(filtered, t)
			}
		}
		items = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleCreateTool(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "tool:write")
	if !ok {
		return
	}
	var in service.ToolDefinitionInput
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	if in.ProjectID != "" {
		if !a.allowProject(w, r, in.ProjectID) {
			return
		}
	} else if !actor.IsService && len(actor.ProjectIDs) > 0 && !containsStar(actor.ProjectIDs) {
		writeError(w, http.StatusForbidden, "forbidden", "项目级 API Key 创建自定义工具时必须指定已授权项目", nil)
		return
	}
	t, err := a.svc.CreateToolDefinition(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (a *Server) handleGetTool(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "tool:read"); !ok {
		return
	}
	t, err := a.svc.GetToolDefinition(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if t.ProjectID != nil && !a.allowProject(w, r, *t.ProjectID) {
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *Server) handleUpdateTool(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "tool:write"); !ok {
		return
	}
	t, err := a.svc.GetToolDefinition(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if t.ProjectID != nil && !a.allowProject(w, r, *t.ProjectID) {
		return
	}
	var in service.ToolDefinitionUpdate
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	updated, err := a.svc.UpdateToolDefinition(r.Context(), t.ID, in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *Server) handleDeleteTool(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "tool:write"); !ok {
		return
	}
	t, err := a.svc.GetToolDefinition(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if t.ProjectID != nil && !a.allowProject(w, r, *t.ProjectID) {
		return
	}
	if err := a.svc.DeleteToolDefinition(r.Context(), t.ID); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": t.ID})
}

func (a *Server) handleListToolCalls(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "tool:read")
	if !ok {
		return
	}
	conversationID := r.URL.Query().Get("conversation_id")
	if conversationID != "" {
		conv, err := a.svc.GetConversation(r.Context(), conversationID)
		if err != nil {
			a.mapError(w, r, err)
			return
		}
		if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
			return
		}
	}
	runID := r.URL.Query().Get("run_id")
	items, err := a.svc.ListToolCalls(r.Context(), runID, conversationID, r.URL.Query().Get("status"), allowedProjects(actor))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleGetToolCall(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "tool:read")
	if !ok {
		return
	}
	tc, err := a.svc.GetToolCall(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if tc.ConversationID != nil {
		conv, err := a.svc.GetConversation(r.Context(), *tc.ConversationID)
		if err != nil {
			a.mapError(w, r, err)
			return
		}
		if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
			return
		}
	} else if !actor.IsService && len(actor.ProjectIDs) > 0 && !containsStar(actor.ProjectIDs) {
		writeError(w, http.StatusForbidden, "forbidden", "该工具调用不属于当前 API Key 获授权的项目", nil)
		return
	}
	writeJSON(w, http.StatusOK, tc)
}
