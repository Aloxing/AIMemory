# 需求实现矩阵

状态说明：**● 已实现**、**◐ 部分实现**、**○ 未实现**、**— 不适用 / 流程规范**。

本矩阵按 `需求文档.md` 的二十章组织。实现边界与 README 的“当前范围”一致；凡是标为 ◐/○ 的内容都在产品 UI 中有明确提示，不做假成功。

## 总览

| 章节 | 状态 | 实现范围 | 主要缺口 |
|---|---|---|---|
| 第一章 产品定位与核心目标 | ◐ | 统一协议、跨模型对话记忆、项目上下文、知识沉淀、REST/MCP 与模型代理开放给其他 AI 的闭环已经形成 | 跨协议模型调用/代理、自动把多个模型接入执行尚未实现 |
| 第二章 整体技术架构 | ◐ | Tauri 2 + Vue 3 + Go + SQLite/FTS5 + 本地文件 + MCP；独立进程、首选固定端口（占用时回退随机端口）、令牌握手 | PostgreSQL、向量库、远程部署、多用户后端 |
| 第三章 模型供应商与模型目录设计 | ◐ | Provider / Model / Capabilities / Profiles 的 CRUD、按协议能力、参数、来源、模型审批状态字段；OS 凭据存储引用；模型详情支持最小真实请求的 API 连接测试 | 模型能力自动探测；Profile ↔ Model 持久绑定；供应商扩展参数执行 |
| 第四章 统一交互协议 Canonical Schema | ● | Role/Channel/Content Parts/Canonical Items/Messages/Runs/Requests/Responses/Reasoning/Tools/Usage/Stream Events 等数据模型与规范化 | 个别供应商特有 item/part 以 custom/raw 保留而非专门语义化 |
| 第五章 思考模式与非思考模式管理 | ● | 配置与返回值分离；mode/effort/budget/summary/visibility/configured；推理内容/摘要/不透明状态分离；Reasoning Inspector；能力矩阵；摘要警示 | 真实调用验证模型推理能力 |
| 第六章 统一模型 API 参数体系 | ◐ | 协议参数/能力/Profile 的可视化配置与模型详情离线检查；参数 schema 元数据；模型代理按同协议转发请求 | 将统一参数反向翻译为各 Provider 请求；跨协议参数转换 |
| 第七章 工具调用系统 | ◐ | Tool Definition（内置/自定义）、Tool Call、Tool Result、lifecycle logs、call_id 关联；Tool Calls 视图；按 Run 分组与并行提示；MCP 工具可执行 | 模型发起的本地 Tool Executor、人工审批、真实执行沙箱；工具版本约束检查的运行态执行 |
| 第八章 模型协议适配引擎 | ◐ | 6 类 Provider 导入规范化 + Custom Raw；自动识别；协议浏览器显示导入/转换/流式适配器状态 | 反向请求生成、流式 SSE 解析与增量规范化、实时流式写库 |
| 第九章 对话、模型调用与流式事件 | ◐ | Conversation/Run 分离、原始请求响应、stream_events 导入保存、事件序列、运行详情（事件分页）、Diff、Usage；同协议模型代理与 SSE 透传，自动记录请求/响应/usage/推理/stream_events；逐请求上下文估算上限与思考强度映射；对话消息按最新页加载并可补取更早消息；模型代理对话以 `origin=model_proxy` 与项目/普通对话分开显示，并记录调用方 API Key 名称与每个 Key 的累计 Token 用量 | 跨协议模型转换、错误重试/自动降级、取消运行 |
| 第十章 数据库设计 | ◐ | 核心表、索引、FTS5 trigram、迁移、WAL、软删除、Backup（另存为、删除、列表/文件恢复、AIMemory 备份校验、自动安全备份与失败回退）、设置页数据维护（缓存/孤立文件清理与 VACUUM、业务数据清除）；项目与 API Key 关联 | PostgreSQL / pgvector / 向量索引；完整请求体审计日志写入 |
| 第十一章 项目知识与上下文管理 | ◐ | 项目、知识版本与关系、来源对话、决策、任务、文档、上下文组装、预算、快照版本、对比、导出 | 自动冲突检测/合并建议 UI；图谱可视化；pgvector 召回 |
| 第十二章 开放 API 与 MCP | ◐ | 本地 REST `/api/v1`、OpenAPI 3.1（含 `/v1` 代理接口）、API Keys/scopes/项目授权/撤销/删除已撤销/过期/Token 用量统计、每 Key 用量仪表盘（调用类型/模型/时间区间）、访问日志、MCP `POST /mcp` 与 20 个工具（含 `save_conversation`、追加纠错与 observer 逐轮记录）、`initialize` 与信息页的通用使用要求、OpenAI 兼容 `/v1/models`、`/v1/chat/completions`、`/v1/responses` 同协议代理、可选逐请求上下文/思考强度控制 | 跨协议模型转换；SSE MCP session；MCP 保存原始 Provider payload/推理/usage |
| 第十三章 桌面应用 UI/UX 设计 | ● | 参考图式深色工作台（近黑画布、石墨面板、翠绿 Primary）、完整文字侧栏 + Quick Create/收件箱、总览指标卡/交互面积图/最近记忆表、默认深色主题、底部服务状态栏、多标签（单标签时隐藏）、右侧出处/Inspector、全局搜索、数据版本自动刷新、系统“另存为”导出、主要列表服务端分页与表格视口自适应、主题化数字分页、长消息/事件/上下文摘要按需加载、自研组件与可折叠 Inspector；无完整 UI 组件库 | 需求中的部分高级可视化（图谱、完整拖拽排序）不是当前重点 |
| 第十四章 桌面功能页面规划 | ◐ | 17 个主要页面/子视图：总览工作台（`/`）、记忆收件箱（`/inbox`）、分析（`/insights`）、项目、项目详情、模型、模型详情（含在线连接测试）、协议、对话（项目对话 / 模型代理分类）、Run、Run 详情、推理、工具、知识、上下文、API/MCP（含每 Key 用量仪表盘）、设置；主要列表/卡片提供时间正序/倒序切换与分页 | 部分规划页面的子视图/高级操作未实现，如知识图谱专属页、模型能力自动探测 |
| 第十五章 Vue 3 前端组件体系 | ● | Vue 3 + TS + Vite + Pinia + Vue Router + Axios + ECharts；自研基础、业务、布局、图表组件；SCSS 设计 token | 无组件库实现；组件级单元测试覆盖有限 |
| 第十六章 Go 后端目录结构 | ● | `cmd/`、`internal/{app,api,contextbuild,importer,mcp,redact,security,service,storage}`、嵌入迁移、SQLite | 无独立 repository 包的严格分层（service 中部分直接使用 sqlx）；多实例协调 |
| 第十七章 安全与权限管理 | ◐ | 默认 loopback、可选局域网访问（仅 API Key，服务令牌限制 loopback，局域网模式 CORS 允许任意 http(s) origin）、API Key 哈希、scope 与项目范围、推理移除、凭据存储引用、CSP、访问日志、响应缓冲 | 多用户、OAuth/OIDC、TLS、密钥轮换 UI、细粒度审计报表、数字签名 |
| 第十八章 开发阶段规划 | ◐ | 超出第一阶段：已完成标准化/知识/上下文/API/MCP；同协议模型代理与 SSE 已实现 | 跨协议模型转换、工具执行器、PostgreSQL、自动重试 |
| 第十九章 最终验收标准 | ◐ | 构建、导入、标准化、推理分离、工具保存、知识/上下文、REST/MCP、同协议模型代理与流式记录、权限、UI 可操作性均有真实运行验证 | 跨协议模型调用、工具自动执行、项目导入等验收项未完成 |
| 第二十章 AI 编程助手执行规范 | — | 开发过程不伪造检查、不编造测试结果；未实现能力显式标注在 UI、README 与文档中 | — |

## 子系统明细

### 统一协议与导入（●/◐）

- 已验证导入：
  - DeepSeek Chat：reasoning_content、tool_calls、tool role result、stream_events 数组；
  - Anthropic Messages：thinking、redacted_thinking、text、tool_use、usage；
  - OpenAI Responses：developer/user input、reasoning summary + encrypted_content、message、function_call、web_search_call；
  - OpenAI Chat 与 OpenAI Compatible 的通用结构；
  - 媒体 data URL/base64 写入附件（在服务层测试中验证）。
- 原始请求/响应与未知字段保存到数据库扩展字段与 `raw/` 文件。

### 推理（●）

- 请求侧：`ReasoningConfig` 的 enabled/mode/effort/budget/summary/visibility/configured/provider_state。
- 响应侧：`reasoning_records.kind`：provider_content / summary / opaque_state。
- 能力：模型目录按协议给出 reasoning / reasoning_effort 等状态；unknown 不会被显示为 supported。
- 客户端 Key 的安全：`internal/redact` 在响应缓冲层、模型代理 JSON/SSE 与 MCP 层递归处理。

### 工具（◐）

- 所有 Tool Call 保留 `call_id`、参数、结果与调用链。
- 对话消息中 tool_role 消息会被转换成 tool_result 并关联到先前的调用。
- `pending` 状态用于未得到结果的调用，不伪造成功。
- 目前没有“模型调用 → 本地工具执行”的闭环。

### 知识、上下文（◐）

- 知识状态与来源、版本、关系、项目归属；Deprecated 不会进入 Context Builder。
- 上下文预算为本地估算，不是 Provider tokenizer。
- 快照支持版本更新、来源与 Markdown 导出、客户端 Diff。
- 没有自动冲突检测与合并 UI；通过版本快照与 Diff 手工处理。

### API/MCP（◐）

- 所有 `/api/v1` 操作在 OpenAPI 文档中有 summary 与 scope 元数据。
- API Key 明文只出现一次；scope 与项目授权在服务端校验。
- 访问日志覆盖 HTTP 访问；不做请求体持久化审计。
- 追加对话的 REST 消息接口与 MCP `save_conversation` 都强制要求 `project_id`；追加已有对话时还会校验对话归属，避免跨项目写入。
- 追加纠错：`save_conversation` 返回 `append_id` 与 `message_ids`；MCP 与 REST 均支持按批次撤回、单条软删除、单条修改（保留修订），均校验项目归属；Provider 导入消息受保护，不能被纠错接口修改或删除。
- 观察者记录：每轮用户消息通过 `observer_begin_turn` / `observer_finish_turn` 保存前后快照与文件 diff，命令/测试/外部 API/git 通过 `observer_record_action` 显式留痕，并用 `observer_list_turns` 读取第三人称记录；快照与 blob 保存在 AIMemory 数据目录。
- 模型代理 API：`GET /v1/models`、`POST /v1/chat/completions`、`POST /v1/responses`；使用 API Key + `model:invoke`，按模型目录/供应商与同协议路由，支持 SSE、usage、推理与 stream_events 记录；支持 `X-AIMemory-Context-Length` 逐请求估算输入上限与完整轮次裁剪、`X-AIMemory-Reasoning-Effort` 到 Chat/Responses 官方推理参数的映射；`/v1/models` 返回上下文长度、输出上限与能力标记。代理记录带 `metadata.origin=model_proxy`，并记录调用方 `api_key_name` / `api_key_id` / `api_key_kind`；对话页可按该来源与项目/普通对话分类；`GET /api/v1/conversations?origin=model_proxy|standard` 支持筛选。客户端 API Key 不转发给上游，无 `reasoning:read` 的 Key 响应中移除推理内容；不实现跨协议转换。
- MCP 只暴露记忆工具（含 `save_conversation` 写入 canonical 文本对话）；不暴露模型调用代理，也不通过 MCP 导入原始 Provider payload/推理/usage。

### 前端页面（◐）

- 所有左侧导航路由均有真实页面，没有指向空白路由的导航项。
- 总览工作台、记忆收件箱、分析、项目、模型、对话、运行、推理、工具、知识、上下文、API/MCP、设置的主要交互都连接真实 API。
- 页面中的“离线检查/尚未实现”区域明确标注，不作为可触发的假操作。
- 键盘快捷键、主题切换、Inspector、标签、搜索跳转、导出、备份等均已具备。

### 构建与测试（●）

- `go test ./...`：Go 单元测试与集成测试。
- `pnpm typecheck`、`pnpm build`、`pnpm tauri build`：前端与桌面产物构建。
- 已实际产出 `AIMemory_1.0.0_x64_en-US.msi`（x64 MSI 安装包）以及可独立运行的桌面包；Tauri WebView 在真实启动后通过 CDP 验证了初始化、页面渲染与 `service_info` 握手。
- 浏览器 QA：自包含 `qa-e2e.mjs` 以真实服务、真实 SQLite、真实导入数据测试主题/快捷键、总览无重复刷新、记忆收件箱筛选/搜索/对话预览/出处/编辑深链、分析、项目、知识、对话导入、推理深链、全局搜索、上下文快照、API Key 与 14 个路由，并自动清理临时数据。
- 已知非阻断项：Windows 上 Go Core 使用纯 Go SQLite（modernc）而非 CGO；Tauri 构建需要 MSVC 工具链；未做代码签名，因此 SmartScreen 可能警告未签名安装包；NSIS 打包辅助组件可能被个别安全软件拦截，因此本项目默认打包目标为 MSI。

## 与第 19 章验收项的关系

第 19 章最终验收包含“模型调用网关与多模型流式切换”。本项目已实现 OpenAI / DeepSeek Chat 与 Responses 兼容的同协议代理和 SSE 实时转发，并通过本地模拟上游测试；跨协议转换、Anthropic/Gemini 调用、自动重试与真实 Provider 端到端验证仍属于后续阶段。其余可以本地/离线验证的验收项已实现并通过真实运行检查。对必须依赖真实 Provider 凭据与网络调用的验收，不把跳过当作通过。
