package api

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"aimemory/internal/app"
	"aimemory/internal/service"
)

func (a *Server) registerProjectRoutes() {
	a.mux.HandleFunc("GET /api/v1/projects", a.handleListProjects)
	a.mux.HandleFunc("POST /api/v1/projects", a.handleCreateProject)
	a.mux.HandleFunc("GET /api/v1/projects/{id}", a.handleGetProject)
	a.mux.HandleFunc("PATCH /api/v1/projects/{id}", a.handleUpdateProject)
	a.mux.HandleFunc("DELETE /api/v1/projects/{id}", a.handleDeleteProject)

	a.mux.HandleFunc("GET /api/v1/projects/{id}/documents", a.handleListDocuments)
	a.mux.HandleFunc("POST /api/v1/projects/{id}/documents", a.handleCreateDocument)
	a.mux.HandleFunc("PATCH /api/v1/documents/{id}", a.handleUpdateDocument)
	a.mux.HandleFunc("DELETE /api/v1/documents/{id}", a.handleDeleteDocument)

	a.mux.HandleFunc("GET /api/v1/projects/{id}/decisions", a.handleListDecisions)
	a.mux.HandleFunc("POST /api/v1/projects/{id}/decisions", a.handleCreateDecision)
	a.mux.HandleFunc("PATCH /api/v1/decisions/{id}", a.handleUpdateDecision)
	a.mux.HandleFunc("DELETE /api/v1/decisions/{id}", a.handleDeleteDecision)

	a.mux.HandleFunc("GET /api/v1/projects/{id}/tasks", a.handleListTasks)
	a.mux.HandleFunc("POST /api/v1/projects/{id}/tasks", a.handleCreateTask)
	a.mux.HandleFunc("PATCH /api/v1/tasks/{id}", a.handleUpdateTask)
	a.mux.HandleFunc("DELETE /api/v1/tasks/{id}", a.handleDeleteTask)

	a.mux.HandleFunc("GET /api/v1/projects/{id}/export", a.handleExportProject)
}

func (a *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "project:read")
	if !ok {
		return
	}
	items, err := a.svc.ListProjects(r.Context(), allowedProjects(actor))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (a *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "project:write")
	if !ok {
		return
	}
	if !actor.IsService && len(actor.ProjectIDs) > 0 && !containsStar(actor.ProjectIDs) {
		writeError(w, http.StatusForbidden, "forbidden", "项目级 API Key 不能创建新项目", nil)
		return
	}
	var in service.ProjectInput
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	p, err := a.svc.CreateProject(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func containsStar(ids []string) bool {
	for _, id := range ids {
		if id == "*" {
			return true
		}
	}
	return false
}

func (a *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:read"); !ok {
		return
	}
	id := r.PathValue("id")
	if !a.allowProject(w, r, id) {
		return
	}
	p, err := a.svc.GetProject(r.Context(), id)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:write"); !ok {
		return
	}
	id := r.PathValue("id")
	if !a.allowProject(w, r, id) {
		return
	}
	var in service.ProjectUpdate
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	p, err := a.svc.UpdateProject(r.Context(), id, in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:write"); !ok {
		return
	}
	id := r.PathValue("id")
	if !a.allowProject(w, r, id) {
		return
	}
	if err := a.svc.DeleteProject(r.Context(), id); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (a *Server) handleListDocuments(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:read"); !ok {
		return
	}
	projectID := r.PathValue("id")
	if !a.allowProject(w, r, projectID) {
		return
	}
	if _, err := a.svc.GetProject(r.Context(), projectID); err != nil {
		a.mapError(w, r, err)
		return
	}
	items, err := a.svc.ListDocuments(r.Context(), projectID)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleCreateDocument(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:write"); !ok {
		return
	}
	projectID := r.PathValue("id")
	if !a.allowProject(w, r, projectID) {
		return
	}
	if _, err := a.svc.GetProject(r.Context(), projectID); err != nil {
		a.mapError(w, r, err)
		return
	}
	var in service.DocumentInput
	if !decodeJSON(w, r, &in, 10<<20) {
		return
	}
	doc, err := a.svc.CreateDocument(r.Context(), projectID, in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (a *Server) handleUpdateDocument(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:write"); !ok {
		return
	}
	doc, err := a.svc.GetDocument(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.allowProject(w, r, doc.ProjectID) {
		return
	}
	var in service.DocumentUpdate
	if !decodeJSON(w, r, &in, 10<<20) {
		return
	}
	updated, err := a.svc.UpdateDocument(r.Context(), doc.ID, in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *Server) handleDeleteDocument(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:write"); !ok {
		return
	}
	doc, err := a.svc.GetDocument(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.allowProject(w, r, doc.ProjectID) {
		return
	}
	if err := a.svc.DeleteDocument(r.Context(), doc.ID); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": doc.ID})
}

func (a *Server) handleListDecisions(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:read"); !ok {
		return
	}
	projectID := r.PathValue("id")
	if !a.allowProject(w, r, projectID) {
		return
	}
	items, err := a.svc.ListDecisions(r.Context(), projectID, r.URL.Query().Get("status"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleCreateDecision(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:write"); !ok {
		return
	}
	projectID := r.PathValue("id")
	if !a.allowProject(w, r, projectID) {
		return
	}
	if _, err := a.svc.GetProject(r.Context(), projectID); err != nil {
		a.mapError(w, r, err)
		return
	}
	var in service.DecisionInput
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	dec, err := a.svc.CreateDecision(r.Context(), projectID, in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, dec)
}

func (a *Server) handleUpdateDecision(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:write"); !ok {
		return
	}
	dec, err := a.svc.GetDecision(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.allowProject(w, r, dec.ProjectID) {
		return
	}
	var in service.DecisionUpdate
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	updated, err := a.svc.UpdateDecision(r.Context(), dec.ID, in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *Server) handleDeleteDecision(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:write"); !ok {
		return
	}
	dec, err := a.svc.GetDecision(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.allowProject(w, r, dec.ProjectID) {
		return
	}
	if err := a.svc.DeleteDecision(r.Context(), dec.ID); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": dec.ID})
}

func (a *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:read"); !ok {
		return
	}
	projectID := r.PathValue("id")
	if !a.allowProject(w, r, projectID) {
		return
	}
	items, err := a.svc.ListTasks(r.Context(), projectID, r.URL.Query().Get("status"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:write"); !ok {
		return
	}
	projectID := r.PathValue("id")
	if !a.allowProject(w, r, projectID) {
		return
	}
	if _, err := a.svc.GetProject(r.Context(), projectID); err != nil {
		a.mapError(w, r, err)
		return
	}
	var in service.TaskInput
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	task, err := a.svc.CreateTask(r.Context(), projectID, in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

func (a *Server) handleUpdateTask(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:write"); !ok {
		return
	}
	task, err := a.svc.GetTask(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.allowProject(w, r, task.ProjectID) {
		return
	}
	var in service.TaskUpdate
	if !decodeJSON(w, r, &in, 2<<20) {
		return
	}
	updated, err := a.svc.UpdateTask(r.Context(), task.ID, in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (a *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "project:write"); !ok {
		return
	}
	task, err := a.svc.GetTask(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.allowProject(w, r, task.ProjectID) {
		return
	}
	if err := a.svc.DeleteTask(r.Context(), task.ID); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": task.ID})
}

func (a *Server) handleExportProject(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "project:read")
	if !ok {
		return
	}
	projectID := r.PathValue("id")
	if !a.allowProject(w, r, projectID) {
		return
	}
	includeReasoning := boolQuery(r, "include_reasoning")
	if includeReasoning && !actor.HasScope("reasoning:read") {
		writeError(w, http.StatusForbidden, "forbidden", "导出推理内容需要 reasoning:read 权限", nil)
		return
	}
	data, err := a.svc.ExportProjectJSON(r.Context(), projectID, includeReasoning)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	b, err := service.ExportJSONBytes(data)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	filename := "aimemory-project-" + projectID + ".json"
	writeDownload(w, "application/json; charset=utf-8", filename, b)
}

func writeDownload(w http.ResponseWriter, contentType, filename string, b []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

// ---------------------------------------------------------------------------
// Attachments
// ---------------------------------------------------------------------------

func (a *Server) attachmentAccess(w http.ResponseWriter, r *http.Request, att *app.Attachment) bool {
	actor := actorOf(r)
	if actor.IsService {
		return true
	}
	if att.ProjectID != nil && *att.ProjectID != "" {
		return a.allowProject(w, r, *att.ProjectID)
	}
	if !a.allowProject(w, r, "") {
		return false
	}
	return true
}

func (a *Server) handleGetAttachment(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:read"); !ok {
		return
	}
	att, err := a.svc.GetAttachment(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.attachmentAccess(w, r, att) {
		return
	}
	writeJSON(w, http.StatusOK, att)
}

func (a *Server) handleAttachmentContent(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:read"); !ok {
		return
	}
	att, data, err := a.svc.ReadAttachment(r.Context(), r.PathValue("id"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	if !a.attachmentAccess(w, r, att) {
		return
	}
	w.Header().Set("Content-Type", att.MimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, strings.ReplaceAll(att.Filename, `"`, "")))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (a *Server) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "conversation:write"); !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 105<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_multipart", "无法解析上传表单或文件过大", nil)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing_file", "缺少 file 字段", nil)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 100<<20+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "upload_failed", "读取上传文件失败", nil)
		return
	}
	projectID := r.FormValue("project_id")
	conversationID := r.FormValue("conversation_id")
	messageID := r.FormValue("message_id")
	if projectID != "" && !a.allowProject(w, r, projectID) {
		return
	}
	if projectID == "" && !a.allowProject(w, r, "") {
		writeError(w, http.StatusForbidden, "forbidden", "需要指定有权限的项目", nil)
		return
	}
	if conversationID != "" {
		conv, err := a.svc.GetConversation(r.Context(), conversationID)
		if err != nil {
			a.mapError(w, r, err)
			return
		}
		if conv.ProjectID != nil && !a.allowProject(w, r, *conv.ProjectID) {
			return
		}
		if projectID == "" && conv.ProjectID != nil {
			projectID = *conv.ProjectID
		}
	}
	mime := header.Header.Get("Content-Type")
	if mime == "" {
		mime = "application/octet-stream"
	}
	att, err := a.svc.CreateAttachment(r.Context(), projectID, conversationID, messageID, filepath.Base(header.Filename), mime, data)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, att)
}
