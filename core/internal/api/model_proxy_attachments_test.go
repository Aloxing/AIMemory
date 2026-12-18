package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

const proxyImageDataURL = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func countFilesUnder(t *testing.T, root string) int {
	t.Helper()
	count := 0
	err := filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if info != nil && !info.IsDir() {
			count++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return count
}

func findFileContaining(t *testing.T, root string, needle []byte) string {
	t.Helper()
	found := ""
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if info == nil || info.IsDir() {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if bytes.Contains(content, needle) {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil && err != filepath.SkipAll {
		t.Fatalf("walk %s: %v", root, err)
	}
	return found
}

func TestModelProxyDoesNotPersistAttachments(t *testing.T) {
	e := newTestEnv(t)
	upstream, capture := newNonStreamProxyUpstream(t)
	defer upstream.Close()
	projectID := createProject(t, e, "Attachment Project")
	providerID := createModelProxyProvider(t, e, "Attachment Provider", upstream.URL, []string{"openai_chat_completions"})
	createModelProxyModel(t, e, providerID, "attachment-test-model", []string{"openai_chat_completions"})
	key := createAPIKeyWithScopes(t, e, "attachment-key", projectID, []string{"model:invoke"})

	status, _, responseBody := proxyCall(t, e, http.MethodPost, "/v1/chat/completions", "key:"+key, map[string]any{
		"model":  "attachment-test-model",
		"stream": false,
		"messages": []any{map[string]any{
			"role": "user",
			"content": []any{
				map[string]any{"type": "text", "text": "describe this image"},
				map[string]any{"type": "image_url", "image_url": map[string]any{"url": proxyImageDataURL}},
			},
		}},
	}, nil)
	requireStatus(t, "proxy call with inline image", status, http.StatusOK, responseBody)

	// The upstream request still receives the complete inline image.
	requests := capture.all()
	if len(requests) != 1 {
		t.Fatalf("upstream requests = %d, want 1", len(requests))
	}
	upstreamBody, err := json.Marshal(requests[0].body)
	if err != nil {
		t.Fatalf("marshal captured upstream request: %v", err)
	}
	if !bytes.Contains(upstreamBody, []byte("iVBORw0KGgo")) {
		t.Fatalf("upstream request lost the inline image data")
	}

	// Nothing attachment-related is kept locally: no rows, no files, and no
	// inline base64 in any persisted payload or raw file.
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM attachments`); n != 0 {
		t.Fatalf("attachments rows = %d, want 0", n)
	}
	if n := countFilesUnder(t, filepath.Join(e.store.DataDir, "attachments")); n != 0 {
		t.Fatalf("attachment files = %d, want 0", n)
	}
	for _, query := range []string{
		`SELECT COUNT(*) FROM model_runs WHERE request_payload LIKE '%iVBORw0KGgo%' OR response_payload LIKE '%iVBORw0KGgo%'
			OR normalized_request LIKE '%iVBORw0KGgo%' OR normalized_response LIKE '%iVBORw0KGgo%'`,
		`SELECT COUNT(*) FROM model_requests WHERE raw_payload LIKE '%iVBORw0KGgo%' OR normalized_payload LIKE '%iVBORw0KGgo%'`,
		`SELECT COUNT(*) FROM model_responses WHERE raw_payload LIKE '%iVBORw0KGgo%' OR normalized_payload LIKE '%iVBORw0KGgo%'`,
		`SELECT COUNT(*) FROM messages WHERE raw_payload LIKE '%iVBORw0KGgo%'`,
		`SELECT COUNT(*) FROM message_parts WHERE raw_payload LIKE '%iVBORw0KGgo%' OR text LIKE '%iVBORw0KGgo%'`,
		`SELECT COUNT(*) FROM canonical_items WHERE payload LIKE '%iVBORw0KGgo%' OR raw_payload LIKE '%iVBORw0KGgo%'`,
	} {
		if n := proxyCount(t, e, query); n != 0 {
			t.Fatalf("stored payload still contains image data (%q): %d rows", query, n)
		}
	}
	if path := findFileContaining(t, filepath.Join(e.store.DataDir, "raw"), []byte("iVBORw0KGgo")); path != "" {
		t.Fatalf("raw file still contains image data: %s", path)
	}

	// The record keeps a readable placeholder and the exact provider usage.
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM model_runs WHERE request_payload LIKE '%attachment omitted%'`); n != 1 {
		t.Fatalf("placeholder rows = %d, want 1", n)
	}
	var totalTokens int
	if err := e.svc.DB().Get(&totalTokens, `SELECT total_tokens FROM model_runs LIMIT 1`); err != nil {
		t.Fatalf("read total_tokens: %v", err)
	}
	if totalTokens != 15 {
		t.Fatalf("recorded total_tokens = %d, want 15", totalTokens)
	}
}
