package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"aimemory/internal/app"
)

const (
	defaultModelProxyMaxMB      int64 = 1024 // 1 GiB
	defaultModelProxyMaxRecords int64 = 2000

	retentionSettingKey = "retention"
)

// RetentionSettings controls how much model-proxy request history is kept.
// A value of 0 disables that particular limit.
type RetentionSettings struct {
	ModelProxyMaxMB      int64 `json:"model_proxy_max_mb"`
	ModelProxyMaxRecords int64 `json:"model_proxy_max_records"`
}

func defaultRetentionSettings() RetentionSettings {
	return RetentionSettings{
		ModelProxyMaxMB:      defaultModelProxyMaxMB,
		ModelProxyMaxRecords: defaultModelProxyMaxRecords,
	}
}

// RetentionSettings reads the retention policy, falling back to the defaults
// when a field is missing from an older settings row.
func (s *Service) RetentionSettings(ctx context.Context) (RetentionSettings, error) {
	out := defaultRetentionSettings()
	var raw app.RawJSON
	err := s.DB().GetContext(ctx, &raw, `SELECT value FROM app_settings WHERE key = ?`, retentionSettingKey)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("parse %s settings: %w", retentionSettingKey, err)
	}
	if out.ModelProxyMaxMB < 0 {
		out.ModelProxyMaxMB = 0
	}
	if out.ModelProxyMaxRecords < 0 {
		out.ModelProxyMaxRecords = 0
	}
	return out, nil
}

func validateRetentionSettings(value json.RawMessage) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(value, &raw); err != nil || raw == nil {
		return validation("value", "保留策略必须是 JSON 对象")
	}
	limits := map[string]int64{
		"model_proxy_max_mb":      1048576,  // 1 TiB
		"model_proxy_max_records": 10000000, // 10 million records
	}
	for key, limit := range limits {
		v, ok := raw[key]
		if !ok {
			continue
		}
		var n int64
		if err := json.Unmarshal(v, &n); err != nil || n < 0 || n > limit {
			return validation(key, fmt.Sprintf("必须是 0 到 %d 之间的整数", limit))
		}
	}
	return nil
}

// ModelProxyRetentionResult describes the work performed by one retention pass.
type ModelProxyRetentionResult struct {
	ConversationsCompacted int64            `json:"conversations_compacted"`
	RowsDeleted            int64            `json:"rows_deleted"`
	DeletedByTable         map[string]int64 `json:"deleted_by_table,omitempty"`
	BytesFreed             int64            `json:"bytes_freed"`
	FilesDeleted           int              `json:"files_deleted"`
	FileBytesFreed         int64            `json:"file_bytes_freed"`
	TotalBytesBefore       int64            `json:"total_bytes_before"`
	TotalBytesAfter        int64            `json:"total_bytes_after"`
	TotalRecordsBefore     int              `json:"total_records_before"`
	TotalRecordsAfter      int              `json:"total_records_after"`
	Warnings               []string         `json:"warnings,omitempty"`
}

// EnforceModelProxyRetention compacts the content of the oldest model-proxy
// records until the configured byte and record limits are satisfied, while
// keeping the lightweight rows used for API key usage statistics. It never
// touches non-proxy conversations.
func (s *Service) EnforceModelProxyRetention(ctx context.Context) (ModelProxyRetentionResult, error) {
	settings, err := s.RetentionSettings(ctx)
	if err != nil {
		return ModelProxyRetentionResult{}, err
	}
	return s.enforceModelProxyRetention(ctx, settings, "")
}

// enforceModelProxyRetentionForConversation is called after a proxy record is
// written. The just-recorded conversation is protected even when its own size
// exceeds the configured cap.
func (s *Service) enforceModelProxyRetentionForConversation(ctx context.Context, protectConversationID string) (ModelProxyRetentionResult, error) {
	settings, err := s.RetentionSettings(ctx)
	if err != nil {
		return ModelProxyRetentionResult{}, err
	}
	// A long-running startup/manual pass may still be backfilling legacy sizes.
	// Never make a proxy request wait for that pass; the next request (or the
	// running pass, if it sees the new row) will enforce the limits.
	if !s.proxyRetentionMu.TryLock() {
		return ModelProxyRetentionResult{}, nil
	}
	defer s.proxyRetentionMu.Unlock()
	var maxBytes int64
	if settings.ModelProxyMaxMB > 0 {
		maxBytes = settings.ModelProxyMaxMB * 1024 * 1024
	}
	return s.pruneModelProxyConversationsLocked(ctx, maxBytes, settings.ModelProxyMaxRecords, protectConversationID)
}

func (s *Service) enforceModelProxyRetention(ctx context.Context, settings RetentionSettings, protectConversationID string) (ModelProxyRetentionResult, error) {
	s.proxyRetentionMu.Lock()
	defer s.proxyRetentionMu.Unlock()

	var maxBytes int64
	if settings.ModelProxyMaxMB > 0 {
		maxBytes = settings.ModelProxyMaxMB * 1024 * 1024
	}
	return s.pruneModelProxyConversationsLocked(ctx, maxBytes, settings.ModelProxyMaxRecords, protectConversationID)
}

func (s *Service) afterModelProxyImport(ctx context.Context, conversationID string) {
	if err := s.updateModelProxyRecordedBytes(ctx, conversationID); err != nil {
		log.Printf("[model-proxy-retention] measure conversation %s: %v", conversationID, err)
	}
	result, err := s.enforceModelProxyRetentionForConversation(ctx, conversationID)
	if err != nil {
		log.Printf("[model-proxy-retention] enforce after conversation %s: %v", conversationID, err)
		return
	}
	if result.ConversationsCompacted > 0 {
		log.Printf("[model-proxy-retention] compacted content of %d old proxy conversations (%d bytes recorded); usage stats kept",
			result.ConversationsCompacted, result.BytesFreed)
	}
}

type proxyConversationRow struct {
	ID          string         `db:"id"`
	CreatedAt   string         `db:"created_at"`
	DeletedAt   sql.NullString `db:"deleted_at"`
	RecordedRaw sql.NullInt64  `db:"recorded_bytes"`
	Archived    int            `db:"archived"`
}

// pruneModelProxyConversationsLocked implements the FIFO retention pass. The
// caller must hold proxyRetentionMu.
func (s *Service) pruneModelProxyConversationsLocked(ctx context.Context, maxBytes, maxRecords int64, protectConversationID string) (ModelProxyRetentionResult, error) {
	result := ModelProxyRetentionResult{DeletedByTable: map[string]int64{}}
	rows := []proxyConversationRow{}
	if err := s.DB().SelectContext(ctx, &rows, `
		SELECT id, created_at, deleted_at,
			CASE WHEN json_valid(metadata) THEN json_extract(metadata, '$.recorded_bytes') END AS recorded_bytes,
			CASE WHEN json_valid(metadata) THEN COALESCE(json_extract(metadata, '$.retention_archived'), 0) ELSE 0 END AS archived
		FROM conversations
		WHERE CASE WHEN json_valid(metadata) THEN json_extract(metadata, '$.origin') = 'model_proxy' ELSE 0 END
		ORDER BY created_at ASC, rowid ASC`); err != nil {
		return result, err
	}

	// Backfill size metadata for proxy conversations recorded before the
	// retention feature existed. This is a one-time cost per legacy record.
	for i := range rows {
		if rows[i].Archived != 0 || rows[i].RecordedRaw.Valid {
			continue
		}
		size, err := s.modelProxyConversationRecordedBytes(ctx, rows[i].ID)
		if err != nil {
			return result, fmt.Errorf("measure proxy conversation %s: %w", rows[i].ID, err)
		}
		if _, err := s.DB().ExecContext(ctx, `
			UPDATE conversations
			SET metadata = json_set(metadata, '$.recorded_bytes', ?)
			WHERE id = ? AND json_valid(metadata)`, size, rows[i].ID); err != nil {
			return result, err
		}
		rows[i].RecordedRaw = sql.NullInt64{Int64: size, Valid: true}
	}

	// Archived conversation rows are lightweight usage tombstones: their
	// request/response content is gone, so they no longer consume the retention
	// budget and must not count toward the configured record limit.
	active := make([]proxyConversationRow, 0, len(rows))
	var totalBytes int64
	for _, row := range rows {
		if row.Archived != 0 {
			continue
		}
		active = append(active, row)
		totalBytes += row.RecordedRaw.Int64
	}
	remainingBytes := totalBytes
	remainingCount := len(active)
	result.TotalBytesBefore = totalBytes
	result.TotalBytesAfter = totalBytes
	result.TotalRecordsBefore = remainingCount
	result.TotalRecordsAfter = remainingCount

	compactIDs := make([]string, 0)
	compacted := make(map[string]bool)
	var freedBytes int64
	markCompacted := func(row proxyConversationRow) {
		compactIDs = append(compactIDs, row.ID)
		compacted[row.ID] = true
		freedBytes += row.RecordedRaw.Int64
		remainingBytes -= row.RecordedRaw.Int64
		remainingCount--
	}

	// Conversations the user already deleted are no longer reachable from the
	// UI but still hold request payloads; strip their content while keeping the
	// lightweight usage rows behind API key statistics.
	for _, row := range active {
		if row.ID == protectConversationID || compacted[row.ID] || !row.DeletedAt.Valid {
			continue
		}
		markCompacted(row)
	}
	// Compact the oldest remaining records until both limits are satisfied.
	for _, row := range active {
		if row.ID == protectConversationID || compacted[row.ID] {
			continue
		}
		overBytes := maxBytes > 0 && remainingBytes > maxBytes
		overCount := maxRecords > 0 && int64(remainingCount) > maxRecords
		if !overBytes && !overCount {
			break
		}
		markCompacted(row)
	}

	result.TotalBytesAfter = remainingBytes
	result.TotalRecordsAfter = remainingCount
	if len(compactIDs) == 0 {
		return result, nil
	}

	counts, files, warnings, err := s.compactModelProxyConversations(ctx, compactIDs)
	result.RowsDeleted = sumTableCounts(counts)
	result.DeletedByTable = counts
	result.ConversationsCompacted = int64(len(compactIDs))
	result.BytesFreed = freedBytes
	result.Warnings = append(result.Warnings, warnings...)
	if err != nil {
		return result, err
	}
	filesDeleted, fileBytes, fileWarnings := s.removeDeletedRecordFiles(files)
	result.FilesDeleted = filesDeleted
	result.FileBytesFreed = fileBytes
	result.Warnings = append(result.Warnings, fileWarnings...)
	return result, nil
}

func sumTableCounts(counts map[string]int64) int64 {
	var total int64
	for _, n := range counts {
		total += n
	}
	return total
}

func (s *Service) updateModelProxyRecordedBytes(ctx context.Context, conversationID string) error {
	size, err := s.modelProxyConversationRecordedBytes(ctx, conversationID)
	if err != nil {
		return err
	}
	_, err = s.DB().ExecContext(ctx, `
		UPDATE conversations
		SET metadata = json_set(metadata, '$.recorded_bytes', ?)
		WHERE id = ? AND json_valid(metadata)
			AND COALESCE(json_extract(metadata, '$.retention_archived'), 0) != 1`, size, conversationID)
	return err
}

// modelProxyConversationRecordedBytes estimates the bytes occupied by one
// proxy conversation: all persisted payload copies plus the raw files written
// alongside them and attachment binaries. Raw request/response/stream-event
// files mirror the corresponding DB payload, so they are counted as a second
// copy instead of touching the filesystem.
func (s *Service) modelProxyConversationRecordedBytes(ctx context.Context, conversationID string) (int64, error) {
	var size sql.NullInt64
	if err := s.DB().GetContext(ctx, &size, modelProxyRecordedBytesQuery, conversationID, conversationID, conversationID,
		conversationID, conversationID, conversationID, conversationID, conversationID, conversationID,
		conversationID, conversationID, conversationID, conversationID, conversationID); err != nil {
		return 0, err
	}
	if !size.Valid {
		return 0, nil
	}
	return size.Int64, nil
}

const modelProxyRecordedBytesQuery = `
SELECT
  COALESCE((SELECT LENGTH(CAST(COALESCE(c.metadata, '') AS BLOB)) FROM conversations c WHERE c.id = ?), 0)
+ COALESCE((SELECT SUM(
      LENGTH(CAST(COALESCE(r.request_payload, '') AS BLOB)) * 2
    + LENGTH(CAST(COALESCE(r.response_payload, '') AS BLOB)) * 2
    + LENGTH(CAST(COALESCE(r.normalized_request, '') AS BLOB))
    + LENGTH(CAST(COALESCE(r.normalized_response, '') AS BLOB))
    + LENGTH(CAST(COALESCE(r.reasoning_configuration, '') AS BLOB))
    + LENGTH(CAST(COALESCE(r.metadata, '') AS BLOB))
  ) FROM model_runs r WHERE r.conversation_id = ?), 0)
+ COALESCE((SELECT SUM(
      LENGTH(CAST(COALESCE(q.raw_payload, '') AS BLOB))
    + LENGTH(CAST(COALESCE(q.normalized_payload, '') AS BLOB))
    + LENGTH(CAST(COALESCE(q.transformed_payload, '') AS BLOB))
    + LENGTH(CAST(COALESCE(q.warnings, '') AS BLOB))
  ) FROM model_requests q JOIN model_runs r ON r.id = q.run_id WHERE r.conversation_id = ?), 0)
+ COALESCE((SELECT SUM(
      LENGTH(CAST(COALESCE(q.raw_payload, '') AS BLOB))
    + LENGTH(CAST(COALESCE(q.normalized_payload, '') AS BLOB))
    + LENGTH(CAST(COALESCE(q.transformed_payload, '') AS BLOB))
    + LENGTH(CAST(COALESCE(q.warnings, '') AS BLOB))
  ) FROM model_responses q JOIN model_runs r ON r.id = q.run_id WHERE r.conversation_id = ?), 0)
+ COALESCE((SELECT SUM(
      LENGTH(CAST(COALESCE(e.payload, '') AS BLOB)) * 2
    + LENGTH(CAST(COALESCE(e.provider_event_type, '') AS BLOB))
    + LENGTH(CAST(COALESCE(e.canonical_event_type, '') AS BLOB))
  ) FROM stream_events e JOIN model_runs r ON r.id = e.run_id WHERE r.conversation_id = ?), 0)
+ COALESCE((SELECT SUM(
      LENGTH(CAST(COALESCE(x.content, '') AS BLOB))
    + LENGTH(CAST(COALESCE(x.raw_payload, '') AS BLOB))
    + LENGTH(CAST(COALESCE(x.metadata, '') AS BLOB))
  ) FROM reasoning_records x JOIN model_runs r ON r.id = x.run_id WHERE r.conversation_id = ?), 0)
+ COALESCE((SELECT SUM(LENGTH(CAST(COALESCE(x.raw_payload, '') AS BLOB)))
  FROM usage_records x JOIN model_runs r ON r.id = x.run_id WHERE r.conversation_id = ?), 0)
+ COALESCE((SELECT SUM(
      LENGTH(CAST(COALESCE(m.raw_payload, '') AS BLOB))
    + LENGTH(CAST(COALESCE(m.metadata, '') AS BLOB))
    + LENGTH(CAST(COALESCE(m.tool_call_ids, '') AS BLOB))
    + LENGTH(CAST(COALESCE(m.source, '') AS BLOB))
  ) FROM messages m WHERE m.conversation_id = ?), 0)
+ COALESCE((SELECT SUM(
      LENGTH(CAST(COALESCE(p.text, '') AS BLOB))
    + CASE WHEN p.type IN ('text', 'refusal', 'json', 'tool_result', 'untrusted_text')
        THEN LENGTH(CAST(COALESCE(p.text, '') AS BLOB)) * 3 ELSE 0 END
    + LENGTH(CAST(COALESCE(p.raw_payload, '') AS BLOB))
    + LENGTH(CAST(COALESCE(p.metadata, '') AS BLOB))
  ) FROM message_parts p JOIN messages m ON m.id = p.message_id WHERE m.conversation_id = ?), 0)
+ COALESCE((SELECT SUM(
      LENGTH(CAST(COALESCE(i.payload, '') AS BLOB))
    + LENGTH(CAST(COALESCE(i.raw_payload, '') AS BLOB))
    + LENGTH(CAST(COALESCE(i.metadata, '') AS BLOB))
  ) FROM canonical_items i WHERE i.run_id IN (SELECT id FROM model_runs r WHERE r.conversation_id = ?)), 0)
+ COALESCE((SELECT SUM(
      LENGTH(CAST(COALESCE(tc.arguments, '') AS BLOB))
    + LENGTH(CAST(COALESCE(tc.metadata, '') AS BLOB))
  ) FROM tool_calls tc WHERE tc.conversation_id = ?), 0)
+ COALESCE((SELECT SUM(
      LENGTH(CAST(COALESCE(tr.output, '') AS BLOB))
    + LENGTH(CAST(COALESCE(tr.error, '') AS BLOB))
    + LENGTH(CAST(COALESCE(tr.metadata, '') AS BLOB))
  ) FROM tool_results tr JOIN tool_calls tc ON tc.id = tr.tool_call_id WHERE tc.conversation_id = ?), 0)
+ COALESCE((SELECT SUM(LENGTH(CAST(COALESCE(tl.detail, '') AS BLOB)))
  FROM tool_execution_logs tl JOIN tool_calls tc ON tc.id = tl.tool_call_id WHERE tc.conversation_id = ?), 0)
+ COALESCE((SELECT SUM(
      COALESCE(a.size_bytes, 0)
    + LENGTH(CAST(COALESCE(a.metadata, '') AS BLOB))
  ) FROM attachments a WHERE a.conversation_id = ?), 0)`

// compactModelProxyConversations strips a proxy conversation down to the small
// rows needed for API key call/token statistics. Messages, parts, raw
// payloads, stream events, reasoning, tool data, attachments and raw files are
// removed; the conversation row, model_runs token columns and usage_records
// stay so historical usage totals survive retention.
func (s *Service) compactModelProxyConversations(ctx context.Context, ids []string) (map[string]int64, []string, []string, error) {
	counts := map[string]int64{}
	files := make([]string, 0)
	warnings := make([]string, 0)
	const batchSize = 200
	for start := 0; start < len(ids); start += batchSize {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		batch := ids[start:end]
		in := placeholders(len(batch))
		args := make([]any, 0, len(batch))
		for _, id := range batch {
			args = append(args, id)
		}

		var runIDs []string
		if err := s.DB().SelectContext(ctx, &runIDs, `SELECT id FROM model_runs WHERE conversation_id IN (`+in+`)`, args...); err != nil {
			return counts, files, warnings, err
		}
		for _, runID := range runIDs {
			files = append(files,
				filepath.Join("raw", "requests", runID+".json"),
				filepath.Join("raw", "responses", runID+".json"),
				filepath.Join("raw", "stream-events", runID+".json"),
			)
		}
		var attachmentPaths []string
		if err := s.DB().SelectContext(ctx, &attachmentPaths, `SELECT storage_path FROM attachments WHERE conversation_id IN (`+in+`)`, args...); err != nil {
			return counts, files, warnings, err
		}
		for _, path := range attachmentPaths {
			if strings.TrimSpace(path) != "" {
				files = append(files, filepath.FromSlash(path))
			}
		}

		tx, err := s.DB().BeginTxx(ctx, nil)
		if err != nil {
			return counts, files, warnings, err
		}
		now := app.Now()
		statements := []struct {
			table string
			query string
			args  []any
		}{
			{"messages_fts", `DELETE FROM messages_fts WHERE conversation_id IN (` + in + `)`, args},
			{"tool_execution_logs", `DELETE FROM tool_execution_logs WHERE tool_call_id IN (SELECT id FROM tool_calls WHERE conversation_id IN (` + in + `))`, args},
			{"tool_results", `DELETE FROM tool_results WHERE tool_call_id IN (SELECT id FROM tool_calls WHERE conversation_id IN (` + in + `))`, args},
			{"tool_calls", `DELETE FROM tool_calls WHERE conversation_id IN (` + in + `)`, args},
			{"reasoning_records", `DELETE FROM reasoning_records WHERE run_id IN (SELECT id FROM model_runs WHERE conversation_id IN (` + in + `))`, args},
			{"stream_events", `DELETE FROM stream_events WHERE run_id IN (SELECT id FROM model_runs WHERE conversation_id IN (` + in + `))`, args},
			{"model_requests", `DELETE FROM model_requests WHERE run_id IN (SELECT id FROM model_runs WHERE conversation_id IN (` + in + `))`, args},
			{"model_responses", `DELETE FROM model_responses WHERE run_id IN (SELECT id FROM model_runs WHERE conversation_id IN (` + in + `))`, args},
			{"canonical_items", `DELETE FROM canonical_items WHERE run_id IN (SELECT id FROM model_runs WHERE conversation_id IN (` + in + `))`, args},
			{"message_parts", `DELETE FROM message_parts WHERE message_id IN (SELECT id FROM messages WHERE conversation_id IN (` + in + `))`, args},
			{"messages", `DELETE FROM messages WHERE conversation_id IN (` + in + `)`, args},
			{"attachments", `DELETE FROM attachments WHERE conversation_id IN (` + in + `)`, args},
			{"conversation_tags", `DELETE FROM conversation_tags WHERE conversation_id IN (` + in + `)`, args},
		}
		for _, statement := range statements {
			res, err := tx.ExecContext(ctx, statement.query, statement.args...)
			if err != nil {
				_ = tx.Rollback()
				return counts, files, warnings, fmt.Errorf("delete %s: %w", statement.table, err)
			}
			if n, err := res.RowsAffected(); err == nil {
				counts[statement.table] += n
			}
		}
		// Keep the run row for token usage, but discard every large payload and
		// hide it from the runs page.
		if _, err := tx.ExecContext(ctx, `
			UPDATE model_runs
			SET request_payload = '{}', response_payload = '{}',
				normalized_request = '{}', normalized_response = '{}',
				reasoning_configuration = '{}',
				metadata = CASE WHEN json_valid(metadata)
					THEN json_remove(metadata, '$.raw_request_file', '$.raw_response_file')
					ELSE '{}' END,
				deleted_at = COALESCE(deleted_at, ?)
			WHERE conversation_id IN (`+in+`)`, append([]any{now}, args...)...); err != nil {
			_ = tx.Rollback()
			return counts, files, warnings, fmt.Errorf("trim model_runs: %w", err)
		}
		// The conversation becomes a lightweight usage tombstone. Its
		// metadata keeps api_key_id/name so the API key dashboard still counts
		// this call, while recorded_bytes drops to zero so it no longer counts
		// against the retention budget.
		if _, err := tx.ExecContext(ctx, `
			UPDATE conversations
			SET deleted_at = COALESCE(deleted_at, ?),
				metadata = json_set(
					CASE WHEN json_valid(metadata) THEN metadata ELSE '{}' END,
					'$.retention_archived', 1,
					'$.retention_archived_at', ?,
					'$.recorded_bytes', 0)
			WHERE id IN (`+in+`)`, append([]any{now, now}, args...)...); err != nil {
			_ = tx.Rollback()
			return counts, files, warnings, fmt.Errorf("archive conversations: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return counts, files, warnings, err
		}
	}
	return counts, files, warnings, nil
}

func (s *Service) removeDeletedRecordFiles(files []string) (int, int64, []string) {
	seen := make(map[string]bool, len(files))
	deleted := 0
	var bytes int64
	warnings := make([]string, 0)
	for _, path := range files {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		abs := path
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(s.Store.DataDir, path)
		}
		info, err := os.Stat(abs)
		if err != nil {
			if !os.IsNotExist(err) {
				warnings = append(warnings, fmt.Sprintf("读取 %s 失败: %v", path, err))
			}
			continue
		}
		if info.IsDir() {
			continue
		}
		if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
			warnings = append(warnings, fmt.Sprintf("删除 %s 失败: %v", path, err))
			continue
		}
		deleted++
		bytes += info.Size()
	}
	return deleted, bytes, warnings
}

// ModelProxyAttachmentCleanup reports attachment binaries removed from older
// model-proxy records.
type ModelProxyAttachmentCleanup struct {
	AttachmentsRemoved int64    `json:"attachments_removed"`
	FilesRemoved       int      `json:"files_removed"`
	FileBytesFreed     int64    `json:"file_bytes_freed"`
	Warnings           []string `json:"warnings,omitempty"`
}

// PurgeModelProxyAttachments removes attachment rows and binaries stored for
// model-proxy conversations by older versions. New proxy recordings no longer
// create attachments (see ImportConversationOptions.DropAttachments). Usage and
// token rows are never touched here.
func (s *Service) PurgeModelProxyAttachments(ctx context.Context) (ModelProxyAttachmentCleanup, error) {
	result := ModelProxyAttachmentCleanup{}
	type attachmentRow struct {
		ID             string `db:"id"`
		ConversationID string `db:"conversation_id"`
		StoragePath    string `db:"storage_path"`
	}
	rows := []attachmentRow{}
	if err := s.DB().SelectContext(ctx, &rows, `
		SELECT a.id, a.conversation_id, a.storage_path
		FROM attachments a
		JOIN conversations c ON c.id = a.conversation_id
		WHERE CASE WHEN json_valid(c.metadata) THEN json_extract(c.metadata, '$.origin') = 'model_proxy' ELSE 0 END`); err != nil {
		return result, err
	}
	if len(rows) == 0 {
		return result, nil
	}
	const batchSize = 200
	files := make([]string, 0, len(rows))
	conversationIDs := make(map[string]bool)
	for start := 0; start < len(rows); start += batchSize {
		end := start + batchSize
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[start:end]
		ids := make([]any, 0, len(batch))
		for _, row := range batch {
			ids = append(ids, row.ID)
			if row.ConversationID != "" {
				conversationIDs[row.ConversationID] = true
			}
			if strings.TrimSpace(row.StoragePath) != "" {
				files = append(files, filepath.FromSlash(row.StoragePath))
			}
		}
		in := placeholders(len(batch))
		tx, err := s.DB().BeginTxx(ctx, nil)
		if err != nil {
			return result, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE message_parts SET attachment_id = NULL WHERE attachment_id IN (`+in+`)`, ids...); err != nil {
			_ = tx.Rollback()
			return result, fmt.Errorf("clear attachment reference: %w", err)
		}
		execResult, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE id IN (`+in+`)`, ids...)
		if err != nil {
			_ = tx.Rollback()
			return result, fmt.Errorf("delete attachments: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return result, err
		}
		if deleted, err := execResult.RowsAffected(); err == nil {
			result.AttachmentsRemoved += deleted
		}
	}
	result.FilesRemoved, result.FileBytesFreed, result.Warnings = s.removeDeletedRecordFiles(files)
	for conversationID := range conversationIDs {
		if err := s.updateModelProxyRecordedBytes(ctx, conversationID); err != nil {
			return result, fmt.Errorf("recalculate proxy conversation %s size: %w", conversationID, err)
		}
	}
	return result, nil
}
