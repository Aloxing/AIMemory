package api

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"aimemory/internal/service"
)

type endpointDoc struct {
	Method  string
	Path    string
	Tag     string
	Summary string
	Scope   string
	Body    bool
	Query   []string
	NoBody  bool
}

// buildOpenAPI produces an OpenAPI 3.1 document for every native REST
// endpoint. Operation-level x-required-scope documents the API key scope; the
// desktop service token bypasses scope checks.
func buildOpenAPI(svc *service.Service) []byte {
	baseURL := "/"
	if svc.Port > 0 {
		baseURL = fmt.Sprintf("http://%s:%d", svc.Host, svc.Port)
	}
	readKnowledge := []string{"project_id", "category", "status", "q", "limit", "offset", "order"}
	readConversations := []string{"project_id", "origin", "q", "status", "limit", "offset", "order"}
	readRuns := []string{"project_id", "conversation_id", "status", "q", "limit", "offset", "order"}
	readKnowledgeSearch := []string{"project_id", "category", "status", "q", "limit", "offset"}
	endpoints := []endpointDoc{
		{"GET", "/api/v1/health", "System", "公共健康检查", "", false, nil, true},
		{"GET", "/api/v1/dashboard", "System", "真实数据库统计与最近记录", "settings:admin", false, nil, true},
		{"GET", "/api/v1/system/status", "System", "服务、数据库、存储与协议状态", "settings:admin", false, nil, true},
		{"GET", "/api/v1/system/version", "System", "数据变更版本号（用于桌面端自动刷新）", "settings:admin", false, nil, true},
		{"GET", "/api/v1/system/backups", "System", "列出本地数据库备份", "settings:admin", false, nil, true},
		{"POST", "/api/v1/system/backups", "System", "创建 SQLite 备份", "settings:admin", false, nil, true},
		{"DELETE", "/api/v1/system/backups/{name}", "System", "删除本地数据库备份文件", "settings:admin", false, nil, true},
		{"POST", "/api/v1/system/maintenance/cleanup-cache", "System", "清理 Core 缓存目录", "settings:admin", false, nil, true},
		{"POST", "/api/v1/system/maintenance/cleanup-junk", "System", "清理孤立文件、临时文件并压缩 SQLite", "settings:admin", false, nil, true},
		{"POST", "/api/v1/system/maintenance/prune-model-proxy", "System", "清理超出保留上限的旧模型代理记录并压缩数据库", "settings:admin", false, nil, true},
		{"POST", "/api/v1/system/maintenance/clear-data", "System", "清除业务数据与相关文件（保留模型/API Key/设置/备份）", "settings:admin", true, nil, false},
		{"GET", "/api/v1/system/settings", "System", "读取应用设置", "settings:admin", false, nil, true},
		{"PUT", "/api/v1/system/settings/{key}", "System", "更新 general/security/appearance/retention 设置", "settings:admin", true, nil, false},
		{"GET", "/api/v1/logs/access", "System", "API 访问日志与耗时", "settings:admin", false, []string{"limit", "offset", "q"}, true},
		{"DELETE", "/api/v1/logs/access", "System", "清空全部 API 访问日志", "settings:admin", false, nil, true},
		{"DELETE", "/api/v1/logs/access/before/{date}", "System", "删除早于指定本地日期的 API 访问日志", "settings:admin", false, []string{"date"}, true},
		{"GET", "/api/v1/search", "Search", "跨项目/对话/知识全局搜索", "project:read", false, []string{"q", "limit"}, true},
		{"GET", "/api/v1/mcp/info", "API & MCP", "MCP 端点、工具、握手与使用要求", "settings:admin", false, nil, true},
		{"GET", "/api/v1/api-keys", "API & MCP", "列出 API Key（不含明文，含模型代理 Token 用量）", "settings:admin", false, nil, true},
		{"POST", "/api/v1/api-keys", "API & MCP", "创建 API Key（明文仅返回一次）", "settings:admin", true, nil, false},
		{"GET", "/api/v1/api-keys/{id}/usage", "API & MCP", "API Key 的模型代理调用仪表盘（Token、模型、类型与时间区间）", "settings:admin", false, []string{"from", "to", "bucket"}, true},
		{"DELETE", "/api/v1/api-keys/{id}", "API & MCP", "撤销 API Key", "settings:admin", false, nil, true},
		{"DELETE", "/api/v1/api-keys/{id}/purge", "API & MCP", "永久删除已撤销的 API Key", "settings:admin", false, nil, true},
		{"GET", "/v1/models", "Model Proxy", "列出可经模型代理调用的已启用模型、上下文长度与能力标记", "model:invoke", false, nil, true},
		{"POST", "/v1/chat/completions", "Model Proxy", "OpenAI 兼容 Chat Completions 模型代理（同协议转发、SSE、可选上下文/思考强度请求头）", "model:invoke", true, nil, false},
		{"POST", "/v1/responses", "Model Proxy", "OpenAI 兼容 Responses 模型代理（同协议转发、SSE、可选上下文/思考强度请求头）", "model:invoke", true, nil, false},
		{"GET", "/api/v1/attachments/{id}", "Attachments", "附件元数据", "conversation:read", false, nil, true},
		{"GET", "/api/v1/attachments/{id}/content", "Attachments", "读取附件二进制内容", "conversation:read", false, nil, true},
		{"POST", "/api/v1/attachments", "Attachments", "上传附件（multipart/form-data，字段 file/project_id/conversation_id/message_id）", "conversation:write", true, nil, false},

		{"GET", "/api/v1/projects", "Projects", "项目列表", "project:read", false, nil, true},
		{"POST", "/api/v1/projects", "Projects", "创建项目", "project:write", true, nil, false},
		{"GET", "/api/v1/projects/{id}", "Projects", "项目详情", "project:read", false, nil, true},
		{"PATCH", "/api/v1/projects/{id}", "Projects", "修改项目", "project:write", true, nil, false},
		{"DELETE", "/api/v1/projects/{id}", "Projects", "软删除项目及子记录", "project:write", false, nil, true},
		{"GET", "/api/v1/projects/{id}/documents", "Projects", "项目文档", "project:read", false, nil, true},
		{"POST", "/api/v1/projects/{id}/documents", "Projects", "创建项目文档", "project:write", true, nil, false},
		{"PATCH", "/api/v1/documents/{id}", "Projects", "修改项目文档", "project:write", true, nil, false},
		{"DELETE", "/api/v1/documents/{id}", "Projects", "删除项目文档", "project:write", false, nil, true},
		{"GET", "/api/v1/projects/{id}/decisions", "Projects", "技术决策列表", "project:read", false, []string{"status"}, true},
		{"POST", "/api/v1/projects/{id}/decisions", "Projects", "创建技术决策", "project:write", true, nil, false},
		{"PATCH", "/api/v1/decisions/{id}", "Projects", "修改技术决策", "project:write", true, nil, false},
		{"DELETE", "/api/v1/decisions/{id}", "Projects", "删除技术决策", "project:write", false, nil, true},
		{"GET", "/api/v1/projects/{id}/tasks", "Projects", "任务列表", "project:read", false, []string{"status"}, true},
		{"POST", "/api/v1/projects/{id}/tasks", "Projects", "创建任务", "project:write", true, nil, false},
		{"PATCH", "/api/v1/tasks/{id}", "Projects", "更新任务", "project:write", true, nil, false},
		{"DELETE", "/api/v1/tasks/{id}", "Projects", "删除任务", "project:write", false, nil, true},
		{"GET", "/api/v1/projects/{id}/export", "Projects", "导出项目完整 JSON", "project:read", false, []string{"include_reasoning"}, true},

		{"GET", "/api/v1/protocols", "Protocols", "协议注册表", "model:read", false, nil, true},
		{"GET", "/api/v1/protocols/{id}", "Protocols", "协议详情", "model:read", false, nil, true},
		{"GET", "/api/v1/registry", "Protocols", "Canonical 词汇、参数、推理值、适配器与多模态定义", "model:read", false, nil, true},
		{"POST", "/api/v1/channels", "Protocols", "创建自定义 Channel", "model:write", true, nil, false},
		{"PATCH", "/api/v1/channels/{id}", "Protocols", "修改 Channel 元数据", "model:write", true, nil, false},
		{"GET", "/api/v1/providers", "Models", "供应商列表", "model:read", false, nil, true},
		{"POST", "/api/v1/providers", "Models", "创建供应商；API Key 写入操作系统凭据存储", "model:write", true, nil, false},
		{"GET", "/api/v1/providers/{id}", "Models", "供应商详情", "model:read", false, nil, true},
		{"PATCH", "/api/v1/providers/{id}", "Models", "修改供应商或轮换密钥引用", "model:write", true, nil, false},
		{"DELETE", "/api/v1/providers/{id}", "Models", "删除供应商", "model:write", false, nil, true},
		{"GET", "/api/v1/models", "Models", "模型目录", "model:read", false, []string{"provider_id"}, true},
		{"POST", "/api/v1/models", "Models", "创建模型与能力明细", "model:write", true, nil, false},
		{"GET", "/api/v1/models/{id}", "Models", "模型详情", "model:read", false, nil, true},
		{"PATCH", "/api/v1/models/{id}", "Models", "修改模型", "model:write", true, nil, false},
		{"DELETE", "/api/v1/models/{id}", "Models", "删除模型", "model:write", false, nil, true},
		{"GET", "/api/v1/models/{id}/capabilities", "Models", "模型能力明细（含 API 版本、参数、来源、验证时间）", "model:read", false, nil, true},
		{"PUT", "/api/v1/models/{id}/capabilities", "Models", "替换模型能力明细", "model:write", true, nil, false},
		{"POST", "/api/v1/models/{id}/test", "Models", "向供应商发送一次最小真实请求以测试模型 API 连接", "model:write", true, nil, false},
		{"GET", "/api/v1/model-profiles", "Models", "Model Profile 列表", "model:read", false, nil, true},
		{"POST", "/api/v1/model-profiles", "Models", "创建 Profile", "model:write", true, nil, false},
		{"GET", "/api/v1/model-profiles/{id}", "Models", "Profile 详情", "model:read", false, nil, true},
		{"PATCH", "/api/v1/model-profiles/{id}", "Models", "修改 Profile", "model:write", true, nil, false},
		{"DELETE", "/api/v1/model-profiles/{id}", "Models", "删除自定义 Profile", "model:write", false, nil, true},
		{"POST", "/api/v1/model-profiles/{id}/duplicate", "Models", "复制 Profile", "model:write", false, nil, true},

		{"GET", "/api/v1/conversations", "Conversations", "对话列表", "conversation:read", false, readConversations, true},
		{"POST", "/api/v1/conversations", "Conversations", "创建对话", "conversation:write", true, nil, false},
		{"POST", "/api/v1/conversations/import", "Conversations", "导入原始 Provider 请求/响应为 Canonical 对话（最多 48MB）", "conversation:write", true, nil, false},
		{"GET", "/api/v1/conversations/{id}", "Conversations", "对话详情", "conversation:read", false, nil, true},
		{"PATCH", "/api/v1/conversations/{id}", "Conversations", "修改对话", "conversation:write", true, nil, false},
		{"DELETE", "/api/v1/conversations/{id}", "Conversations", "软删除对话", "conversation:write", false, nil, true},
		{"GET", "/api/v1/conversations/{id}/messages", "Conversations", "消息时间线", "conversation:read", false, []string{"limit", "offset", "order"}, true},
		{"POST", "/api/v1/conversations/{id}/messages", "Conversations", "追加 Canonical 消息（必须提供与对话所属项目一致的 project_id）", "conversation:write", true, nil, false},
		{"PATCH", "/api/v1/conversations/{id}/messages/{message_id}", "Conversations", "修改 Agent/手动追加的消息（必须提供 project_id；Provider 导入消息受保护）", "conversation:write", true, nil, false},
		{"DELETE", "/api/v1/conversations/{id}/messages/{message_id}", "Conversations", "删除一条 Agent/手动追加的消息（必须提供 project_id；Provider 导入消息受保护）", "conversation:write", true, nil, false},
		{"POST", "/api/v1/conversations/{id}/messages/rollback", "Conversations", "撤回一次 save_conversation 追加批次（必须提供 project_id 与 append_id）", "conversation:write", true, nil, false},
		{"GET", "/api/v1/conversations/{id}/export", "Conversations", "导出对话 JSON 或 Markdown", "conversation:read", false, []string{"format", "include_reasoning"}, true},
		{"GET", "/api/v1/messages/{id}", "Conversations", "消息详情", "conversation:read", false, nil, true},
		{"POST", "/api/v1/messages", "Conversations", "向已有对话追加消息（必须提供 project_id 与 conversation_id）", "conversation:write", true, nil, false},

		{"GET", "/api/v1/runs", "Runs", "Model Run 列表", "conversation:read", false, readRuns, true},
		{"GET", "/api/v1/runs/{id}", "Runs", "Model Run 详情", "conversation:read", false, nil, true},
		{"GET", "/api/v1/runs/{id}/events", "Runs", "流式事件", "conversation:read", false, []string{"limit", "offset"}, true},
		{"GET", "/api/v1/runs/{id}/items", "Runs", "Canonical Items", "conversation:read", false, nil, true},
		{"GET", "/api/v1/runs/{id}/messages", "Runs", "运行关联消息", "conversation:read", false, nil, true},
		{"GET", "/api/v1/runs/{id}/reasoning", "Runs", "推理记录（需要 reasoning:read）", "conversation:read + reasoning:read", false, nil, true},
		{"GET", "/api/v1/runs/{id}/tool-calls", "Runs", "运行关联工具调用", "conversation:read", false, nil, true},
		{"GET", "/api/v1/runs/{id}/usage", "Runs", "Token Usage 记录", "conversation:read", false, nil, true},
		{"GET", "/api/v1/runs/{id}/request", "Runs", "请求记录与标准化请求", "conversation:read", false, nil, true},
		{"GET", "/api/v1/runs/{id}/response", "Runs", "响应记录与标准化响应", "conversation:read", false, nil, true},

		{"GET", "/api/v1/tools", "Tools", "工具定义（内置 MCP + 自定义）", "tool:read", false, []string{"project_id"}, true},
		{"POST", "/api/v1/tools", "Tools", "创建自定义工具定义", "tool:write", true, nil, false},
		{"GET", "/api/v1/tools/{id}", "Tools", "工具定义详情", "tool:read", false, nil, true},
		{"PATCH", "/api/v1/tools/{id}", "Tools", "修改自定义工具定义", "tool:write", true, nil, false},
		{"DELETE", "/api/v1/tools/{id}", "Tools", "删除自定义工具定义", "tool:write", false, nil, true},
		{"GET", "/api/v1/tool-calls", "Tools", "工具调用与生命周期", "tool:read", false, []string{"run_id", "conversation_id", "status"}, true},
		{"GET", "/api/v1/tool-calls/{id}", "Tools", "工具调用详情（含结果与执行日志）", "tool:read", false, nil, true},

		{"GET", "/api/v1/knowledge", "Knowledge", "知识节点列表", "knowledge:read", false, readKnowledge, true},
		{"POST", "/api/v1/knowledge", "Knowledge", "创建知识节点（版本 1）", "knowledge:write", true, nil, false},
		{"POST", "/api/v1/knowledge/search", "Knowledge", "检索知识", "knowledge:read", true, nil, false},
		{"GET", "/api/v1/knowledge/{id}", "Knowledge", "知识详情", "knowledge:read", false, nil, true},
		{"PATCH", "/api/v1/knowledge/{id}", "Knowledge", "修改知识并产生新版本", "knowledge:write", true, nil, false},
		{"DELETE", "/api/v1/knowledge/{id}", "Knowledge", "软删除知识", "knowledge:write", false, nil, true},
		{"GET", "/api/v1/knowledge/{id}/versions", "Knowledge", "知识版本历史", "knowledge:read", false, nil, true},
		{"GET", "/api/v1/knowledge/{id}/relations", "Knowledge", "知识关联", "knowledge:read", false, nil, true},
		{"POST", "/api/v1/knowledge/{id}/relations", "Knowledge", "创建知识关联", "knowledge:write", true, nil, false},
		{"DELETE", "/api/v1/knowledge/relations/{id}", "Knowledge", "删除知识关联", "knowledge:write", false, nil, true},

		{"POST", "/api/v1/context/assemble", "Context", "按任务组装上下文（Token 预算、来源追溯、排除推理）", "context:generate", true, nil, false},
		{"GET", "/api/v1/context/snapshots", "Context", "上下文快照列表", "context:read", false, []string{"project_id"}, true},
		{"POST", "/api/v1/context/snapshots", "Context", "保存上下文快照（可提交手动编辑内容）", "context:write", true, nil, false},
		{"GET", "/api/v1/context/snapshots/{id}", "Context", "快照详情", "context:read", false, nil, true},
		{"PATCH", "/api/v1/context/snapshots/{id}", "Context", "手动修改快照并增加版本", "context:write", true, nil, false},
		{"DELETE", "/api/v1/context/snapshots/{id}", "Context", "删除快照", "context:write", false, nil, true},
		{"GET", "/api/v1/context/snapshots/{id}/markdown", "Context", "导出快照 Markdown", "context:read", false, nil, true},
		{"GET", "/api/v1/context/snapshots/{id}/sources", "Context", "快照来源记录", "context:read", false, nil, true},
	}
	_ = readKnowledgeSearch
	paths := map[string]map[string]any{}
	paramRe := regexp.MustCompile(`\{([^}]+)\}`)
	for _, ep := range endpoints {
		full := ep.Path
		item, ok := paths[full]
		if !ok {
			item = map[string]any{}
			paths[full] = item
		}
		op := map[string]any{
			"tags": []string{ep.Tag}, "summary": ep.Summary,
			"operationId": operationID(ep.Method, full),
			"responses": map[string]any{
				"200": map[string]any{"description": "成功", "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "object"}}}},
				"400": errorResponse("请求或业务校验失败"),
				"401": errorResponse("未认证"),
				"403": errorResponse("缺少权限或项目授权"),
				"404": errorResponse("资源不存在"),
				"500": errorResponse("服务器内部错误"),
			},
		}
		if ep.Method == "POST" && ep.Path != "/api/v1/conversations/{id}/messages/rollback" {
			op["responses"].(map[string]any)["201"] = map[string]any{"description": "已创建", "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "object"}}}}
		}
		if ep.Scope != "" {
			op["x-required-scope"] = ep.Scope
		}
		if ep.Tag == "System" && ep.Path == "/api/v1/health" {
			op["security"] = []any{}
		}
		// Parameters
		params := []any{}
		for _, m := range paramRe.FindAllStringSubmatch(full, -1) {
			params = append(params, map[string]any{
				"name": m[1], "in": "path", "required": true, "schema": map[string]any{"type": "string"},
			})
		}
		for _, q := range ep.Query {
			params = append(params, map[string]any{
				"name": q, "in": "query", "required": false, "schema": map[string]any{"type": "string"},
			})
		}
		if len(params) > 0 {
			op["parameters"] = params
		}
		if ep.Body && !ep.NoBody {
			content := map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "object"}}}
			switch ep.Path {
			case "/api/v1/attachments":
				content = map[string]any{"multipart/form-data": map[string]any{"schema": map[string]any{
					"type": "object", "required": []string{"file"},
					"properties": map[string]any{"file": map[string]any{"type": "string", "format": "binary"}, "project_id": map[string]any{"type": "string"}, "conversation_id": map[string]any{"type": "string"}, "message_id": map[string]any{"type": "string"}},
				}}}
			case "/api/v1/conversations/{id}/messages":
				content = map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/ConversationMessageAppendRequest"}}}
			case "/api/v1/messages":
				content = map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/ConversationMessageCreateRequest"}}}
			case "/api/v1/conversations/{id}/messages/{message_id}":
				if ep.Method == "DELETE" {
					content = map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/ConversationMessageDeleteRequest"}}}
				} else {
					content = map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/ConversationMessageUpdateRequest"}}}
				}
			case "/api/v1/conversations/{id}/messages/rollback":
				content = map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/ConversationMessageRollbackRequest"}}}
			}
			op["requestBody"] = map[string]any{"required": true, "content": content}
		}
		if strings.HasSuffix(ep.Path, "/markdown") || strings.HasSuffix(ep.Path, "/export") {
			op["responses"].(map[string]any)["200"] = map[string]any{"description": "导出内容", "content": map[string]any{
				"application/json": map[string]any{"schema": map[string]any{"type": "object"}},
				"text/markdown":    map[string]any{"schema": map[string]any{"type": "string"}},
			}}
		}
		if strings.HasSuffix(ep.Path, "/content") {
			op["responses"].(map[string]any)["200"] = map[string]any{"description": "附件二进制内容", "content": map[string]any{"application/octet-stream": map[string]any{"schema": map[string]any{"type": "string", "format": "binary"}}}}
		}
		item[strings.ToLower(ep.Method)] = op
	}
	doc := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title": "AIMemory Native REST API", "version": svc.Version,
			"description": "AIMemory 本地优先的跨模型记忆服务。每个操作标明 API Key 所需 scope；桌面服务令牌可访问全部接口。API Key 未持有 reasoning:read 时，响应中的模型推理内容会被服务端移除。MCP endpoint: POST /mcp (JSON-RPC 2.0, Bearer API Key)。/v1 模型代理提供同协议 Chat Completions / Responses 转发并记录调用。",
		},
		"servers":  []any{map[string]any{"url": baseURL}},
		"security": []any{map[string]any{"ServiceToken": []any{}}, map[string]any{"BearerAuth": []any{}}},
		"tags": []any{
			map[string]any{"name": "System"}, map[string]any{"name": "Projects"}, map[string]any{"name": "Models"},
			map[string]any{"name": "Protocols"}, map[string]any{"name": "Conversations"}, map[string]any{"name": "Runs"},
			map[string]any{"name": "Tools"}, map[string]any{"name": "Knowledge"}, map[string]any{"name": "Context"},
			map[string]any{"name": "Search"}, map[string]any{"name": "API & MCP"}, map[string]any{"name": "Model Proxy"}, map[string]any{"name": "Attachments"},
		},
		"paths": paths,
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"ServiceToken": map[string]any{"type": "apiKey", "in": "header", "name": "X-AIMemory-Token", "description": "由桌面应用启动 Go Core Service 时生成并与前端共享的本地服务令牌。"},
				"BearerAuth":   map[string]any{"type": "http", "scheme": "bearer", "description": "外部 API Key（amk_ 前缀）。权限由 scopes 与 project_ids 共同限制。"},
			},
			"schemas": map[string]any{
				"Error": map[string]any{
					"type": "object", "required": []string{"error"},
					"properties": map[string]any{"error": map[string]any{
						"type": "object", "required": []string{"code", "message"},
						"properties": map[string]any{"code": map[string]any{"type": "string"}, "message": map[string]any{"type": "string"}, "details": map[string]any{"type": "object"}},
					}},
				},
				"APIKey": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id": map[string]any{"type": "string"}, "name": map[string]any{"type": "string"},
						"key_prefix": map[string]any{"type": "string"}, "scopes": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"project_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"enabled":     map[string]any{"type": "boolean"}, "created_at": map[string]any{"type": "string"},
						"last_used_at": map[string]any{"type": []any{"string", "null"}}, "expires_at": map[string]any{"type": []any{"string", "null"}},
						"revoked_at": map[string]any{"type": []any{"string", "null"}},
					},
				},
				"ReasoningConfig": map[string]any{
					"type": "object", "description": "推理配置永远与返回内容分离保存。",
					"properties": map[string]any{
						"enabled": map[string]any{"type": "boolean"}, "mode": map[string]any{"type": "string", "enum": []string{"off", "on", "adaptive", "provider_default"}},
						"effort":        map[string]any{"type": "string", "enum": []string{"none", "minimal", "low", "medium", "high", "xhigh", "max", "provider_default"}},
						"budget_tokens": map[string]any{"type": []any{"integer", "null"}}, "summary": map[string]any{"type": "string"},
						"visibility": map[string]any{"type": "string"}, "configured": map[string]any{"type": "boolean"},
					},
				},
				"ContextAssembleRequest": map[string]any{
					"type": "object", "required": []string{"project_id"},
					"properties": map[string]any{
						"project_id": map[string]any{"type": "string"}, "task": map[string]any{"type": "string"},
						"include":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"exclude":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"max_tokens": map[string]any{"type": "integer"},
					},
				},
				"ConversationMessageAppendRequest":   conversationMessageSchema(false),
				"ConversationMessageCreateRequest":   conversationMessageSchema(true),
				"ConversationMessageUpdateRequest":   conversationMessageUpdateSchema(),
				"ConversationMessageDeleteRequest":   conversationMessageDeleteSchema(),
				"ConversationMessageRollbackRequest": conversationMessageRollbackSchema(),
			},
		},
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return []byte("{}")
	}
	return b
}

func errorResponse(description string) map[string]any {
	return map[string]any{"description": description, "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/Error"}}}}
}

// conversationMessageSchema documents the canonical message append contract.
// The service layer rejects appends without project_id or with a project that
// does not own the target conversation.
func conversationMessageSchema(requireConversationID bool) map[string]any {
	properties := map[string]any{
		"project_id": map[string]any{"type": "string", "description": "必填。追加消息时必须与对话所属项目一致。"},
		"conversation_id": map[string]any{
			"type":        "string",
			"description": "已有对话 ID。POST /api/v1/messages 时必填；在 /conversations/{id}/messages 路径下可省略。",
		},
		"role":              map[string]any{"type": "string", "description": "Canonical 角色，例如 user / assistant / system / tool。"},
		"channel":           map[string]any{"type": "string", "description": "消息通道，默认 final。"},
		"visibility":        map[string]any{"type": "string", "description": "可见性，默认 normal。"},
		"parent_message_id": map[string]any{"type": "string"},
		"content": map[string]any{
			"type": "array", "minItems": 1, "description": "消息内容块，至少一个。",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"type":          map[string]any{"type": "string", "description": "内容块类型，默认 text。"},
					"text":          map[string]any{"type": "string"},
					"mime_type":     map[string]any{"type": "string"},
					"attachment_id": map[string]any{"type": "string"},
					"provider_type": map[string]any{"type": "string"},
					"raw_payload":   map[string]any{"type": "object"},
					"metadata":      map[string]any{"type": "object"},
				},
			},
		},
		"raw_payload": map[string]any{"type": "object"},
		"metadata":    map[string]any{"type": "object"},
		"source":      map[string]any{"type": "object"},
	}
	required := []string{"project_id", "role", "content"}
	if requireConversationID {
		required = append(required, "conversation_id")
	}
	return map[string]any{"type": "object", "required": required, "properties": properties, "additionalProperties": false}
}

func conversationMessageUpdateSchema() map[string]any {
	return map[string]any{
		"type": "object", "required": []string{"project_id"},
		"anyOf": []any{
			map[string]any{"required": []string{"role"}},
			map[string]any{"required": []string{"channel"}},
			map[string]any{"required": []string{"content"}},
		},
		"properties": map[string]any{
			"project_id": map[string]any{"type": "string", "description": "必填。必须与对话所属项目一致。"},
			"role":       map[string]any{"type": "string", "description": "新的 canonical 角色；修改后必须仍为有效角色。"},
			"channel":    map[string]any{"type": "string", "description": "新的消息通道。"},
			"content":    map[string]any{"type": "string", "description": "新的可见文本；仅纯文本 Agent/手动消息可修改，会替换该消息的内容块。"},
		},
		"additionalProperties": false,
	}
}

func conversationMessageDeleteSchema() map[string]any {
	return map[string]any{
		"type": "object", "required": []string{"project_id"},
		"properties": map[string]any{
			"project_id": map[string]any{"type": "string", "description": "必填。必须与对话所属项目一致。"},
		},
		"additionalProperties": false,
	}
}

func conversationMessageRollbackSchema() map[string]any {
	return map[string]any{
		"type": "object", "required": []string{"project_id", "append_id"},
		"properties": map[string]any{
			"project_id": map[string]any{"type": "string", "description": "必填。必须与对话所属项目一致。"},
			"append_id":  map[string]any{"type": "string", "description": "保存对话时返回的追加批次 ID（save_conversation 结果中的 append_id）。"},
		},
		"additionalProperties": false,
	}
}

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]+`)

func operationID(method, path string) string {
	parts := strings.Split(path, "/")
	var b strings.Builder
	b.WriteString(strings.ToLower(method))
	for _, p := range parts {
		p = strings.Trim(p, "{}")
		if p == "" || p == "api" || p == "v1" {
			continue
		}
		b.WriteString(strings.Title(strings.ReplaceAll(nonAlnum.ReplaceAllString(p, " "), " ", "")))
	}
	return b.String()
}
