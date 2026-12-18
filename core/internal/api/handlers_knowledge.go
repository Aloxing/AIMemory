package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"aimemory/internal/app"
	"aimemory/internal/service"
)

func (a *Server) registerKnowledgeRoutes() {
	a.mux.HandleFunc("GET /api/v1/knowledge", a.handleListKnowledge)
	a.mux.HandleFunc("POST /api/v1/knowledge", a.handleCreateKnowledge)
	a.mux.HandleFunc("POST /api/v1/knowledge/search", a.handleSearchKnowledge)
	a.mux.HandleFunc("GET /api/v1/knowledge/{id}", a.handleGetKnowledge)
	a.mux.HandleFunc("PATCH /api/v1/knowledge/{id}", a.handleUpdateKnowledge)
	a.mux.HandleFunc("DELETE /api/v1/knowledge/{id}", a.handleDeleteKnowledge)
	a.mux.HandleFunc("GET /api/v1/knowledge/{id}/versions", a.handleKnowledgeVersions)
	a.mux.HandleFunc("GET /api/v1/knowledge/{id}/relations", a.handleListRelations)
	a.mux.HandleFunc("POST /api/v1/knowledge/{id}/relations", a.handleCreateRelation)
	a.mux.HandleFunc("DELETE /api/v1/knowledge/relations/{id}", a.handleDeleteRelation)
}

func (a *Server) knowledgeAccess(w http.ResponseWriter, r *http.Request, k *app.KnowledgeNode) bool {
	if k.ProjectID == nil || *k.ProjectID == "" {
		if actorOf(r).IsService {
			return true
		}
		writeError(w, http.StatusForbidden, "forbidden", "该知识未归属任何项目，外部凭据不可访问", nil)
		return false
	}
	return a.allowProject(w, r, *k.ProjectID)
}

func (a *Server) handleListKnowledge(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "knowledge:read")
	if !ok {
		return
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("project_id"))
	if projectID != "" && !a.allowProject(w, r, projectID) {
		return
	}
	items, total, err := a.svc.ListKnowledge(r.Context(), service.KnowledgeFilter{
		ProjectID: projectID, Category: r.URL.Query().Get("category"), Status: r.URL.Query().Get("status"),
		Query: r.URL.Query().Get("q"), Limit: intQuery(r, "limit", 50), Offset: intQuery(r, "offset", 0),
		Order:           r.URL.Query().Get("order"),
		AllowedProjects: allowedProjects(actor),
	})
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (a *Server) handleSearchKnowledge(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "knowledge:read")
	if !ok {
		return
	}
	var in struct {
		Query     string `json:"query"`
		ProjectID string `json:"project_id"`
		Category  string `json:"category"`
		Status    string `json:"status"`
		Limit     int    `json:"limit"`
	}
	if !decodeJSON(w, r, &in, 1<<20) {
		return
	}
	if in.ProjectID != "" {
		if !a.allowProject(w, r, in.ProjectID) {
			return
		}
	}
	items, _, err := a.svc.ListKnowledge(r.Context(), service.KnowledgeFilter{
		ProjectID: in.ProjectID, Category: in.Category, Status: in.Status, Query: in.Query,
		Limit: in.Limit, AllowedProjects: allowedProjects(actor),
	})
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (a *Server) handleGetKnowledge(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "knowledge:read"); !ok {
		return
	}
	k, err := a.svc.GetKnowledge(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.knowledgeAccess(w, r, k) {
		return
	}
	writeJSON(w, http.StatusOK, k)
}

func (a *Server) handleCreateKnowledge(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "knowledge:write"); !ok {
		return
	}
	var in service.KnowledgeInput
	if !decodeJSON(w, r, &in, 8<<20) {
		return
	}
	if in.ProjectID != "" && !a.allowProject(w, r, in.ProjectID) {
		return
	}
	k, err := a.svc.CreateKnowledge(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, k)
}

func (a *Server) handleUpdateKnowledge(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "knowledge:write"); !ok {
		return
	}
	existing, err := a.svc.GetKnowledge(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.knowledgeAccess(w, r, existing) {
		return
	}
	var in service.KnowledgeUpdate
	if !decodeJSON(w, r, &in, 8<<20) {
		return
	}
	if in.ProjectID != nil && *in.ProjectID != "" {
		if !a.allowProject(w, r, *in.ProjectID) {
			return
		}
	}
	updated, err := a.svc.UpdateKnowledge(r.Context(), existing.ID, in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *Server) handleDeleteKnowledge(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "knowledge:write"); !ok {
		return
	}
	existing, err := a.svc.GetKnowledge(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.knowledgeAccess(w, r, existing) {
		return
	}
	if err := a.svc.DeleteKnowledge(r.Context(), existing.ID); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": existing.ID})
}

func (a *Server) handleKnowledgeVersions(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "knowledge:read"); !ok {
		return
	}
	k, err := a.svc.GetKnowledge(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.knowledgeAccess(w, r, k) {
		return
	}
	items, err := a.svc.ListKnowledgeVersions(r.Context(), k.ID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleListRelations(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "knowledge:read"); !ok {
		return
	}
	k, err := a.svc.GetKnowledge(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.knowledgeAccess(w, r, k) {
		return
	}
	items, err := a.svc.ListRelations(r.Context(), k.ID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleCreateRelation(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "knowledge:write"); !ok {
		return
	}
	from, err := a.svc.GetKnowledge(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.knowledgeAccess(w, r, from) {
		return
	}
	var in service.RelationInput
	if !decodeJSON(w, r, &in, 1<<20) {
		return
	}
	in.FromKnowledgeID = from.ID
	var to app.KnowledgeNode
	if err := a.svc.DB().GetContext(r.Context(), &to, `SELECT * FROM knowledge_nodes WHERE id = ? AND deleted_at IS NULL`, in.ToKnowledgeID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusBadRequest, "validation_error", "目标知识不存在", nil)
			return
		}
		a.mapError(w, r, err)
		return
	}
	if to.ProjectID != nil && !a.allowProject(w, r, *to.ProjectID) {
		return
	}
	rel, err := a.svc.CreateRelation(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, rel)
}

func (a *Server) handleDeleteRelation(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "knowledge:write"); !ok {
		return
	}
	var rel app.KnowledgeRelation
	if err := a.svc.DB().GetContext(r.Context(), &rel, `SELECT * FROM knowledge_relations WHERE id = ?`, r.PathValue("id")); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "not_found", "关系不存在", nil)
			return
		}
		a.mapError(w, r, err)
		return
	}
	if rel.ProjectID != nil && !a.allowProject(w, r, *rel.ProjectID) {
		return
	}
	if err := a.svc.DeleteRelation(r.Context(), rel.ID); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": rel.ID})
}
