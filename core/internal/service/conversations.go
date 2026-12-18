package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"aimemory/internal/app"
	"aimemory/internal/importer"
)

type ConversationFilter struct {
	ProjectID       string
	Origin          string
	Search          string
	Status          string
	Limit           int
	Offset          int
	Order           string
	AllowedProjects []string
}

type SearchResult struct {
	MessageID         string  `db:"message_id" json:"message_id"`
	ConversationID    string  `db:"conversation_id" json:"conversation_id"`
	ConversationTitle string  `db:"conversation_title" json:"conversation_title"`
	ProjectID         *string `db:"project_id" json:"project_id"`
	Role              string  `db:"role" json:"role"`
	Channel           string  `db:"channel" json:"channel"`
	Sequence          int     `db:"sequence" json:"sequence"`
	Snippet           string  `db:"-" json:"snippet"`
	Content           string  `db:"content" json:"content"`
	CreatedAt         string  `db:"created_at" json:"created_at"`
}

func (s *Service) ListConversations(ctx context.Context, f ConversationFilter) ([]app.Conversation, int, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	where := []string{"c.deleted_at IS NULL"}
	args := []any{}
	if f.ProjectID != "" {
		where = append(where, "c.project_id = ?")
		args = append(args, f.ProjectID)
	}
	if f.Status != "" {
		where = append(where, "c.status = ?")
		args = append(args, f.Status)
	}
	switch f.Origin {
	case "model_proxy":
		where = append(where, "json_extract(c.metadata, '$.origin') = 'model_proxy'")
	case "standard":
		where = append(where, "COALESCE(json_extract(c.metadata, '$.origin'), '') <> 'model_proxy'")
	}
	if f.Search != "" {
		where = append(where, "(c.title LIKE ? OR c.id IN (SELECT conversation_id FROM messages_fts WHERE content LIKE ?))")
		like := "%" + f.Search + "%"
		args = append(args, like, like)
	}
	if len(f.AllowedProjects) > 0 {
		where = append(where, "c.project_id IN ("+placeholders(len(f.AllowedProjects))+")")
		for _, id := range f.AllowedProjects {
			args = append(args, id)
		}
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.DB().GetContext(ctx, &total, "SELECT COUNT(*) FROM conversations c WHERE "+whereSQL, args...); err != nil {
		return nil, 0, err
	}
	query := `SELECT c.*,
		(SELECT COUNT(*) FROM messages m WHERE m.conversation_id = c.id AND m.deleted_at IS NULL) AS message_count,
		(SELECT COUNT(*) FROM model_runs r WHERE r.conversation_id = c.id AND r.deleted_at IS NULL) AS run_count,
		COALESCE((SELECT p.name FROM projects p WHERE p.id = c.project_id), '') AS project_name
		FROM conversations c WHERE ` + whereSQL + ` ORDER BY c.updated_at ` + sortDirection(f.Order) + ` LIMIT ? OFFSET ?`
	args = append(args, f.Limit, f.Offset)
	rows := []app.Conversation{}
	if err := s.DB().SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *Service) GetConversation(ctx context.Context, id string) (*app.Conversation, error) {
	var c app.Conversation
	err := s.DB().GetContext(ctx, &c, `SELECT c.*,
		(SELECT COUNT(*) FROM messages m WHERE m.conversation_id = c.id AND m.deleted_at IS NULL) AS message_count,
		(SELECT COUNT(*) FROM model_runs r WHERE r.conversation_id = c.id AND r.deleted_at IS NULL) AS run_count,
		COALESCE((SELECT p.name FROM projects p WHERE p.id = c.project_id), '') AS project_name
		FROM conversations c WHERE c.id = ? AND c.deleted_at IS NULL`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

type ConversationInput struct {
	ProjectID      string       `json:"project_id"`
	Title          string       `json:"title"`
	Status         string       `json:"status"`
	Tags           []string     `json:"tags"`
	SourceProvider string       `json:"source_provider"`
	SourceProtocol string       `json:"source_protocol"`
	SourceModel    string       `json:"source_model"`
	Metadata       RawJSONInput `json:"metadata"`
}

func (s *Service) CreateConversation(ctx context.Context, in ConversationInput) (*app.Conversation, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "新对话"
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if in.Status != "active" && in.Status != "archived" {
		return nil, validation("status", "无效的对话状态")
	}
	projectID := emptyToNil(in.ProjectID)
	if projectID != nil {
		if _, err := s.GetProject(ctx, *projectID); err != nil {
			return nil, validation("project_id", "项目不存在")
		}
	}
	id := app.NewID("conv")
	now := app.Now()
	if in.Tags == nil {
		in.Tags = []string{}
	}
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO conversations
		(id, project_id, title, source_provider, source_protocol, source_model, status, tags, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, projectID, title, emptyToNil(in.SourceProvider), emptyToNil(in.SourceProtocol), emptyToNil(in.SourceModel),
		in.Status, app.JSONOf(in.Tags), in.Metadata.orEmpty(), now, now); err != nil {
		return nil, err
	}
	for _, tag := range in.Tags {
		if strings.TrimSpace(tag) == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO conversation_tags(conversation_id, tag, created_at) VALUES (?, ?, ?)`, id, strings.TrimSpace(tag), now); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetConversation(ctx, id)
}

type ConversationUpdate struct {
	Title     *string       `json:"title"`
	ProjectID *string       `json:"project_id"`
	Status    *string       `json:"status"`
	Tags      *[]string     `json:"tags"`
	Metadata  *RawJSONInput `json:"metadata"`
}

func (s *Service) UpdateConversation(ctx context.Context, id string, in ConversationUpdate) (*app.Conversation, error) {
	c, err := s.GetConversation(ctx, id)
	if err != nil {
		return nil, err
	}
	title := c.Title
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
		if title == "" {
			return nil, validation("title", "对话标题不能为空")
		}
	}
	projectID := c.ProjectID
	if in.ProjectID != nil {
		pid := emptyToNil(*in.ProjectID)
		if pid != nil {
			if _, err := s.GetProject(ctx, *pid); err != nil {
				return nil, validation("project_id", "项目不存在")
			}
		}
		projectID = pid
	}
	status := c.Status
	if in.Status != nil {
		status = *in.Status
		if status != "active" && status != "archived" {
			return nil, validation("status", "无效的对话状态")
		}
	}
	tags := c.Tags
	if in.Tags != nil {
		tags = app.JSONOf(*in.Tags)
	}
	metadata := c.Metadata
	if in.Metadata != nil {
		metadata = in.Metadata.orEmpty()
	}
	now := app.Now()
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE conversations SET title = ?, project_id = ?, status = ?, tags = ?, metadata = ?, updated_at = ? WHERE id = ?`,
		title, projectID, status, tags, metadata, now, id); err != nil {
		return nil, err
	}
	if in.Tags != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM conversation_tags WHERE conversation_id = ?`, id); err != nil {
			return nil, err
		}
		for _, tag := range *in.Tags {
			if strings.TrimSpace(tag) == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO conversation_tags(conversation_id, tag, created_at) VALUES (?, ?, ?)`, id, strings.TrimSpace(tag), now); err != nil {
				return nil, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetConversation(ctx, id)
}

func (s *Service) DeleteConversation(ctx context.Context, id string) error {
	if _, err := s.GetConversation(ctx, id); err != nil {
		return err
	}
	now := app.Now()
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE conversations SET deleted_at = ?, updated_at = ? WHERE id = ?`, now, now, id); err != nil {
		return err
	}
	for _, table := range []string{"messages", "model_runs"} {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET deleted_at = ? WHERE conversation_id = ? AND deleted_at IS NULL`, table), now, id); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM messages_fts WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) ListMessages(ctx context.Context, conversationID string) ([]app.Message, error) {
	rows := []app.Message{}
	if err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM messages WHERE conversation_id = ? AND deleted_at IS NULL ORDER BY sequence ASC, created_at ASC`, conversationID); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return rows, nil
	}
	parts := []app.MessagePart{}
	if err := s.DB().SelectContext(ctx, &parts, `SELECT mp.* FROM message_parts mp
		JOIN messages m ON m.id = mp.message_id
		WHERE m.conversation_id = ? AND m.deleted_at IS NULL ORDER BY mp.sequence ASC`, conversationID); err != nil {
		return nil, err
	}
	byMessage := make(map[string][]app.MessagePart)
	for _, p := range parts {
		byMessage[p.MessageID] = append(byMessage[p.MessageID], p)
	}
	for i := range rows {
		rows[i].Content = byMessage[rows[i].ID]
		if rows[i].Content == nil {
			rows[i].Content = []app.MessagePart{}
		}
	}
	return rows, nil
}

func (s *Service) ListMessagesPage(ctx context.Context, conversationID string, limit, offset int, order string) ([]app.Message, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var total int
	if err := s.DB().GetContext(ctx, &total, `SELECT COUNT(*) FROM messages WHERE conversation_id = ? AND deleted_at IS NULL`, conversationID); err != nil {
		return nil, 0, err
	}
	direction := sortDirection(order)
	rows := []app.Message{}
	if err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM messages WHERE conversation_id = ? AND deleted_at IS NULL
		ORDER BY sequence `+direction+`, created_at `+direction+` LIMIT ? OFFSET ?`, conversationID, limit, offset); err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return rows, total, nil
	}
	args := []any{conversationID}
	for i := range rows {
		args = append(args, rows[i].ID)
	}
	parts := []app.MessagePart{}
	if err := s.DB().SelectContext(ctx, &parts, `SELECT mp.* FROM message_parts mp
		JOIN messages m ON m.id = mp.message_id
		WHERE m.conversation_id = ? AND m.deleted_at IS NULL AND m.id IN (`+placeholders(len(rows))+`)
		ORDER BY mp.sequence ASC`, args...); err != nil {
		return nil, 0, err
	}
	byMessage := make(map[string][]app.MessagePart)
	for _, part := range parts {
		byMessage[part.MessageID] = append(byMessage[part.MessageID], part)
	}
	for i := range rows {
		rows[i].Content = byMessage[rows[i].ID]
		if rows[i].Content == nil {
			rows[i].Content = []app.MessagePart{}
		}
	}
	return rows, total, nil
}

func (s *Service) GetMessage(ctx context.Context, id string) (*app.Message, error) {
	var m app.Message
	if err := s.DB().GetContext(ctx, &m, `SELECT * FROM messages WHERE id = ? AND deleted_at IS NULL`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	parts := []app.MessagePart{}
	if err := s.DB().SelectContext(ctx, &parts, `SELECT * FROM message_parts WHERE message_id = ? ORDER BY sequence ASC`, id); err != nil {
		return nil, err
	}
	m.Content = parts
	return &m, nil
}

// AddMessage appends a canonical message to an existing conversation. It is
// used by manual conversation editing and by the native API. The caller must
// provide a project_id matching the conversation's project so an agent cannot
// silently append content to a conversation from another project. Imported
// provider conversations use ImportConversation instead.
type MessagePartInput struct {
	Type         string       `json:"type"`
	Text         string       `json:"text"`
	MimeType     string       `json:"mime_type"`
	AttachmentID string       `json:"attachment_id"`
	ProviderType string       `json:"provider_type"`
	RawPayload   RawJSONInput `json:"raw_payload"`
	Metadata     RawJSONInput `json:"metadata"`
}

type MessageInput struct {
	ProjectID       string             `json:"project_id"`
	ConversationID  string             `json:"conversation_id"`
	Role            string             `json:"role"`
	Channel         string             `json:"channel"`
	Visibility      string             `json:"visibility"`
	ParentMessageID string             `json:"parent_message_id"`
	Content         []MessagePartInput `json:"content"`
	RawPayload      RawJSONInput       `json:"raw_payload"`
	Metadata        RawJSONInput       `json:"metadata"`
	Source          RawJSONInput       `json:"source"`
}

func (s *Service) AddMessage(ctx context.Context, in MessageInput) (*app.Message, error) {
	conv, err := s.GetConversation(ctx, in.ConversationID)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(in.ProjectID)
	if projectID == "" {
		return nil, validation("project_id", "追加对话内容必须提供 project_id")
	}
	if conv.ProjectID == nil || strings.TrimSpace(*conv.ProjectID) == "" {
		return nil, validation("project_id", "该对话尚未关联项目，请先为对话指定项目")
	}
	if strings.TrimSpace(*conv.ProjectID) != projectID {
		return nil, validation("project_id", "project_id 与对话所属项目不一致")
	}
	role := in.Role
	if !s.RoleExists(ctx, role) {
		return nil, validation("role", "无效的消息角色")
	}
	channel := in.Channel
	if channel == "" {
		channel = "final"
	}
	if !s.ChannelExists(ctx, channel) {
		return nil, validation("channel", "无效的通道")
	}
	visibility := in.Visibility
	if visibility == "" {
		visibility = "normal"
	}
	if in.Content == nil {
		in.Content = []MessagePartInput{}
	}
	if len(in.Content) == 0 {
		return nil, validation("content", "消息至少需要一个内容块")
	}
	var maxSeq sql.NullInt64
	if err := s.DB().GetContext(ctx, &maxSeq, `SELECT MAX(sequence) FROM messages WHERE conversation_id = ?`, in.ConversationID); err != nil {
		return nil, err
	}
	seq := 1
	if maxSeq.Valid {
		seq = int(maxSeq.Int64) + 1
	}
	now := app.Now()
	id := app.NewID("msg")
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO messages
		(id, conversation_id, parent_message_id, sequence, role, channel, source, visibility, raw_payload, metadata, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.ConversationID, emptyToNil(in.ParentMessageID), seq, role, channel,
		in.Source.orEmpty(), visibility, in.RawPayload.orEmpty(), in.Metadata.orEmpty(), now)
	if err != nil {
		return nil, err
	}
	var textContent strings.Builder
	for i, p := range in.Content {
		partID := app.NewID("part")
		typeName := p.Type
		if typeName == "" {
			typeName = "text"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO message_parts
			(id, message_id, sequence, type, text, mime_type, attachment_id, provider_type, raw_payload, metadata, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			partID, id, i, typeName, p.Text, emptyToNil(p.MimeType), emptyToNil(p.AttachmentID), emptyToNil(p.ProviderType),
			p.RawPayload.orEmpty(), p.Metadata.orEmpty(), now); err != nil {
			return nil, err
		}
		if indexablePart(typeName) {
			textContent.WriteString(p.Text)
			textContent.WriteString("\n")
		}
	}
	if err := indexMessage(ctx, tx, id, in.ConversationID, role, textContent.String()); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE conversations SET updated_at = ? WHERE id = ?`, now, in.ConversationID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetMessage(ctx, id)
}

func validChannel(c string) bool {
	switch c {
	case "analysis", "final", "commentary", "summary", "justify", "confidence", "complete", "notification", "delegate_summary", "juicepred", "custom":
		return true
	}
	return false
}

func indexablePart(t string) bool {
	switch t {
	case "text", "refusal", "json", "tool_result", "untrusted_text":
		return true
	}
	return false
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func indexMessage(ctx context.Context, db execer, messageID, conversationID, role, content string) error {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil
	}
	_, err := db.ExecContext(ctx, `INSERT INTO messages_fts(message_id, conversation_id, role, content) VALUES (?, ?, ?, ?)`,
		messageID, conversationID, role, content)
	return err
}

// Search performs FTS5 trigram full-text search. Queries shorter than three
// runes and queries that FTS cannot parse fall back to substring matching over
// the FTS content table, which still excludes restricted reasoning text.
func (s *Service) Search(ctx context.Context, q, projectID string, allowed []string, limit int) ([]SearchResult, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return []SearchResult{}, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	query := `SELECT m.id AS message_id, m.conversation_id AS conversation_id,
		COALESCE(c.title, '') AS conversation_title, c.project_id AS project_id,
		m.role AS role, m.channel AS channel, m.sequence AS sequence,
		messages_fts.content AS content, m.created_at AS created_at
		FROM messages_fts
		JOIN messages m ON m.id = messages_fts.message_id
		JOIN conversations c ON c.id = m.conversation_id
		WHERE m.deleted_at IS NULL AND c.deleted_at IS NULL`
	args := []any{}
	if projectID != "" {
		query += ` AND c.project_id = ?`
		args = append(args, projectID)
	}
	if len(allowed) > 0 {
		query += ` AND c.project_id IN (` + placeholders(len(allowed)) + `)`
		for _, id := range allowed {
			args = append(args, id)
		}
	}
	if utf8.RuneCountInString(q) >= 3 {
		fts := `"` + strings.ReplaceAll(q, `"`, `""`) + `"`
		rows, err := s.searchMessages(ctx, query+` AND messages_fts MATCH ? ORDER BY bm25(messages_fts) LIMIT ?`, append(append([]any{}, args...), fts, limit)...)
		if err == nil {
			for i := range rows {
				rows[i].Snippet = snippet(rows[i].Content, q, 160)
			}
			return rows, nil
		}
	}
	rows, err := s.searchMessages(ctx, query+` AND messages_fts.content LIKE ? ORDER BY m.created_at DESC LIMIT ?`, append(append([]any{}, args...), "%"+q+"%", limit)...)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Snippet = snippet(rows[i].Content, q, 160)
	}
	return rows, nil
}

func (s *Service) searchMessages(ctx context.Context, query string, args ...any) ([]SearchResult, error) {
	rows := []SearchResult{}
	if err := s.DB().SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

func snippet(content, q string, max int) string {
	content = strings.Join(strings.Fields(content), " ")
	runes := []rune(content)
	if len(runes) <= max {
		return content
	}
	lower := strings.ToLower(content)
	idx := strings.Index(lower, strings.ToLower(q))
	if idx < 0 {
		return string(runes[:max]) + "…"
	}
	start := idx - max/3
	if start < 0 {
		start = 0
	}
	// Byte offsets differ from rune offsets for non-ASCII text; convert using
	// a rune-based search to keep the snippet anchored near the match.
	qr := []rune(q)
	startRune := 0
	contentRunes := []rune(content)
	for i := 0; i+len(qr) <= len(contentRunes); i++ {
		if strings.EqualFold(string(contentRunes[i:i+len(qr)]), q) {
			startRune = i
			break
		}
	}
	startRune -= max / 3
	if startRune < 0 {
		startRune = 0
	}
	endRune := startRune + max
	if endRune > len(contentRunes) {
		endRune = len(contentRunes)
	}
	out := string(contentRunes[startRune:endRune])
	if startRune > 0 {
		out = "…" + out
	}
	if endRune < len(contentRunes) {
		out += "…"
	}
	return out
}

// ImportConversation normalizes a raw provider payload, creates a conversation,
// and stores messages, canonical items, runs, tools, reasoning, usage and raw
// files. All database work is transactional.
func (s *Service) ImportConversation(ctx context.Context, projectID, title, format string, data []byte) (*app.Conversation, *app.ModelRun, error) {
	return s.ImportConversationWithOptions(ctx, projectID, title, format, data, ImportConversationOptions{})
}

type ImportConversationOptions struct {
	Metadata map[string]any
	// DropAttachments omits inline media binaries from the stored record. The
	// upstream request has already been forwarded at this point, so this only
	// affects what is persisted locally.
	DropAttachments bool
}

func (s *Service) ImportConversationWithOptions(ctx context.Context, projectID, title, format string, data []byte, options ImportConversationOptions) (*app.Conversation, *app.ModelRun, error) {
	if _, err := s.GetProject(ctx, projectID); err != nil && projectID != "" {
		return nil, nil, validation("project_id", "项目不存在")
	}
	if options.DropAttachments {
		cleaned, changed, err := stripAttachmentData(data)
		if err != nil {
			return nil, nil, validation("data", err.Error())
		}
		if changed {
			data = cleaned
		}
	}
	norm, err := importer.Normalize(importer.Input{Title: title, Format: format, Data: data})
	if err != nil {
		return nil, nil, validation("data", err.Error())
	}
	now := app.Now()
	convID := app.NewID("conv")
	runID := app.NewID("run")
	if projectID == "" {
		projectID = ""
	}

	// Resolve a catalog model when possible; otherwise model_id stays empty and
	// the provider-returned model name remains in run metadata.
	var modelID *string
	if norm.ProviderID != "" && norm.ModelName != "" {
		var id string
		err := s.DB().GetContext(ctx, &id, `SELECT id FROM model_catalog WHERE provider_id = ? AND model_name = ? AND deleted_at IS NULL LIMIT 1`, norm.ProviderID, norm.ModelName)
		if err == nil && id != "" {
			modelID = &id
		}
	}

	// Attachments are written before the DB transaction; SQLite stores only
	// metadata and references while bytes live under the attachments tree.
	attachmentIDs := make([][]*string, len(norm.Messages))
	attachments := []app.Attachment{}
	for mi := range norm.Messages {
		attachmentIDs[mi] = make([]*string, len(norm.Messages[mi].Parts))
		if options.DropAttachments {
			continue
		}
		for pi := range norm.Messages[mi].Parts {
			p := &norm.Messages[mi].Parts[pi]
			if p.Inline == nil || len(p.Inline.Data) == 0 {
				continue
			}
			att, err := s.writeInlineAttachment(ctx, emptyToNil(projectID), &convID, nil, p.Inline)
			if err != nil {
				return nil, nil, err
			}
			attachments = append(attachments, *att)
			attachmentIDs[mi][pi] = &att.ID
			p.MimeType = att.MimeType
		}
	}

	warnings := app.JSONOf(norm.Warnings)
	rawReqPath, _ := s.Store.WriteRaw("requests", runID, norm.Request)
	rawRespPath, _ := s.Store.WriteRaw("responses", runID, norm.Response)
	runMetadata := map[string]any{
		"model_name": norm.ModelName, "provider_id": norm.ProviderID, "imported": true,
		"raw_request_file": rawReqPath, "raw_response_file": rawRespPath, "warnings": norm.Warnings,
	}
	convMeta := map[string]any{"imported": true, "format": norm.Protocol, "warnings": norm.Warnings}
	for key, value := range options.Metadata {
		if strings.TrimSpace(key) != "" {
			convMeta[key] = value
		}
	}

	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `INSERT INTO conversations
		(id, project_id, title, source_provider, source_protocol, source_model, status, tags, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 'active', '[]', ?, ?, ?)`,
		convID, emptyToNil(projectID), norm.Title, emptyToNil(norm.ProviderID), emptyToNil(norm.Protocol), emptyToNil(norm.ModelName),
		app.JSONOf(convMeta), now, now); err != nil {
		return nil, nil, err
	}

	normReqMessages := messagesForPhase(norm.Messages, "request")
	normRespMessages := messagesForPhase(norm.Messages, "response")
	normReq := map[string]any{
		"protocol": norm.Protocol, "provider_id": norm.ProviderID, "model": norm.ModelName,
		"reasoning_configuration": norm.ReasoningConfig, "messages": normReqMessages,
	}
	normResp := map[string]any{
		"status": norm.Status, "finish_reason": norm.FinishReason, "messages": normRespMessages,
		"usage": norm.Usage.Raw.JSON(), "warnings": norm.Warnings,
	}
	reasoningJSON := norm.ReasoningConfig.ToJSON()
	var totalTokens *int
	var inputTokens, outputTokens, reasoningTokens, cachedTokens = norm.Usage.InputTokens, norm.Usage.OutputTokens, norm.Usage.ReasoningTokens, norm.Usage.CachedTokens
	if norm.Usage.TotalTokens != nil {
		totalTokens = norm.Usage.TotalTokens
	}
	var finishReason *string
	finishReason = norm.FinishReason
	_, err = tx.ExecContext(ctx, `INSERT INTO model_runs
		(id, conversation_id, project_id, provider_id, model_id, protocol, profile_id,
		 request_payload, response_payload, normalized_request, normalized_response, reasoning_configuration,
		 status, input_tokens, output_tokens, reasoning_tokens, cached_tokens, total_tokens, latency_ms,
		 finish_reason, error, metadata, created_at, completed_at)
		VALUES (?, ?, ?, ?, ?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL)`,
		runID, convID, emptyToNil(projectID), emptyToNil(norm.ProviderID), modelID, norm.Protocol,
		norm.Request, norm.Response, app.JSONOf(normReq), app.JSONOf(normResp), reasoningJSON,
		norm.Status, inputTokens, outputTokens, reasoningTokens, cachedTokens, totalTokens, norm.LatencyMS,
		finishReason, emptyToNil(norm.Error), app.JSONOf(runMetadata), now)
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO model_requests
		(id, run_id, raw_payload, normalized_payload, transformed_payload, warnings, created_at)
		VALUES (?, ?, ?, ?, '{}', ?, ?)`,
		app.NewID("mreq"), runID, norm.Request, app.JSONOf(normReq), warnings, now); err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO model_responses
		(id, run_id, raw_payload, normalized_payload, transformed_payload, warnings, created_at)
		VALUES (?, ?, ?, ?, '{}', ?, ?)`,
		app.NewID("mresp"), runID, norm.Response, app.JSONOf(normResp), warnings, now); err != nil {
		return nil, nil, err
	}

	// Attachments metadata rows.
	for _, att := range attachments {
		if _, err := tx.ExecContext(ctx, `INSERT INTO attachments
			(id, project_id, conversation_id, message_id, filename, mime_type, kind, size_bytes, sha256, storage_path, metadata, created_at)
			VALUES (?, ?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, ?)`,
			att.ID, att.ProjectID, att.ConversationID, att.Filename, att.MimeType, att.Kind, att.SizeBytes,
			att.SHA256, att.StoragePath, att.Metadata, att.CreatedAt); err != nil {
			return nil, nil, err
		}
	}

	// Messages and content parts.
	messageIDs := make([]string, len(norm.Messages))
	for i, nm := range norm.Messages {
		msgID := app.NewID("msg")
		messageIDs[i] = msgID
		source := map[string]any{"provider": norm.ProviderID, "protocol": norm.Protocol, "model": norm.ModelName}
		toolCallIDs := nm.ToolCallIDs
		if toolCallIDs == nil {
			toolCallIDs = []string{}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO messages
			(id, conversation_id, run_id, parent_message_id, sequence, role, channel, tool_call_ids, source, visibility, raw_payload, metadata, created_at)
			VALUES (?, ?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			msgID, convID, runID, i+1, nm.Role, nm.Channel, app.JSONOf(toolCallIDs),
			app.JSONOf(source), nm.Visibility, nm.RawPayload, nm.Metadata, now); err != nil {
			return nil, nil, err
		}
		var searchText strings.Builder
		for pi, part := range nm.Parts {
			partID := app.NewID("part")
			var attachmentID *string
			if pi < len(attachmentIDs[i]) {
				attachmentID = attachmentIDs[i][pi]
			}
			mime := part.MimeType
			var mimePtr *string
			if mime != "" {
				mimePtr = &mime
			}
			providerType := part.ProviderType
			var providerPtr *string
			if providerType != "" {
				providerPtr = &providerType
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO message_parts
				(id, message_id, sequence, type, text, mime_type, attachment_id, provider_type, raw_payload, metadata, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				partID, msgID, pi, part.Type, part.Text, mimePtr, attachmentID, providerPtr, part.RawPayload, part.Metadata, now); err != nil {
				return nil, nil, err
			}
			if attachmentID != nil {
				if _, err := tx.ExecContext(ctx, `UPDATE attachments SET message_id = ? WHERE id = ?`, msgID, *attachmentID); err != nil {
					return nil, nil, err
				}
			}
			if indexablePart(part.Type) {
				searchText.WriteString(part.Text)
				searchText.WriteString("\n")
			}
		}
		if err := indexMessage(ctx, tx, msgID, convID, nm.Role, searchText.String()); err != nil {
			return nil, nil, err
		}
	}
	// Canonical items.
	for i, item := range norm.Items {
		if _, err := tx.ExecContext(ctx, `INSERT INTO canonical_items
			(id, conversation_id, run_id, sequence, item_type, payload, provider_type, raw_payload, metadata, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			app.NewID("item"), convID, runID, i, item.ItemType, item.Payload, emptyToNil(item.ProviderType), item.RawPayload, item.Metadata, now); err != nil {
			return nil, nil, err
		}
	}

	// Tool calls/results.
	resultByCall := map[string]importer.NormalizedToolResult{}
	for _, r := range norm.ToolResults {
		if _, exists := resultByCall[r.CallID]; !exists {
			resultByCall[r.CallID] = r
		}
	}
	toolCallIDByCall := map[string]string{}
	for _, tc := range norm.ToolCalls {
		status := "pending"
		if r, ok := resultByCall[tc.CallID]; ok {
			status = r.Status
		}
		callRowID := app.NewID("tc")
		toolCallIDByCall[tc.CallID] = callRowID
		var msgIDPtr *string
		if tc.MessageIdx >= 0 && tc.MessageIdx < len(messageIDs) {
			mid := messageIDs[tc.MessageIdx]
			msgIDPtr = &mid
		}
		meta := app.JSONOf(mergeJSON(tc.Metadata.JSON(), map[string]any{"imported": true, "phase": tc.Phase}))
		if _, err := tx.ExecContext(ctx, `INSERT INTO tool_calls
			(id, conversation_id, run_id, message_id, call_id, tool_name, arguments, status, started_at, completed_at, metadata, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, NULL, ?, ?, ?)`,
			callRowID, convID, runID, msgIDPtr, tc.CallID, tc.ToolName, tc.Arguments, status, meta, now, now); err != nil {
			return nil, nil, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tool_execution_logs(id, tool_call_id, event, detail, created_at) VALUES (?, ?, ?, ?, ?)`,
			app.NewID("tlog"), callRowID, "imported_call", app.JSONOf(map[string]any{"phase": tc.Phase, "call_id": tc.CallID}), now); err != nil {
			return nil, nil, err
		}
	}
	for _, tr := range norm.ToolResults {
		toolCallID := toolCallIDByCall[tr.CallID]
		meta := app.JSONOf(mergeJSON(tr.Metadata.JSON(), map[string]any{"imported": true, "phase": tr.Phase}))
		if _, err := tx.ExecContext(ctx, `INSERT INTO tool_results
			(id, tool_call_id, call_id, status, output, error, metadata, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			app.NewID("tr"), toolCallID, tr.CallID, tr.Status, tr.Output, emptyToNil(tr.Error), meta, now); err != nil {
			return nil, nil, err
		}
		if toolCallID != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO tool_execution_logs(id, tool_call_id, event, detail, created_at) VALUES (?, ?, ?, ?, ?)`,
				app.NewID("tlog"), toolCallID, "imported_result", app.JSONOf(map[string]any{"status": tr.Status}), now); err != nil {
				return nil, nil, err
			}
		}
	}

	// Reasoning records (provider-returned only; nothing is generated).
	for _, rr := range norm.ReasoningRecords {
		var msgIDPtr *string
		if rr.MessageIdx >= 0 && rr.MessageIdx < len(messageIDs) {
			mid := messageIDs[rr.MessageIdx]
			msgIDPtr = &mid
		}
		meta := app.JSONOf(mergeJSON(rr.Metadata.JSON(), map[string]any{"imported": true, "phase": rr.Phase}))
		if _, err := tx.ExecContext(ctx, `INSERT INTO reasoning_records
			(id, run_id, message_id, kind, content, raw_payload, metadata, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			app.NewID("rsn"), runID, msgIDPtr, rr.Kind, rr.Content, rr.RawPayload, meta, now); err != nil {
			return nil, nil, err
		}
	}

	if len(norm.StreamEvents) > 0 {
		for i, ev := range norm.StreamEvents {
			if _, err := tx.ExecContext(ctx, `INSERT INTO stream_events
				(id, run_id, sequence, provider_event_type, canonical_event_type, payload, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`,
				app.NewID("evt"), runID, i, emptyToNil(ev.ProviderEventType), emptyToNil(ev.CanonicalEventType), ev.Payload, now); err != nil {
				return nil, nil, err
			}
		}
		if _, err := s.Store.WriteRaw("stream-events", runID, norm.StreamEvents); err != nil {
			return nil, nil, err
		}
	}
	if len(norm.Usage.Raw) > 0 && string(norm.Usage.Raw) != "null" && string(norm.Usage.Raw) != "{}" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO usage_records
			(id, run_id, input_tokens, output_tokens, reasoning_tokens, cached_tokens, total_tokens, raw_payload, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			app.NewID("use"), runID, inputTokens, outputTokens, reasoningTokens, cachedTokens, totalTokens, norm.Usage.Raw, now); err != nil {
			return nil, nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	if origin, _ := convMeta["origin"].(string); origin == "model_proxy" {
		s.afterModelProxyImport(ctx, convID)
	}
	conv, err := s.GetConversation(ctx, convID)
	if err != nil {
		return nil, nil, err
	}
	run, err := s.GetRun(ctx, runID)
	if err != nil {
		return nil, nil, err
	}
	_ = totalTokens
	return conv, run, nil
}

// messagesForPhase returns the canonical subset belonging to a request or
// response phase, used inside normalized_request / normalized_response.
func messagesForPhase(messages []importer.NormalizedMessage, phase string) []map[string]any {
	out := []map[string]any{}
	for _, m := range messages {
		if m.Phase != phase {
			continue
		}
		parts := make([]map[string]any, 0, len(m.Parts))
		for _, p := range m.Parts {
			parts = append(parts, map[string]any{
				"type": p.Type, "text": p.Text, "mime_type": p.MimeType, "provider_type": p.ProviderType,
				"raw_payload": p.RawPayload.JSON(), "metadata": p.Metadata.JSON(),
			})
		}
		out = append(out, map[string]any{
			"role": m.Role, "channel": m.Channel, "visibility": m.Visibility,
			"content": parts, "raw_payload": m.RawPayload.JSON(), "metadata": m.Metadata.JSON(),
		})
	}
	return out
}

func mergeJSON(base, overlay map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(overlay))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range overlay {
		out[k] = v
	}
	return out
}

func mimeKind(mime string) (kind, dir, ext string) {
	mime = strings.ToLower(strings.TrimSpace(mime))
	parts := strings.SplitN(mime, ";", 2)
	mime = parts[0]
	ext = ".bin"
	switch mime {
	case "image/png":
		ext = ".png"
	case "image/jpeg", "image/jpg":
		ext = ".jpg"
	case "image/gif":
		ext = ".gif"
	case "image/webp":
		ext = ".webp"
	case "image/svg+xml":
		ext = ".svg"
	case "audio/mpeg", "audio/mp3":
		ext = ".mp3"
	case "audio/wav", "audio/x-wav":
		ext = ".wav"
	case "audio/ogg":
		ext = ".ogg"
	case "video/mp4":
		ext = ".mp4"
	case "video/webm":
		ext = ".webm"
	case "application/pdf":
		ext = ".pdf"
	case "text/plain":
		ext = ".txt"
	case "text/markdown":
		ext = ".md"
	case "application/json":
		ext = ".json"
	}
	if strings.HasPrefix(mime, "image/") {
		return "image", "images", ext
	}
	if strings.HasPrefix(mime, "audio/") {
		return "audio", "audio", ext
	}
	if strings.HasPrefix(mime, "video/") {
		return "video", "video", ext
	}
	return "document", "documents", ext
}

func sanitizeFilename(name string) string {
	name = strings.TrimSpace(filepath.Base(strings.ReplaceAll(name, "\\", "/")))
	if name == "" || name == "." || name == "/" {
		return "attachment"
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := b.String()
	if len(out) > 120 {
		out = out[:120]
	}
	return out
}

func (s *Service) writeInlineAttachment(ctx context.Context, projectID, conversationID *string, messageID *string, inline *importer.InlineData) (*app.Attachment, error) {
	mime := inline.MimeType
	if mime == "" {
		mime = "application/octet-stream"
	}
	kind, dir, ext := mimeKind(mime)
	if !strings.HasSuffix(strings.ToLower(inline.Filename), ext) {
		// Keep the original filename, but the stored filename uses the safe
		// extension inferred from MIME type.
	}
	id := app.NewID("att")
	filename := sanitizeFilename(inline.Filename)
	if filename == "attachment" {
		filename = kind + ext
	}
	storagePath := filepath.ToSlash(filepath.Join("attachments", dir, id+ext))
	abs := filepath.Join(s.Store.DataDir, filepath.FromSlash(storagePath))
	sum := sha256.Sum256(inline.Data)
	if err := os.WriteFile(abs, inline.Data, 0o644); err != nil {
		return nil, fmt.Errorf("write attachment: %w", err)
	}
	_ = ctx
	proj := projectID
	conv := conversationID
	return &app.Attachment{
		ID: id, ProjectID: proj, ConversationID: conv, MessageID: messageID, Filename: filename, MimeType: mime,
		Kind: kind, SizeBytes: int64(len(inline.Data)), SHA256: hex.EncodeToString(sum[:]), StoragePath: storagePath,
		Metadata: app.JSONOf(map[string]any{"source": "inline_import"}), CreatedAt: app.Now(),
	}, nil
}
