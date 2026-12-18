package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"aimemory/internal/app"
	"aimemory/internal/security"
)

// AllScopes lists the permissions an external API key can be granted.
var AllScopes = []string{
	"project:read", "project:write",
	"conversation:read", "conversation:write",
	"knowledge:read", "knowledge:write",
	"context:generate", "context:write",
	"model:read", "model:write", "model:invoke",
	"tool:read", "tool:write", "tool:execute",
	"context:read", "reasoning:read", "settings:admin",
}

var defaultKeyScopes = []string{
	"project:read", "project:write", "conversation:read", "conversation:write", "knowledge:read", "knowledge:write",
	"context:read", "context:generate", "tool:read",
}

func knownScope(scope string) bool {
	if scope == "*" {
		return true
	}
	for _, s := range AllScopes {
		if s == scope {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// API keys
// ---------------------------------------------------------------------------

func (s *Service) ListAPIKeys(ctx context.Context) ([]app.APIKey, error) {
	rows := []app.APIKey{}
	if err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM api_keys ORDER BY created_at DESC`); err != nil {
		return nil, err
	}
	usage, err := s.ListAPIKeyTokenUsage(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]app.APIKeyTokenUsage, len(usage))
	for _, item := range usage {
		byID[item.APIKeyID] = item
	}
	for i := range rows {
		item := byID[rows[i].ID]
		rows[i].Usage = &item
	}
	return rows, nil
}

// ListAPIKeyTokenUsage aggregates model-proxy usage by the caller API key
// stored on its conversations. Usage records are used so that token history
// remains available after a conversation is soft-deleted.
func (s *Service) ListAPIKeyTokenUsage(ctx context.Context) ([]app.APIKeyTokenUsage, error) {
	rows := []app.APIKeyTokenUsage{}
	err := s.DB().SelectContext(ctx, &rows, apiKeyUsageCTE+`
		SELECT
			COALESCE(json_extract(c.metadata, '$.api_key_id'), '') AS api_key_id,
			COALESCE(MAX(json_extract(c.metadata, '$.api_key_name')), '') AS api_key_name,
			COALESCE(MAX(json_extract(c.metadata, '$.api_key_kind')), '') AS api_key_kind,
			COUNT(DISTINCT c.id) AS conversation_count,
			COUNT(DISTINCT r.id) AS run_count,
			`+apiKeyUsageTokenSums+`
		FROM model_runs r
		JOIN conversations c ON c.id = r.conversation_id
		LEFT JOIN usage_by_run u ON u.run_id = r.id
		WHERE json_extract(c.metadata, '$.origin') = 'model_proxy'
			AND COALESCE(json_extract(c.metadata, '$.api_key_id'), '') <> ''
		GROUP BY json_extract(c.metadata, '$.api_key_id')
	`)
	if err != nil {
		return rows, err
	}
	for i := range rows {
		rows[i].CacheHitRate = cacheHitRate(rows[i].CachedTokens, rows[i].TotalInputTokens)
	}
	return rows, nil
}

type APIKeyInput struct {
	Name       string   `json:"name"`
	Scopes     []string `json:"scopes"`
	ProjectIDs []string `json:"project_ids"`
	ExpiresAt  string   `json:"expires_at"`
}

// CreateAPIKey returns the plaintext key once. Only its hash and prefix are
// stored. An empty project_ids list grants access to all projects; a non-empty
// list is an explicit project grant.
func (s *Service) CreateAPIKey(ctx context.Context, in APIKeyInput) (*app.APIKey, string, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, "", validation("name", "API Key 名称不能为空")
	}
	if len(in.Scopes) == 0 {
		in.Scopes = append([]string{}, defaultKeyScopes...)
	}
	seen := map[string]bool{}
	var scopes []string
	for _, sc := range in.Scopes {
		sc = strings.TrimSpace(sc)
		if sc == "" || seen[sc] {
			continue
		}
		if !knownScope(sc) {
			return nil, "", validation("scopes", "未知权限: "+sc)
		}
		seen[sc] = true
		scopes = append(scopes, sc)
	}
	if len(scopes) == 0 {
		return nil, "", validation("scopes", "至少需要一项权限")
	}
	if len(in.ProjectIDs) > 0 {
		for _, pid := range in.ProjectIDs {
			if _, err := s.GetProject(ctx, pid); err != nil {
				return nil, "", validation("project_ids", "项目不存在: "+pid)
			}
		}
	}
	var expires *string
	if strings.TrimSpace(in.ExpiresAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(in.ExpiresAt))
		if err != nil {
			return nil, "", validation("expires_at", "过期时间必须是 RFC3339 格式")
		}
		v := app.Timestamp(t)
		expires = &v
	}
	plain, prefix, hash, err := security.GenerateAPIKey()
	if err != nil {
		return nil, "", err
	}
	now := app.Now()
	id := app.NewID("key")
	projectIDs := in.ProjectIDs
	if projectIDs == nil {
		projectIDs = []string{}
	}
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO api_keys
		(id, name, key_prefix, key_hash, scopes, project_ids, enabled, metadata, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, 1, '{}', ?, ?)`,
		id, name, prefix, hash, app.JSONOf(scopes), app.JSONOf(projectIDs), now, expires); err != nil {
		return nil, "", err
	}
	for _, sc := range scopes {
		resource, action := sc, ""
		if idx := strings.Index(sc, ":"); idx > 0 {
			resource, action = sc[:idx], sc[idx+1:]
		}
		if len(projectIDs) == 0 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO api_permissions(id, api_key_id, resource, action, project_id, created_at)
				VALUES (?, ?, ?, ?, NULL, ?)`, app.NewID("perm"), id, resource, action, now); err != nil {
				return nil, "", err
			}
		} else {
			for _, pid := range projectIDs {
				if _, err := tx.ExecContext(ctx, `INSERT INTO api_permissions(id, api_key_id, resource, action, project_id, created_at)
					VALUES (?, ?, ?, ?, ?, ?)`, app.NewID("perm"), id, resource, action, pid, now); err != nil {
					return nil, "", err
				}
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, "", err
	}
	key, err := s.GetAPIKey(ctx, id)
	if err != nil {
		return nil, "", err
	}
	return key, plain, nil
}

func (s *Service) GetAPIKey(ctx context.Context, id string) (*app.APIKey, error) {
	var k app.APIKey
	if err := s.DB().GetContext(ctx, &k, `SELECT * FROM api_keys WHERE id = ?`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &k, nil
}

func (s *Service) RevokeAPIKey(ctx context.Context, id string) error {
	if _, err := s.GetAPIKey(ctx, id); err != nil {
		return err
	}
	now := app.Now()
	_, err := s.DB().ExecContext(ctx, `UPDATE api_keys SET enabled = 0, revoked_at = ?, metadata = json_set(COALESCE(metadata, '{}'), '$.revoked', 1) WHERE id = ?`, now, id)
	if err != nil {
		// json_set can fail on malformed metadata; fall back to a plain update.
		_, err = s.DB().ExecContext(ctx, `UPDATE api_keys SET enabled = 0, revoked_at = ? WHERE id = ?`, now, id)
	}
	return err
}

// PurgeAPIKey permanently removes a key that has already been revoked. Active
// keys must be revoked first so the destructive action is explicit. Access
// logs are kept as an audit trail but no longer reference the removed key.
func (s *Service) PurgeAPIKey(ctx context.Context, id string) error {
	key, err := s.GetAPIKey(ctx, id)
	if err != nil {
		return err
	}
	if key.RevokedAt == nil || strings.TrimSpace(*key.RevokedAt) == "" {
		return validation("id", "只能删除已撤销的 API Key")
	}
	tx, err := s.DB().BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM api_permissions WHERE api_key_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE api_access_logs SET api_key_id = NULL WHERE api_key_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM api_keys WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------------------------------------------------------------------------
// Access logs
// ---------------------------------------------------------------------------

func (s *Service) RecordAccessLog(ctx context.Context, method, path string, status int, latencyMS int, actor string, apiKeyID *string, ip, errText string) {
	_, _ = s.DB().ExecContext(ctx, `INSERT INTO api_access_logs
		(id, method, path, status_code, latency_ms, actor, api_key_id, ip, error, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?)`,
		app.NewID("log"), method, path, status, latencyMS, actor, apiKeyID, ip, errText, app.Now())
}

func (s *Service) ListAccessLogs(ctx context.Context, limit, offset int, query string) ([]app.APIAccessLog, int, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	where := ""
	args := []any{}
	if q := strings.TrimSpace(query); q != "" {
		like := "%" + q + "%"
		where = ` WHERE method LIKE ? OR path LIKE ? OR actor LIKE ? OR COALESCE(error, '') LIKE ?`
		args = append(args, like, like, like, like)
	}
	var total int
	if err := s.DB().GetContext(ctx, &total, `SELECT COUNT(*) FROM api_access_logs`+where, args...); err != nil {
		return nil, 0, err
	}
	rows := []app.APIAccessLog{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT * FROM api_access_logs`+where+` ORDER BY created_at DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	return rows, total, err
}

// DeleteAccessLogsBeforeDate removes access logs older than the local start
// of the selected calendar day. Logs from the selected day and later remain.
func (s *Service) DeleteAccessLogsBeforeDate(ctx context.Context, date string) (int64, error) {
	day, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(date), time.Local)
	if err != nil {
		return 0, validation("date", "日期格式必须为 YYYY-MM-DD")
	}
	res, err := s.DB().ExecContext(ctx, `DELETE FROM api_access_logs WHERE julianday(created_at) < julianday(?)`, app.Timestamp(day))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Service) ClearAccessLogs(ctx context.Context) (int64, error) {
	res, err := s.DB().ExecContext(ctx, `DELETE FROM api_access_logs`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ---------------------------------------------------------------------------
// System status / dashboard
// ---------------------------------------------------------------------------

type SystemStatus struct {
	Version                 string   `json:"version"`
	StartedAt               string   `json:"started_at"`
	UptimeSeconds           int64    `json:"uptime_seconds"`
	Host                    string   `json:"host"`
	Port                    int      `json:"port"`
	APIBaseURL              string   `json:"api_base_url"`
	MCPURL                  string   `json:"mcp_url"`
	DataDir                 string   `json:"data_dir"`
	DatabasePath            string   `json:"database_path"`
	DatabaseSizeBytes       int64    `json:"database_size_bytes"`
	StorageBytes            int64    `json:"storage_bytes"`
	SchemaVersion           int      `json:"schema_version"`
	BindLoopbackOnly        bool     `json:"bind_loopback_only"`
	AttachmentCount         int      `json:"attachment_count"`
	OpenAPIAvailable        bool     `json:"openapi_available"`
	MCPAvailable            bool     `json:"mcp_available"`
	AuthMode                string   `json:"auth_mode"`
	ServiceStartedAt        string   `json:"service_started_at"`
	ModelProxyRecords       int      `json:"model_proxy_records"`
	ModelProxyRecordedBytes int64    `json:"model_proxy_recorded_bytes"`
	LANURLs                 []string `json:"lan_urls,omitempty"`
}

func (s *Service) SystemStatus(ctx context.Context) (*SystemStatus, error) {
	dbSize := fileSize(s.Store.DBPath)
	for _, suffix := range []string{"-wal", "-shm"} {
		dbSize += fileSize(s.Store.DBPath + suffix)
	}
	var attachments int
	_ = s.DB().GetContext(ctx, &attachments, `SELECT COUNT(*) FROM attachments WHERE deleted_at IS NULL`)
	var proxyUsage struct {
		Records int   `db:"records"`
		Bytes   int64 `db:"bytes"`
	}
	_ = s.DB().GetContext(ctx, &proxyUsage, `
		SELECT COUNT(*) AS records,
			COALESCE(SUM(CASE WHEN json_valid(metadata)
				THEN CAST(COALESCE(json_extract(metadata, '$.recorded_bytes'), 0) AS INTEGER)
				ELSE 0 END), 0) AS bytes
		FROM conversations
		WHERE CASE WHEN json_valid(metadata) THEN json_extract(metadata, '$.origin') = 'model_proxy' ELSE 0 END
			AND CASE WHEN json_valid(metadata) THEN COALESCE(json_extract(metadata, '$.retention_archived'), 0) ELSE 0 END = 0`)
	apiBase := ""
	mcpURL := ""
	if s.Port > 0 {
		apiBase = fmt.Sprintf("http://%s:%d", s.Host, s.Port)
		mcpURL = apiBase + s.MCPPath
	}
	loopback := s.LoopbackOnly()
	lanURLs := []string{}
	if !loopback && s.Port > 0 {
		lanURLs = localLANURLs(s.Port)
	}
	return &SystemStatus{
		Version: s.Version, StartedAt: app.Timestamp(s.StartedAt), UptimeSeconds: int64(time.Since(s.StartedAt).Seconds()),
		Host: s.Host, Port: s.Port, APIBaseURL: apiBase, MCPURL: mcpURL,
		DataDir: s.Store.DataDir, DatabasePath: s.Store.DBPath, DatabaseSizeBytes: dbSize,
		StorageBytes: dirSizeSafe(s.Store.DataDir), SchemaVersion: s.Store.SchemaVersion(),
		BindLoopbackOnly: loopback, AttachmentCount: attachments, OpenAPIAvailable: true, MCPAvailable: true,
		AuthMode: "service-token + api-keys", ServiceStartedAt: app.Timestamp(s.StartedAt),
		ModelProxyRecords: proxyUsage.Records, ModelProxyRecordedBytes: proxyUsage.Bytes,
		LANURLs: lanURLs,
	}, nil
}

func (s *Service) LoopbackOnly() bool {
	host := strings.TrimSpace(s.Host)
	return host == "" || host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func localLANURLs(port int) []string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return []string{}
	}
	seen := map[string]bool{}
	out := []string{}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch value := addr.(type) {
			case *net.IPNet:
				ip = value.IP
			case *net.IPAddr:
				ip = value.IP
			}
			if ip == nil || ip.To4() == nil || !ip.IsPrivate() {
				continue
			}
			value := fmt.Sprintf("http://%s:%d", ip.String(), port)
			if !seen[value] {
				seen[value] = true
				out = append(out, value)
			}
		}
	}
	sort.Strings(out)
	return out
}

func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

func dirSizeSafe(root string) int64 {
	var total int64
	_ = filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

type DailyStat struct {
	Date            string `json:"date"`
	Runs            int    `json:"runs"`
	Completed       int    `json:"completed"`
	Failed          int    `json:"failed"`
	InputTokens     int64  `json:"input_tokens"`
	OutputTokens    int64  `json:"output_tokens"`
	ReasoningTokens int64  `json:"reasoning_tokens"`
	CachedTokens    int64  `json:"cached_tokens"`
	TotalTokens     int64  `json:"total_tokens"`
	HasTokenData    bool   `json:"has_token_data"`
}

type ModelUsageItem struct {
	ProviderID   string   `json:"provider_id"`
	ModelID      string   `json:"model_id"`
	ModelName    string   `json:"model_name"`
	ProviderName string   `json:"provider_name"`
	Runs         int      `json:"runs"`
	TotalTokens  *int64   `json:"total_tokens"`
	SuccessRate  *float64 `json:"success_rate"`
}

type DashboardStats struct {
	ProjectCount        int                `json:"project_count"`
	ConversationCount   int                `json:"conversation_count"`
	MessageCount        int                `json:"message_count"`
	ProviderCount       int                `json:"provider_count"`
	ModelCount          int                `json:"model_count"`
	RunCount            int                `json:"run_count"`
	KnowledgeCount      int                `json:"knowledge_count"`
	ToolCallCount       int                `json:"tool_call_count"`
	TotalTokens         *int64             `json:"total_tokens"`
	InputTokens         *int64             `json:"input_tokens"`
	OutputTokens        *int64             `json:"output_tokens"`
	ReasoningTokens     *int64             `json:"reasoning_tokens"`
	CachedTokens        *int64             `json:"cached_tokens"`
	SuccessRate         *float64           `json:"success_rate"`
	CompletedRuns       int                `json:"completed_runs"`
	FailedRuns          int                `json:"failed_runs"`
	PendingRuns         int                `json:"pending_runs"`
	RecentProjects      []app.Project      `json:"recent_projects"`
	RecentConversations []app.Conversation `json:"recent_conversations"`
	RecentRuns          []app.ModelRun     `json:"recent_runs"`
	Daily               []DailyStat        `json:"daily"`
	ModelUsage          []ModelUsageItem   `json:"model_usage"`
	Service             *SystemStatus      `json:"service"`
}

func nullInt64ToPtr(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

func (s *Service) Dashboard(ctx context.Context) (*DashboardStats, error) {
	st := &DashboardStats{
		RecentProjects: []app.Project{}, RecentConversations: []app.Conversation{}, RecentRuns: []app.ModelRun{},
		Daily: []DailyStat{}, ModelUsage: []ModelUsageItem{},
	}
	counts := []struct {
		table string
		dest  *int
	}{
		{"projects", &st.ProjectCount}, {"conversations", &st.ConversationCount}, {"model_providers", &st.ProviderCount},
		{"model_catalog", &st.ModelCount}, {"model_runs", &st.RunCount}, {"knowledge_nodes", &st.KnowledgeCount},
		{"tool_calls", &st.ToolCallCount},
	}
	for _, c := range counts {
		where := "deleted_at IS NULL"
		if c.table == "tool_calls" || c.table == "model_runs" {
			// Token/usage statistics are cumulative and must survive retention
			// compaction and conversation soft-deletion, matching the API key
			// usage dashboards.
			where = "1 = 1"
		}
		if err := s.DB().GetContext(ctx, c.dest, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s", c.table, where)); err != nil {
			return nil, err
		}
	}
	_ = s.DB().GetContext(ctx, &st.MessageCount, `SELECT COUNT(*) FROM messages WHERE deleted_at IS NULL`)
	var input, output, reasoning, cached, total sql.NullInt64
	_ = s.DB().QueryRowContext(ctx, `SELECT SUM(input_tokens), SUM(output_tokens), SUM(reasoning_tokens), SUM(cached_tokens), SUM(total_tokens)
		FROM model_runs`).Scan(&input, &output, &reasoning, &cached, &total)
	st.InputTokens, st.OutputTokens, st.ReasoningTokens, st.CachedTokens, st.TotalTokens = nullInt64ToPtr(input), nullInt64ToPtr(output), nullInt64ToPtr(reasoning), nullInt64ToPtr(cached), nullInt64ToPtr(total)
	_ = s.DB().GetContext(ctx, &st.CompletedRuns, `SELECT COUNT(*) FROM model_runs WHERE status = 'completed'`)
	_ = s.DB().GetContext(ctx, &st.FailedRuns, `SELECT COUNT(*) FROM model_runs WHERE status = 'failed'`)
	_ = s.DB().GetContext(ctx, &st.PendingRuns, `SELECT COUNT(*) FROM model_runs WHERE status NOT IN ('completed', 'failed')`)
	denom := st.CompletedRuns + st.FailedRuns
	if denom > 0 {
		rate := float64(st.CompletedRuns) / float64(denom) * 100
		st.SuccessRate = &rate
	}

	// Daily stats for the last 14 calendar days in UTC.
	const days = 14
	today := time.Now().UTC().Truncate(24 * time.Hour)
	start := today.AddDate(0, 0, -(days - 1))
	type row struct {
		Day       string        `db:"day"`
		Runs      int           `db:"runs"`
		Completed sql.NullInt64 `db:"completed"`
		Failed    sql.NullInt64 `db:"failed"`
		Input     sql.NullInt64 `db:"input_tokens"`
		Output    sql.NullInt64 `db:"output_tokens"`
		Reasoning sql.NullInt64 `db:"reasoning_tokens"`
		Cached    sql.NullInt64 `db:"cached_tokens"`
		Total     sql.NullInt64 `db:"total_tokens"`
	}
	rows := []row{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT substr(created_at, 1, 10) AS day, COUNT(*) AS runs,
		SUM(CASE WHEN status = 'completed' THEN 1 ELSE 0 END) AS completed,
		SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END) AS failed,
		SUM(input_tokens) AS input_tokens, SUM(output_tokens) AS output_tokens,
		SUM(reasoning_tokens) AS reasoning_tokens, SUM(cached_tokens) AS cached_tokens, SUM(total_tokens) AS total_tokens
		FROM model_runs WHERE substr(created_at, 1, 10) >= ?
		GROUP BY substr(created_at, 1, 10) ORDER BY day`, start.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	byDay := map[string]row{}
	for _, r := range rows {
		byDay[r.Day] = r
	}
	for i := 0; i < days; i++ {
		day := start.AddDate(0, 0, i).Format("2006-01-02")
		ds := DailyStat{Date: day}
		if r, ok := byDay[day]; ok {
			ds.Runs = r.Runs
			ds.Completed = int(r.Completed.Int64)
			ds.Failed = int(r.Failed.Int64)
			ds.InputTokens = r.Input.Int64
			ds.OutputTokens = r.Output.Int64
			ds.ReasoningTokens = r.Reasoning.Int64
			ds.CachedTokens = r.Cached.Int64
			ds.TotalTokens = r.Total.Int64
			ds.HasTokenData = r.Total.Valid || r.Input.Valid || r.Output.Valid
		}
		st.Daily = append(st.Daily, ds)
	}

	type usageRow struct {
		ProviderID sql.NullString `db:"provider_id"`
		ModelID    sql.NullString `db:"model_id"`
		Runs       int            `db:"runs"`
		Completed  int            `db:"completed"`
		Failed     int            `db:"failed"`
		Total      sql.NullInt64  `db:"total_tokens"`
	}
	usageRows := []usageRow{}
	_ = s.DB().SelectContext(ctx, &usageRows, `SELECT provider_id, model_id, COUNT(*) AS runs,
		SUM(CASE WHEN status = 'completed' THEN 1 ELSE 0 END) AS completed,
		SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END) AS failed, SUM(total_tokens) AS total_tokens
		FROM model_runs GROUP BY provider_id, model_id
		ORDER BY runs DESC LIMIT 8`)
	for _, u := range usageRows {
		item := ModelUsageItem{ProviderID: u.ProviderID.String, ModelID: u.ModelID.String, Runs: u.Runs, TotalTokens: nullInt64ToPtr(u.Total)}
		if item.ModelID != "" {
			_ = s.DB().GetContext(ctx, &item.ModelName, `SELECT display_name FROM model_catalog WHERE id = ?`, item.ModelID)
		}
		if item.ProviderID != "" {
			_ = s.DB().GetContext(ctx, &item.ProviderName, `SELECT name FROM model_providers WHERE id = ?`, item.ProviderID)
		}
		if item.ProviderName == "" {
			item.ProviderName = item.ProviderID
		}
		if item.ModelName == "" {
			item.ModelName = item.ModelID
		}
		if item.ModelName == "" {
			item.ModelName = "未登记模型"
		}
		if d := u.Completed + u.Failed; d > 0 {
			rate := float64(u.Completed) / float64(d) * 100
			item.SuccessRate = &rate
		}
		st.ModelUsage = append(st.ModelUsage, item)
	}

	// Recent lists.
	projects, err := s.ListProjects(ctx, nil)
	if err == nil {
		if len(projects) > 5 {
			projects = projects[:5]
		}
		st.RecentProjects = projects
	}
	convs, _, err := s.ListConversations(ctx, ConversationFilter{Limit: 5})
	if err == nil {
		st.RecentConversations = convs
	}
	runs, _, err := s.ListRuns(ctx, RunFilter{Limit: 5})
	if err == nil {
		st.RecentRuns = runs
	}
	status, err := s.SystemStatus(ctx)
	if err == nil {
		st.Service = status
	}
	return st, nil
}

// ---------------------------------------------------------------------------
// Backups
// ---------------------------------------------------------------------------

type BackupInfo struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
	CreatedAt string `json:"created_at"`
}

func (s *Service) CreateBackup(ctx context.Context) (*BackupInfo, error) {
	if err := s.Store.Checkpoint(ctx); err != nil {
		return nil, err
	}
	dir := filepath.Join(s.Store.DataDir, "exports", "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	name := "aimemory-" + time.Now().Format("20060102-150405") + ".db"
	abs := filepath.Join(dir, name)
	if _, err := os.Stat(abs); err == nil {
		name = "aimemory-" + time.Now().Format("20060102-150405.000") + ".db"
		abs = filepath.Join(dir, name)
	}
	quoted := strings.ReplaceAll(filepath.ToSlash(abs), "'", "''")
	if _, err := s.DB().ExecContext(ctx, "VACUUM INTO '"+quoted+"'"); err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	return &BackupInfo{Name: name, Path: filepath.ToSlash(filepath.Join("exports", "backups", name)), SizeBytes: info.Size(), CreatedAt: app.Timestamp(info.ModTime())}, nil
}

func (s *Service) ListBackups() ([]BackupInfo, error) {
	dir := filepath.Join(s.Store.DataDir, "exports", "backups")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []BackupInfo{}, nil
		}
		return nil, err
	}
	out := []BackupInfo{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, BackupInfo{Name: e.Name(), Path: filepath.ToSlash(filepath.Join("exports", "backups", e.Name())), SizeBytes: info.Size(), CreatedAt: app.Timestamp(info.ModTime())})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}

func (s *Service) DeleteBackup(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || name != filepath.Base(name) || !strings.HasSuffix(strings.ToLower(name), ".db") {
		return validation("name", "无效的备份文件名")
	}
	path := filepath.Join(s.Store.DataDir, "exports", "backups", name)
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrNotFound
		}
		return err
	}
	if info.IsDir() {
		return validation("name", "备份路径不是文件")
	}
	return os.Remove(path)
}

// ---------------------------------------------------------------------------
// Settings
// ---------------------------------------------------------------------------

type Setting struct {
	Key       string      `db:"key" json:"key"`
	Value     app.RawJSON `db:"value" json:"value"`
	UpdatedAt string      `db:"updated_at" json:"updated_at"`
}

func (s *Service) ListSettings(ctx context.Context) ([]Setting, error) {
	rows := []Setting{}
	err := s.DB().SelectContext(ctx, &rows, `SELECT key, value, updated_at FROM app_settings ORDER BY key`)
	return rows, err
}

func (s *Service) UpdateSetting(ctx context.Context, key string, value json.RawMessage) error {
	key = strings.TrimSpace(key)
	switch key {
	case "general", "security", "appearance", retentionSettingKey:
	default:
		return validation("key", "不支持的设置项")
	}
	if !json.Valid(value) {
		return validation("value", "设置值不是合法 JSON")
	}
	if key == retentionSettingKey {
		if err := validateRetentionSettings(value); err != nil {
			return err
		}
	}
	_, err := s.DB().ExecContext(ctx, `INSERT INTO app_settings(key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, string(value), app.Now())
	if err != nil {
		return err
	}
	if key == retentionSettingKey {
		if _, enforceErr := s.EnforceModelProxyRetention(ctx); enforceErr != nil {
			log.Printf("[model-proxy-retention] enforce after settings update: %v", enforceErr)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Global search
// ---------------------------------------------------------------------------

type GlobalSearchResult struct {
	Query         string              `json:"query"`
	Conversations []SearchResult      `json:"conversations"`
	Knowledge     []app.KnowledgeNode `json:"knowledge"`
	Projects      []app.Project       `json:"projects"`
}

func (s *Service) GlobalSearch(ctx context.Context, q string, allowed []string, limit int) (*GlobalSearchResult, error) {
	q = strings.TrimSpace(q)
	out := &GlobalSearchResult{Query: q, Conversations: []SearchResult{}, Knowledge: []app.KnowledgeNode{}, Projects: []app.Project{}}
	if q == "" {
		return out, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	msgs, err := s.Search(ctx, q, "", allowed, limit)
	if err != nil {
		return nil, err
	}
	out.Conversations = msgs
	know, _, err := s.ListKnowledge(ctx, KnowledgeFilter{Query: q, Limit: limit, AllowedProjects: allowed})
	if err != nil {
		return nil, err
	}
	out.Knowledge = know
	projects, err := s.ListProjects(ctx, allowed)
	if err != nil {
		return nil, err
	}
	for _, p := range projects {
		if strings.Contains(strings.ToLower(p.Name+" "+p.Description), strings.ToLower(q)) {
			out.Projects = append(out.Projects, p)
		}
	}
	if len(out.Projects) > limit {
		out.Projects = out.Projects[:limit]
	}
	return out, nil
}
