package service

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"aimemory/internal/app"
)

// AgentConversationMessage is one visible text message supplied by an external
// agent. It intentionally carries no provider reasoning, tool-call structure or
// usage data; those require the provider import pipeline.
type AgentConversationMessage struct {
	Role    string `json:"role"`
	Channel string `json:"channel,omitempty"`
	Content string `json:"content"`
}

// AgentConversationInput creates a new conversation or appends messages to an
// existing one. Appending requires the conversation to belong to ProjectID.
type AgentConversationInput struct {
	ProjectID      string                     `json:"project_id"`
	ConversationID string                     `json:"conversation_id,omitempty"`
	Title          string                     `json:"title,omitempty"`
	Model          string                     `json:"model,omitempty"`
	Messages       []AgentConversationMessage `json:"messages"`
	Metadata       RawJSONInput               `json:"metadata,omitempty"`
}

// AgentConversationResult is the compact result returned by the MCP tool. The
// full conversation can be read through the normal conversation endpoints.
type AgentConversationResult struct {
	Conversation  *app.Conversation `json:"conversation"`
	SavedMessages int               `json:"saved_message_count"`
	Appended      bool              `json:"appended"`
	AppendID      string            `json:"append_id"`
	MessageIDs    []string          `json:"message_ids"`
}

// SaveAgentConversation persists a plain-text conversation from another agent.
// A new conversation and all message rows are written atomically; appends are
// likewise committed as one transaction. Only canonical text message parts are
// created (source "mcp"), not raw provider payloads or model runs.
func (s *Service) SaveAgentConversation(ctx context.Context, in AgentConversationInput) (*AgentConversationResult, error) {
	projectID := strings.TrimSpace(in.ProjectID)
	if projectID == "" {
		return nil, validation("project_id", "project_id 不能为空")
	}
	if _, err := s.GetProject(ctx, projectID); err != nil {
		return nil, validation("project_id", "项目不存在")
	}
	if len(in.Messages) == 0 {
		return nil, validation("messages", "至少需要一条消息")
	}
	for i := range in.Messages {
		message := &in.Messages[i]
		message.Role = strings.TrimSpace(message.Role)
		message.Channel = strings.TrimSpace(message.Channel)
		if message.Channel == "" {
			message.Channel = "final"
		}
		if message.Role == "" || !s.RoleExists(ctx, message.Role) {
			return nil, validation(fmt.Sprintf("messages[%d].role", i), "无效的消息角色")
		}
		if !s.ChannelExists(ctx, message.Channel) {
			return nil, validation(fmt.Sprintf("messages[%d].channel", i), "无效的消息通道")
		}
		if strings.TrimSpace(message.Content) == "" {
			return nil, validation(fmt.Sprintf("messages[%d].content", i), "消息内容不能为空")
		}
	}

	conversationID := strings.TrimSpace(in.ConversationID)
	appended := conversationID != ""
	title := strings.TrimSpace(in.Title)
	model := strings.TrimSpace(in.Model)
	now := app.Now()
	appendID := app.NewID("apd")
	messageSource := app.JSONOf(map[string]any{"via": "mcp"})

	if appended {
		conversation, err := s.GetConversation(ctx, conversationID)
		if err != nil {
			return nil, err
		}
		if conversation.ProjectID == nil || *conversation.ProjectID != projectID {
			return nil, validation("conversation_id", "该对话不属于指定项目")
		}
	} else if title == "" {
		title = agentConversationTitle(in.Messages)
	}

	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if appended {
		if title != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE conversations SET title = ? WHERE id = ?`, title, conversationID); err != nil {
				return nil, err
			}
		}
		if model != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE conversations SET source_model = ? WHERE id = ?`, model, conversationID); err != nil {
				return nil, err
			}
		}
	} else {
		conversationID = app.NewID("conv")
		metadata := in.Metadata.orEmpty()
		if _, err := tx.ExecContext(ctx, `INSERT INTO conversations
			(id, project_id, title, source_provider, source_protocol, source_model, status, tags, metadata, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			conversationID, projectID, title, "mcp", "mcp", emptyToNil(model), "active", "[]", string(metadata), now, now); err != nil {
			return nil, err
		}
	}

	var maxSequence sql.NullInt64
	if err := tx.GetContext(ctx, &maxSequence, `SELECT MAX(sequence) FROM messages WHERE conversation_id = ?`, conversationID); err != nil {
		return nil, err
	}
	sequence := 1
	if maxSequence.Valid {
		sequence = int(maxSequence.Int64) + 1
	}
	messageIDs := make([]string, 0, len(in.Messages))
	for _, message := range in.Messages {
		messageID := app.NewID("msg")
		messageIDs = append(messageIDs, messageID)
		messageMetadata := app.JSONOf(map[string]any{"append_id": appendID})
		if _, err := tx.ExecContext(ctx, `INSERT INTO messages
			(id, conversation_id, sequence, role, channel, source, visibility, raw_payload, metadata, created_at)
			VALUES (?, ?, ?, ?, ?, ?, 'normal', '{}', ?, ?)`,
			messageID, conversationID, sequence, message.Role, message.Channel, string(messageSource), string(messageMetadata), now); err != nil {
			return nil, err
		}
		partID := app.NewID("part")
		if _, err := tx.ExecContext(ctx, `INSERT INTO message_parts
			(id, message_id, sequence, type, text, mime_type, attachment_id, provider_type, raw_payload, metadata, created_at)
			VALUES (?, ?, 0, 'text', ?, NULL, NULL, NULL, '{}', '{}', ?)`,
			partID, messageID, message.Content, now); err != nil {
			return nil, err
		}
		if err := indexMessage(ctx, tx, messageID, conversationID, message.Role, message.Content); err != nil {
			return nil, err
		}
		sequence++
	}
	if _, err := tx.ExecContext(ctx, `UPDATE conversations SET updated_at = ? WHERE id = ?`, now, conversationID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	conversation, err := s.GetConversation(ctx, conversationID)
	if err != nil {
		return nil, err
	}
	return &AgentConversationResult{
		Conversation:  conversation,
		SavedMessages: len(in.Messages),
		Appended:      appended,
		AppendID:      appendID,
		MessageIDs:    messageIDs,
	}, nil
}

func agentConversationTitle(messages []AgentConversationMessage) string {
	for _, message := range messages {
		if message.Role != "user" {
			continue
		}
		title := strings.Join(strings.Fields(message.Content), " ")
		if title == "" {
			continue
		}
		runes := []rune(title)
		if len(runes) > 80 {
			return string(runes[:80]) + "…"
		}
		return title
	}
	return "Agent 对话"
}
