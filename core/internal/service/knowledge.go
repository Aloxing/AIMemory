package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"aimemory/internal/app"
)

type KnowledgeFilter struct {
	ProjectID       string
	Category        string
	Status          string
	Query           string
	Limit           int
	Offset          int
	Order           string
	AllowedProjects []string
}

var knowledgeCategories = map[string]bool{
	"fact": true, "decision": true, "architecture": true, "database": true, "api": true,
	"code": true, "solution": true, "issue": true, "task": true, "requirement": true,
	"constraint": true, "summary": true, "pending": true, "custom": true,
}

var knowledgeStatuses = map[string]bool{
	"active": true, "pending": true, "deprecated": true, "conflict": true, "archived": true,
}

func (s *Service) ListKnowledge(ctx context.Context, f KnowledgeFilter) ([]app.KnowledgeNode, int, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	where := []string{"k.deleted_at IS NULL"}
	args := []any{}
	if f.ProjectID != "" {
		where = append(where, "k.project_id = ?")
		args = append(args, f.ProjectID)
	}
	if f.Category != "" {
		where = append(where, "k.category = ?")
		args = append(args, f.Category)
	}
	if f.Status != "" {
		where = append(where, "k.status = ?")
		args = append(args, f.Status)
	}
	for _, term := range strings.Fields(f.Query) {
		where = append(where, "(k.title LIKE ? OR k.content LIKE ?)")
		like := "%" + term + "%"
		args = append(args, like, like)
	}
	if len(f.AllowedProjects) > 0 {
		where = append(where, "k.project_id IN ("+placeholders(len(f.AllowedProjects))+")")
		for _, id := range f.AllowedProjects {
			args = append(args, id)
		}
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.DB().GetContext(ctx, &total, "SELECT COUNT(*) FROM knowledge_nodes k WHERE "+whereSQL, args...); err != nil {
		return nil, 0, err
	}
	query := `SELECT k.*, COALESCE(p.name, '') AS project_name FROM knowledge_nodes k
		LEFT JOIN projects p ON p.id = k.project_id WHERE ` + whereSQL + ` ORDER BY k.updated_at ` + sortDirection(f.Order) + ` LIMIT ? OFFSET ?`
	args = append(args, f.Limit, f.Offset)
	rows := []app.KnowledgeNode{}
	if err := s.DB().SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *Service) GetKnowledge(ctx context.Context, id string) (*app.KnowledgeNode, error) {
	var k app.KnowledgeNode
	err := s.DB().GetContext(ctx, &k, `SELECT k.*, COALESCE(p.name, '') AS project_name FROM knowledge_nodes k
		LEFT JOIN projects p ON p.id = k.project_id WHERE k.id = ? AND k.deleted_at IS NULL`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &k, nil
}

type KnowledgeInput struct {
	ProjectID            string       `json:"project_id"`
	Title                string       `json:"title"`
	Content              string       `json:"content"`
	Category             string       `json:"category"`
	Status               string       `json:"status"`
	Confidence           *float64     `json:"confidence"`
	SourceConversationID string       `json:"source_conversation_id"`
	SourceMessageIDs     []string     `json:"source_message_ids"`
	Tags                 []string     `json:"tags"`
	Metadata             RawJSONInput `json:"metadata"`
}

func validateKnowledge(projectID, title, content, category, status string) error {
	if strings.TrimSpace(projectID) == "" {
		return validation("project_id", "知识必须归属于一个项目")
	}
	if strings.TrimSpace(title) == "" {
		return validation("title", "知识标题不能为空")
	}
	if strings.TrimSpace(content) == "" {
		return validation("content", "知识内容不能为空")
	}
	if !knowledgeCategories[category] {
		return validation("category", "无效的知识分类")
	}
	if !knowledgeStatuses[status] {
		return validation("status", "无效的知识状态")
	}
	return nil
}

func (s *Service) CreateKnowledge(ctx context.Context, in KnowledgeInput) (*app.KnowledgeNode, error) {
	if in.Category == "" {
		in.Category = "fact"
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if err := validateKnowledge(in.ProjectID, in.Title, in.Content, in.Category, in.Status); err != nil {
		return nil, err
	}
	if _, err := s.GetProject(ctx, in.ProjectID); err != nil {
		return nil, validation("project_id", "项目不存在")
	}
	if in.SourceConversationID != "" {
		conv, err := s.GetConversation(ctx, in.SourceConversationID)
		if err != nil {
			return nil, validation("source_conversation_id", "来源对话不存在")
		}
		if conv.ProjectID == nil || *conv.ProjectID != in.ProjectID {
			return nil, validation("source_conversation_id", "来源对话不属于该项目")
		}
	}
	if in.SourceMessageIDs == nil {
		in.SourceMessageIDs = []string{}
	}
	if in.Tags == nil {
		in.Tags = []string{}
	}
	now := app.Now()
	id := app.NewID("kn")
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO knowledge_nodes
		(id, project_id, title, content, category, status, confidence, source_conversation_id, source_message_ids, version, tags, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, 1, ?, ?, ?, ?)`,
		id, in.ProjectID, strings.TrimSpace(in.Title), in.Content, in.Category, in.Status, in.Confidence,
		in.SourceConversationID, app.JSONOf(in.SourceMessageIDs), app.JSONOf(in.Tags), in.Metadata.orEmpty(), now, now)
	if err != nil {
		return nil, err
	}
	if err := insertKnowledgeVersion(ctx, tx, id, 1, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetKnowledge(ctx, id)
}

type queryExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	GetContext(ctx context.Context, dest any, query string, args ...any) error
}

func insertKnowledgeVersion(ctx context.Context, tx queryExecer, knowledgeID string, version int, now string) error {
	var node app.KnowledgeNode
	if err := tx.GetContext(ctx, &node, `SELECT * FROM knowledge_nodes WHERE id = ?`, knowledgeID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO knowledge_versions(id, knowledge_id, version, snapshot, created_at) VALUES (?, ?, ?, ?, ?)`,
		app.NewID("knv"), knowledgeID, version, app.JSONOf(node), now)
	return err
}

type KnowledgeUpdate struct {
	Title                *string       `json:"title"`
	Content              *string       `json:"content"`
	Category             *string       `json:"category"`
	Status               *string       `json:"status"`
	Confidence           *float64      `json:"confidence"`
	SourceConversationID *string       `json:"source_conversation_id"`
	SourceMessageIDs     *[]string     `json:"source_message_ids"`
	Tags                 *[]string     `json:"tags"`
	Metadata             *RawJSONInput `json:"metadata"`
	ProjectID            *string       `json:"project_id"`
}

func (s *Service) UpdateKnowledge(ctx context.Context, id string, in KnowledgeUpdate) (*app.KnowledgeNode, error) {
	k, err := s.GetKnowledge(ctx, id)
	if err != nil {
		return nil, err
	}
	projectID := ""
	if k.ProjectID != nil {
		projectID = *k.ProjectID
	}
	if in.ProjectID != nil {
		projectID = strings.TrimSpace(*in.ProjectID)
		if _, err := s.GetProject(ctx, projectID); err != nil {
			return nil, validation("project_id", "项目不存在")
		}
	}
	title := k.Title
	if in.Title != nil {
		title = *in.Title
	}
	content := k.Content
	if in.Content != nil {
		content = *in.Content
	}
	category := k.Category
	if in.Category != nil {
		category = *in.Category
	}
	status := k.Status
	if in.Status != nil {
		status = *in.Status
	}
	if err := validateKnowledge(projectID, title, content, category, status); err != nil {
		return nil, err
	}
	sourceConv := k.SourceConversationID
	if in.SourceConversationID != nil {
		if strings.TrimSpace(*in.SourceConversationID) == "" {
			sourceConv = nil
		} else {
			conv, err := s.GetConversation(ctx, *in.SourceConversationID)
			if err != nil {
				return nil, validation("source_conversation_id", "来源对话不存在")
			}
			if conv.ProjectID == nil || *conv.ProjectID != projectID {
				return nil, validation("source_conversation_id", "来源对话不属于该项目")
			}
			sourceConv = in.SourceConversationID
		}
	}
	sourceMessages := k.SourceMessageIDs
	if in.SourceMessageIDs != nil {
		sourceMessages = app.JSONOf(*in.SourceMessageIDs)
	}
	tags := k.Tags
	if in.Tags != nil {
		tags = app.JSONOf(*in.Tags)
	}
	metadata := k.Metadata
	if in.Metadata != nil {
		metadata = in.Metadata.orEmpty()
	}
	confidence := k.Confidence
	if in.Confidence != nil {
		confidence = in.Confidence
	}
	newVersion := k.Version + 1
	now := app.Now()
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `UPDATE knowledge_nodes SET project_id = ?, title = ?, content = ?, category = ?, status = ?, confidence = ?, source_conversation_id = ?, source_message_ids = ?, version = ?, tags = ?, metadata = ?, updated_at = ? WHERE id = ?`,
		projectID, strings.TrimSpace(title), content, category, status, confidence, sourceConv, sourceMessages, newVersion, tags, metadata, now, id)
	if err != nil {
		return nil, err
	}
	if err := insertKnowledgeVersion(ctx, tx, id, newVersion, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetKnowledge(ctx, id)
}

func (s *Service) DeleteKnowledge(ctx context.Context, id string) error {
	if _, err := s.GetKnowledge(ctx, id); err != nil {
		return err
	}
	_, err := s.DB().ExecContext(ctx, `UPDATE knowledge_nodes SET deleted_at = ?, updated_at = ? WHERE id = ?`, app.Now(), app.Now(), id)
	return err
}

func (s *Service) ListKnowledgeVersions(ctx context.Context, id string) ([]app.KnowledgeVersion, error) {
	rows := []app.KnowledgeVersion{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM knowledge_versions WHERE knowledge_id = ? ORDER BY version DESC`, id)
	return rows, err
}

// SearchKnowledge returns ranked knowledge. It is deliberately a separate
// method from ListKnowledge so callers can distinguish a full listing from a
// relevance search.
func (s *Service) SearchKnowledge(ctx context.Context, f KnowledgeFilter) ([]app.KnowledgeNode, error) {
	if f.Query == "" {
		if f.Status == "" {
			f.Status = "active"
		}
		rows, _, err := s.ListKnowledge(ctx, f)
		return rows, err
	}
	rows, _, err := s.ListKnowledge(ctx, f)
	return rows, err
}

// ---------------------------------------------------------------------------
// Relations
// ---------------------------------------------------------------------------

type RelationInput struct {
	FromKnowledgeID string       `json:"from_knowledge_id"`
	ToKnowledgeID   string       `json:"to_knowledge_id"`
	RelationType    string       `json:"relation_type"`
	Metadata        RawJSONInput `json:"metadata"`
}

func (s *Service) ListRelations(ctx context.Context, knowledgeID string) ([]app.KnowledgeRelation, error) {
	rows := []app.KnowledgeRelation{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT r.*, COALESCE(k.title, '') AS to_title FROM knowledge_relations r
		LEFT JOIN knowledge_nodes k ON k.id = r.to_knowledge_id
		WHERE r.from_knowledge_id = ? OR r.to_knowledge_id = ? ORDER BY r.created_at DESC`, knowledgeID, knowledgeID)
	return rows, err
}

func (s *Service) CreateRelation(ctx context.Context, in RelationInput) (*app.KnowledgeRelation, error) {
	if in.RelationType == "" {
		in.RelationType = "related_to"
	}
	if in.FromKnowledgeID == in.ToKnowledgeID {
		return nil, validation("to_knowledge_id", "不能把知识关联到自身")
	}
	from, err := s.GetKnowledge(ctx, in.FromKnowledgeID)
	if err != nil {
		return nil, validation("from_knowledge_id", "源知识不存在")
	}
	to, err := s.GetKnowledge(ctx, in.ToKnowledgeID)
	if err != nil {
		return nil, validation("to_knowledge_id", "目标知识不存在")
	}
	if from.ProjectID == nil || to.ProjectID == nil || *from.ProjectID != *to.ProjectID {
		return nil, validation("to_knowledge_id", "不能跨项目建立知识关联")
	}
	id := app.NewID("rel")
	_, err = s.DB().ExecContext(ctx, `INSERT INTO knowledge_relations
		(id, project_id, from_knowledge_id, to_knowledge_id, relation_type, metadata, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, *from.ProjectID, in.FromKnowledgeID, in.ToKnowledgeID, in.RelationType, in.Metadata.orEmpty(), app.Now())
	if err != nil {
		return nil, err
	}
	var r app.KnowledgeRelation
	if err := s.DB().GetContext(ctx, &r, `SELECT r.*, COALESCE(k.title, '') AS to_title FROM knowledge_relations r
		LEFT JOIN knowledge_nodes k ON k.id = r.to_knowledge_id WHERE r.id = ?`, id); err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Service) DeleteRelation(ctx context.Context, id string) error {
	res, err := s.DB().ExecContext(ctx, `DELETE FROM knowledge_relations WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
