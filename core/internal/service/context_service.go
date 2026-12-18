package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"aimemory/internal/app"
	"aimemory/internal/contextbuild"
)

func (s *Service) AssembleContext(ctx context.Context, in contextbuild.Input) (*contextbuild.Result, error) {
	if strings.TrimSpace(in.ProjectID) == "" {
		return nil, validation("project_id", "project_id 不能为空")
	}
	res, err := contextbuild.Assemble(ctx, s.DB(), in)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, validation("project_id", "项目不存在")
		}
		return nil, err
	}
	return res, nil
}

type SnapshotCreateInput struct {
	ProjectID       string                `json:"project_id"`
	Title           string                `json:"title"`
	Task            string                `json:"task"`
	Include         []string              `json:"include"`
	Exclude         []string              `json:"exclude"`
	MaxTokens       int                   `json:"max_tokens"`
	ContentMarkdown string                `json:"content_markdown"`
	Context         map[string]string     `json:"context"`
	Sources         []contextbuild.Source `json:"sources"`
	TokenEstimate   int                   `json:"token_estimate"`
}

func (s *Service) SaveSnapshot(ctx context.Context, in SnapshotCreateInput) (*app.ContextSnapshot, error) {
	if strings.TrimSpace(in.ProjectID) == "" {
		return nil, validation("project_id", "项目不能为空")
	}
	if _, err := s.GetProject(ctx, in.ProjectID); err != nil {
		return nil, validation("project_id", "项目不存在")
	}
	content := in.ContentMarkdown
	contextMap := in.Context
	sources := in.Sources
	tokenEstimate := in.TokenEstimate
	include := in.Include
	exclude := in.Exclude
	maxTokens := in.MaxTokens
	if maxTokens <= 0 {
		maxTokens = contextbuild.DefaultMaxTokens
	}
	if strings.TrimSpace(content) == "" {
		res, err := s.AssembleContext(ctx, contextbuild.Input{
			ProjectID: in.ProjectID, Task: in.Task, Include: in.Include, Exclude: in.Exclude, MaxTokens: maxTokens,
		})
		if err != nil {
			return nil, err
		}
		content = res.Markdown
		contextMap = res.Context
		sources = res.Sources
		tokenEstimate = res.TokenEstimate
		include = res.Include
		exclude = res.Exclude
	}
	if tokenEstimate <= 0 {
		tokenEstimate = contextbuild.EstimateTokens(content)
	}
	if contextMap == nil {
		contextMap = map[string]string{"manual": content}
	}
	if sources == nil {
		sources = []contextbuild.Source{}
	}
	if include == nil {
		include = []string{}
	}
	if exclude == nil {
		exclude = []string{}
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		task := strings.TrimSpace(in.Task)
		if task != "" {
			runes := []rune(task)
			if len(runes) > 40 {
				task = string(runes[:40]) + "…"
			}
			title = "上下文 · " + task
		} else {
			title = "上下文快照"
		}
	}
	now := app.Now()
	id := app.NewID("ctx")
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO context_snapshots
		(id, project_id, title, task, "include", "exclude", max_tokens, context, sources, token_estimate, content_markdown, version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		id, in.ProjectID, title, in.Task, app.JSONOf(include), app.JSONOf(exclude), maxTokens,
		app.JSONOf(contextMap), app.JSONOf(sources), tokenEstimate, content, now, now)
	if err != nil {
		return nil, err
	}
	for _, src := range sources {
		sourceID := src.ID
		if src.Type == "conversation" && sourceID == "" {
			sourceID = src.ConversationID
		}
		if sourceID == "" {
			sourceID = "project:" + in.ProjectID
		}
		meta := app.JSONOf(src)
		if _, err := tx.ExecContext(ctx, `INSERT INTO context_sources(id, snapshot_id, source_type, source_id, metadata, created_at)
			VALUES (?, ?, ?, ?, ?, ?)`, app.NewID("csrc"), id, src.Type, sourceID, meta, now); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetSnapshot(ctx, id)
}

func (s *Service) ListSnapshots(ctx context.Context, projectID string) ([]app.ContextSnapshot, error) {
	rows := []app.ContextSnapshot{}
	query := `SELECT * FROM context_snapshots WHERE deleted_at IS NULL`
	args := []any{}
	if projectID != "" {
		query += ` AND project_id = ?`
		args = append(args, projectID)
	}
	query += ` ORDER BY updated_at DESC`
	if err := s.DB().SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Service) ListSnapshotSummaries(ctx context.Context, projectID string) ([]app.ContextSnapshot, error) {
	rows := []app.ContextSnapshot{}
	query := `SELECT id, project_id, title, task, include, exclude, max_tokens, sources,
		token_estimate, version, created_at, updated_at, deleted_at
		FROM context_snapshots WHERE deleted_at IS NULL`
	args := []any{}
	if projectID != "" {
		query += ` AND project_id = ?`
		args = append(args, projectID)
	}
	query += ` ORDER BY updated_at DESC`
	if err := s.DB().SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Service) GetSnapshot(ctx context.Context, id string) (*app.ContextSnapshot, error) {
	var snap app.ContextSnapshot
	if err := s.DB().GetContext(ctx, &snap, `SELECT * FROM context_snapshots WHERE id = ? AND deleted_at IS NULL`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &snap, nil
}

type SnapshotUpdate struct {
	Title           *string            `json:"title"`
	ContentMarkdown *string            `json:"content_markdown"`
	Context         *map[string]string `json:"context"`
}

func (s *Service) UpdateSnapshot(ctx context.Context, id string, in SnapshotUpdate) (*app.ContextSnapshot, error) {
	snap, err := s.GetSnapshot(ctx, id)
	if err != nil {
		return nil, err
	}
	title := snap.Title
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
		if title == "" {
			return nil, validation("title", "快照标题不能为空")
		}
	}
	content := snap.ContentMarkdown
	if in.ContentMarkdown != nil {
		content = *in.ContentMarkdown
	}
	contextMap := snap.Context
	tokenEstimate := snap.TokenEstimate
	if in.Context != nil {
		contextMap = app.JSONOf(*in.Context)
	}
	if in.ContentMarkdown != nil {
		tokenEstimate = contextbuild.EstimateTokens(content)
		if in.Context == nil {
			// A manual edit replaces the section view with the edited text.
			contextMap = app.JSONOf(map[string]string{"manual_edit": content})
		}
	}
	if strings.TrimSpace(content) == "" {
		return nil, validation("content_markdown", "快照内容不能为空")
	}
	_, err = s.DB().ExecContext(ctx, `UPDATE context_snapshots SET title = ?, content_markdown = ?, context = ?, token_estimate = ?, version = version + 1, updated_at = ? WHERE id = ?`,
		title, content, contextMap, tokenEstimate, app.Now(), id)
	if err != nil {
		return nil, err
	}
	return s.GetSnapshot(ctx, id)
}

func (s *Service) DeleteSnapshot(ctx context.Context, id string) error {
	if _, err := s.GetSnapshot(ctx, id); err != nil {
		return err
	}
	_, err := s.DB().ExecContext(ctx, `UPDATE context_snapshots SET deleted_at = ?, updated_at = ? WHERE id = ?`, app.Now(), app.Now(), id)
	return err
}

func (s *Service) SnapshotSources(ctx context.Context, snapshotID string) ([]app.ContextSource, error) {
	rows := []app.ContextSource{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM context_sources WHERE snapshot_id = ? ORDER BY created_at ASC`, snapshotID)
	return rows, err
}
