package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"aimemory/internal/app"
	"aimemory/internal/mcp"
	"aimemory/internal/redact"
	"aimemory/internal/security"
	"aimemory/internal/service"
)

type Server struct {
	svc          *service.Service
	serviceToken string
	mux          *http.ServeMux
	mcp          *mcp.Server
	openapi      []byte
	dataVersion  atomic.Uint64
}

func New(svc *service.Service, serviceToken string) *Server {
	a := &Server{svc: svc, serviceToken: serviceToken, mux: http.NewServeMux(), mcp: mcp.New(svc)}
	a.openapi = buildOpenAPI(svc)
	a.routes()
	return a
}

// Handler returns the root HTTP handler with authentication, CORS, request
// logging, panic recovery and reasoning redaction for restricted API keys.
func (a *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		setCORS(w, r, !a.svc.LoopbackOnly())
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		path := r.URL.Path
		if path != "/openapi.json" && path != "/mcp" && !strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/v1/") {
			http.NotFound(w, r)
			return
		}
		public := path == "/api/v1/health" || path == "/openapi.json"
		var actor security.Actor
		var keyID *string
		if !public {
			var err error
			actor, keyID, err = a.authenticate(r)
			if err != nil {
				if errors.Is(err, errUnauthorized) {
					if strings.HasPrefix(path, "/v1/") {
						writeOpenAIError(w, http.StatusUnauthorized, "invalid_api_key", "需要有效的 API Key", "", "authentication_error")
					} else {
						writeError(w, http.StatusUnauthorized, "unauthorized", "需要有效的本地服务令牌或 API Key", nil)
					}
				} else {
					if strings.HasPrefix(path, "/v1/") {
						writeOpenAIError(w, http.StatusInternalServerError, "authentication_failed", "认证过程失败", "", "server_error")
					} else {
						writeError(w, http.StatusInternalServerError, "auth_error", "认证过程失败", nil)
					}
				}
				return
			}
			r = r.WithContext(security.WithActor(r.Context(), actor))
		}
		if strings.HasPrefix(path, "/v1/") {
			a.serveModelProxyPath(w, r, actor, keyID, start)
			return
		}

		rec := &bufferWriter{header: http.Header{}, status: http.StatusOK}
		func() {
			defer func() {
				if p := recover(); p != nil {
					rec = &bufferWriter{header: http.Header{}, status: http.StatusInternalServerError}
					rec.Header().Set("Content-Type", "application/json; charset=utf-8")
					rec.WriteHeader(http.StatusInternalServerError)
					_, _ = rec.Write([]byte(`{"error":{"code":"internal_error","message":"internal server error"}}`))
				}
			}()
			if path == "/mcp" {
				a.mcp.Handle(rec, r)
				return
			}
			a.mux.ServeHTTP(rec, r)
		}()

		body := rec.body.Bytes()
		// API keys without reasoning:read never receive provider reasoning
		// content. Service tokens and keys with the scope are allowed.
		if !public && !actor.HasScope("reasoning:read") && strings.Contains(rec.Header().Get("Content-Type"), "json") && len(body) > 0 {
			if redacted, ok := redactJSON(body); ok {
				body = redacted
			}
		}
		for k, vals := range rec.header {
			if k == "Content-Length" {
				continue
			}
			w.Header()[k] = vals
		}
		w.WriteHeader(rec.status)
		if r.Method != http.MethodHead {
			_, _ = w.Write(body)
		}

		elapsed := time.Since(start).Milliseconds()
		errText := ""
		if rec.status >= 400 {
			errText = extractErrorMessage(body)
		}
		// Keep the access-log endpoints and the version poll out of the access
		// log itself: reading or clearing logs must not generate new rows.
		skipAccessLog := path == "/api/v1/system/version" || strings.HasPrefix(path, "/api/v1/logs/access")
		if !public && !skipAccessLog {
			logCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			a.svc.RecordAccessLog(logCtx, r.Method, path, rec.status, int(elapsed), actor.Name, keyID, clientIP(r), errText)
			cancel()
		}
		if rec.status < 400 && (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete) {
			a.dataVersion.Add(1)
		}
	})
}

type bufferWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *bufferWriter) Header() http.Header { return b.header }

func (b *bufferWriter) WriteHeader(status int) { b.status = status }

func (b *bufferWriter) Write(p []byte) (int, error) { return b.body.Write(p) }

func redactJSON(body []byte) ([]byte, bool) {
	var generic any
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&generic); err != nil {
		return body, false
	}
	cleaned := redact.Value(generic)
	out, err := json.Marshal(cleaned)
	if err != nil {
		return body, false
	}
	return out, true
}

func extractErrorMessage(body []byte) string {
	var env struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &env) == nil {
		if env.Error.Message != "" {
			return env.Error.Message
		}
		return env.Message
	}
	return ""
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func setCORS(w http.ResponseWriter, r *http.Request, allowLAN bool) {
	origin := r.Header.Get("Origin")
	if origin != "" && allowedOrigin(origin, allowLAN) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-AIMemory-Token, X-API-Key, Accept, MCP-Protocol-Version, Mcp-Session-Id, X-AIMemory-Project, X-AIMemory-Provider, X-AIMemory-Title, X-AIMemory-Context-Length, X-AIMemory-Reasoning-Effort, OpenAI-Organization, OpenAI-Project, OpenAI-Beta")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition, X-AIMemory-Context-Length, X-AIMemory-Context-Truncated, X-AIMemory-Context-Estimated-Tokens, X-AIMemory-Reasoning-Effort")
		w.Header().Set("Access-Control-Max-Age", "600")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
}

func allowedOrigin(origin string, allowLAN bool) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if u.Scheme == "tauri" {
		return true
	}
	if allowLAN && (u.Scheme == "http" || u.Scheme == "https") {
		return true
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1", "tauri.localhost":
		return true
	}
	return false
}

var errUnauthorized = errors.New("unauthorized")

func (a *Server) authenticate(r *http.Request) (security.Actor, *string, error) {
	token := strings.TrimSpace(r.Header.Get("X-AIMemory-Token"))
	if token == "" {
		token = strings.TrimSpace(r.Header.Get("X-API-Key"))
	}
	if token == "" {
		authz := strings.TrimSpace(r.Header.Get("Authorization"))
		if len(authz) > 7 && strings.EqualFold(authz[:7], "Bearer ") {
			token = strings.TrimSpace(authz[7:])
		}
	}
	if token == "" {
		return security.Actor{}, nil, errUnauthorized
	}
	if security.SecureEqual(token, a.serviceToken) {
		if !isLoopbackRemote(r) {
			return security.Actor{}, nil, errUnauthorized
		}
		return security.Actor{Kind: "service", ID: "local-service", Name: "local-service", Scopes: []string{"*"}, IsService: true}, nil, nil
	}
	if !strings.HasPrefix(token, "amk_") || len(token) < 16 {
		return security.Actor{}, nil, errUnauthorized
	}
	prefix := token[:16]
	var key app.APIKey
	err := a.svc.DB().GetContext(r.Context(), &key, `SELECT * FROM api_keys WHERE key_prefix = ? LIMIT 1`, prefix)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return security.Actor{}, nil, errUnauthorized
		}
		return security.Actor{}, nil, err
	}
	if !security.SecureEqual(security.HashToken(token), key.KeyHash) {
		return security.Actor{}, nil, errUnauthorized
	}
	if !key.Enabled || key.RevokedAt != nil {
		// A revoked/disabled key is an authentication failure, not an internal
		// server error. Do not hint at the key's former validity in the HTTP response.
		return security.Actor{}, nil, errUnauthorized
	}
	if key.ExpiresAt != nil && *key.ExpiresAt != "" {
		if t, err := time.Parse(time.RFC3339, *key.ExpiresAt); err == nil && time.Now().After(t) {
			return security.Actor{}, nil, errUnauthorized
		}
	}
	var scopes, projectIDs []string
	_ = json.Unmarshal(key.Scopes, &scopes)
	_ = json.Unmarshal(key.ProjectIDs, &projectIDs)
	id := key.ID
	now := app.Now()
	if _, err := a.svc.DB().ExecContext(r.Context(), `UPDATE api_keys SET last_used_at = ? WHERE id = ?`, now, id); err == nil {
		// last_used_at is visible data in the API/MCP page, so a key use should
		// also wake the desktop's live-refresh watcher.
		a.dataVersion.Add(1)
	}
	return security.Actor{Kind: "api_key", ID: key.ID, Name: key.Name, Scopes: scopes, ProjectIDs: projectIDs}, &id, nil
}

func isLoopbackRemote(r *http.Request) bool {
	host := clientIP(r)
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return strings.EqualFold(host, "localhost")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string, details any) {
	payload := map[string]any{"code": code, "message": message}
	if details != nil {
		payload["details"] = details
	}
	writeJSON(w, status, map[string]any{"error": payload})
}

func (a *Server) mapError(w http.ResponseWriter, r *http.Request, err error) {
	if err == nil {
		return
	}
	var ve *service.ValidationError
	if errors.As(err, &ve) {
		details := map[string]any{"message": ve.Message}
		if ve.Field != "" {
			details["field"] = ve.Field
		}
		writeError(w, http.StatusBadRequest, "validation_error", err.Error(), details)
		return
	}
	if service.IsNotFound(err) {
		writeError(w, http.StatusNotFound, "not_found", "资源不存在", nil)
		return
	}
	log.Printf("internal error %s %s: %v", r.Method, r.URL.Path, err)
	writeError(w, http.StatusInternalServerError, "internal_error", "服务器内部错误", nil)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) bool {
	if maxBytes <= 0 {
		maxBytes = 8 << 20
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "请求体过大或无法读取", nil)
		return false
	}
	if len(bytes.TrimSpace(body)) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_json", "请求体不能为空", nil)
		return false
	}
	if err := json.Unmarshal(body, dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "请求体不是合法 JSON: "+err.Error(), nil)
		return false
	}
	return true
}

func actorOf(r *http.Request) security.Actor {
	a, _ := security.ActorFromContext(r.Context())
	return a
}

func allowedProjects(a security.Actor) []string {
	if a.IsService || len(a.ProjectIDs) == 0 {
		return nil
	}
	for _, id := range a.ProjectIDs {
		if id == "*" {
			return nil
		}
	}
	return a.ProjectIDs
}

// requireScope returns the actor and whether the required scope is present.
func (a *Server) requireScope(w http.ResponseWriter, r *http.Request, scope string) (security.Actor, bool) {
	actor := actorOf(r)
	if !actor.HasScope(scope) {
		writeError(w, http.StatusForbidden, "forbidden", "缺少所需权限: "+scope, nil)
		return actor, false
	}
	return actor, true
}

func (a *Server) allowProject(w http.ResponseWriter, r *http.Request, projectID string) bool {
	actor := actorOf(r)
	if !actor.CanProject(projectID) {
		writeError(w, http.StatusForbidden, "forbidden", "当前凭据未获授权访问该项目", nil)
		return false
	}
	return true
}

func intQuery(r *http.Request, key string, def int) int {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return def
	}
	var n int
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil {
		return def
	}
	return n
}

func boolQuery(r *http.Request, key string) bool {
	v := strings.ToLower(strings.TrimSpace(r.URL.Query().Get(key)))
	return v == "1" || v == "true" || v == "yes"
}

func (a *Server) routes() {
	a.mux.HandleFunc("GET /api/v1/health", a.handleHealth)
	a.mux.HandleFunc("GET /openapi.json", a.handleOpenAPI)

	a.mux.HandleFunc("GET /api/v1/dashboard", a.handleDashboard)
	a.mux.HandleFunc("GET /api/v1/system/status", a.handleSystemStatus)
	a.mux.HandleFunc("GET /api/v1/system/version", a.handleDataVersion)
	a.mux.HandleFunc("GET /api/v1/system/backups", a.handleListBackups)
	a.mux.HandleFunc("POST /api/v1/system/backups", a.handleCreateBackup)
	a.mux.HandleFunc("DELETE /api/v1/system/backups/{name}", a.handleDeleteBackup)
	a.mux.HandleFunc("POST /api/v1/system/maintenance/cleanup-cache", a.handleMaintenanceCleanupCache)
	a.mux.HandleFunc("POST /api/v1/system/maintenance/cleanup-junk", a.handleMaintenanceCleanupJunk)
	a.mux.HandleFunc("POST /api/v1/system/maintenance/prune-model-proxy", a.handleMaintenancePruneModelProxy)
	a.mux.HandleFunc("POST /api/v1/system/maintenance/clear-data", a.handleMaintenanceClearData)
	a.mux.HandleFunc("GET /api/v1/system/settings", a.handleListSettings)
	a.mux.HandleFunc("PUT /api/v1/system/settings/{key}", a.handleUpdateSetting)
	a.mux.HandleFunc("GET /api/v1/logs/access", a.handleAccessLogs)
	a.mux.HandleFunc("DELETE /api/v1/logs/access", a.handleClearAccessLogs)
	a.mux.HandleFunc("DELETE /api/v1/logs/access/before/{date}", a.handleDeleteAccessLogsBeforeDate)
	a.mux.HandleFunc("GET /api/v1/search", a.handleGlobalSearch)
	a.mux.HandleFunc("GET /api/v1/mcp/info", a.handleMCPInfo)
	a.mux.HandleFunc("GET /api/v1/api-keys", a.handleListAPIKeys)
	a.mux.HandleFunc("POST /api/v1/api-keys", a.handleCreateAPIKey)
	a.mux.HandleFunc("GET /api/v1/api-keys/{id}/usage", a.handleAPIKeyUsage)
	a.mux.HandleFunc("DELETE /api/v1/api-keys/{id}", a.handleRevokeAPIKey)
	a.mux.HandleFunc("DELETE /api/v1/api-keys/{id}/purge", a.handlePurgeAPIKey)

	a.mux.HandleFunc("GET /api/v1/attachments/{id}", a.handleGetAttachment)
	a.mux.HandleFunc("GET /api/v1/attachments/{id}/content", a.handleAttachmentContent)
	a.mux.HandleFunc("POST /api/v1/attachments", a.handleUploadAttachment)

	a.registerProjectRoutes()
	a.registerCatalogRoutes()
	a.registerConversationRoutes()
	a.registerRunRoutes()
	a.registerToolRoutes()
	a.registerKnowledgeRoutes()
	a.registerContextRoutes()
	a.registerModelProxyRoutes()
}

func (a *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	status := http.StatusOK
	state := "ok"
	if err := a.svc.DB().PingContext(r.Context()); err != nil {
		status = http.StatusServiceUnavailable
		state = "degraded"
	}
	writeJSON(w, status, map[string]any{
		"status": state, "name": "AIMemory Core", "version": a.svc.Version,
		"api_version": "v1", "database": state, "uptime_seconds": int64(time.Since(a.svc.StartedAt).Seconds()),
		"time": app.Now(),
	})
}

func (a *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(a.openapi)
}

func (a *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	stats, err := a.svc.Dashboard(r.Context())
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (a *Server) handleDataVersion(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": a.dataVersion.Load()})
}

// NotifyDataChanged wakes the desktop live-refresh watcher after background
// maintenance work outside an HTTP request (for example, startup retention).
func (a *Server) NotifyDataChanged() {
	a.dataVersion.Add(1)
}

func (a *Server) handleSystemStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	status, err := a.svc.SystemStatus(r.Context())
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (a *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	items, err := a.svc.ListBackups()
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	info, err := a.svc.CreateBackup(r.Context())
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, info)
}

func (a *Server) handleDeleteBackup(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	name := r.PathValue("name")
	if err := a.svc.DeleteBackup(name); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "name": name})
}

func (a *Server) handleListSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	items, err := a.svc.ListSettings(r.Context())
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *Server) handleUpdateSetting(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	var body struct {
		Value json.RawMessage `json:"value"`
	}
	if !decodeJSON(w, r, &body, 1<<20) {
		return
	}
	if err := a.svc.UpdateSetting(r.Context(), r.PathValue("key"), body.Value); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": r.PathValue("key"), "updated": true})
}

func (a *Server) handleAccessLogs(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	limit := intQuery(r, "limit", 100)
	offset := intQuery(r, "offset", 0)
	items, total, err := a.svc.ListAccessLogs(r.Context(), limit, offset, r.URL.Query().Get("q"))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (a *Server) handleDeleteAccessLogsBeforeDate(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	date := strings.TrimSpace(r.PathValue("date"))
	deleted, err := a.svc.DeleteAccessLogsBeforeDate(r.Context(), date)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted, "scope": "before", "date": date})
}

func (a *Server) handleClearAccessLogs(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	deleted, err := a.svc.ClearAccessLogs(r.Context())
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted, "scope": "all"})
}

func (a *Server) handleGlobalSearch(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireScope(w, r, "project:read")
	if !ok {
		return
	}
	res, err := a.svc.GlobalSearch(r.Context(), r.URL.Query().Get("q"), allowedProjects(actor), intQuery(r, "limit", 10))
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *Server) handleMCPInfo(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	status, err := a.svc.SystemStatus(r.Context())
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	defs, err := a.svc.ListToolDefinitions(r.Context(), "")
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	tools := []map[string]any{}
	for _, d := range defs {
		if d.ProjectID != nil || d.Source != "builtin" {
			continue
		}
		tools = append(tools, map[string]any{
			"id": d.ID, "name": d.Name, "description": d.Description, "input_schema": d.InputSchema, "version": d.Version,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": true, "transport": "streamable-http", "protocol_version": "2024-11-05",
		"endpoint": status.MCPURL, "bearer_auth": true, "tools": tools,
		"instructions": mcp.Instructions,
		"note":         "使用外部 API Key 作为 Bearer Token。MCP 工具与 REST API 使用同一套核心服务；推理内容不会通过 MCP 返回。",
	})
}

func (a *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	items, err := a.svc.ListAPIKeys(r.Context())
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "scopes_available": service.AllScopes})
}

func (a *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	var in service.APIKeyInput
	if !decodeJSON(w, r, &in, 1<<20) {
		return
	}
	key, plain, err := a.svc.CreateAPIKey(r.Context(), in)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"key": key, "plaintext": plain, "notice": "完整 API Key 只显示这一次，请立即保存。"})
}

func (a *Server) handleAPIKeyUsage(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	query := service.APIKeyUsageQuery{Bucket: strings.TrimSpace(r.URL.Query().Get("bucket"))}
	parseOptional := func(name string) (*time.Time, bool) {
		raw := strings.TrimSpace(r.URL.Query().Get(name))
		if raw == "" {
			return nil, true
		}
		value, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", name+" 必须是 RFC3339 时间", map[string]any{"field": name})
			return nil, false
		}
		return &value, true
	}
	if query.Bucket != "" && query.Bucket != "hour" && query.Bucket != "day" {
		writeError(w, http.StatusBadRequest, "validation_error", "bucket 只支持 hour 或 day", map[string]any{"field": "bucket"})
		return
	}
	if query.Bucket == "" {
		query.Bucket = "day"
	}
	var valid bool
	if query.From, valid = parseOptional("from"); !valid {
		return
	}
	if query.To, valid = parseOptional("to"); !valid {
		return
	}
	if query.From != nil && query.To != nil && query.From.After(*query.To) {
		writeError(w, http.StatusBadRequest, "validation_error", "from 不能晚于 to", map[string]any{"field": "from"})
		return
	}
	detail, err := a.svc.APIKeyUsage(r.Context(), r.PathValue("id"), query)
	if err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (a *Server) handleRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	if err := a.svc.RevokeAPIKey(r.Context(), r.PathValue("id")); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true, "id": r.PathValue("id")})
}

func (a *Server) handlePurgeAPIKey(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireScope(w, r, "settings:admin"); !ok {
		return
	}
	id := r.PathValue("id")
	if err := a.svc.PurgeAPIKey(r.Context(), id); err != nil {
		a.mapError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}
