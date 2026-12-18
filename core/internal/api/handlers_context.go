package api

import (
	"net/http"
	"strings"

	"aimemory/internal/app"
	"aimemory/internal/contextbuild"
	"aimemory/internal/service"
)

func (a *Server) registerContextRoutes() {
	a.mux.HandleFunc("POST /api/v1/context/assemble", a.handleAssembleContext)
	a.mux.HandleFunc("GET /api/v1/context/snapshots", a.handleListSnapshots)
	a.mux.HandleFunc("POST /api/v1/context/snapshots", a.handleCreateSnapshot)
	a.mux.HandleFunc("GET /api/v1/context/snapshots/{id}", a.handleGetSnapshot)
	a.mux.HandleFunc("PATCH /api/v1/context/snapshots/{id}", a.handleUpdateSnapshot)
	a.mux.HandleFunc("DELETE /api/v1/context/snapshots/{id}", a.handleDeleteSnapshot)
	a.mux.HandleFunc("GET /api/v1/context/snapshots/{id}/markdown", a.handleSnapshotMarkdown)
	a.mux.HandleFunc("GET /api/v1/context/snapshots/{id}/sources", a.handleSnapshotSources)
}

func (a *Server) snapshotAccess(w http.ResponseWriter, r *http.Request, snap *app.ContextSnapshot) bool {
	return a.allowProject(w, r, snap.ProjectID)
}

func (a *Server) handleAssembleContext(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "context:generate"); !ok {
		return
	}
	var in contextbuild.Input
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	if strings.TrimSpace(in.ProjectID) == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "project_id 不能为空", map[string]any{"field": "project_id"})
		return
	}
	if !a.allowProject(w, r, in.ProjectID) {
		return
	}
	res, err := a.svc.AssembleContext(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *Server) handleListSnapshots(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "context:read")
	if !ok {
		return
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("project_id"))
	if projectID != "" && !a.allowProject(w, r, projectID) {
		return
	}
	items, err := a.svc.ListSnapshotSummaries(r.Context(), projectID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !actor.IsService && len(actor.ProjectIDs) > 0 && !containsStar(actor.ProjectIDs) {
		filtered := make([]app.ContextSnapshot, 0, len(items))
		for _, s := range items {
			if actor.CanProject(s.ProjectID) {
				filtered = append(filtered, s)
			}
		}
		items = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleCreateSnapshot(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "context:write")
	if !ok {
		return
	}
	var in service.SnapshotCreateInput
	if !decodeJSON(w, r, &in, 10<<20) {
		return
	}
	if !a.allowProject(w, r, in.ProjectID) {
		return
	}
	if strings.TrimSpace(in.ContentMarkdown) == "" && !actor.HasScope("context:generate") {
		writeError(w, http.StatusForbidden, "forbidden", "自动组装上下文快照需要 context:generate 权限", nil)
		return
	}
	snap, err := a.svc.SaveSnapshot(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, snap)
}

func (a *Server) handleGetSnapshot(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "context:read"); !ok {
		return
	}
	snap, err := a.svc.GetSnapshot(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.snapshotAccess(w, r, snap) {
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *Server) handleUpdateSnapshot(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "context:write"); !ok {
		return
	}
	snap, err := a.svc.GetSnapshot(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.snapshotAccess(w, r, snap) {
		return
	}
	var in service.SnapshotUpdate
	if !decodeJSON(w, r, &in, 10<<20) {
		return
	}
	updated, err := a.svc.UpdateSnapshot(r.Context(), snap.ID, in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *Server) handleDeleteSnapshot(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "context:write"); !ok {
		return
	}
	snap, err := a.svc.GetSnapshot(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.snapshotAccess(w, r, snap) {
		return
	}
	if err := a.svc.DeleteSnapshot(r.Context(), snap.ID); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": snap.ID})
}

func (a *Server) handleSnapshotMarkdown(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "context:read"); !ok {
		return
	}
	snap, err := a.svc.GetSnapshot(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.snapshotAccess(w, r, snap) {
		return
	}
	writeDownload(w, "text/markdown; charset=utf-8", "aimemory-context-"+snap.ID+".md", []byte(snap.ContentMarkdown))
}

func (a *Server) handleSnapshotSources(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "context:read"); !ok {
		return
	}
	snap, err := a.svc.GetSnapshot(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.snapshotAccess(w, r, snap) {
		return
	}
	items, err := a.svc.SnapshotSources(r.Context(), snap.ID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
