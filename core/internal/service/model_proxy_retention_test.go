package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aimemory/internal/storage"
)

func newRetentionTestService(t *testing.T) *Service {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	svc := New(store)
	t.Cleanup(func() { _ = store.Close() })
	return svc
}

func importRetentionTestProxy(t *testing.T, svc *Service, content string) (string, string) {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"request": map[string]any{
			"model": "retention-test-model",
			"messages": []any{
				map[string]any{"role": "user", "content": content},
			},
		},
		"response": map[string]any{
			"id": "chatcmpl_retention", "object": "chat.completion", "model": "retention-test-model",
			"choices": []any{map[string]any{
				"index": 0, "finish_reason": "stop",
				"message": map[string]any{"role": "assistant", "content": "ok"},
			}},
			"usage": map[string]any{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
		},
	})
	if err != nil {
		t.Fatalf("marshal import data: %v", err)
	}
	conv, run, err := svc.ImportConversationWithOptions(context.Background(), "", "模型代理 · retention test",
		"openai_chat_completions", data, ImportConversationOptions{
			Metadata: map[string]any{"origin": "model_proxy"},
		})
	if err != nil {
		t.Fatalf("import proxy conversation: %v", err)
	}
	return conv.ID, run.ID
}

const retentionTestImageDataURL = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func importRetentionTestProxyWithImage(t *testing.T, svc *Service, metadata map[string]any) (string, string) {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"request": map[string]any{
			"model": "retention-test-model",
			"messages": []any{map[string]any{
				"role": "user",
				"content": []any{
					map[string]any{"type": "text", "text": "describe this image"},
					map[string]any{"type": "image_url", "image_url": map[string]any{"url": retentionTestImageDataURL}},
				},
			}},
		},
		"response": map[string]any{
			"id": "chatcmpl_retention", "object": "chat.completion", "model": "retention-test-model",
			"choices": []any{map[string]any{
				"index": 0, "finish_reason": "stop",
				"message": map[string]any{"role": "assistant", "content": "ok"},
			}},
			"usage": map[string]any{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
		},
	})
	if err != nil {
		t.Fatalf("marshal import data: %v", err)
	}
	conv, run, err := svc.ImportConversationWithOptions(context.Background(), "", "模型代理 · attachment test",
		"openai_chat_completions", data, ImportConversationOptions{Metadata: metadata})
	if err != nil {
		t.Fatalf("import conversation: %v", err)
	}
	return conv.ID, run.ID
}

func recordedBytes(t *testing.T, svc *Service, conversationID string) int64 {
	t.Helper()
	var size sql.NullInt64
	if err := svc.DB().Get(&size, `SELECT json_extract(metadata, '$.recorded_bytes') FROM conversations WHERE id = ?`, conversationID); err != nil {
		t.Fatalf("read recorded_bytes: %v", err)
	}
	if !size.Valid {
		t.Fatalf("recorded_bytes missing for %s", conversationID)
	}
	return size.Int64
}

func countRows(t *testing.T, svc *Service, table, column, id string) int {
	t.Helper()
	var n int
	if err := svc.DB().Get(&n, "SELECT COUNT(*) FROM "+table+" WHERE "+column+" = ?", id); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func conversationRetentionState(t *testing.T, svc *Service, conversationID string) (archived bool, recorded int64, deleted bool) {
	t.Helper()
	var row struct {
		Archived int            `db:"archived"`
		Recorded sql.NullInt64  `db:"recorded_bytes"`
		Deleted  sql.NullString `db:"deleted_at"`
	}
	if err := svc.DB().Get(&row, `
		SELECT
			CASE WHEN json_valid(metadata) THEN COALESCE(json_extract(metadata, '$.retention_archived'), 0) ELSE 0 END AS archived,
			CASE WHEN json_valid(metadata) THEN json_extract(metadata, '$.recorded_bytes') END AS recorded_bytes,
			deleted_at
		FROM conversations WHERE id = ?`, conversationID); err != nil {
		t.Fatalf("read retention state for %s: %v", conversationID, err)
	}
	return row.Archived != 0, row.Recorded.Int64, row.Deleted.Valid
}

func runRetentionState(t *testing.T, svc *Service, runID string) (deleted bool, requestPayload string) {
	t.Helper()
	var row struct {
		Deleted sql.NullString `db:"deleted_at"`
		Request string         `db:"request_payload"`
	}
	if err := svc.DB().Get(&row, `SELECT deleted_at, request_payload FROM model_runs WHERE id = ?`, runID); err != nil {
		t.Fatalf("read run retention state for %s: %v", runID, err)
	}
	return row.Deleted.Valid, row.Request
}

func TestModelProxyRetentionEvictsOldestBySize(t *testing.T) {
	svc := newRetentionTestService(t)
	ctx := context.Background()
	content := strings.Repeat("retention payload ", 1000)
	type record struct {
		convID string
		runID  string
		size   int64
	}
	records := make([]record, 4)
	for i := range records {
		convID, runID := importRetentionTestProxy(t, svc, content)
		records[i] = record{convID: convID, runID: runID, size: recordedBytes(t, svc, convID)}
	}

	// Allow only the two newest conversations to fit.
	maxBytes := records[2].size + records[3].size
	result, err := svc.pruneModelProxyConversationsLocked(ctx, maxBytes, 0, records[3].convID)
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if result.ConversationsCompacted != 2 || result.TotalRecordsAfter != 2 {
		t.Fatalf("prune result = %+v, want 2 compacted and 2 active remaining", result)
	}
	if result.TotalBytesAfter > maxBytes {
		t.Fatalf("remaining bytes %d exceeds limit %d", result.TotalBytesAfter, maxBytes)
	}
	for i, rec := range records {
		archived, recorded, deleted := conversationRetentionState(t, svc, rec.convID)
		runDeleted, requestPayload := runRetentionState(t, svc, rec.runID)
		if i < 2 {
			if !archived || recorded != 0 || !deleted {
				t.Fatalf("conversation %d should be an archived tombstone: archived=%v recorded=%d deleted=%v", i, archived, recorded, deleted)
			}
			if !runDeleted || requestPayload != "{}" {
				t.Fatalf("model run %d should be trimmed and hidden: deleted=%v request_payload=%q", i, runDeleted, requestPayload)
			}
			for _, table := range []string{"messages", "model_requests", "model_responses", "stream_events"} {
				column := "conversation_id"
				if table == "model_requests" || table == "model_responses" || table == "stream_events" {
					column = "run_id"
				}
				id := rec.convID
				if column == "run_id" {
					id = rec.runID
				}
				if n := countRows(t, svc, table, column, id); n != 0 {
					t.Fatalf("%s for archived conversation %d = %d, want 0", table, i, n)
				}
			}
			// Token usage survives retention for API key statistics.
			if n := countRows(t, svc, "usage_records", "run_id", rec.runID); n != 1 {
				t.Fatalf("usage records for archived run %d = %d, want 1", i, n)
			}
			for _, kind := range []string{"requests", "responses"} {
				path := filepath.Join(svc.Store.DataDir, "raw", kind, rec.runID+".json")
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("raw %s file for archived run still exists: %v", kind, err)
				}
			}
		} else {
			if archived || recorded <= 0 || deleted {
				t.Fatalf("conversation %d should stay active: archived=%v recorded=%d deleted=%v", i, archived, recorded, deleted)
			}
			if runDeleted || requestPayload == "{}" {
				t.Fatalf("model run %d should stay active: deleted=%v request_payload=%q", i, runDeleted, requestPayload)
			}
			if n := countRows(t, svc, "model_runs", "conversation_id", rec.convID); n != 1 {
				t.Fatalf("conversation %d runs = %d, want 1", i, n)
			}
			path := filepath.Join(svc.Store.DataDir, "raw", "requests", rec.runID+".json")
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("raw request file for retained run missing: %v", err)
			}
		}
	}
}

func TestModelProxyRetentionCountLimitAndSoftDeleted(t *testing.T) {
	svc := newRetentionTestService(t)
	ctx := context.Background()
	ids := make([]string, 4)
	for i := range ids {
		ids[i], _ = importRetentionTestProxy(t, svc, "count limit")
	}
	if _, err := svc.DB().Exec(`UPDATE conversations SET deleted_at = ? WHERE id = ?`, "2026-01-01T00:00:00Z", ids[0]); err != nil {
		t.Fatalf("soft delete conversation: %v", err)
	}

	result, err := svc.pruneModelProxyConversationsLocked(ctx, 0, 2, "")
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	// The soft-deleted conversation is archived and the oldest live one is
	// compacted so that two active conversations remain.
	if result.TotalRecordsAfter != 2 || result.ConversationsCompacted != 2 {
		t.Fatalf("prune result = %+v, want 2 active remaining and 2 compacted", result)
	}
	for i, id := range ids {
		archived, _, _ := conversationRetentionState(t, svc, id)
		if i < 2 && !archived {
			t.Fatalf("old conversation %d should be archived", i)
		}
		if i >= 2 && archived {
			t.Fatalf("new conversation %d should stay active", i)
		}
	}
}

func TestModelProxyRetentionBackfillsLegacySizes(t *testing.T) {
	svc := newRetentionTestService(t)
	ctx := context.Background()
	oldID, _ := importRetentionTestProxy(t, svc, "legacy old payload")
	newID, _ := importRetentionTestProxy(t, svc, "legacy new payload")
	if _, err := svc.DB().Exec(`UPDATE conversations SET metadata = json_remove(metadata, '$.recorded_bytes') WHERE id IN (?, ?)`, oldID, newID); err != nil {
		t.Fatalf("remove recorded_bytes: %v", err)
	}

	result, err := svc.pruneModelProxyConversationsLocked(ctx, 0, 1, newID)
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if result.TotalRecordsAfter != 1 || result.TotalBytesBefore <= 0 {
		t.Fatalf("prune result = %+v, want 1 active and a non-zero measured total", result)
	}
	oldArchived, oldRecorded, _ := conversationRetentionState(t, svc, oldID)
	if !oldArchived || oldRecorded != 0 {
		t.Fatalf("old legacy conversation should be archived with recorded_bytes=0: archived=%v recorded=%d", oldArchived, oldRecorded)
	}
	newArchived, newRecorded, newDeleted := conversationRetentionState(t, svc, newID)
	if newArchived || newRecorded <= 0 || newDeleted {
		t.Fatalf("new conversation should stay active with a size: archived=%v recorded=%d deleted=%v", newArchived, newRecorded, newDeleted)
	}
}

func TestModelProxyRetentionProtectsNewestRecord(t *testing.T) {
	svc := newRetentionTestService(t)
	ctx := context.Background()
	convID, _ := importRetentionTestProxy(t, svc, "newest payload")
	if _, err := svc.DB().Exec(`UPDATE conversations SET metadata = json_set(metadata, '$.recorded_bytes', 1) WHERE id = ?`, convID); err != nil {
		t.Fatalf("shrink recorded_bytes: %v", err)
	}
	result, err := svc.pruneModelProxyConversationsLocked(ctx, 1, 0, convID)
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	archived, _, deleted := conversationRetentionState(t, svc, convID)
	if result.ConversationsCompacted != 0 || archived || deleted {
		t.Fatalf("protected conversation was compacted: %+v archived=%v deleted=%v", result, archived, deleted)
	}
}

func TestPurgeModelProxyAttachmentsRemovesOnlyProxyAttachments(t *testing.T) {
	svc := newRetentionTestService(t)
	ctx := context.Background()
	proxyConv, proxyRun := importRetentionTestProxyWithImage(t, svc, map[string]any{"origin": "model_proxy"})
	manualConv, _ := importRetentionTestProxyWithImage(t, svc, map[string]any{"origin": "manual"})

	// Both imports stored one attachment before the new no-attachment policy.
	if n := countRows(t, svc, "attachments", "conversation_id", proxyConv); n != 1 {
		t.Fatalf("proxy attachments = %d, want 1", n)
	}
	if n := countRows(t, svc, "attachments", "conversation_id", manualConv); n != 1 {
		t.Fatalf("manual attachments = %d, want 1", n)
	}
	var proxyPath, manualPath string
	if err := svc.DB().Get(&proxyPath, `SELECT storage_path FROM attachments WHERE conversation_id = ?`, proxyConv); err != nil {
		t.Fatalf("load proxy attachment path: %v", err)
	}
	if err := svc.DB().Get(&manualPath, `SELECT storage_path FROM attachments WHERE conversation_id = ?`, manualConv); err != nil {
		t.Fatalf("load manual attachment path: %v", err)
	}

	cleanup, err := svc.PurgeModelProxyAttachments(ctx)
	if err != nil {
		t.Fatalf("purge proxy attachments: %v", err)
	}
	if cleanup.AttachmentsRemoved != 1 || cleanup.FilesRemoved != 1 {
		t.Fatalf("cleanup = %+v, want one attachment and one file removed", cleanup)
	}
	if n := countRows(t, svc, "attachments", "conversation_id", proxyConv); n != 0 {
		t.Fatalf("proxy attachments after purge = %d, want 0", n)
	}
	if n := countRows(t, svc, "attachments", "conversation_id", manualConv); n != 1 {
		t.Fatalf("manual attachments after purge = %d, want 1", n)
	}
	if _, err := os.Stat(filepath.Join(svc.Store.DataDir, proxyPath)); !os.IsNotExist(err) {
		t.Fatalf("proxy attachment file still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(svc.Store.DataDir, manualPath)); err != nil {
		t.Fatalf("manual attachment file was removed: %v", err)
	}
	if n := countRows(t, svc, "usage_records", "run_id", proxyRun); n != 1 {
		t.Fatalf("proxy usage records after purge = %d, want 1", n)
	}
}

func TestStripAttachmentDataRemovesInlineMediaAndKeepsUsage(t *testing.T) {
	input := []byte(`{
		"request": {
			"messages": [{"role":"user","content":[
				{"type":"text","text":"keep this text"},
				{"type":"image_url","image_url":{"url":"` + retentionTestImageDataURL + `"}},
				{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + strings.Repeat("A", 128) + `"}}
			]}]
		},
		"response": {"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15}}
	}`)
	cleaned, changed, err := stripAttachmentData(input)
	if err != nil {
		t.Fatalf("stripAttachmentData: %v", err)
	}
	if !changed {
		t.Fatalf("stripAttachmentData did not change media payload")
	}
	text := string(cleaned)
	for _, forbidden := range []string{"iVBORw0KGgo", strings.Repeat("A", 128)} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("cleaned payload still contains attachment data")
		}
	}
	for _, required := range []string{"keep this text", `"total_tokens":15`, "attachment omitted"} {
		if !strings.Contains(text, required) {
			t.Fatalf("cleaned payload lost %q: %s", required, text)
		}
	}
}
