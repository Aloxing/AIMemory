package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"

	"aimemory/internal/app"
	"aimemory/migrations"
)

// Store wraps the SQLite connection and the local data directory layout.
type Store struct {
	DB       *sqlx.DB
	DataDir  string
	DBPath   string
	location *time.Location
}

// Directory groups required by the technical specification.
var requiredDirs = []string{
	"database",
	"attachments/images", "attachments/audio", "attachments/video", "attachments/documents",
	"raw/requests", "raw/responses", "raw/stream-events",
	"exports/conversations", "exports/projects", "exports/backups",
	"cache", "logs",
}

func Open(dataDir string) (*Store, error) {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	for _, d := range requiredDirs {
		if err := os.MkdirAll(filepath.Join(abs, filepath.FromSlash(d)), 0o755); err != nil {
			return nil, fmt.Errorf("create data directory %s: %w", d, err)
		}
	}
	dbPath := filepath.Join(abs, "database", "aimemory.db")
	db, err := sqlx.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	// A single local connection keeps SQLite deterministic for WAL + FTS writes.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("%s: %w", pragma, err)
		}
	}
	s := &Store{DB: db, DataDir: abs, DBPath: dbPath}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.seed(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) migrate() error {
	if _, err := s.DB.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL
	)`); err != nil {
		return err
	}
	entries, err := migrations.Files.ReadDir(".")
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		version, err := migrationVersion(name)
		if err != nil {
			return err
		}
		var existing int
		err = s.DB.Get(&existing, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, version)
		if err != nil {
			return err
		}
		if existing > 0 {
			continue
		}
		raw, err := migrations.Files.ReadFile(name)
		if err != nil {
			return err
		}
		tx, err := s.DB.Begin()
		if err != nil {
			return err
		}
		for _, stmt := range splitStatements(string(raw)) {
			if _, err := tx.Exec(stmt); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("migration %s: %w", name, err)
			}
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations(version, name, applied_at) VALUES (?, ?, ?)`, version, name, app.Now()); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func migrationVersion(name string) (int, error) {
	parts := strings.SplitN(name, "_", 2)
	v, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, fmt.Errorf("invalid migration filename %q", name)
	}
	return v, nil
}

// splitStatements splits migration files on semicolons. Migration SQL is
// authored without semicolons inside literals so this is sufficient and keeps
// the runner dependency-free.
func splitStatements(sqlText string) []string {
	var out []string
	for _, part := range strings.Split(sqlText, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		// Skip blocks that are only comments.
		lines := strings.Split(part, "\n")
		hasSQL := false
		for _, line := range lines {
			trim := strings.TrimSpace(line)
			if trim != "" && !strings.HasPrefix(trim, "--") {
				hasSQL = true
				break
			}
		}
		if hasSQL {
			out = append(out, part)
		}
	}
	return out
}

func (s *Store) SchemaVersion() int {
	var v sql.NullInt64
	_ = s.DB.Get(&v, `SELECT MAX(version) FROM schema_migrations`)
	return int(v.Int64)
}

// ---------------------------------------------------------------------------
// Seed registries and presets. Only registry metadata is seeded; no sample
// conversations, usage numbers, or credentials are manufactured.
// ---------------------------------------------------------------------------

type seedProtocol struct {
	ID, Name, Display, Version, Endpoint, Auth, Description string
	Features                                                map[string]any
	Request, Response                                       map[string]any
}

type seedProvider struct {
	ID, Name, BaseURL, Auth string
	Protocols               []string
}

type seedProfile struct {
	Name, Description string
	Config            map[string]any
}

type seedTool struct {
	Name, Description string
	Schema            map[string]any
}

func (s *Store) seed() error {
	now := app.Now()
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, tool := range seedTools {
		schemaJSON, _ := json.Marshal(tool.Schema)
		if _, err := tx.Exec(`INSERT OR IGNORE INTO tool_definitions
			(id, project_id, name, description, input_schema, version, enabled, metadata, created_at, updated_at)
			VALUES (?, NULL, ?, ?, ?, 1, 1, ?, ?, ?)`,
			"tool_"+tool.Name, tool.Name, tool.Description, string(schemaJSON),
			string(app.JSONOf(map[string]any{"builtin": true, "kind": "mcp"})), now, now); err != nil {
			return err
		}
	}

	// Keep the built-in save_conversation contract synchronized for databases
	// created before append operations required an explicit project_id. Built-in
	// tool definitions are read-only in the service layer, so this cannot
	// overwrite user-authored tools.
	for _, tool := range seedTools {
		if tool.Name != "save_conversation" {
			continue
		}
		schemaJSON, _ := json.Marshal(tool.Schema)
		if _, err := tx.Exec(`UPDATE tool_definitions SET description = ?, input_schema = ?
			WHERE id = ? AND (description <> ? OR input_schema <> ?)`,
			tool.Description, string(schemaJSON), "tool_"+tool.Name,
			tool.Description, string(schemaJSON)); err != nil {
			return err
		}
	}

	for _, p := range seedProtocols {
		reqJSON, _ := json.Marshal(p.Request)
		resJSON, _ := json.Marshal(p.Response)
		featJSON, _ := json.Marshal(p.Features)
		if _, err := tx.Exec(`INSERT OR IGNORE INTO protocols
			(id, name, display_name, api_version, endpoint, authentication_type, description,
			 request_schema, response_schema, features, enabled, metadata, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, '{}', ?, ?)`,
			p.ID, p.Name, p.Display, p.Version, p.Endpoint, p.Auth, p.Description,
			string(reqJSON), string(resJSON), string(featJSON), now, now); err != nil {
			return err
		}
	}

	for _, p := range seedProviders {
		protoJSON, _ := json.Marshal(p.Protocols)
		if _, err := tx.Exec(`INSERT OR IGNORE INTO model_providers
			(id, name, base_url, authentication_type, enabled, supported_protocols, metadata, created_at, updated_at)
			VALUES (?, ?, ?, ?, 1, ?, '{}', ?, ?)`,
			p.ID, p.Name, p.BaseURL, p.Auth, string(protoJSON), now, now); err != nil {
			return err
		}
	}

	for i, r := range seedRoles {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO roles(id, name, description, built_in) VALUES (?, ?, ?, 1)`,
			r[0], r[1], r[2]); err != nil {
			return err
		}
		_ = i
	}

	for i, c := range seedChannels {
		rawChannels, _ := json.Marshal(c.RawChannels)
		if _, err := tx.Exec(`INSERT OR IGNORE INTO channels
			(id, name, display_name, description, visibility, sort_order, raw_provider_channels, is_custom, built_in, metadata, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 0, 1, '{}', ?, ?)`,
			c.Name, c.Name, c.Display, c.Description, c.Visibility, (i+1)*10, string(rawChannels), now, now); err != nil {
			return err
		}
	}

	for _, p := range seedProfiles {
		cfg, _ := json.Marshal(p.Config)
		if _, err := tx.Exec(`INSERT OR IGNORE INTO model_profiles
			(id, name, description, protocol, config, is_system, metadata, created_at, updated_at)
			VALUES (?, ?, ?, NULL, ?, 1, '{}', ?, ?)`,
			"profile_"+slug(p.Name), p.Name, p.Description, string(cfg), now, now); err != nil {
			return err
		}
	}

	defaults := map[string]any{
		"general": map[string]any{
			"product_name":       "AIMemory",
			"confirm_deletions":  true,
			"default_task_limit": 50,
		},
		"security": map[string]any{
			"restrict_reasoning_in_context": true,
			"bind_loopback_only":            true,
			"mask_sensitive_values":         true,
		},
		"retention": map[string]any{
			"model_proxy_max_mb":      1024,
			"model_proxy_max_records": 2000,
		},
	}
	for k, v := range defaults {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO app_settings(key, value, updated_at) VALUES (?, ?, ?)`,
			k, string(app.JSONOf(v)), now); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteByte('_')
		}
	}
	return b.String()
}

var seedRoles = [][3]string{
	{"system", "System", "Agent 或产品的系统级指令，独立于 developer 保留。"},
	{"developer", "Developer", "开发者指令。不得与 system 合并。"},
	{"user", "User", "终端用户输入，可包含文本与多模态内容。"},
	{"assistant", "Assistant", "模型输出，可同时包含 final、analysis、工具调用等结构。"},
	{"tool", "Tool", "工具执行结果，携带对应调用 ID。"},
	{"function_legacy", "Function (legacy)", "旧式 function call 协议兼容层。"},
	{"custom", "Custom", "任意自定义角色，原始角色名保存在 raw_payload。"},
}

type seedChannel struct {
	Name, Display, Description, Visibility string
	RawChannels                            []string
}

var seedChannels = []seedChannel{
	{"analysis", "Analysis", "模型分析、思考草稿或显式推理通道。默认折叠显示。", "collapsed", []string{"analysis", "reasoning"}},
	{"final", "Final", "面向用户的最终回答。", "normal", []string{"final", "answer"}},
	{"commentary", "Commentary", "过程性说明、工具调用前的自然语言叙述。", "normal", []string{"commentary"}},
	{"summary", "Summary", "上下文或推理摘要。不得标记为完整推理过程。", "normal", []string{"summary"}},
	{"justify", "Justify", "结论的依据或论证。", "normal", []string{"justify"}},
	{"confidence", "Confidence", "置信度或不确定性说明。", "normal", []string{"confidence"}},
	{"complete", "Complete", "补全内容或未完成片段。", "normal", []string{"complete"}},
	{"notification", "Notification", "运行时通知与状态消息。", "normal", []string{"notification"}},
	{"delegate_summary", "Delegate Summary", "委派给子代理或工具的摘要。", "collapsed", []string{"delegate_summary"}},
	{"juicepred", "Juice Prediction", "预测性推理/预算提示通道。", "hidden", []string{"juicepred"}},
	{"custom", "Custom", "供应商或用户的非标准通道。", "normal", []string{"custom"}},
}

var seedProviders = []seedProvider{
	{"provider_openai", "OpenAI", "https://api.openai.com", "bearer", []string{"openai_chat_completions", "openai_responses"}},
	{"provider_anthropic", "Anthropic", "https://api.anthropic.com", "x-api-key", []string{"anthropic_messages"}},
	{"provider_deepseek", "DeepSeek", "https://api.deepseek.com", "bearer", []string{"deepseek_chat_completions", "deepseek_responses"}},
	{"provider_google", "Google Gemini", "https://generativelanguage.googleapis.com", "x-goog-api-key", []string{}},
	{"provider_openai_compatible", "OpenAI Compatible", "http://127.0.0.1:8000/v1", "bearer", []string{"openai_compatible"}},
	{"provider_custom", "Custom Provider", "", "custom", []string{"custom"}},
}

var profileReasoningNone = map[string]any{
	"enabled": false, "mode": "off", "effort": "none", "budget_tokens": nil, "summary": "none", "visibility": "provider_dependent",
}

func reasoningProfile(mode, effort string) map[string]any {
	return map[string]any{
		"enabled": mode != "off", "mode": mode, "effort": effort, "budget_tokens": nil,
		"summary": "auto", "visibility": "provider_dependent",
	}
}

var seedProfiles = []seedProfile{
	{"General Chat", "通用对话的平衡默认值。", map[string]any{"temperature": 0.7, "reasoning": reasoningProfile("provider_default", "provider_default")}},
	{"Fast Response", "优先降低延迟与输出长度。", map[string]any{"temperature": 0.3, "max_tokens": 1024, "reasoning": profileReasoningNone}},
	{"Non-Thinking", "明确请求关闭推理；不支持关闭的模型会被标记为不兼容。", map[string]any{"temperature": 0.7, "reasoning": profileReasoningNone}},
	{"Reasoning Low", "低强度推理。", map[string]any{"temperature": 0.3, "reasoning": reasoningProfile("on", "low")}},
	{"Reasoning Medium", "中强度推理。", map[string]any{"temperature": 0.2, "reasoning": reasoningProfile("on", "medium")}},
	{"Reasoning High", "高强度推理。", map[string]any{"temperature": 0.2, "reasoning": reasoningProfile("on", "high")}},
	{"Adaptive Thinking", "由模型根据任务复杂度决定推理程度。", map[string]any{"temperature": 0.4, "reasoning": reasoningProfile("adaptive", "medium")}},
	{"Code Generation", "代码生成偏好的低随机性配置。", map[string]any{"temperature": 0.2, "top_p": 0.95, "reasoning": reasoningProfile("on", "medium")}},
	{"Creative Writing", "创意写作偏好的高随机性配置。", map[string]any{"temperature": 0.9, "top_p": 0.95, "reasoning": profileReasoningNone}},
	{"Long Context", "面向长上下文的保守采样配置。", map[string]any{"temperature": 0.3, "max_tokens": 8192, "reasoning": reasoningProfile("provider_default", "provider_default")}},
	{"Tool Agent", "工具代理：允许并行调用并启用自适应推理。", map[string]any{"temperature": 0.2, "tool_choice": "auto", "parallel_tool_calls": true, "reasoning": reasoningProfile("adaptive", "medium")}},
	{"Multimodal", "准备给视觉/音频等能力校验的内容配置。", map[string]any{"temperature": 0.4, "modalities": []string{"text"}, "reasoning": reasoningProfile("provider_default", "provider_default")}},
	{"Custom", "空白起点，所有参数由用户显式填写。", map[string]any{}},
}

var seedProtocols = []seedProtocol{
	{
		ID: "openai_chat_completions", Name: "openai_chat_completions", Display: "OpenAI Chat Completions",
		Version: "v1", Endpoint: "/v1/chat/completions", Auth: "bearer",
		Description: "OpenAI 及兼容服务使用的 messages[] 协议。AIMemory 保留原始消息、工具调用、未知字段与 usage。",
		Features: map[string]any{
			"streaming": true, "tools": true, "parallel_tool_calls": true, "multimodal": true,
			"reasoning": "vendor_extensions", "native_channels": []string{"final", "tool_call"},
			"message_roles": []string{"system", "developer", "user", "assistant", "tool"}, "request_shape": "messages",
		},
		Request: map[string]any{
			"type": "object", "required": []string{"model", "messages"},
			"properties": map[string]any{
				"model": map[string]any{"type": "string"}, "messages": map[string]any{"type": "array"},
				"stream": map[string]any{"type": "boolean"}, "temperature": map[string]any{"type": "number"},
				"max_tokens": map[string]any{"type": "integer"}, "tools": map[string]any{"type": "array"},
				"reasoning_effort": map[string]any{"type": "string"},
			},
		},
		Response: map[string]any{
			"type": "object", "required": []string{"choices"},
			"properties": map[string]any{
				"id": map[string]any{"type": "string"}, "choices": map[string]any{"type": "array"},
				"usage": map[string]any{"type": "object"},
			},
		},
	},
	{
		ID: "openai_responses", Name: "openai_responses", Display: "OpenAI Responses",
		Version: "v1", Endpoint: "/v1/responses", Auth: "bearer",
		Description: "以 items 为交互单元的 Responses 协议，原生支持 reasoning、function_call、computer_call 等结构化项目。",
		Features: map[string]any{
			"streaming": true, "tools": true, "item_stream": true, "multimodal": true,
			"reasoning": "supported", "native_channels": []string{"final", "commentary"},
			"item_types": []string{"message", "function_call", "function_call_output", "reasoning", "web_search_call", "computer_call", "image_generation_call", "custom_item"},
		},
		Request: map[string]any{
			"type": "object", "required": []string{"model", "input"},
			"properties": map[string]any{
				"model": map[string]any{"type": "string"}, "input": map[string]any{},
				"instructions": map[string]any{"type": "string"}, "previous_response_id": map[string]any{"type": "string"},
				"stream": map[string]any{"type": "boolean"}, "reasoning": map[string]any{"type": "object"},
				"tools": map[string]any{"type": "array"},
			},
		},
		Response: map[string]any{
			"type": "object", "required": []string{"output"},
			"properties": map[string]any{
				"id": map[string]any{"type": "string"}, "output": map[string]any{"type": "array"},
				"usage": map[string]any{"type": "object"}, "status": map[string]any{"type": "string"},
			},
		},
	},
	{
		ID: "anthropic_messages", Name: "anthropic_messages", Display: "Anthropic Messages",
		Version: "2023-06-01", Endpoint: "/v1/messages", Auth: "x-api-key",
		Description: "Claude Messages 协议。system 独立，content blocks 支持 text / image / tool_use / tool_result / thinking / redacted_thinking。",
		Features: map[string]any{
			"streaming": true, "tools": true, "multimodal": true, "reasoning": "adaptive_or_budget",
			"native_channels": []string{"final"}, "content_blocks": true,
			"thinking_modes": []string{"enabled", "adaptive", "disabled"},
		},
		Request: map[string]any{
			"type": "object", "required": []string{"model", "max_tokens", "messages"},
			"properties": map[string]any{
				"model": map[string]any{"type": "string"}, "max_tokens": map[string]any{"type": "integer"},
				"system": map[string]any{}, "messages": map[string]any{"type": "array"},
				"thinking": map[string]any{"type": "object"}, "output_config": map[string]any{"type": "object"},
				"stream": map[string]any{"type": "boolean"}, "tools": map[string]any{"type": "array"},
			},
		},
		Response: map[string]any{
			"type": "object", "required": []string{"content"},
			"properties": map[string]any{
				"id": map[string]any{"type": "string"}, "content": map[string]any{"type": "array"},
				"stop_reason": map[string]any{"type": "string"}, "usage": map[string]any{"type": "object"},
			},
		},
	},
	{
		ID: "deepseek_chat_completions", Name: "deepseek_chat_completions", Display: "DeepSeek Chat Completions",
		Version: "v1", Endpoint: "/chat/completions", Auth: "bearer",
		Description: "DeepSeek Chat Completions。通过 thinking.type 与 reasoning_effort 表达思考配置，响应可含 reasoning_content。",
		Features: map[string]any{
			"streaming": true, "tools": true, "multimodal": true, "structured_output": true,
			"vision_models": []string{"deepseek-flash"}, "reasoning": "thinking_type_and_effort",
			"reasoning_effort_values": []string{"none", "low", "high", "max"}, "default_reasoning_effort": "high",
			"native_channels": []string{"final", "analysis"}, "reasoning_content_field": "reasoning_content",
			"thinking_modes": []string{"enabled", "disabled"}, "reasoning_return_fields": []string{"reasoning_content"},
		},
		Request: map[string]any{
			"type": "object", "required": []string{"model", "messages"},
			"properties": map[string]any{
				"model": map[string]any{"type": "string"}, "messages": map[string]any{"type": "array"},
				"thinking": map[string]any{"type": "object"}, "reasoning_effort": map[string]any{"type": "string"},
				"stream": map[string]any{"type": "boolean"}, "tools": map[string]any{"type": "array"},
			},
		},
		Response: map[string]any{
			"type": "object", "required": []string{"choices"},
			"properties": map[string]any{
				"id": map[string]any{"type": "string"}, "choices": map[string]any{"type": "array"},
				"usage": map[string]any{"type": "object"},
			},
		},
	},
	{
		ID: "deepseek_responses", Name: "deepseek_responses", Display: "DeepSeek Responses",
		Version: "v1", Endpoint: "/responses", Auth: "bearer",
		Description: "DeepSeek Responses 协议，使用 reasoning.effort 并返回结构化 items。",
		Features: map[string]any{
			"streaming": true, "tools": true, "item_stream": true, "multimodal": true, "structured_output": true,
			"vision_models": []string{"deepseek-flash"}, "reasoning": "supported",
			"reasoning_effort_values": []string{"none", "low", "high", "max"}, "default_reasoning_effort": "high",
			"parallel_tool_calls": "always_on",
			"native_channels":     []string{"final"},
			"item_types":          []string{"message", "function_call", "function_call_output", "reasoning"},
		},
		Request: map[string]any{
			"type": "object", "required": []string{"model", "input"},
			"properties": map[string]any{
				"model": map[string]any{"type": "string"}, "input": map[string]any{},
				"reasoning": map[string]any{"type": "object"}, "stream": map[string]any{"type": "boolean"},
			},
		},
		Response: map[string]any{
			"type": "object", "required": []string{"output"},
			"properties": map[string]any{
				"id": map[string]any{"type": "string"}, "output": map[string]any{"type": "array"},
				"usage": map[string]any{"type": "object"},
			},
		},
	},
	{
		ID: "openai_compatible", Name: "openai_compatible", Display: "OpenAI Compatible",
		Version: "v1", Endpoint: "/chat/completions", Auth: "bearer",
		Description: "第三方 OpenAI 兼容实现。兼容范围必须按具体模型和实现进行能力验证，不能假定与 OpenAI 完全相同。",
		Features: map[string]any{
			"streaming": "unknown", "tools": "unknown", "reasoning": "unknown", "multimodal": "unknown",
			"native_channels": []string{"final"}, "compatibility": "must_verify_per_endpoint",
		},
		Request:  map[string]any{"type": "object", "required": []string{"model", "messages"}},
		Response: map[string]any{"type": "object", "properties": map[string]any{"choices": map[string]any{"type": "array"}}},
	},
	{
		ID: "custom", Name: "custom", Display: "Custom Protocol",
		Version: "v1", Endpoint: "", Auth: "custom",
		Description: "用户自定义协议适配器。原始 payload 始终原样保留，未知字段不会丢失。",
		Features:    map[string]any{"streaming": "unknown", "tools": "unknown", "reasoning": "unknown", "native_channels": []string{"final"}},
		Request:     map[string]any{"type": "object", "additionalProperties": true},
		Response:    map[string]any{"type": "object", "additionalProperties": true},
	},
}

var seedTools = []seedTool{
	{"list_projects", "列出 AIMemory 中的项目及摘要。", map[string]any{
		"type": "object", "properties": map[string]any{}, "additionalProperties": false,
	}},
	{"get_project", "获取指定项目的元数据、技术栈与统计信息。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id": map[string]any{"type": "string", "description": "项目 ID"},
		}, "required": []string{"project_id"}, "additionalProperties": false,
	}},
	{"get_project_context", "按任务组装项目上下文，包含概览、架构、数据库、决策、相关知识与对话，并返回来源。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id": map[string]any{"type": "string"},
			"task":       map[string]any{"type": "string"},
			"include":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"max_tokens": map[string]any{"type": "integer"},
		}, "required": []string{"project_id", "task"}, "additionalProperties": false,
	}},
	{"search_conversations", "全文检索历史对话消息。", map[string]any{
		"type": "object", "properties": map[string]any{
			"query": map[string]any{"type": "string"}, "project_id": map[string]any{"type": "string"},
			"limit": map[string]any{"type": "integer"},
		}, "required": []string{"query"}, "additionalProperties": false,
	}},
	{"get_conversation", "获取对话、消息时间线及关联运行记录。", map[string]any{
		"type": "object", "properties": map[string]any{
			"conversation_id": map[string]any{"type": "string"},
		}, "required": []string{"conversation_id"}, "additionalProperties": false,
	}},
	{"search_knowledge", "按关键词和项目检索知识节点。", map[string]any{
		"type": "object", "properties": map[string]any{
			"query": map[string]any{"type": "string"}, "project_id": map[string]any{"type": "string"},
			"limit": map[string]any{"type": "integer"},
		}, "required": []string{"query"}, "additionalProperties": false,
	}},
	{"get_knowledge", "获取知识节点详情、版本与关系。", map[string]any{
		"type": "object", "properties": map[string]any{
			"knowledge_id": map[string]any{"type": "string"},
		}, "required": []string{"knowledge_id"}, "additionalProperties": false,
	}},
	{"get_project_decisions", "获取项目的技术决策记录。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id": map[string]any{"type": "string"}, "status": map[string]any{"type": "string"},
		}, "required": []string{"project_id"}, "additionalProperties": false,
	}},
	{"get_project_tasks", "获取项目任务列表。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id": map[string]any{"type": "string"}, "status": map[string]any{"type": "string"},
		}, "required": []string{"project_id"}, "additionalProperties": false,
	}},
	{"save_knowledge", "向指定项目写入或更新一条知识。写入的节点默认状态为 active，并记录来源。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id": map[string]any{"type": "string"}, "title": map[string]any{"type": "string"},
			"content": map[string]any{"type": "string"}, "category": map[string]any{"type": "string"},
			"status": map[string]any{"type": "string"}, "tags": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		}, "required": []string{"project_id", "title", "content"}, "additionalProperties": false,
	}},
	{"update_project_task", "更新项目任务状态、优先级或描述。", map[string]any{
		"type": "object", "properties": map[string]any{
			"task_id": map[string]any{"type": "string"}, "status": map[string]any{"type": "string"},
			"priority": map[string]any{"type": "string"}, "description": map[string]any{"type": "string"},
		}, "required": []string{"task_id"}, "additionalProperties": false,
	}},
	{"append_development_log", "以带来源的知识节点保存一段开发记录，后续可由 Context Builder 检索。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id": map[string]any{"type": "string"}, "title": map[string]any{"type": "string"},
			"content": map[string]any{"type": "string"}, "tags": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		}, "required": []string{"project_id", "title", "content"}, "additionalProperties": false,
	}},
	{"save_conversation", "保存外部 Agent 的一段文本对话，或向同项目的已有对话追加消息。project_id 在创建与追加时均必填；追加时 project_id 必须与 conversation_id 所属项目一致，否则拒绝写入。结果返回 append_id 与 message_ids，可用于后续撤回/删除/修改。仅写入 canonical 文本消息，不保存原始 Provider payload、推理、usage、流式事件或工具调用结构。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id":      map[string]any{"type": "string", "description": "AIMemory 项目 ID；创建与追加时均必填，追加时必须与 conversation_id 所属项目一致"},
			"conversation_id": map[string]any{"type": "string", "description": "已有对话 ID；提供时追加消息（同时必须传 project_id），省略时创建新对话"},
			"title":           map[string]any{"type": "string", "description": "对话标题；创建时省略则从第一条 user 消息生成，追加时提供则更新标题"},
			"model":           map[string]any{"type": "string", "description": "可选来源模型名称，仅用于展示"},
			"messages": map[string]any{"type": "array", "minItems": 1, "description": "按时间顺序排列的对话消息", "items": map[string]any{
				"type": "object", "properties": map[string]any{
					"role":    map[string]any{"type": "string", "enum": []string{"system", "developer", "user", "assistant", "tool", "function_legacy", "custom"}},
					"channel": map[string]any{"type": "string", "enum": []string{"analysis", "final", "commentary", "summary", "justify", "confidence", "complete", "notification", "delegate_summary", "juicepred", "custom"}, "default": "final"},
					"content": map[string]any{"type": "string", "minLength": 1, "description": "可见文本内容；不要包含模型内部推理"},
				}, "required": []string{"role", "content"}, "additionalProperties": false,
			}},
		}, "required": []string{"project_id", "messages"}, "additionalProperties": false,
	}},
	{"update_conversation_message", "修改一条由 Agent 或手动追加的消息。必须提供 project_id、conversation_id、message_id，并至少提供 role、channel、content 之一；content 仅支持纯文本追加消息。Provider 导入的消息受保护，不能通过此工具修改。修改会保存上一版本信息到 metadata.revisions。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id":      map[string]any{"type": "string", "description": "项目 ID，必须与对话所属项目一致"},
			"conversation_id": map[string]any{"type": "string", "description": "对话 ID"},
			"message_id":      map[string]any{"type": "string", "description": "要修改的消息 ID"},
			"role":            map[string]any{"type": "string", "description": "新的 canonical 角色"},
			"channel":         map[string]any{"type": "string", "description": "新的消息通道"},
			"content":         map[string]any{"type": "string", "description": "新的可见文本；替换该消息的内容块（仅纯文本消息）"},
		}, "required": []string{"project_id", "conversation_id", "message_id"}, "additionalProperties": false,
	}},
	{"delete_conversation_message", "删除一条由 Agent 或手动追加的消息。必须提供 project_id、conversation_id、message_id；Provider 导入的消息受保护，不能通过此工具删除。删除为软删除，保留审计记录。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id":      map[string]any{"type": "string", "description": "项目 ID，必须与对话所属项目一致"},
			"conversation_id": map[string]any{"type": "string", "description": "对话 ID"},
			"message_id":      map[string]any{"type": "string", "description": "要删除的消息 ID"},
		}, "required": []string{"project_id", "conversation_id", "message_id"}, "additionalProperties": false,
	}},
	{"rollback_conversation_append", "撤回一次 save_conversation 追加批次，删除该批次在对话中仍然存在的消息。必须提供 project_id、conversation_id 与保存时返回的 append_id；不会影响其它批次或 Provider 导入消息。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id":      map[string]any{"type": "string", "description": "项目 ID，必须与对话所属项目一致"},
			"conversation_id": map[string]any{"type": "string", "description": "对话 ID"},
			"append_id":       map[string]any{"type": "string", "description": "save_conversation 结果中的 append_id"},
		}, "required": []string{"project_id", "conversation_id", "append_id"}, "additionalProperties": false,
	}},
	{"observer_begin_turn", "以当前 AI 切换观察者角色的方式开始一轮观察。每轮用户消息开始时调用：创建或复用观察会话、保存开始快照并记录用户消息。workspace_path 必须是本机项目目录，快照保存在 AIMemory 数据目录。返回 session_id 与 turn_id；后续轮次复用 session_id。文件变化在 observer_finish_turn 中自动比对，命令/测试/外部 API/git 操作需用 observer_record_action 显式记录。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id":      map[string]any{"type": "string", "description": "项目 ID"},
			"workspace_path":  map[string]any{"type": "string", "description": "项目工作区目录的绝对路径（本机）"},
			"user_message":    map[string]any{"type": "string", "description": "本轮用户消息全文"},
			"session_id":      map[string]any{"type": "string", "description": "已有观察会话 ID；首次开始新会话时省略"},
			"conversation_id": map[string]any{"type": "string", "description": "已有对话 ID（可选），必须属于当前项目"},
		}, "required": []string{"project_id", "workspace_path", "user_message"}, "additionalProperties": false,
	}},
	{"observer_record_action", "记录本轮观察中无法由文件快照证明的显式操作，例如命令、测试、外部 API 调用和 git 操作。每执行一次非文件操作后调用；文件修改不需要手动记录，由快照 diff 自动发现。必须带 project_id、turn_id、kind 与 summary；summary 写清操作实现了什么，不要在 summary 中粘贴大段输出。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id": map[string]any{"type": "string", "description": "项目 ID"},
			"turn_id":    map[string]any{"type": "string", "description": "observer_begin_turn 返回的 turn_id"},
			"kind":       map[string]any{"type": "string", "enum": []string{"command", "test", "api", "git", "other"}, "description": "操作类型"},
			"summary":    map[string]any{"type": "string", "description": "简短说明动作与功能结果"},
			"target":     map[string]any{"type": "string", "description": "目标路径、端点、分支或提交；可选"},
			"command":    map[string]any{"type": "string", "description": "执行的命令（命令/测试/git 时填写）"},
			"detail":     map[string]any{"type": "string", "description": "补充说明；可选"},
			"result":     map[string]any{"type": "string", "description": "结果摘要；可选"},
			"evidence":   map[string]any{"type": "string", "description": "日志位置、响应 ID、commit 等证据；可选"},
			"metadata":   map[string]any{"type": "object", "description": "结构化细节，例如 exit_code、method、status_code、commit；可选"},
		}, "required": []string{"project_id", "turn_id", "kind", "summary"}, "additionalProperties": false,
	}},
	{"observer_finish_turn", "结束本轮观察：拍摄结束快照、自动比对文件变化，并保存第三人称简洁记录。必须在将本轮答复发给用户之前调用；需要提供 assistant_answer、summary，以及可选的 verification/limitations。文件变化自动写入，不要把大段代码或完整 diff 放进 summary；Provider 导入的消息不受影响。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id":       map[string]any{"type": "string", "description": "项目 ID"},
			"turn_id":          map[string]any{"type": "string", "description": "observer_begin_turn 返回的 turn_id"},
			"assistant_answer": map[string]any{"type": "string", "description": "本轮最终答复给用户的可见文本"},
			"summary":          map[string]any{"type": "string", "description": "第三人称简洁总结：用户请求、做了什么、实现什么；不要粘贴大段代码"},
			"verification":     map[string]any{"type": "string", "description": "已执行的验证/测试；可选"},
			"limitations":      map[string]any{"type": "string", "description": "未验证或未完成事项；可选"},
		}, "required": []string{"project_id", "turn_id", "assistant_answer", "summary"}, "additionalProperties": false,
	}},
	{"observer_list_turns", "读取项目中的观察轮次记录。可按 session_id 或 conversation_id 过滤；返回用户消息、助手答复、第三人称 summary、显式操作、文件变化摘要与快照/证据引用。", map[string]any{
		"type": "object", "properties": map[string]any{
			"project_id":      map[string]any{"type": "string", "description": "项目 ID"},
			"session_id":      map[string]any{"type": "string", "description": "观察会话 ID；可选"},
			"conversation_id": map[string]any{"type": "string", "description": "对话 ID；可选"},
			"limit":           map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "description": "最多返回轮数，默认 20"},
		}, "required": []string{"project_id"}, "additionalProperties": false,
	}},
}

// WriteRaw persists a raw provider payload under raw/<kind>/ and returns its
// project-relative path so the DB record can reference it without duplication.
func (s *Store) WriteRaw(kind, id string, payload any) (string, error) {
	dir := filepath.Join(s.DataDir, "raw", kind)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	var data []byte
	switch v := payload.(type) {
	case []byte:
		data = v
	case json.RawMessage:
		data = v
	case string:
		data = []byte(v)
	default:
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return "", err
		}
		data = b
	}
	filename := id + ".json"
	if err := os.WriteFile(filepath.Join(dir, filename), data, 0o644); err != nil {
		return "", err
	}
	return "raw/" + kind + "/" + filename, nil
}

// DirSize returns the total bytes of files under a directory (non-recursive
// errors are ignored to keep dashboard status responsive).
func DirSize(root string) int64 {
	var total int64
	_ = filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// Checkpoint flushes the WAL before backups.
func (s *Store) Checkpoint(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}
