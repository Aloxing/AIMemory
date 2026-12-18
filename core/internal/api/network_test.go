package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServiceTokenIsRejectedFromNonLoopback(t *testing.T) {
	e := newTestEnv(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/system/status", nil)
	req.Header.Set("X-AIMemory-Token", e.token)
	req.RemoteAddr = "192.168.1.25:4321"
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	requireStatus(t, "remote service token", rec.Code, http.StatusUnauthorized, rec.Body.Bytes())
}

func TestAPIKeyWorksFromNonLoopback(t *testing.T) {
	e := newTestEnv(t)
	projectID := createProject(t, e, "局域网 API Key")
	key := createAPIKeyWithScopes(t, e, "lan-key", projectID, []string{"settings:admin"})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/system/status", nil)
	req.Header.Set("X-API-Key", key)
	req.RemoteAddr = "192.168.1.25:4321"
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	requireStatus(t, "remote api key", rec.Code, http.StatusOK, rec.Body.Bytes())
}

func TestLANModeAllowsBrowserOrigins(t *testing.T) {
	e := newTestEnv(t)
	e.svc.Host = "0.0.0.0"
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Header.Set("Origin", "http://192.168.1.50:3000")
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("lan health status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://192.168.1.50:3000" {
		t.Fatalf("lan CORS origin = %q", got)
	}

	e.svc.Host = "127.0.0.1"
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Header.Set("Origin", "http://192.168.1.50:3000")
	e.handler.ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("loopback CORS should not allow LAN origin, got %q", got)
	}
}
