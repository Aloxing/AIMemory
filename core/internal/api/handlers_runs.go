package api

import (
	"net/http"
	"strings"

	"aimemory/internal/app"
	"aimemory/internal/service"
)

func (a *Server) registerRunRoutes() {
	a.mux.HandleFunc("GET /api/v1/runs", a.handleListRuns)
	a.mux.HandleFunc("GET /api/v1/runs/{id}", a.handleGetRun)
	a.mux.HandleFunc("GET /api/v1/runs/{id}/events", a.handleRunEvents)
	a.mux.HandleFunc("GET /api/v1/runs/{id}/items", a.handleRunItems)
	a.mux.HandleFunc("GET /api/v1/runs/{id}/messages", a.handleRunMessages)
	a.mux.HandleFunc("GET /api/v1/runs/{id}/reasoning", a.handleRunReasoning)
	a.mux.HandleFunc("GET /api/v1/runs/{id}/tool-calls", a.handleRunToolCalls)
	a.mux.HandleFunc("GET /api/v1/runs/{id}/usage", a.handleRunUsage)
	a.mux.HandleFunc("GET /api/v1/runs/{id}/request", a.handleRunRequest)
	a.mux.HandleFunc("GET /api/v1/runs/{id}/response", a.handleRunResponse)
}

func (a *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "conversation:read")
	if !ok {
		return
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("project_id"))
	if projectID != "" && !a.allowProject(w, r, projectID) {
		return
	}
	conversationID := strings.TrimSpace(r.URL.Query().Get("conversation_id"))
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
	items, total, err := a.svc.ListRuns(r.Context(), service.RunFilter{
		ConversationID: conversationID, ProjectID: projectID, Status: r.URL.Query().Get("status"),
		Query: r.URL.Query().Get("q"),
		Limit: intQuery(r, "limit", 50), Offset: intQuery(r, "offset", 0), Order: r.URL.Query().Get("order"),
		AllowedProjects: allowedProjects(actor),
	})
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (a *Server) runAccess(w http.ResponseWriter, r *http.Request, run *app.ModelRun) bool {
	if run.ProjectID != nil && *run.ProjectID != "" {
		return a.allowProject(w, r, *run.ProjectID)
	}
	if run.ConversationID != nil {
		conv, err := a.svc.GetConversation(r.Context(), *run.ConversationID)
		if err == nil && conv.ProjectID != nil {
			return a.allowProject(w, r, *conv.ProjectID)
		}
	}
	actor := actorOf(r)
	if !actor.IsService && len(actor.ProjectIDs) > 0 && !containsStar(actor.ProjectIDs) {
		writeError(w, http.StatusForbidden, "forbidden", "该运行记录不属于当前 API Key 获授权的项目", nil)
		return false
	}
	return true
}

func (a *Server) loadRunForRead(w http.ResponseWriter, r *http.Request, extraScope string) (*app.ModelRun, bool) {
	if _, ok := a.requireScope(w, r, "conversation:read"); !ok {
		return nil, false
	}
	if extraScope != "" {
		if _, ok := a.requireScope(w, r, extraScope); !ok {
			return nil, false
		}
	}
	run, err := a.svc.GetRun(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return nil, false
	}
	if !a.runAccess(w, r, run) {
		return nil, false
	}
	return run, true
}

func (a *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	run, ok := a.loadRunForRead(w, r, "")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (a *Server) handleRunEvents(w http.ResponseWriter, r *http.Request) {
	run, ok := a.loadRunForRead(w, r, "")
	if !ok {
		return
	}
	if limit := intQuery(r, "limit", 0); limit > 0 {
		items, total, err := a.svc.RunEventsPage(r.Context(), run.ID, limit, intQuery(r, "offset", 0))
		if err != nil {
			a.mapError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
		return
	}
	items, err := a.svc.RunEvents(r.Context(), run.ID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleRunItems(w http.ResponseWriter, r *http.Request) {
	run, ok := a.loadRunForRead(w, r, "")
	if !ok {
		return
	}
	items, err := a.svc.RunItems(r.Context(), run.ID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleRunMessages(w http.ResponseWriter, r *http.Request) {
	run, ok := a.loadRunForRead(w, r, "")
	if !ok {
		return
	}
	items, err := a.svc.RunMessages(r.Context(), run.ID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleRunReasoning(w http.ResponseWriter, r *http.Request) {
	run, ok := a.loadRunForRead(w, r, "reasoning:read")
	if !ok {
		return
	}
	items, err := a.svc.RunReasoning(r.Context(), run.ID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleRunToolCalls(w http.ResponseWriter, r *http.Request) {
	run, ok := a.loadRunForRead(w, r, "")
	if !ok {
		return
	}
	items, err := a.svc.ListToolCalls(r.Context(), run.ID, "", "", nil)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleRunUsage(w http.ResponseWriter, r *http.Request) {
	run, ok := a.loadRunForRead(w, r, "")
	if !ok {
		return
	}
	items, err := a.svc.RunUsage(r.Context(), run.ID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleRunRequest(w http.ResponseWriter, r *http.Request) {
	run, ok := a.loadRunForRead(w, r, "")
	if !ok {
		return
	}
	req, err := a.svc.RunRequest(r.Context(), run.ID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}

func (a *Server) handleRunResponse(w http.ResponseWriter, r *http.Request) {
	run, ok := a.loadRunForRead(w, r, "")
	if !ok {
		return
	}
	resp, err := a.svc.RunResponse(r.Context(), run.ID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
