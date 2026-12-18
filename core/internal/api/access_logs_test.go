package api_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestAccessLogCleanupByDateAndClearAll(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	now := time.Now()
	oldPath := "/test-access-log-old-" + now.Format("150405")
	todayPath := "/test-access-log-today-" + now.Format("150405")
	_, err := e.svc.DB().ExecContext(ctx, `INSERT INTO api_access_logs
		(id, method, path, status_code, latency_ms, actor, created_at)
		VALUES (?, 'GET', ?, 200, 1, 'test', ?), (?, 'GET', ?, 200, 1, 'test', ?)`,
		"log_test_old", oldPath, now.AddDate(0, 0, -2).Format(time.RFC3339Nano),
		"log_test_today", todayPath, now.Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("insert access logs: %v", err)
	}

	status, body := e.call(http.MethodDelete, "/api/v1/logs/access/before/"+now.Format("2006-01-02"), "service", nil)
	requireStatus(t, "delete access logs before date", status, http.StatusOK, body)
	deleted := decode[struct {
		Deleted int64 `json:"deleted"`
	}](t, body, "delete access logs before date")
	if deleted.Deleted < 1 {
		t.Fatalf("deleted before date = %d", deleted.Deleted)
	}

	status, body = e.call(http.MethodGet, "/api/v1/logs/access?q="+url.QueryEscape(oldPath), "service", nil)
	requireStatus(t, "list old access logs", status, http.StatusOK, body)
	oldResult := decode[struct {
		Total int `json:"total"`
	}](t, body, "list old access logs")
	if oldResult.Total != 0 {
		t.Fatalf("old access logs still present: %d", oldResult.Total)
	}

	status, body = e.call(http.MethodGet, "/api/v1/logs/access?q="+url.QueryEscape(todayPath), "service", nil)
	requireStatus(t, "list today access logs", status, http.StatusOK, body)
	todayResult := decode[struct {
		Total int `json:"total"`
	}](t, body, "list today access logs")
	if todayResult.Total != 1 {
		t.Fatalf("today access logs = %d, want 1", todayResult.Total)
	}

	status, body = e.call(http.MethodDelete, "/api/v1/logs/access/before/not-a-date", "service", nil)
	requireStatus(t, "reject invalid access-log date", status, http.StatusBadRequest, body)

	status, body = e.call(http.MethodDelete, "/api/v1/logs/access", "service", nil)
	requireStatus(t, "clear access logs", status, http.StatusOK, body)
	status, body = e.call(http.MethodGet, "/api/v1/logs/access?q="+url.QueryEscape(todayPath), "service", nil)
	requireStatus(t, "list access logs after clear", status, http.StatusOK, body)
	cleared := decode[struct {
		Total int `json:"total"`
	}](t, body, "list access logs after clear")
	if cleared.Total != 0 {
		t.Fatalf("access logs after clear = %d, want 0", cleared.Total)
	}
}
