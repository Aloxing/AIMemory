package service

import (
	"context"
	"encoding/json"
	"strings"

	"aimemory/internal/app"
)

// MessageUpdateInput edits an Agent/manual message inside a project-scoped
// conversation. Provider-imported messages are deliberately not editable here:
// their source of truth is the original raw request/response import.
type MessageUpdateInput struct {
	ProjectID      string  `json:"project_id"`
	ConversationID string  `json:"conversation_id"`
	MessageID      string  `json:"message_id"`
	Role           *string `json:"role,omitempty"`
	Channel        *string `json:"channel,omitempty"`
	Content        *string `json:"content,omitempty"`
}

// MessageRollbackResult reports which messages were removed by rolling back one
// save_conversation append batch.
type MessageRollbackResult struct {
	AppendID          string   `json:"append_id"`
	ConversationID    string   `json:"conversation_id"`
	DeletedMessageIDs []string `json:"deleted_message_ids"`
	DeletedCount      int      `json:"deleted_message_count"`
}

type rollbackMessageRow struct {
	ID        string      `db:"id"`
	RunID     *string     `db:"run_id"`
	DeletedAt *string     `db:"deleted_at"`
	Metadata  app.RawJSON `db:"metadata"`
}

func (s *Service) ownedConversation(ctx context.Context, projectID, conversationID string) (*app.Conversation, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, validation("project_id", "project_id 不能为空")
	}
	conv, err := s.GetConversation(ctx, strings.TrimSpace(conversationID))
	if err != nil {
		return nil, err
	}
	if conv.ProjectID == nil || strings.TrimSpace(*conv.ProjectID) == "" {
		return nil, validation("project_id", "该对话尚未关联项目，请先为对话指定项目")
	}
	if strings.TrimSpace(*conv.ProjectID) != projectID {
		return nil, validation("project_id", "project_id 与对话所属项目不一致")
	}
	return conv, nil
}

func (s *Service) correctableMessage(ctx context.Context, conversationID, messageID string) (*app.Message, error) {
	messageID = strings.TrimSpace(messageID)
	if messageID == "" {
		return nil, validation("message_id", "message_id 不能为空")
	}
	msg, err := s.GetMessage(ctx, messageID)
	if err != nil {
		return nil, err
	}
	if msg.ConversationID != conversationID {
		return nil, ErrNotFound
	}
	if msg.RunID != nil {
		return nil, validation("message_id", "Provider 导入的消息受保护，只有 Agent/手动追加的消息可以撤回、删除或修改")
	}
	return msg, nil
}

func messageSearchText(parts []app.MessagePart) string {
	var b strings.Builder
	for _, part := range parts {
		if strings.TrimSpace(part.Text) == "" || !indexablePart(part.Type) {
			continue
		}
		b.WriteString(part.Text)
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String())
}

func messagePartsAreTextOnly(parts []app.MessagePart) bool {
	for _, part := range parts {
		if part.Type != "text" {
			return false
		}
	}
	return true
}

// UpdateMessage edits role, channel and/or visible text of an Agent/manual
// message. The previous values are retained in metadata.revisions so a mistaken
// correction can still be audited.
func (s *Service) UpdateMessage(ctx context.Context, in MessageUpdateInput) (*app.Message, error) {
	conv, err := s.ownedConversation(ctx, in.ProjectID, in.ConversationID)
	if err != nil {
		return nil, err
	}
	msg, err := s.correctableMessage(ctx, conv.ID, in.MessageID)
	if err != nil {
		return nil, err
	}
	if in.Role == nil && in.Channel == nil && in.Content == nil {
		return nil, validation("message", "至少需要提供 role、channel 或 content 之一")
	}

	role := msg.Role
	if in.Role != nil {
		role = strings.TrimSpace(*in.Role)
		if role == "" || !s.RoleExists(ctx, role) {
			return nil, validation("role", "无效的消息角色")
		}
	}
	channel := msg.Channel
	if in.Channel != nil {
		channel = strings.TrimSpace(*in.Channel)
		if channel == "" || !s.ChannelExists(ctx, channel) {
			return nil, validation("channel", "无效的消息通道")
		}
	}
	content := ""
	if in.Content != nil {
		content = *in.Content
		if strings.TrimSpace(content) == "" {
			return nil, validation("content", "消息内容不能为空")
		}
		if !messagePartsAreTextOnly(msg.Content) {
			return nil, validation("content", "只有纯文本追加消息可以修改 content；请分别修改 role/channel，或撤回后重新追加")
		}
	}

	now := app.Now()
	metadata := msg.Metadata.JSON()
	if metadata == nil {
		metadata = map[string]any{}
	}
	revisions, _ := metadata["revisions"].([]any)
	metadata["revisions"] = append(revisions, map[string]any{
		"edited_at":        now,
		"previous_role":    msg.Role,
		"previous_channel": msg.Channel,
		"previous_content": messageSearchText(msg.Content),
	})
	metadata["edited_at"] = now
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return nil, err
	}

	indexText := messageSearchText(msg.Content)
	if in.Content != nil {
		indexText = strings.TrimSpace(content)
	}

	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if in.Content != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM message_parts WHERE message_id = ?`, msg.ID); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO message_parts
			(id, message_id, sequence, type, text, mime_type, attachment_id, provider_type, raw_payload, metadata, created_at)
			VALUES (?, ?, 0, 'text', ?, NULL, NULL, NULL, '{}', '{}', ?)`,
			app.NewID("part"), msg.ID, content, now); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE messages SET role = ?, channel = ?, metadata = ?
		WHERE id = ? AND deleted_at IS NULL`, role, channel, string(metadataJSON), msg.ID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM messages_fts WHERE message_id = ?`, msg.ID); err != nil {
		return nil, err
	}
	if indexText != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO messages_fts(message_id, conversation_id, role, content) VALUES (?, ?, ?, ?)`,
			msg.ID, conv.ID, role, indexText); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE conversations SET updated_at = ? WHERE id = ?`, now, conv.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetMessage(ctx, msg.ID)
}

// DeleteMessage soft-deletes one Agent/manual message. The row and its parts are
// retained for recovery/audit; list/read APIs hide it and FTS is updated.
func (s *Service) DeleteMessage(ctx context.Context, projectID, conversationID, messageID string) error {
	conv, err := s.ownedConversation(ctx, projectID, conversationID)
	if err != nil {
		return err
	}
	msg, err := s.correctableMessage(ctx, conv.ID, messageID)
	if err != nil {
		return err
	}
	now := app.Now()
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE messages SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, now, msg.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM messages_fts WHERE message_id = ?`, msg.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE conversations SET updated_at = ? WHERE id = ?`, now, conv.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// RollbackMessageAppend removes all still-active messages that belong to one
// save_conversation append batch (metadata.append_id). It is scoped to the
// conversation and project and never removes Provider-imported messages.
func (s *Service) RollbackMessageAppend(ctx context.Context, projectID, conversationID, appendID string) (*MessageRollbackResult, error) {
	conv, err := s.ownedConversation(ctx, projectID, conversationID)
	if err != nil {
		return nil, err
	}
	appendID = strings.TrimSpace(appendID)
	if appendID == "" {
		return nil, validation("append_id", "append_id 不能为空")
	}
	rows := []rollbackMessageRow{}
	if err := s.DB().SelectContext(ctx, &rows, `SELECT id, run_id, deleted_at, metadata FROM messages
		WHERE conversation_id = ? ORDER BY sequence ASC, created_at ASC`, conv.ID); err != nil {
		return nil, err
	}
	activeIDs := []string{}
	found := false
	for _, row := range rows {
		metadata := row.Metadata.JSON()
		if metadata == nil || metadata["append_id"] != appendID {
			continue
		}
		if row.RunID != nil {
			continue
		}
		found = true
		if row.DeletedAt == nil {
			activeIDs = append(activeIDs, row.ID)
		}
	}
	if !found {
		return nil, validation("append_id", "未找到该追加批次，或该批次不是 Agent 追加的消息")
	}
	if len(activeIDs) > 0 {
		now := app.Now()
		tx, err := s.DB().BeginTxx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		for _, id := range activeIDs {
			if _, err := tx.ExecContext(ctx, `UPDATE messages SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, now, id); err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM messages_fts WHERE message_id = ?`, id); err != nil {
				return nil, err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE conversations SET updated_at = ? WHERE id = ?`, now, conv.ID); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	return &MessageRollbackResult{
		AppendID:          appendID,
		ConversationID:    conv.ID,
		DeletedMessageIDs: activeIDs,
		DeletedCount:      len(activeIDs),
	}, nil
}
