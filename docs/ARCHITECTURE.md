# AIMemory 架构设计

本文件描述 AIMemory v1.1.0 的**实际实现**，而不是未来规划。需求文档中属于后续阶段的能力（跨协议模型转换、反向协议转换、工具执行器、PostgreSQL 等）在本文末尾集中列出，避免把设计目标误读为已经交付的功能。

## 1. 设计目标

1. **模型供应商解耦**：不同 Provider 的请求/响应统一成 Canonical Schema，同时原始数据完整保留。
2. **本地优先**：SQLite、本地文件系统、操作系统凭据存储；仅回环网络可达。
3. **上下文可追溯**：每个知识、决策、任务、对话、快照都有稳定 ID 与来源关系。
4. **推理数据严格隔离**：配置、Provider 推理内容、摘要、不透明状态、最终回答是不同字段和不同记录，不互相冒充。
5. **对外接口开放**：REST API 与 MCP 共用服务层，权限语义一致。
6. **界面透明**：未实现或未验证的能力必须有明确标签，不能做成看似可用的假控件。

## 2. 进程与组件

```text
┌──────────────────────────────────────────────────────────────────────┐
│ Tauri 2 桌面进程 (Rust)                                              │
│  - 解析本地数据目录 %LOCALAPPDATA%\AIMemoryData                       │
│  - 启动 aimemory.exe --data-dir <dir> --watch-stdin                  │
│  - 读取 stdout 的 AIMEMORY_READY {...} 握手获得 host/port/token       │
│  - 命令 service_info 将 base_url + service token 交给 WebView         │
│  - 退出时 kill 子进程；崩溃时 stdin 管道关闭，Go 侧自动退出           │
└───────────────┬──────────────────────────────────────────────────────┘
                │ invoke('service_info') / HTTP 127.0.0.1:<random>
┌───────────────▼──────────────────────────────────────────────────────┐
│ Vue 3 WebView                                                        │
│  main.ts → Pinia / Router → App.vue → AppShell                       │
│  services/http.ts 根据 Tauri 或 Vite env 选择 baseURL + token        │
│  View → Service → Axios；Pinia 管理布局、主题、项目、模型、对话列表  │
└───────────────┬──────────────────────────────────────────────────────┘
                │ HTTP JSON /api/v1/*；MCP 客户端走 POST /mcp
┌───────────────▼──────────────────────────────────────────────────────┐
│ Go Core Service                                                      │
│  internal/api                                                        │
│   ├─ 认证：X-AIMemory-Token / Bearer API Key / X-API-Key             │
│   ├─ 请求日志 → api_access_logs；CORS；缓冲写响应                     │
│   ├─ 推理移除中间件（无 reasoning:read 的 Key）                      │
│   └─ 业务处理器 → service 层                                         │
│  internal/mcp                                                        │
│   └─ initialize / tools/list / tools/call（20 个内置工具）          │
│  internal/service                                                    │
│   ├─ 项目/文档/决策/任务/知识/上下文/供应商/模型/Profile             │
│   ├─ 对话/消息/导入事务/搜索/导出/附件                               │
│   ├─ 模型 Run/请求/响应/流式事件/推理记录/工具调用                   │
│   └─ API Key、访问日志、设置、Dashboard、备份、状态                  │
│  internal/importer   ← 协议检测、规范化、工具调用/结果配对           │
│  internal/contextbuild ← 上下文检索、预算裁剪、来源列表              │
│  internal/redact      ← 递归移除推理字段与受限内容类型                │
│  internal/security    ← token / API key / keyring / scope             │
│  internal/storage     ← sqlx + modernc SQLite + 迁移 + 种子           │
└───────────────┬──────────────────────────────────────┬───────────────┘
                │                                      │
        SQLite + FTS5                      文件系统（按数据目录）
  database/aimemory.db                 attachments/{images,audio,video,documents}
                                        raw/{requests,responses,stream-events}
                                        exports/{conversations,projects,backups}
                                        context/ cache/ logs/
```

### 2.1 Go Core 的生命周期

- `cmd/aimemory/main.go` 参数：`--data-dir`、`--host`（为空时读取 `app_settings.security.bind_loopback_only`，默认 `127.0.0.1`；支持显式覆盖）、`--port`（默认 `0`：单独运行未传端口时随机选择；Tauri 桌面端会优先传入固定端口，失败时回退 `0`）、`--token`（可选）、`--watch-stdin`、`--validate-backup <path>`（只校验备份并退出）。
- 桌面端设置页切换局域网访问时只写入 `security.bind_loopback_only` 并重启 Core；`--host` 空值时由 Core 自行解析监听地址。
- 启动时创建数据目录结构、打开 SQLite、设置 `journal_mode=WAL`、`foreign_keys=ON`、`busy_timeout`，并执行 `migrations/` 中尚未应用的迁移。
- 如果未显式传 `--token`，读取或生成 `<data-dir>/service-token`。`--token` 也支持直接启动开发。
- 启动完成后 stdout 输出一行 `AIMEMORY_READY {json}`，包含 host、port、token、version、data_dir、pid；日志输出到 stderr 与 `logs/core.log`。
- `--watch-stdin` 下监听 stdin EOF；Tauri 进程退出或崩溃导致管道关闭后，Core 会尝试优雅退出。
- SQLite 连接池最大 1，避免 SQLite 写并发在单一本地服务下产生不必要锁竞争；写操作由业务事务保护。

### 2.2 Tauri 壳

- `desktop/src-tauri/src/main.rs` 负责启动、读取握手、保存 `Child` 与 `ChildStdin`、提供 `service_info` / `set_core_port` / `clear_webview_cache` / `restart_core` / `save_backup_as` / `pick_backup_file` / `restore_backup` 命令以及退出清理。备份恢复与局域网开关通过同一个 Core 重启路径生效。
- 桌面端数据目录默认是 `%LOCALAPPDATA%\AIMemoryData`，但可在 `pick_data_directory` / `migrate_data_directory` 命令中迁移：`migrate_data_directory` 校验目标为空文件夹且不与当前目录互相包含，停止 Core、递归复制整个数据目录、把新路径写入应用配置目录下的 `data-location.json`（Tauri `app_config_dir`），以新目录启动 Core；成功后删除原目录，失败时恢复原目录配置并用旧目录重启 Core。`data_dir()` 每次解析配置，因此迁移后备份、恢复、固定端口等路径自动切换；设置页 Storage 分区提供入口和确认对话框。
- 桌面端优先使用固定 Core 端口（默认 `8787`，保存在数据目录的 `desktop-preferences.json`，可在 API 与 MCP 页面修改）；端口被占用或固定端口启动失败时自动回退到随机空闲端口。`service_info` 返回实际端口、首选端口与是否发生回退。
- 窗口使用 `backgroundColor: #0a0a0a`，`index.html` 内联启动页与页面样式在首帧即可显示；`main.ts` 立即挂载 App，再等待 `initRuntime()` 与 `router.isReady()`，避免 HTML/CSS/JS 或 Core 启动期间出现白屏。
- Windows 下使用 `CREATE_NO_WINDOW` 防止控制台窗口闪烁。
- 调试构建优先读取仓库中的 `core/bin/aimemory.exe`；发布构建读取打包资源 `binaries/aimemory.exe`。
- 应用使用 CSP 与国家/地区无关的本地窗口配置；能力文件仅授予 `core:default`。
- 不把服务令牌写入 `localStorage` 或任何前端持久化层；每次运行时从 Rust 进程中的服务状态读取。

## 3. 数据模型

迁移文件：`core/migrations/001_init.sql`、`core/migrations/002_observer.sql`。表可以分为八组：

### 3.1 配置与目录

- `schema_migrations`、`app_settings`
- `protocols`：协议名称、展示名、元数据 JSON。
- `model_providers`：供应商、Base URL、支持协议、凭证引用。
- `model_catalog`、`model_capabilities`、`model_profiles`：模型目录、按协议/能力维度的支持状态与参数、可复用 Profile。

### 3.2 角色与通道

- `roles`、`channels`：去重注册表；`analysis`、`final`、`commentary` 等通道作为一等对象，与 Role 独立。
- 消息保存原始角色与通道名，同时关联注册表；未知角色不会丢弃。

### 3.3 项目域

- `projects`、`project_documents`、`project_decisions`、`project_tasks`
- `conversations`、`conversation_tags`、`messages`、`message_parts`
- `canonical_items`
- `attachments`
- `knowledge_nodes` 及版本/关系相关表。
- `context_snapshots`、`context_sources`

### 3.4 模型运行

- `model_runs`：逻辑运行身份、状态、协议、供应商/模型、错误、延迟、Token、推理配置快照。
- `model_requests`、`model_responses`：原始 payload、标准化 payload、原始文件相对路径、HTTP 状态等。
- `stream_events`：流式事件序列（类型、canonical 类型、payload、顺序）。
- `reasoning_records`：`provider_content`、`summary`、`opaque_state` 三类至少彼此区分；附带 `summary` 标记防止摘要被当成完整推理。
- `usage_records`：供应商返回的输入/输出/总量/推理/缓存等，保留原始 usage。

### 3.5 工具

- `tool_definitions`：内置与自定义定义；内置定义不可变。
- `tool_calls`、`tool_results`、`tool_execution_logs`：保存 `call_id`、参数、状态、结果与执行日志。
- 导入时，role=tool / function 的消息体会转成 tool_result，并与先前 tool_call 的 call_id 对应；真实模型调用产生的悬挂调用保持 `pending`，不会伪造成功。

### 3.6 安全与运维

- `api_keys`、`api_permissions`、`api_access_logs`、`api_request_logs`
- `app_settings`

### 3.7 全文检索

- `messages_fts` 使用 SQLite FTS5 trigram tokenizer。查询 >= 3 字符用 `MATCH`，更短查询回退到 `LIKE`，以便中文两字查询也可用。
- 搜索范围包括消息正文与知识标题/正文/标签；知识维护独立的状态和来源字段。

### 3.8 观察者记录

- `observer_sessions`：项目、可选的对话关联、工作区路径与时间；一个 session 对应一段被观察的项目对话。
- `observer_turns`：每轮用户消息、助手答复、第三人称 summary、验证/未完成事项、开始/结束快照、文件变化 JSON、状态与时间。
- `observer_actions`：命令/测试/外部 API/git/其它操作的 kind、summary、target、command、detail、result、evidence、metadata 和顺序。
- `observer_snapshots`：每轮 before/after 快照的 manifest 路径、文件数与字节数。
- 快照内容在数据目录 `observer/` 下，以 SHA-256 内容寻址的 blob 保存，并按 session/turn 写 manifest 与 `diff.patch`；这些文件不在 SQLite `.db` 备份内。

**设计选择**：不把整个协议响应当作一个字符串保存，而是同时保存“原始响应”和标准化结构；不把 Provider 的推理状态塞进普通文本；不把工具调用当作普通消息；不在标准化时删除未知字段。

## 4. 协议导入管线

入口：`POST /api/v1/conversations/import`；MCP 的 `save_conversation` 保存的是 canonical 文本消息，不经过 Provider 规范化管线。输入信封：

```json
{
  "title": "可选，覆盖标题",
  "format": "auto | openai_chat_completions | openai_responses | anthropic_messages | deepseek_chat_completions | deepseek_responses | openai_compatible | custom_raw",
  "project_id": "prj_...",
  "data": { "request": { }, "response": { }, "stream_events": [] }
}
```

导入流程：

1. **格式检测**：显式 `format` 优先；否则根据字段特征判断 Chat/Responses/Anthropic/DeepSeek/OpenAI Compatible，未知格式保存为 Custom Raw。
2. **解析请求**：提取模型、System/Developer 消息、消息列表或 input items、工具定义、参数、流式标记、Provider 扩展参数。
3. **解析响应**：提取输出消息/items、工具调用、工具结果、完成原因、usage、错误、请求 ID、实际模型。
4. **规范化**：
   - 消息型协议拆分为消息，并建立 `syntheticItems`；
   - Responses 型协议保留真实 Items 顺序；
   - 推理内容进入 `reasoning_records`，同时保留在原始 payload 中；
   - 工具调用与结果按 `call_id` 关联；没有对应结果的调用保持 `pending`；
   - 媒体 data URL/base64 落盘到附件库并建立记录；
5. **持久化**（事务）：
   - 生成 conversation、model_run；
   - 写入 request/response 原始记录与 `raw/` 文件；
   - 写入 messages/parts、items、tool calls/results、reasoning records、stream events、usage；
   - 写入 FTS 索引。
6. **响应**：返回新建 conversation、run、消息数量、警告、工具调用摘要。

### 4.1 支持矩阵

| Provider 入口 | 请求形态 | 响应形态 | 规范化后的特点 |
|---|---|---|---|
| OpenAI Chat Completions | `messages` | `choices[].message` | 消息/parts；assistant reasoning 单独记录 |
| OpenAI Responses | `input[]` | `output[]` | 真实 Canonical Items：reasoning / message / function_call / web_search_call… |
| Anthropic Messages | `messages[]` + content blocks | `content[]` | thinking / redacted_thinking / text / tool_use；`syntheticItems=true` |
| DeepSeek Chat | Chat 结构 + `thinking` / `reasoning_content`、DeepSeek 扩展 | Choices | 推理配置、usage details、缓存命中等保留 |
| DeepSeek Responses | Responses 结构 | Responses items | 与 OpenAI Responses 的语义对齐，但保留原始 usage/扩展 |
| OpenAI Compatible | Chat 风格 | Chat 风格 | 通用兼容；未知字段保留 |
| Custom Raw | 任意 | 任意 | 解析不可识别时保留完整 JSON，UI 标注为 raw-only |

### 4.2 明确未实现

- 从 canonical 反向生成 Provider 请求；
- 向 Provider 发起模型调用与流式消费；
- 将 SSE 文本直接解析成事件；
- 自动执行 Provider/模型返回的 Tool Call。

因此 Protocol Explorer 中适配器状态诚实显示：导入 `implemented`，转换/流式 `not_implemented`，Custom Raw 为 `raw_only`。

## 5. 推理隔离

推理数据有四个不同概念：

1. **推理配置**（请求方希望模型如何推理）：enabled、mode、effort、budget、summary、visibility、configured、provider_state。`configured=false` 表示用户没有显式配置，而不是“已关闭”。
2. **Provider 返回的推理内容**（`reasoning_content` / `thinking` / Responses reasoning items）。
3. **推理摘要**（Responses reasoning summary 等）。
4. **不透明状态**（Anthropic `redacted_thinking`、OpenAI `encrypted_content`、签名、Provider opaque state）。

持久化时使用不同 `reasoning_records.kind`。UI 的 Reasoning Inspector 会区分并明确标注摘要不是完整推理过程；不会根据配置推断模型一定返回推理内容。

响应安全：`internal/redact` 递归移除推理内容字段与受限类型；API 路由在写响应前缓冲 JSON 并应用策略，MCP 的 `get_conversation` 也应用相同策略。检查覆盖：

- `messages` 列表与消息 parts；
- `model_run` 的原始请求/响应；
- 对话/项目导出；
- MCP get_conversation。

只有运行在服务端的 Tauri 令牌或持有 `reasoning:read` 的外部 API Key 能看到推理记录。

## 6. Context Builder

入口：`POST /api/v1/context/assemble`，也可通过 `POST /context/snapshots` 保存快照。

输入：`project_id`、`task`（任务文本）、`include`、`exclude`、`max_tokens`。

可用 Sections：`project_overview`、`decisions`、`architecture`、`database`、`api`、`requirements`、`constraints`、`related_knowledge`、`related_conversations`、`documents`、`tasks`。

流程：

1. 读取项目资料，仅取有效知识（按 `status` 排除 `deprecated` / 已归档），只取 `accepted` 决策与未完成任务（按具体 section 规则）。
2. 基于任务生成关键词：拉丁词 + CJK 二元组；知识/对话按 FTS5 或 LIKE 检索；无任务时退化为项目结构与最近资料。
3. 构造带优先级的 section 文本；系统/developer 内容不进入上下文中的“推理”区域；`restricted_reasoning` 永远排除并在 `exclude` 中记录。
4. Token 预算：
   - 本地启发式：CJK 字符约 1 token/字符，其他约 4 字符/token；
   - 按 section 优先级截断，超限时返回 warnings；
   - `token_estimate` 不是供应商 tokenizer 的精确值，UI 标明“本地估算”。
5. 生成 `content_markdown`、分节 `context`、`sources`、`include`/`exclude`、`warnings`。
6. Sources 记录来源类型、ID、标题、分类/状态、引用的 message_ids；知识/对话/项目/决策/任务/文档均可下钻。
7. 保存快照时记录版本，更新时递增版本；手动编辑把完整内容作为一个 `manual_edit` 分区，保留来源并重新估算 Token。
8. 快照对比在客户端使用 LCS 行级 Diff。

## 7. API、MCP 与授权

### 7.1 认证

- 内部/桌面：`X-AIMemory-Token` 或 Bearer 服务令牌。服务令牌绕过 scope 限制，但只接受 loopback 请求；局域网模式也必须使用 API Key。
- 外部：API Key（`amk_` 前缀）。存储：SHA-256 哈希 + 前缀；明文只返回一次。
- API Key 具备：`name`、`scopes`、`project_ids`（空=全部）、`expires_at`、`revoked_at`、`enabled`、`last_used_at`。
- 撤销通过 `DELETE /api/v1/api-keys/{id}`；已撤销 Key 可通过 `DELETE /api/v1/api-keys/{id}/purge` 永久删除，同时清理权限记录与访问日志中的 Key 引用，但保留日志审计条目。
- 新 Key 默认 scopes（界面预选）：project:read/write、conversation:read、knowledge:read/write、context:read/generate、tool:read。
- `model:invoke` 不默认预选；调用模型代理或其它未来模型调用接口时需要显式授权。无 `reasoning:read` 的 Key 仍看不到 Provider 推理内容。
- Token 用量：`GET /api/v1/api-keys` 在 Key 对象的 `usage` 中返回调用方 Key 的 `conversation_count`、`run_count`、输入/输出/推理/缓存/总 Token、`total_input_tokens` 与 `cache_hit_rate`。聚合来自 `usage_records` 与代理对话 metadata，包含已软删除对话的历史运行。
- 用量仪表盘：`GET /api/v1/api-keys/{id}/usage?from=&to=&bucket=hour|day` 返回 Key 详情、区间汇总、按本机时区分桶的点列、按调用类型（Chat Completions / Responses 等）和模型/供应商拆分、以及最近 20 条调用；汇总、时间分桶、调用类型与模型明细都带 `total_input_tokens` 与 `cache_hit_rate`；未传 `from`/`to` 时统计全部历史。
- 缓存命中率口径：缓存命中率 = 缓存读取 Token ÷ Provider 归一化总输入 Token，不直接用 `cached_tokens / input_tokens`。OpenAI / DeepSeek / Gemini 的输入 Token 已包含缓存读取，分母使用输入的 prompt/input Token；Anthropic 的 `input_tokens` 只表示最后一个缓存断点之后的未缓存部分，因此分母使用 `input_tokens + cache_read_input_tokens + cache_creation_input_tokens`（`cache_creation_input_tokens` 从 `usage_records.raw_payload` 提取）。缓存写入计入 Anthropic 总输入，但不计入命中。官方依据：[OpenAI Prompt Caching](https://developers.openai.com/api/docs/guides/prompt-caching)、[Anthropic Prompt Caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching)、[DeepSeek Context Caching](https://api-docs.deepseek.com/guides/kv_cache)、[Gemini UsageMetadata](https://ai.google.dev/api/generate-content#UsageMetadata)。

### 7.2 范围判定

`internal/security` 的语义：

- `*` 表示全部；
- 空 `project_ids` 表示全部项目；
- 服务令牌等同于全部权限，但仅限 loopback；
- 其他请求必须同时具备所需 scope 且通过项目归属检查。

API 列表路由在列表查询中过滤项目范围；详情路由禁止访问范围外资源。项目权限也适用于知识、对话、快照、文档、决策、任务和工具调用。

### 7.3 OpenAPI 与访问日志

- `GET /openapi.json` 是公开的 OpenAPI 3.1 JSON，由 `internal/api/openapi.go` 根据路由构建，每个操作带有 `x-required-scope`；其中也列出 `/v1/models`、`/v1/chat/completions` 与 `/v1/responses` 模型代理接口。
- 访问日志写入 `api_access_logs`（时间、方法、路径、状态码、耗时、凭据名称/类型、IP、错误）。
- 访问日志清理：`DELETE /api/v1/logs/access` 清空全部日志；`DELETE /api/v1/logs/access/before/{date}` 删除早于指定本地日期零点（`YYYY-MM-DD`）的日志，所选日期当天与之后的记录保留。访问日志列表、清理请求与 `/system/version` 轮询不写入访问日志，避免读取/清空操作产生新的日志行。
- API 请求日志表已预留在迁移文件中，但当前未完整写入请求体与响应体审计。

### 7.4 MCP

- 传输：POST `/mcp`，JSON-RPC 2.0；Bearer API Key。
- 状态：无状态，单次 POST 即完成；`initialize` 返回协议版本、服务信息与能力。
- 工具返回 `content[0].type = "text"` 的 JSON 文本。错误以 JSON-RPC error 或 tool result `isError` 表达。
- 工具 scope 见 README；MCP 无读取 `reasoning_records` 的工具，`get_conversation` 会移除推理内容。
- `initialize` 返回 `instructions`，要求任何对话都调用本 MCP，并共享给 `/api/v1/mcp/info` 供桌面端展示。客户端不会自动执行该指令，仍需写入客户端全局/项目级 Agent 指令。
- 写回工具包括 `save_knowledge`、`append_development_log`、`update_project_task`、`save_conversation`，以及追加纠错工具 `update_conversation_message`、`delete_conversation_message`、`rollback_conversation_append`。`save_conversation` 在单个事务中创建/追加 canonical 文本消息（project、title、role、channel、text），并写入 FTS；追加已有对话时必须同时提供 `project_id` 与 `conversation_id`，且项目必须与对话所属项目一致。它返回 `append_id` 与 `message_ids`，消息 metadata 记录 append_id。纠错工具按同一 project/conversation 校验；Provider 导入消息（run_id 非空）受保护，不能修改或删除；删除为软删除，修改在 metadata.revisions 保留上一版本。它不写原始 Provider payload、reasoning、usage、流式事件或工具调用结构。REST 的 `POST /api/v1/conversations/{id}/messages` 与 `POST /api/v1/messages` 同样要求 message body 中的 `project_id` 与对话所属项目一致；REST 还提供 `PATCH/DELETE /api/v1/conversations/{id}/messages/{message_id}` 与 `POST /api/v1/conversations/{id}/messages/rollback`。
- 观察者工具：`observer_begin_turn` 在每轮用户消息开始时创建/复用 session、保存 project 工作区开始快照并记录用户消息；`observer_record_action` 保存当前 AI 显式报告的命令/测试/外部 API/git 操作；`observer_finish_turn` 保存结束快照、计算文件 diff 并写入第三人称简报；`observer_list_turns` 读取记录。文件快照内容保存在 AIMemory 数据目录的 `observer/` 下（blob 采用 SHA-256 内容寻址，manifest 记录路径/大小/哈希/diff）；默认忽略 `.git`、`node_modules`、构建缓存、`.env`、私钥等。观察者写入使用 `conversation:write`，读取使用 `conversation:read`，项目范围仍然受 API Key 限制。文件变化属于自动证据，命令/测试/API/git 属于自述证据，skill 要求逐条调用记录；Provider 导入消息不会被观察者工具修改。

### 7.5 模型代理 API

- 传输：`GET /v1/models`、`POST /v1/chat/completions`、`POST /v1/responses` 挂在根 `/v1/` 路径；根 Handler 对 `/v1/` 绕过原 REST 的整包缓冲与通用后处理，直接交给模型代理处理器，以便 SSE 立即写出。认证、CORS、访问日志与数据版本号仍由根 Handler 统一处理。API Key 需要 `model:invoke`。
- 解析：`model` 可为模型名称、显示名或模型 ID；`provider_id/model_name`（也支持 `::`）或 `X-AIMemory-Provider` 可强制指定供应商。同名模型存在多个可用供应商时拒绝并提示消歧。已登记模型下按模型/供应商协议交集选择同协议；显式供应商但模型未登记时允许按该供应商协议直通。
- 协议：Chat 端点支持 `openai_chat_completions`、`deepseek_chat_completions`、`openai_compatible`；Responses 端点支持 `openai_responses`、`deepseek_responses`。请求体只替换实际模型名并保持未知字段；按 Provider 的 Base URL 与协议 Registry 的 Endpoint 拼接上游 URL。
- 逐请求控制：可选 `X-AIMemory-Context-Length` 是 AIMemory 扩展（DeepSeek 官方没有逐请求上下文长度参数），按本地启发式估算输入上下文；超出时按完整用户轮次裁剪旧历史，保留开头 system/developer 指令与最新一轮，无法保留则返回 400。媒体内容块按固定 1024 Token 近似，内联 base64 不按文本计费；响应头回显上限、估算值、是否裁剪。可选 `X-AIMemory-Reasoning-Effort` 接受 `none/low/high/max` 及兼容别名并归一化，Chat 映射为 `thinking` + `reasoning_effort`，Responses 映射为 `reasoning.effort`；未提供时透传官方请求字段。
- 模型元数据：`/v1/models` 返回模型目录的 `context_length`、`max_output_tokens` 与 `capabilities`（如 `vision`、`reasoning`、`reasoning_effort`、`tool_calling`、`streaming`、`structured_output`、音频/视频输入输出），便于客户端选择模型与参数。DeepSeek 协议种子同步为官方当前能力（思考模式、图像理解仅 `deepseek-flash`、结构化输出、Responses 并行工具调用始终开启等）。
- 凭据：供应商 `credential_ref` 从操作系统凭据存储读取，并按 `authentication_type` 写入 Authorization / x-api-key / x-goog-api-key；客户端 API Key 不转发。上游错误尽量原样透传状态码与响应体。
- 流式：`stream: true` 且上游返回 `text/event-stream` 时按 SSE 事件块读取、逐块 flush 并转发；可在每个事件上解析 JSON，保存 `stream_events`。Chat 流按 choice/delta 聚合成最终 `chat.completion` 响应（含 reasoning_content、tool_calls），Responses 流取最终 `response.completed/failed/incomplete` 的 `response` 对象。非流式响应直接按 JSON 记录。
- 记录：每次调用通过 `ImportConversation` 写入一条对话与模型运行，保存原始请求/响应、usage、推理与流式事件；对话 metadata 标记 `origin = model_proxy`，并记录 `api_key_name` / `api_key_id` / `api_key_kind`，用于在对话页与项目/普通对话分开显示并识别调用方；旧代理记录在访问日志唯一匹配时由迁移回填。标题默认 `模型代理 · <model> · <timestamp>`，可用 `X-AIMemory-Title` 覆盖。`X-AIMemory-Project` 指定项目；Key 只授权一个项目时默认写入该项目，否则允许 projectless 记录。记录使用独立于请求取消的超时上下文，避免客户端结束流后取消审计写入。`ImportConversationOptions.DropAttachments` 在代理记录路径启用：写入本地前把 data URL / base64 媒体字段替换为短占位符，不写 attachments 行和附件二进制；上游请求在记录前已经按原样转发，因此不受影响。服务启动时还会清理旧版本为代理对话保存的附件行与文件。每条代理对话的估算占用写入 metadata 的 `recorded_bytes`；每次写入后执行保留检查，超过 `retention` 设置中的 `model_proxy_max_mb`（默认 1024 MB）或 `model_proxy_max_records`（默认 2000 条，0 表示不限制）时，按时间顺序清理最旧的代理记录内容：删除消息、`model_requests` / `model_responses`、流式事件、推理、工具调用与 raw 文件，清空 `model_runs` 的大 payload 并标记软删除，对话 metadata 写入 `retention_archived = true`、`recorded_bytes = 0`。对话行、ModelRun 的 token 字段与 `usage_records` 保留：API Key 卡片、API Key 用量仪表盘，以及全局 Dashboard 的 Token / 调用统计都按历史累计口径计算，不因保留清理或软删除而减少；未归档的代理记录才计入保留条数与字节上限，新写入的对话始终保留。服务启动时也会在后台执行一次保留检查，以清理升级前遗留的超限记录。
- 推理脱敏：没有 `reasoning:read` 的 Key，其 JSON 响应通过 `redact.Value` 清除推理字段；SSE 对 reasoning/thinking 事件整块丢弃，其余事件深度脱敏后再写出。服务端记录始终基于原始 Provider 数据。
- 边界：只做同协议直通，不做 Anthropic/Gemini 跨协议转换、请求重试、自动降级或不兼容参数报告；每次调用创建一个对话，暂不支持把多次代理调用追加到同一对话。

### 7.6 模型连接测试

- `POST /api/v1/models/{id}/test`（`model:write`）向模型所属供应商发送一次最小真实请求，用于检查 Base URL、凭据、协议端点、模型名和实际响应；默认使用模型与供应商共同支持的第一个可测试协议，也可在请求体中指定 `protocol`。
- 支持 Chat Completions（OpenAI / DeepSeek / OpenAI Compatible）、Responses（OpenAI / DeepSeek）与 Anthropic Messages；其他协议返回不可测试提示。Anthropic 测试会附带协议 `api_version` 对应的 `anthropic-version` 头。
- 请求输出上限为 1 个 Token（部分推理模型仍可能产生少量推理 Token）；供应商凭据只从本机凭据存储读取，不返回给客户端。测试请求不写入对话、ModelRun 或 `usage_records`，结果包含 `ok`、HTTP 状态、延迟、错误、端点、Request ID 与响应 usage 摘要。

### 7.7 数据维护

- `POST /api/v1/system/maintenance/cleanup-cache`：清空数据目录 `cache/` 的内容。桌面端随后调用 Tauri `clear_webview_cache` 清理 WebView 浏览器缓存，并在异步清理后恢复主题、布局、排序等 localStorage 界面偏好。
- `POST /api/v1/system/maintenance/cleanup-junk`：删除未被 `model_runs` / `attachments` 引用的 raw 与附件文件、过期 `.ingest-*` / `.tmp` / `.part` 临时文件，然后执行 SQLite `wal_checkpoint(TRUNCATE)` 与 `VACUUM` 回收空间；最近 10 分钟内修改的文件受保护。不会删除数据库业务记录。
- `POST /api/v1/system/maintenance/clear-data`（请求体 `{"confirm":"DELETE"}`）：在一个事务中清除项目、对话、消息、知识、上下文、模型运行及 payload、工具调用、观察者表、附件、API 访问/请求日志，并移除 attachments/raw/observer 与已生成的对话/项目导出文件；保留供应商、模型目录、API Key、工具定义、协议/角色/通道路由、应用设置、`exports/backups` 与日志文件。随后执行 SQLite 压缩。
- 三个接口均要求 `settings:admin`；清除数据还会递增 Core 数据版本。设置页“Maintenance”分区集中提供三个带确认的维护按钮。
- `POST /api/v1/system/maintenance/prune-model-proxy`：先清理旧代理对话的附件行与文件并执行模型代理保留检查（同时清理用户已软删除的代理记录内容），再执行 SQLite `WAL checkpoint` / `VACUUM` 回收空间，返回清理内容的历史对话数、估算释放字节与压缩前后数据库大小；设置页“数据维护”中的模型代理保留卡片可修改上限并触发此操作，清理后历史 API Key 用量统计仍然保留。
- 备份：`GET/POST /api/v1/system/backups` 维持 `VACUUM INTO` 列表与创建，`DELETE /api/v1/system/backups/{name}` 删除备份文件；桌面端用原生保存对话框另存为任意路径。恢复支持从列表备份或外部文件，先通过 `--validate-backup` 校验（SQLite 完整性与 AIMemory 必备表）、自动创建当前数据库安全备份，再停止 Core、替换 `database/aimemory.db` 并重启；目标启动失败时回退到安全备份。Core 还提供 `--validate-backup <path>` 独立校验模式。
- 数据目录迁移：设置页 Storage 分区的“数据目录迁移”通过原生文件夹选择器选择空文件夹，确认后停止 Core、复制当前数据目录全部内容到新位置、写入 `data-location.json` 并重启 Core；成功后删除旧数据目录，失败时自动回到旧目录并重启 Core。迁移期间页面禁用自动刷新并显示进度状态，完成后自动重新加载以读取新的数据目录。
- 网络：`app_settings.security.bind_loopback_only` 决定 Core 启动时是否监听 `0.0.0.0`（默认 true → `127.0.0.1`）；`--host` 可显式覆盖。局域网模式仅接受 API Key，服务令牌在非 loopback 请求返回 401；CORS 在局域网模式下允许任意 http(s) origin，关闭后仅允许 loopback/Tauri origin。Tauri 的 Core 客户端地址始终解析为 loopback，避免 `0.0.0.0` 被 WebView 当作目标地址。

## 8. 前端架构

- 入口：`desktop/src/main.ts`；注册 Pinia/Router 并初始化主题后立即挂载 App，先显示启动页；`initRuntime()`（获取 baseURL/token）、首次路由就绪以及全部页面模块预加载完成后再进入 AppShell。
- 启动预热：页面模块加载完成后，AppShell 在启动遮罩下依次访问所有静态一级页面，屏蔽工作区标签创建，等待网络请求静默后再恢复初始路由并显示界面。所有一级路由组件及其首屏数据已进入 KeepAlive 缓存，后续点击不再触发首次页面 chunk 与首屏数据加载。`waitForNetworkIdle` 通过 HTTP 请求计数与静默窗口判断预热完成。
- 路由与缓存：hash 路由（与 Tauri 静态资源兼容）；动态路由 `/conversations/:id`、`/runs/:id` 不自动新建标签，`router.afterEach` 统一打开工作区标签并清空 Inspector payload；对话详情弹窗内部提供独立的数据详情面板，不依赖全局 Inspector。AppShell 用 `<KeepAlive :max="30">` 缓存路由视图，切页保留筛选、加载结果与滚动状态；顶部标签栏始终显示并采用胶囊式标签，左侧提供返回上一页按钮（读取浏览器历史并在无上一页时禁用，支持 Alt+←），标签区独立横向滚动，溢出时显示左右滚动按钮，激活标签自动滚入视口，标签上限 30；带浮层的组件在 `onDeactivated` 时关闭对话框、下拉菜单与附件灯箱，避免缓存页面遮挡当前页面。
- 状态：Pinia stores：
  - `app`：布局持久化（`aimemory.layout.v3`，默认 252px 文字侧栏、Inspector 隐藏）、侧栏/Inspector 宽度、工作区标签、Inspector payload、search dialog 状态、运行时服务状态、数据版本号与自动刷新连接状态。
  - `settings`：主题（dark 默认 / light / system），主题 key 为 `aimemory.theme.v2`，resolved theme、后端设置项。
  - `projects` / `models` / `conversations`：列表缓存与选中状态。
  - `toast`：全局提示。
- HTTP：`services/http.ts` 根据 `isTauri()` 决定使用 `invoke('service_info')` 还是 `VITE_DEV_API_BASE`/`VITE_DEV_TOKEN`；Axios 统一加 token、错误归一化、附件 blob 获取与导出保存。导出优先调用 File System Access API 的“另存为”对话框，用户取消不产生文件；不支持该系统 API 时才退化为浏览器下载。
- 实时刷新：`useLiveDataSync` 在 AppShell 中每 2 秒轮询 `/api/v1/system/version`（窗口重新聚焦时立即检查）；Core 在成功写入或 API Key 更新 `last_used_at` 时递增版本号。版本变化触发 `app.dataRevision`，各页面通过 `useLiveRefresh` 静默重载自己的 loader；失活（KeepAlive deactivated）的页面不后台刷新，激活时若已有数据版本变化再补刷；图表在激活时 resize。项目设置页、手动编辑中的上下文预览和正在编辑的对话框会暂停刷新。
- 视图路由：
  - 总览 `/`（`views/dashboard/OverviewDashboardView.vue`，指标卡 + 记忆增长面积图 + 最近记忆表）
  - 分析 `/insights`（KPI/Token/调用/模型图表与最近实体，`views/dashboard/DashboardView.vue`）
  - 项目 `/projects`、`/projects/:id`
  - 模型中心 `/models`、`/models/:id`
  - 协议浏览器 `/protocols`
  - 对话 `/conversations`、`/conversations/:id`（列表区分「项目对话」与「模型代理」，模型代理列表筛选 `origin=model_proxy`）
  - 模型运行 `/runs`、`/runs/:id`
  - 推理 `/reasoning`
  - 工具 `/tools`
  - 知识 `/knowledge`
  - 上下文 `/context`
  - API 与 MCP `/api`
  - API Key 用量 `/api/keys/:id/usage`（按调用类型、模型与时间区间展示 Token 与调用次数）
  - 设置 `/settings`
- 详情页面通过 query tab 保持可分享的状态，例如 `/projects/:id?tab=tasks`、`/api?tab=openapi`、`/settings?section=about`、`/context?project_id=...&snapshot=...`。
- 主题：CSS 自定义属性 + `data-theme`；默认深色，主题偏好存于 `localStorage` 的 `aimemory.theme.v2`。ECharts 组件监听主题解析变化并重建配色。
- 界面语言：`src/i18n/index.ts` 提供 `t()`、语言状态与 `setLanguage()`；`messages.zh.json` / `messages.en.json` 保存两套界面文案，`zhTerms.ts` 清理中文界面中残留的非必要英文术语。设置页“外观”中的语言选择器在切换后自动重新加载应用；中文与英文界面均可用于常规页面、设置、模态框与图表标签。
- 大消息列表：消息时间线超过 100 条时切换为动态虚拟列表，使用绝对定位与测量高度；可以通过搜索框跳到对应消息。
- 分页与按需加载：对话列表、知识、模型运行、推理运行列表、访问日志与 Run 事件统一每页 32 条，并支持服务端时间顺序；运行与访问日志搜索在数据库侧执行。模型运行与访问日志表格使用 `.page--fit` 视口布局：固定每页 32 行、固定行高、固定表头与分页条；列表容器随窗口高度伸缩，窗口本身不产生滚动条，列表内部仍可滚动。访问日志视图会收起顶部 API 概览卡以释放列表高度。`BasePagination` 为主题化数字分页（页码、省略号、首尾页与上一页/下一页），窄侧栏使用 compact 模式；推理运行列表使用 `showSinglePage`，即使当前不足 32 条也会显示页数信息。对话详情只加载最新 32 条消息，顶部“加载更早消息”按页补取；Run 详情只加载当前页的 Stream Events（默认 32 条）；上下文快照列表只返回摘要，打开快照或进入版本对比时才获取完整 `context` / `content_markdown`。
- 推理检查页同样使用 `.page--fit`：运行卡片单列展示并支持每页 32 条的服务端分页，点击卡片后通过模态框打开推理详情，不再使用左右分栏；运行时列表与模态框内的推理内容分别在各自区域内滚动，窗口本身不产生滚动条。`?run=<id>` 深链会直接打开对应推理模态框。
- 知识页卡片采用单列全宽布局，一张卡片占一行；列表区域在固定视口内滚动，分页固定底部，不再以多列卡片挤压标题与内容。
- API Keys 卡片同样采用单列全宽布局；API Keys 标签页使用 `.page--fit` 固定页头、概览与标签栏，卡片列表在固定区域内部滚动。卡片内部压缩为身份、Token 用量、权限/项目、元信息/操作四个横向信息区，降低单卡高度；整张卡片可点击并直接进入对应 Key 的用量仪表盘，卡片内撤销/删除按钮阻止冒泡。
- 对话页改为单列全宽卡片列表，点击卡片在当前列表页打开详情模态框，不新增标签页；模态框内复用详情头部与消息时间线，时间线在模态框内滚动。深链 `/conversations/:id` 仍会打开同一模态框，关闭后返回列表。模态框右侧内嵌数据详情面板，默认展示当前对话属性，点击消息右上角的面板图标后切换为消息属性与原始 JSON；面板不再挂在全局 Inspector 上，因此不会被模态框遮挡。
- 时间顺序：`TimeOrderToggle` + `useTimeOrder` 提供全局时间正序/倒序偏好（localStorage 持久化），项目、对话、知识、模型运行、推理、工具调用、上下文快照与模型中心统一读取该偏好。
- 图表：总览（`/`）使用 `MemoryActivityChart` 展示真实知识/对话记录时间戳聚合的 7/14/30 天新增趋势；分析页（`/insights`）的 Token 使用、调用趋势、模型分布继续使用 ECharts，数据来自聚合 API。

## 9. 存储布局

数据根目录 `--data-dir`（Tauri 默认 `%LOCALAPPDATA%\AIMemoryData`）结构：

```text
database/         SQLite 数据库
attachments/      按 images/audio/video/documents 保存的原始附件
raw/              requests/responses/stream-events 原始 JSON 文件
exports/          backups（项目/对话/上下文导出通过系统“另存为”保存）
context/          预留给上下文导出（当前快照保存在数据库）
cache/
logs/core.log
observer/         观察者会话的文件快照、manifest、内容 blob 与 diff patch（按项目/会话/轮次组织）
service-token     (未显式传入 token 时自动生成)
```

- 附件的数据库记录保存元数据、MIME、大小、哈希/平台信息；消息只引用附件 ID。
- 导入的原始请求/响应文件路径记录在请求/响应表，便于排查。
- 备份使用 `VACUUM INTO` 生成数据库一致性副本；不包含附件二进制与 raw 文件，README/设置页明确说明。恢复前校验 SQLite 完整性和 AIMemory 必备表，先从运行中的 Core 创建当前数据库安全备份，再替换数据库并重启；失败的启动会回退到安全备份。

## 10. 可测试性与 QA

- Go 单元测试覆盖导入规范化（Chat/Responses/Anthropic/Custom Raw），集成测试通过真实 HTTP 服务器验证导入、搜索、上下文、API Key 授权、推理移除、MCP 工具列表与 `save_conversation` 创建/追加、追加批次撤回/单条删除/修改、FTS 更新、Provider 消息保护、模型代理的 Chat/Responses 非流式与 SSE 转发、逐请求上下文裁剪与思考强度映射、供应商/模型路由、usage/推理/stream_events 记录、调用方 API Key 元数据、每 Key 用量仪表盘、模型在线连接测试、消息/事件分页、模型代理记录保留（按字节与条数清理最旧记录内容、清理 raw 文件、旧记录大小回填、保留 API Key 调用次数与 Token 统计、全局 Dashboard Token 累计、保留策略接口与维护清理接口）、模型代理请求的附件不落盘且上游请求仍收到完整 data URL、旧版本代理附件清理、备份文件校验与删除、缓存/孤立文件清理与数据清除、局域网服务令牌/API Key/CORS 行为、目录列表、observer 每轮前后快照/文件 diff/显式动作/第三人称记录/忽略规则、MCP 使用要求、数据版本变更、撤销/永久删除已撤销 Key 与 OpenAPI。
- 浏览器 QA 使用真实 Core Service、SQLite 数据库与真实浏览器（Playwright Core + 本机 Edge/Chrome）。`desktop/scripts/qa-e2e.mjs` 自包含地测试主题、快捷键、总览无数据变更时不重复刷新、知识编辑深链与「分析」入口、项目/知识/对话导入、知识详情与编辑模态互斥显示、推理深链、全局搜索、上下文快照、API Key 创建/撤销/删除、图标文字对齐、导出另存为、数据版本自动刷新、自绘下拉框/日期时间选择器、卡片圆角、无原生 select/date 控件与主要路由，并在结束时通过 API 清理临时数据。
- Tauri 产物通过 `pnpm tauri build` 构建为 MSI；桌面 WebView 可以在 `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=9333` 下由 `qa-tauri.mjs` 检查。
- 前端 `pnpm typecheck` 为 `vue-tsc --noEmit`，构建使用 Vite/Rolldown。
- QA 数据目录 `.tmp/` 不在交付物中，也不作为应用内置示例数据。

## 11. 已知限制（与需求文档对照）

- 模型代理已实现 OpenAI Chat/Responses 兼容的同协议转发与 SSE 透传；无跨协议模型转换（Anthropic/Gemini）、请求重试/降级与对外部 Agent 的自动工具执行。
- 无模型工具执行器/人工审批、工具版本兼容矩阵的全自动执行。
- 无项目 JSON 导入还原；目前只有项目/对话导出。
- 无 PostgreSQL/pgvector、向量检索、远程同步、多用户、OAuth/OIDC、Tauri 代码签名。
- SSE 原始文本解析不支持；包含 `stream_events` 信封的导入支持。
- Profile 与模型没有持久绑定；能力验证没有真实网络测试，UI 明确标为离线配置检查。
- 一些需求规划中的高级视图（知识图谱、冲突解决 UI、Provider 调用测试台）未实现；对应功能所在页面会显示实际可做范围。
