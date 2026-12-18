package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"aimemory/internal/app"
)

func (s *Service) GetAttachment(ctx context.Context, id string) (*app.Attachment, error) {
	var att app.Attachment
	if err := s.DB().GetContext(ctx, &att, `SELECT * FROM attachments WHERE id = ? AND deleted_at IS NULL`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &att, nil
}

// ReadAttachment returns metadata and bytes, resolving the stored relative
// path under the data directory.
func (s *Service) ReadAttachment(ctx context.Context, id string) (*app.Attachment, []byte, error) {
	att, err := s.GetAttachment(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	rel := filepath.Clean(filepath.FromSlash(att.StoragePath))
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "..") {
		return nil, nil, validation("storage_path", "非法的附件存储路径")
	}
	data, err := os.ReadFile(filepath.Join(s.Store.DataDir, rel))
	if err != nil {
		return nil, nil, err
	}
	return att, data, nil
}

func (s *Service) CreateAttachment(ctx context.Context, projectID, conversationID, messageID, filename, mime string, data []byte) (*app.Attachment, error) {
	if len(data) == 0 {
		return nil, validation("file", "文件内容为空")
	}
	if len(data) > 100<<20 {
		return nil, validation("file", "附件超过 100MB 限制")
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	if projectID != "" {
		if _, err := s.GetProject(ctx, projectID); err != nil {
			return nil, validation("project_id", "项目不存在")
		}
	}
	if conversationID != "" {
		conv, err := s.GetConversation(ctx, conversationID)
		if err != nil {
			return nil, validation("conversation_id", "对话不存在")
		}
		if projectID == "" && conv.ProjectID != nil {
			projectID = *conv.ProjectID
		}
		if conv.ProjectID != nil && projectID != "" && *conv.ProjectID != projectID {
			return nil, validation("project_id", "对话不属于该项目")
		}
	}
	kind, dir, ext := mimeKind(mime)
	id := app.NewID("att")
	name := sanitizeFilename(filename)
	if name == "" || name == "attachment" {
		name = kind + ext
	}
	storagePath := filepath.ToSlash(filepath.Join("attachments", dir, id+ext))
	if err := os.WriteFile(filepath.Join(s.Store.DataDir, filepath.FromSlash(storagePath)), data, 0o644); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	now := app.Now()
	att := &app.Attachment{
		ID: id, ProjectID: emptyToNil(projectID), ConversationID: emptyToNil(conversationID), MessageID: emptyToNil(messageID),
		Filename: name, MimeType: mime, Kind: kind, SizeBytes: int64(len(data)), SHA256: hex.EncodeToString(sum[:]),
		StoragePath: storagePath, Metadata: app.JSONOf(map[string]any{"source": "upload"}), CreatedAt: now,
	}
	if _, err := s.DB().ExecContext(ctx, `INSERT INTO attachments
		(id, project_id, conversation_id, message_id, filename, mime_type, kind, size_bytes, sha256, storage_path, metadata, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		att.ID, att.ProjectID, att.ConversationID, att.MessageID, att.Filename, att.MimeType, att.Kind, att.SizeBytes, att.SHA256, att.StoragePath, att.Metadata, att.CreatedAt); err != nil {
		return nil, err
	}
	return att, nil
}
