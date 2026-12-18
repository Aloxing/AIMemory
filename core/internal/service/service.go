package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"

	"aimemory/internal/app"
	"aimemory/internal/storage"
)

var ErrNotFound = errors.New("not found")

type ValidationError struct {
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

func (e *ValidationError) Error() string { return e.Message }

func validation(field, message string) error {
	return &ValidationError{Field: field, Message: message}
}

func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound) || errors.Is(err, sql.ErrNoRows)
}

type Service struct {
	Store     *storage.Store
	Host      string
	Port      int
	Version   string
	StartedAt time.Time
	MCPPath   string

	proxyRetentionMu sync.Mutex
}

func New(store *storage.Store) *Service {
	return &Service{
		Store: store, Host: "127.0.0.1", Version: "1.0.0", StartedAt: time.Now(), MCPPath: "/mcp",
	}
}

func (s *Service) DB() *sqlx.DB { return s.Store.DB }

func strOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func emptyToNil(v string) *string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	return &v
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func sortDirection(order string) string {
	if strings.EqualFold(strings.TrimSpace(order), "asc") {
		return "ASC"
	}
	return "DESC"
}

// ---------------------------------------------------------------------------
// Projects
// ---------------------------------------------------------------------------

type ProjectInput struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Status      string       `json:"status"`
	TechStack   []string     `json:"tech_stack"`
	Tags        []string     `json:"tags"`
	Metadata    RawJSONInput `json:"metadata"`
}

type ProjectUpdate struct {
	Name        *string       `json:"name"`
	Description *string       `json:"description"`
	Status      *string       `json:"status"`
	TechStack   *[]string     `json:"tech_stack"`
	Tags        *[]string     `json:"tags"`
	Metadata    *RawJSONInput `json:"metadata"`
}

// RawJSONInput accepts an arbitrary JSON value from request bodies.
type RawJSONInput struct {
	Set   bool
	Value json.RawMessage
}

func (r *RawJSONInput) UnmarshalJSON(data []byte) error {
	r.Set = true
	r.Value = append(r.Value[:0], data...)
	return nil
}

func (r RawJSONInput) orEmpty() app.RawJSON {
	if !r.Set || len(r.Value) == 0 {
		return app.EmptyObject()
	}
	return app.RawJSON(r.Value)
}

func validProjectStatus(status string) bool {
	switch status {
	case "active", "paused", "completed", "archived":
		return true
	}
	return false
}

func (s *Service) ListProjects(ctx context.Context, allowed []string) ([]app.Project, error) {
	query := `SELECT p.*,
		(SELECT COUNT(*) FROM conversations c WHERE c.project_id = p.id AND c.deleted_at IS NULL) AS conversation_count,
		(SELECT COUNT(*) FROM knowledge_nodes k WHERE k.project_id = p.id AND k.deleted_at IS NULL) AS knowledge_count
		FROM projects p WHERE p.deleted_at IS NULL`
	var args []any
	if len(allowed) > 0 {
		query += ` AND p.id IN (` + placeholders(len(allowed)) + `)`
		for _, id := range allowed {
			args = append(args, id)
		}
	}
	query += ` ORDER BY p.updated_at DESC`
	rows := []app.Project{}
	if err := s.DB().SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Service) GetProject(ctx context.Context, id string) (*app.Project, error) {
	var p app.Project
	err := s.DB().GetContext(ctx, &p, `SELECT p.*,
		(SELECT COUNT(*) FROM conversations c WHERE c.project_id = p.id AND c.deleted_at IS NULL) AS conversation_count,
		(SELECT COUNT(*) FROM knowledge_nodes k WHERE k.project_id = p.id AND k.deleted_at IS NULL) AS knowledge_count
		FROM projects p WHERE p.id = ? AND p.deleted_at IS NULL`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (s *Service) CreateProject(ctx context.Context, in ProjectInput) (*app.Project, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, validation("name", "项目名称不能为空")
	}
	status := in.Status
	if status == "" {
		status = "active"
	}
	if !validProjectStatus(status) {
		return nil, validation("status", "无效的项目状态")
	}
	if in.TechStack == nil {
		in.TechStack = []string{}
	}
	if in.Tags == nil {
		in.Tags = []string{}
	}
	now := app.Now()
	id := app.NewID("prj")
	_, err := s.DB().ExecContext(ctx, `INSERT INTO projects
		(id, name, description, status, tech_stack, tags, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, name, in.Description, status, app.JSONOf(in.TechStack), app.JSONOf(in.Tags), in.Metadata.orEmpty(), now, now)
	if err != nil {
		return nil, err
	}
	return s.GetProject(ctx, id)
}

func (s *Service) UpdateProject(ctx context.Context, id string, in ProjectUpdate) (*app.Project, error) {
	current, err := s.GetProject(ctx, id)
	if err != nil {
		return nil, err
	}
	name := current.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, validation("name", "项目名称不能为空")
		}
	}
	description := current.Description
	if in.Description != nil {
		description = *in.Description
	}
	status := current.Status
	if in.Status != nil {
		status = *in.Status
		if !validProjectStatus(status) {
			return nil, validation("status", "无效的项目状态")
		}
	}
	tech := current.TechStack
	if in.TechStack != nil {
		tech = app.JSONOf(*in.TechStack)
	}
	tags := current.Tags
	if in.Tags != nil {
		tags = app.JSONOf(*in.Tags)
	}
	metadata := current.Metadata
	if in.Metadata != nil {
		metadata = in.Metadata.orEmpty()
	}
	_, err = s.DB().ExecContext(ctx, `UPDATE projects SET name = ?, description = ?, status = ?, tech_stack = ?, tags = ?, metadata = ?, updated_at = ? WHERE id = ?`,
		name, description, status, tech, tags, metadata, app.Now(), id)
	if err != nil {
		return nil, err
	}
	return s.GetProject(ctx, id)
}

func (s *Service) DeleteProject(ctx context.Context, id string) error {
	if _, err := s.GetProject(ctx, id); err != nil {
		return err
	}
	now := app.Now()
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET deleted_at = ?, updated_at = ? WHERE id = ?`, now, now, id); err != nil {
		return err
	}
	for _, table := range []string{"conversations", "project_documents", "project_decisions", "project_tasks", "knowledge_nodes", "context_snapshots", "model_runs"} {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET deleted_at = ? WHERE project_id = ? AND deleted_at IS NULL`, table), now, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---------------------------------------------------------------------------
// Documents
// ---------------------------------------------------------------------------

type DocumentInput struct {
	Title        string       `json:"title"`
	Content      string       `json:"content"`
	MimeType     string       `json:"mime_type"`
	SourceURL    string       `json:"source_url"`
	AttachmentID string       `json:"attachment_id"`
	Metadata     RawJSONInput `json:"metadata"`
}

func (s *Service) ListDocuments(ctx context.Context, projectID string) ([]app.ProjectDocument, error) {
	rows := []app.ProjectDocument{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM project_documents WHERE project_id = ? AND deleted_at IS NULL ORDER BY updated_at DESC`, projectID)
	return rows, err
}

func (s *Service) GetDocument(ctx context.Context, id string) (*app.ProjectDocument, error) {
	var d app.ProjectDocument
	if err := s.DB().GetContext(ctx, &d, `SELECT * FROM project_documents WHERE id = ? AND deleted_at IS NULL`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &d, nil
}

func (s *Service) CreateDocument(ctx context.Context, projectID string, in DocumentInput) (*app.ProjectDocument, error) {
	if strings.TrimSpace(in.Title) == "" {
		return nil, validation("title", "文档标题不能为空")
	}
	if in.MimeType == "" {
		in.MimeType = "text/markdown"
	}
	now := app.Now()
	id := app.NewID("doc")
	_, err := s.DB().ExecContext(ctx, `INSERT INTO project_documents
		(id, project_id, title, content, mime_type, source_url, attachment_id, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, projectID, strings.TrimSpace(in.Title), in.Content, in.MimeType, emptyToNil(in.SourceURL), emptyToNil(in.AttachmentID), in.Metadata.orEmpty(), now, now)
	if err != nil {
		return nil, err
	}
	return s.GetDocument(ctx, id)
}

type DocumentUpdate struct {
	Title     *string `json:"title"`
	Content   *string `json:"content"`
	MimeType  *string `json:"mime_type"`
	SourceURL *string `json:"source_url"`
}

func (s *Service) UpdateDocument(ctx context.Context, id string, in DocumentUpdate) (*app.ProjectDocument, error) {
	d, err := s.GetDocument(ctx, id)
	if err != nil {
		return nil, err
	}
	title := d.Title
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
		if title == "" {
			return nil, validation("title", "文档标题不能为空")
		}
	}
	content := d.Content
	if in.Content != nil {
		content = *in.Content
	}
	mime := d.MimeType
	if in.MimeType != nil && *in.MimeType != "" {
		mime = *in.MimeType
	}
	sourceURL := d.SourceURL
	if in.SourceURL != nil {
		sourceURL = emptyToNil(*in.SourceURL)
	}
	_, err = s.DB().ExecContext(ctx, `UPDATE project_documents SET title = ?, content = ?, mime_type = ?, source_url = ?, updated_at = ? WHERE id = ?`,
		title, content, mime, sourceURL, app.Now(), id)
	if err != nil {
		return nil, err
	}
	return s.GetDocument(ctx, id)
}

func (s *Service) DeleteDocument(ctx context.Context, id string) error {
	res, err := s.DB().ExecContext(ctx, `UPDATE project_documents SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, app.Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Decisions
// ---------------------------------------------------------------------------

type DecisionInput struct {
	Title             string       `json:"title"`
	Content           string       `json:"content"`
	Status            string       `json:"status"`
	SourceKnowledgeID string       `json:"source_knowledge_id"`
	DecidedAt         string       `json:"decided_at"`
	Metadata          RawJSONInput `json:"metadata"`
}

func validDecisionStatus(s string) bool {
	switch s {
	case "proposed", "accepted", "rejected", "superseded":
		return true
	}
	return false
}

func (s *Service) ListDecisions(ctx context.Context, projectID, status string) ([]app.ProjectDecision, error) {
	rows := []app.ProjectDecision{}
	query := `SELECT * FROM project_decisions WHERE project_id = ? AND deleted_at IS NULL`
	args := []any{projectID}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY CASE status WHEN 'accepted' THEN 0 WHEN 'proposed' THEN 1 WHEN 'superseded' THEN 2 ELSE 3 END, updated_at DESC`
	err := s.DB().SelectContext(ctx, &rows, query, args...)
	return rows, err
}

func (s *Service) GetDecision(ctx context.Context, id string) (*app.ProjectDecision, error) {
	var d app.ProjectDecision
	if err := s.DB().GetContext(ctx, &d, `SELECT * FROM project_decisions WHERE id = ? AND deleted_at IS NULL`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &d, nil
}

func (s *Service) CreateDecision(ctx context.Context, projectID string, in DecisionInput) (*app.ProjectDecision, error) {
	if strings.TrimSpace(in.Title) == "" {
		return nil, validation("title", "决策标题不能为空")
	}
	status := in.Status
	if status == "" {
		status = "accepted"
	}
	if !validDecisionStatus(status) {
		return nil, validation("status", "无效的决策状态")
	}
	id := app.NewID("dec")
	now := app.Now()
	decidedAt := emptyToNil(in.DecidedAt)
	if decidedAt == nil && status == "accepted" {
		d := now
		decidedAt = &d
	}
	_, err := s.DB().ExecContext(ctx, `INSERT INTO project_decisions
		(id, project_id, title, content, status, source_knowledge_id, decided_at, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, projectID, strings.TrimSpace(in.Title), in.Content, status, emptyToNil(in.SourceKnowledgeID), decidedAt, in.Metadata.orEmpty(), now, now)
	if err != nil {
		return nil, err
	}
	return s.GetDecision(ctx, id)
}

type DecisionUpdate struct {
	Title     *string `json:"title"`
	Content   *string `json:"content"`
	Status    *string `json:"status"`
	DecidedAt *string `json:"decided_at"`
}

func (s *Service) UpdateDecision(ctx context.Context, id string, in DecisionUpdate) (*app.ProjectDecision, error) {
	d, err := s.GetDecision(ctx, id)
	if err != nil {
		return nil, err
	}
	title := d.Title
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
		if title == "" {
			return nil, validation("title", "决策标题不能为空")
		}
	}
	content := d.Content
	if in.Content != nil {
		content = *in.Content
	}
	status := d.Status
	if in.Status != nil {
		status = *in.Status
		if !validDecisionStatus(status) {
			return nil, validation("status", "无效的决策状态")
		}
	}
	decidedAt := d.DecidedAt
	if in.DecidedAt != nil {
		decidedAt = emptyToNil(*in.DecidedAt)
	}
	_, err = s.DB().ExecContext(ctx, `UPDATE project_decisions SET title = ?, content = ?, status = ?, decided_at = ?, updated_at = ? WHERE id = ?`,
		title, content, status, decidedAt, app.Now(), id)
	if err != nil {
		return nil, err
	}
	return s.GetDecision(ctx, id)
}

func (s *Service) DeleteDecision(ctx context.Context, id string) error {
	res, err := s.DB().ExecContext(ctx, `UPDATE project_decisions SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, app.Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Tasks
// ---------------------------------------------------------------------------

type TaskInput struct {
	Title             string       `json:"title"`
	Description       string       `json:"description"`
	Status            string       `json:"status"`
	Priority          string       `json:"priority"`
	SourceKnowledgeID string       `json:"source_knowledge_id"`
	Metadata          RawJSONInput `json:"metadata"`
}

type TaskUpdate struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
	Priority    *string `json:"priority"`
}

func validTaskStatus(s string) bool {
	switch s {
	case "todo", "in_progress", "blocked", "done", "cancelled":
		return true
	}
	return false
}

func validPriority(s string) bool {
	switch s {
	case "low", "medium", "high", "urgent":
		return true
	}
	return false
}

func (s *Service) ListTasks(ctx context.Context, projectID, status string) ([]app.ProjectTask, error) {
	rows := []app.ProjectTask{}
	query := `SELECT * FROM project_tasks WHERE project_id = ? AND deleted_at IS NULL`
	args := []any{projectID}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY CASE status WHEN 'in_progress' THEN 0 WHEN 'blocked' THEN 1 WHEN 'todo' THEN 2 WHEN 'done' THEN 3 ELSE 4 END,
		CASE priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END, updated_at DESC`
	err := s.DB().SelectContext(ctx, &rows, query, args...)
	return rows, err
}

func (s *Service) GetTask(ctx context.Context, id string) (*app.ProjectTask, error) {
	var t app.ProjectTask
	if err := s.DB().GetContext(ctx, &t, `SELECT * FROM project_tasks WHERE id = ? AND deleted_at IS NULL`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

func (s *Service) CreateTask(ctx context.Context, projectID string, in TaskInput) (*app.ProjectTask, error) {
	if strings.TrimSpace(in.Title) == "" {
		return nil, validation("title", "任务标题不能为空")
	}
	status := in.Status
	if status == "" {
		status = "todo"
	}
	if !validTaskStatus(status) {
		return nil, validation("status", "无效的任务状态")
	}
	priority := in.Priority
	if priority == "" {
		priority = "medium"
	}
	if !validPriority(priority) {
		return nil, validation("priority", "无效的优先级")
	}
	id := app.NewID("task")
	now := app.Now()
	var completed *string
	if status == "done" || status == "cancelled" {
		c := now
		completed = &c
	}
	_, err := s.DB().ExecContext(ctx, `INSERT INTO project_tasks
		(id, project_id, title, description, status, priority, source_knowledge_id, metadata, created_at, updated_at, completed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, projectID, strings.TrimSpace(in.Title), in.Description, status, priority, emptyToNil(in.SourceKnowledgeID), in.Metadata.orEmpty(), now, now, completed)
	if err != nil {
		return nil, err
	}
	return s.GetTask(ctx, id)
}

func (s *Service) UpdateTask(ctx context.Context, id string, in TaskUpdate) (*app.ProjectTask, error) {
	t, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	title := t.Title
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
		if title == "" {
			return nil, validation("title", "任务标题不能为空")
		}
	}
	desc := t.Description
	if in.Description != nil {
		desc = *in.Description
	}
	status := t.Status
	if in.Status != nil {
		status = *in.Status
		if !validTaskStatus(status) {
			return nil, validation("status", "无效的任务状态")
		}
	}
	priority := t.Priority
	if in.Priority != nil {
		priority = *in.Priority
		if !validPriority(priority) {
			return nil, validation("priority", "无效的优先级")
		}
	}
	completed := t.CompletedAt
	if status == "done" || status == "cancelled" {
		if completed == nil {
			now := app.Now()
			completed = &now
		}
	} else {
		completed = nil
	}
	_, err = s.DB().ExecContext(ctx, `UPDATE project_tasks SET title = ?, description = ?, status = ?, priority = ?, completed_at = ?, updated_at = ? WHERE id = ?`,
		title, desc, status, priority, completed, app.Now(), id)
	if err != nil {
		return nil, err
	}
	return s.GetTask(ctx, id)
}

func (s *Service) DeleteTask(ctx context.Context, id string) error {
	res, err := s.DB().ExecContext(ctx, `UPDATE project_tasks SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, app.Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
