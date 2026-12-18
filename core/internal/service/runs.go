package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"aimemory/internal/app"
)

type RunFilter struct {
	ConversationID  string
	ProjectID       string
	Status          string
	Query           string
	Limit           int
	Offset          int
	Order           string
	AllowedProjects []string
}

func (s *Service) ListRuns(ctx context.Context, f RunFilter) ([]app.ModelRun, int, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	where := []string{"r.deleted_at IS NULL"}
	args := []any{}
	if f.ConversationID != "" {
		where = append(where, "r.conversation_id = ?")
		args = append(args, f.ConversationID)
	}
	if f.ProjectID != "" {
		where = append(where, "r.project_id = ?")
		args = append(args, f.ProjectID)
	}
	if f.Status != "" {
		where = append(where, "r.status = ?")
		args = append(args, f.Status)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + q + "%"
		where = append(where, `(r.id LIKE ? OR COALESCE(r.protocol, '') LIKE ? OR COALESCE(r.finish_reason, '') LIKE ?
			OR COALESCE((SELECT name FROM model_providers p WHERE p.id = r.provider_id), '') LIKE ?
			OR COALESCE((SELECT display_name FROM model_catalog m WHERE m.id = r.model_id), '') LIKE ?
			OR COALESCE((SELECT title FROM conversations c WHERE c.id = r.conversation_id), '') LIKE ?)`)
		args = append(args, like, like, like, like, like, like)
	}
	if len(f.AllowedProjects) > 0 {
		where = append(where, "r.project_id IN ("+placeholders(len(f.AllowedProjects))+")")
		for _, id := range f.AllowedProjects {
			args = append(args, id)
		}
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.DB().GetContext(ctx, &total, "SELECT COUNT(*) FROM model_runs r WHERE "+whereSQL, args...); err != nil {
		return nil, 0, err
	}
	rows := []app.ModelRun{}
	query := `SELECT r.* FROM model_runs r WHERE ` + whereSQL + ` ORDER BY r.created_at ` + sortDirection(f.Order) + ` LIMIT ? OFFSET ?`
	args = append(args, f.Limit, f.Offset)
	if err := s.DB().SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, 0, err
	}
	for i := range rows {
		s.fillRunNames(ctx, &rows[i])
	}
	return rows, total, nil
}

func (s *Service) fillRunNames(ctx context.Context, r *app.ModelRun) {
	if r.ProviderID != nil && *r.ProviderID != "" {
		var name string
		if err := s.DB().GetContext(ctx, &name, `SELECT name FROM model_providers WHERE id = ?`, *r.ProviderID); err == nil {
			r.ProviderName = name
		}
	}
	if r.ModelID != nil && *r.ModelID != "" {
		var name string
		if err := s.DB().GetContext(ctx, &name, `SELECT display_name FROM model_catalog WHERE id = ?`, *r.ModelID); err == nil {
			r.ModelName = name
		}
	}
	if r.ModelName == "" {
		if md := r.Metadata.JSON(); md != nil {
			if name, ok := md["model_name"].(string); ok {
				r.ModelName = name
			}
		}
	}
	if r.ConversationID != nil && *r.ConversationID != "" {
		var title string
		if err := s.DB().GetContext(ctx, &title, `SELECT title FROM conversations WHERE id = ?`, *r.ConversationID); err == nil {
			r.ConversationTitle = title
		}
	}
}

func (s *Service) GetRun(ctx context.Context, id string) (*app.ModelRun, error) {
	var r app.ModelRun
	if err := s.DB().GetContext(ctx, &r, `SELECT * FROM model_runs WHERE id = ? AND deleted_at IS NULL`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	s.fillRunNames(ctx, &r)
	return &r, nil
}

func (s *Service) RunEvents(ctx context.Context, runID string) ([]app.StreamEvent, error) {
	rows := []app.StreamEvent{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM stream_events WHERE run_id = ? ORDER BY sequence ASC`, runID)
	return rows, err
}

func (s *Service) RunEventsPage(ctx context.Context, runID string, limit, offset int) ([]app.StreamEvent, int, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var total int
	if err := s.DB().GetContext(ctx, &total, `SELECT COUNT(*) FROM stream_events WHERE run_id = ?`, runID); err != nil {
		return nil, 0, err
	}
	rows := []app.StreamEvent{}
	if err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM stream_events WHERE run_id = ? ORDER BY sequence ASC LIMIT ? OFFSET ?`, runID, limit, offset); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *Service) RunItems(ctx context.Context, runID string) ([]app.CanonicalItem, error) {
	rows := []app.CanonicalItem{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM canonical_items WHERE run_id = ? ORDER BY sequence ASC`, runID)
	return rows, err
}

func (s *Service) RunMessages(ctx context.Context, runID string) ([]app.Message, error) {
	rows := []app.Message{}
	if err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM messages WHERE run_id = ? AND deleted_at IS NULL ORDER BY sequence ASC`, runID); err != nil {
		return nil, err
	}
	for i := range rows {
		parts := []app.MessagePart{}
		if err := s.DB().SelectContext(ctx, &parts, `SELECT * FROM message_parts WHERE message_id = ? ORDER BY sequence ASC`, rows[i].ID); err != nil {
			return nil, err
		}
		rows[i].Content = parts
	}
	return rows, nil
}

func (s *Service) RunReasoning(ctx context.Context, runID string) ([]app.ReasoningRecord, error) {
	rows := []app.ReasoningRecord{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM reasoning_records WHERE run_id = ? ORDER BY created_at ASC`, runID)
	return rows, err
}

func (s *Service) RunUsage(ctx context.Context, runID string) ([]app.UsageRecord, error) {
	rows := []app.UsageRecord{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM usage_records WHERE run_id = ? ORDER BY created_at ASC`, runID)
	return rows, err
}

func (s *Service) RunRequest(ctx context.Context, runID string) (*app.ModelRequest, error) {
	var r app.ModelRequest
	if err := s.DB().GetContext(ctx, &r, `SELECT * FROM model_requests WHERE run_id = ? ORDER BY created_at DESC LIMIT 1`, runID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &r, nil
}

func (s *Service) RunResponse(ctx context.Context, runID string) (*app.ModelResponse, error) {
	var r app.ModelResponse
	if err := s.DB().GetContext(ctx, &r, `SELECT * FROM model_responses WHERE run_id = ? ORDER BY created_at DESC LIMIT 1`, runID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &r, nil
}

// ---------------------------------------------------------------------------
// Tool definitions and calls
// ---------------------------------------------------------------------------

type ToolDefinitionInput struct {
	ProjectID   string       `json:"project_id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	InputSchema RawJSONInput `json:"input_schema"`
	Version     int          `json:"version"`
	Enabled     *bool        `json:"enabled"`
	Metadata    RawJSONInput `json:"metadata"`
}

func (s *Service) ListToolDefinitions(ctx context.Context, projectID string) ([]app.ToolDefinition, error) {
	rows := []app.ToolDefinition{}
	query := `SELECT * FROM tool_definitions WHERE deleted_at IS NULL`
	args := []any{}
	if projectID != "" {
		query += ` AND (project_id = ? OR project_id IS NULL)`
		args = append(args, projectID)
	}
	query += ` ORDER BY CASE WHEN project_id IS NULL THEN 0 ELSE 1 END, name`
	if err := s.DB().SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	for i := range rows {
		md := rows[i].Metadata.JSON()
		if b, ok := md["builtin"].(bool); ok && b {
			rows[i].Source = "builtin"
		} else {
			rows[i].Source = "custom"
		}
	}
	return rows, nil
}

func (s *Service) GetToolDefinition(ctx context.Context, id string) (*app.ToolDefinition, error) {
	var t app.ToolDefinition
	if err := s.DB().GetContext(ctx, &t, `SELECT * FROM tool_definitions WHERE id = ? AND deleted_at IS NULL`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	md := t.Metadata.JSON()
	if b, ok := md["builtin"].(bool); ok && b {
		t.Source = "builtin"
	} else {
		t.Source = "custom"
	}
	return &t, nil
}

func (s *Service) CreateToolDefinition(ctx context.Context, in ToolDefinitionInput) (*app.ToolDefinition, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, validation("name", "工具名称不能为空")
	}
	if in.Version <= 0 {
		in.Version = 1
	}
	if in.ProjectID != "" {
		if _, err := s.GetProject(ctx, in.ProjectID); err != nil {
			return nil, validation("project_id", "项目不存在")
		}
	}
	if len(in.InputSchema.Value) == 0 {
		in.InputSchema.Value = []byte(`{"type":"object","properties":{}}`)
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	meta := in.Metadata.orEmpty()
	if md := meta.JSON(); md != nil {
		md["builtin"] = false
		meta = app.JSONOf(md)
	}
	now := app.Now()
	id := app.NewID("tool")
	_, err := s.DB().ExecContext(ctx, `INSERT INTO tool_definitions
		(id, project_id, name, description, input_schema, version, enabled, metadata, created_at, updated_at)
		VALUES (?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.ProjectID, name, in.Description, in.InputSchema.Value, in.Version, enabled, meta, now, now)
	if err != nil {
		return nil, err
	}
	return s.GetToolDefinition(ctx, id)
}

type ToolDefinitionUpdate struct {
	Name        *string       `json:"name"`
	Description *string       `json:"description"`
	InputSchema *RawJSONInput `json:"input_schema"`
	Version     *int          `json:"version"`
	Enabled     *bool         `json:"enabled"`
}

func (s *Service) UpdateToolDefinition(ctx context.Context, id string, in ToolDefinitionUpdate) (*app.ToolDefinition, error) {
	t, err := s.GetToolDefinition(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.Source == "builtin" {
		return nil, validation("id", "内置 MCP 工具定义不可修改")
	}
	name := t.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, validation("name", "工具名称不能为空")
		}
	}
	desc := t.Description
	if in.Description != nil {
		desc = *in.Description
	}
	schema := t.InputSchema
	if in.InputSchema != nil {
		schema = in.InputSchema.orEmpty()
	}
	version := t.Version
	if in.Version != nil && *in.Version > 0 {
		version = *in.Version
	}
	enabled := t.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	if _, err := s.DB().ExecContext(ctx, `UPDATE tool_definitions SET name = ?, description = ?, input_schema = ?, version = ?, enabled = ?, updated_at = ? WHERE id = ?`,
		name, desc, schema, version, enabled, app.Now(), id); err != nil {
		return nil, err
	}
	return s.GetToolDefinition(ctx, id)
}

func (s *Service) DeleteToolDefinition(ctx context.Context, id string) error {
	t, err := s.GetToolDefinition(ctx, id)
	if err != nil {
		return err
	}
	if t.Source == "builtin" {
		return validation("id", "内置 MCP 工具定义不可删除")
	}
	_, err = s.DB().ExecContext(ctx, `UPDATE tool_definitions SET deleted_at = ?, updated_at = ? WHERE id = ?`, app.Now(), app.Now(), id)
	return err
}

func (s *Service) ListToolCalls(ctx context.Context, runID, conversationID, status string, allowed []string) ([]app.ToolCall, error) {
	query := `SELECT tc.* FROM tool_calls tc
		LEFT JOIN conversations c ON c.id = tc.conversation_id
		WHERE 1 = 1`
	args := []any{}
	if runID != "" {
		query += ` AND tc.run_id = ?`
		args = append(args, runID)
	}
	if conversationID != "" {
		query += ` AND tc.conversation_id = ?`
		args = append(args, conversationID)
	}
	if status != "" {
		query += ` AND tc.status = ?`
		args = append(args, status)
	}
	if len(allowed) > 0 {
		query += ` AND c.project_id IN (` + placeholders(len(allowed)) + `)`
		for _, id := range allowed {
			args = append(args, id)
		}
	}
	query += ` ORDER BY tc.created_at DESC`
	rows := []app.ToolCall{}
	if err := s.DB().SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	for i := range rows {
		s.fillToolCall(ctx, &rows[i])
	}
	return rows, nil
}

func (s *Service) GetToolCall(ctx context.Context, id string) (*app.ToolCall, error) {
	var tc app.ToolCall
	if err := s.DB().GetContext(ctx, &tc, `SELECT * FROM tool_calls WHERE id = ?`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	s.fillToolCall(ctx, &tc)
	return &tc, nil
}

func (s *Service) fillToolCall(ctx context.Context, tc *app.ToolCall) {
	var result app.ToolResult
	if err := s.DB().GetContext(ctx, &result, `SELECT * FROM tool_results WHERE tool_call_id = ? OR (tool_call_id = '' AND call_id = ?) ORDER BY created_at DESC LIMIT 1`, tc.ID, tc.CallID); err == nil {
		tc.Result = &result
	}
	logs := []app.ToolExecutionLog{}
	if err := s.DB().SelectContext(ctx, &logs, `SELECT * FROM tool_execution_logs WHERE tool_call_id = ? ORDER BY created_at ASC`, tc.ID); err == nil {
		tc.Logs = logs
	}
}

func (s *Service) ListToolExecutionLogs(ctx context.Context, toolCallID string) ([]app.ToolExecutionLog, error) {
	rows := []app.ToolExecutionLog{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM tool_execution_logs WHERE tool_call_id = ? ORDER BY created_at ASC`, toolCallID)
	return rows, err
}
