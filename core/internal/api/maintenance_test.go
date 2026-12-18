package api_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type maintenanceResponse struct {
	Action             string   `json:"action"`
	Message            string   `json:"message"`
	FilesRemoved       int      `json:"files_removed"`
	BytesFreed         int64    `json:"bytes_freed"`
	OrphanFilesRemoved int      `json:"orphan_files_removed"`
	OrphanBytesRemoved int64    `json:"orphan_bytes_removed"`
	TempFilesRemoved   int      `json:"temp_files_removed"`
	TempBytesRemoved   int64    `json:"temp_bytes_removed"`
	RecordsDeleted     int64    `json:"records_deleted"`
	Vacuumed           bool     `json:"vacuumed"`
	Warnings           []string `json:"warnings"`
}

func TestMaintenanceCleanupCache(t *testing.T) {
	e := newTestEnv(t)
	cacheDir := filepath.Join(e.store.DataDir, "cache")
	nested := filepath.Join(cacheDir, "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "one.bin"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "two.bin"), []byte("abcdef"), 0o644); err != nil {
		t.Fatal(err)
	}
	status, body := e.call(http.MethodPost, "/api/v1/system/maintenance/cleanup-cache", "service", nil)
	requireStatus(t, "cleanup cache", status, http.StatusOK, body)
	result := decode[maintenanceResponse](t, body, "cleanup cache")
	if result.FilesRemoved != 2 || result.BytesFreed != 11 {
		t.Fatalf("cleanup cache result = %+v", result)
	}
	if entries, err := os.ReadDir(cacheDir); err != nil || len(entries) != 0 {
		t.Fatalf("cache directory was not emptied: entries=%v err=%v", entries, err)
	}
}

func TestDeleteBackup(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.call(http.MethodPost, "/api/v1/system/backups", "service", nil)
	requireStatus(t, "create backup", status, http.StatusCreated, body)
	created := decode[struct {
		Name string `json:"name"`
	}](t, body, "create backup")
	if created.Name == "" {
		t.Fatalf("backup name missing: %s", body)
	}
	status, body = e.call(http.MethodDelete, "/api/v1/system/backups/"+created.Name, "service", nil)
	requireStatus(t, "delete backup", status, http.StatusOK, body)
	status, body = e.call(http.MethodGet, "/api/v1/system/backups", "service", nil)
	requireStatus(t, "list backups after delete", status, http.StatusOK, body)
	list := decode[struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}](t, body, "list backups after delete")
	for _, item := range list.Items {
		if item.Name == created.Name {
			t.Fatalf("deleted backup still listed: %s", item.Name)
		}
	}
	status, body = e.call(http.MethodDelete, "/api/v1/system/backups/"+created.Name, "service", nil)
	requireStatus(t, "delete missing backup", status, http.StatusNotFound, body)
}

func TestMaintenanceCleanupJunk(t *testing.T) {
	e := newTestEnv(t)
	projectID := createProject(t, e, "清理垃圾测试")
	_, runID := importConversation(t, e, projectID, "原始记录")

	validRaw := filepath.Join(e.store.DataDir, "raw", "requests", runID+".json")
	if _, err := os.Stat(validRaw); err != nil {
		t.Fatalf("imported raw request missing: %v", err)
	}
	orphanRaw := filepath.Join(e.store.DataDir, "raw", "requests", "orphan_run.json")
	orphanAttachment := filepath.Join(e.store.DataDir, "attachments", "images", "orphan.png")
	staleTemp := filepath.Join(e.store.DataDir, "observer", "blobs", ".ingest-old")
	for path, content := range map[string]string{orphanRaw: "orphan", orphanAttachment: "image", staleTemp: "temp"} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}

	status, body := e.call(http.MethodPost, "/api/v1/system/maintenance/cleanup-junk", "service", nil)
	requireStatus(t, "cleanup junk", status, http.StatusOK, body)
	result := decode[maintenanceResponse](t, body, "cleanup junk")
	if result.OrphanFilesRemoved != 2 || result.TempFilesRemoved != 1 ||
		result.FilesRemoved != 3 || result.OrphanBytesRemoved != 11 || result.TempBytesRemoved != 4 {
		t.Fatalf("cleanup junk result = %+v", result)
	}
	for _, path := range []string{orphanRaw, orphanAttachment, staleTemp} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("junk file still exists: %s (err=%v)", path, err)
		}
	}
	if _, err := os.Stat(validRaw); err != nil {
		t.Fatalf("referenced raw file was removed: %v", err)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM model_runs`); n != 1 {
		t.Fatalf("cleanup junk deleted model runs, count=%d", n)
	}
}

func TestMaintenanceClearBusinessData(t *testing.T) {
	e := newTestEnv(t)
	projectID := createProject(t, e, "清除数据测试")
	_, runID := importConversation(t, e, projectID, "待清除对话")
	createAPIKeyWithScopes(t, e, "keep-me", projectID, []string{"conversation:read"})
	providerID := createModelProxyProvider(t, e, "Keep Provider", "http://127.0.0.1:1", []string{"openai_chat_completions"})
	createModelProxyModel(t, e, providerID, "keep-model", []string{"openai_chat_completions"})
	rawPath := filepath.Join(e.store.DataDir, "raw", "requests", runID+".json")
	if _, err := os.Stat(rawPath); err != nil {
		t.Fatalf("raw request missing before clear: %v", err)
	}

	status, body := e.call(http.MethodPost, "/api/v1/system/maintenance/clear-data", "service", map[string]any{"confirm": "WRONG"})
	requireStatus(t, "reject wrong clear-data confirmation", status, http.StatusBadRequest, body)
	status, body = e.call(http.MethodPost, "/api/v1/system/maintenance/clear-data", "service", map[string]any{"confirm": "DELETE"})
	requireStatus(t, "clear business data", status, http.StatusOK, body)
	result := decode[maintenanceResponse](t, body, "clear business data")
	if result.RecordsDeleted == 0 || result.FilesRemoved == 0 {
		t.Fatalf("clear business data result = %+v", result)
	}
	for _, table := range []string{"projects", "conversations", "messages", "messages_fts", "model_runs"} {
		if n := proxyCount(t, e, `SELECT COUNT(*) FROM `+table); n != 0 {
			t.Fatalf("%s not cleared, count=%d", table, n)
		}
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM api_keys WHERE name = ?`, "keep-me"); n != 1 {
		t.Fatalf("API keys not preserved, count=%d", n)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM model_providers WHERE id = ?`, providerID); n != 1 {
		t.Fatalf("model providers not preserved, count=%d", n)
	}
	if n := proxyCount(t, e, `SELECT COUNT(*) FROM model_catalog WHERE provider_id = ? AND model_name = ?`, providerID, "keep-model"); n != 1 {
		t.Fatalf("models not preserved, count=%d", n)
	}
	if _, err := os.Stat(rawPath); !os.IsNotExist(err) {
		t.Fatalf("raw file still exists after clear: %v", err)
	}
}
