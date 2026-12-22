# 将 AIMemory 接入其它 AI 客户端（MCP）

AIMemory 本身就是一个 **MCP Server**，不需要再给 AIMemory “装一个 MCP”。
所谓“安装 MCP”，实际是在 Claude Desktop、Cursor、Claude Code、VS Code 等支持 MCP 的客户端里，把 AIMemory 的本地 MCP 地址和 API Key 添加为一项服务。

前提：**AIMemory Core Service 正在运行**。MCP 和 REST 共用同一个 Core：

- 桌面应用运行时，Core 由桌面进程自动启动；关闭桌面应用，MCP 也会停止。
- 也可以单独运行 `aimemory.exe` 作为固定端口的本地服务，详见第 5 节。

> **使用要求：任何对话都必须调用 AIMemory MCP。** 开始前先调用 `list_projects` / `get_project_context` 读取项目记忆，结束时写回结论与任务，并调用 `save_conversation` 保存可见对话；追加已有对话时必须同时提供 `project_id` 与 `conversation_id`，且项目必须与对话归属一致。追加写错时使用 `rollback_conversation_append` / `delete_conversation_message` / `update_conversation_message` 纠错，三者同样必须带 `project_id` 与 `conversation_id`。项目工作区还可以按轮次启用 observer 观察记录（begin/record/finish），快照保存在 AIMemory 数据目录。桌面端 **API 与 MCP → MCP Server** 会显示同一份要求，MCP `initialize` 响应也会返回 `instructions`。MCP 协议只提供指令，不会强制客户端执行；请同时把这条要求写入客户端的全局或项目级 Agent 指令。

## 1. 先确认你的 AI 客户端能不能用

MCP 有三种常见客户端形态：

| 客户端形态 | 能否接 AIMemory | 做法 |
|---|---|---|
| 支持 Streamable HTTP 的桌面/IDE/CLI 客户端 | 可以 | 填 `http://127.0.0.1:<port>/mcp` 和 Authorization header |
| 同一局域网中的另一台电脑/客户端 | 可以（需开启局域网访问） | 在 设置 → API Server 打开“允许局域网访问”，使用 `http://<局域网 IP>:<port>/mcp` 和 API Key；服务令牌仅限本机 |
| 只支持本地 stdio 的客户端（部分 Claude Desktop 版本等） | 可以 | 用一个 `npx mcp-remote ...` 的 stdio 桥接配置 |
| 只有网页版、运行在云端的对话（如网页版 ChatGPT、DeepSeek 网页、Gemini 网页） | 通常不行 | 它们访问不到你电脑上的 `127.0.0.1`。本版本也没有公网托管/远程部署能力 |

可以在 Cursor、VS Code、Claude Code、Claude Desktop、Cherry Studio、Chatbox 等本机 MCP 客户端中使用 DeepSeek、Claude、GPT 等模型；只要是支持 MCP 的客户端即可。

## 2. 在 AIMemory 中创建 API Key

1. 打开 AIMemory 桌面应用。
2. 左侧打开 **API 与 MCP**。
3. 在 **API Keys** 标签点击 **创建 API Key**。
4. 填写名称，例如 `Claude Desktop`、`Cursor`、`VS Code`。
5. 选择 scopes：

   **只读记忆（推荐先这样试）：**
   `project:read`、`conversation:read`、`knowledge:read`、`context:generate`、`tool:read`

   **需要 AI 写回知识/任务时再增加：**
   `project:write`、`knowledge:write`

   **需要 AI 在会话结束时保存可见对话时再增加：**
   `conversation:write`

   界面默认会勾选这一组可读写 scopes（含 `conversation:write`）。通常**不要勾选** `reasoning:read`，外部 AI 不需要模型的推理内容。
6. 项目授权：
   - 勾选某个项目：这份 Key 只能访问该项目；
   - 全部不选：允许访问全部项目；
   - 建议按客户端用途拆分 Key，不要把所有客户端都用一把全权限 Key。
7. 可选填过期时间。
8. 创建后会显示一次完整 Key（`amk_` 开头）。立即复制保存；关闭后无法再次查看，只能重新创建。
9. 不需要把 AIMemory 的本地 `service-token` 交给任何 AI 客户端；那只是桌面端访问 Core 的内部令牌。

## 3. 在 AIMemory 中找到 MCP 地址

在 **API 与 MCP → MCP Server** 页面可以看到：

- Endpoint，例如 `http://127.0.0.1:8787/mcp`
- Transport：Streamable HTTP（无状态，POST JSON-RPC 2.0）
- Protocol version
- 可直接复制的客户端配置 JSON 和 20 个工具

桌面应用默认优先使用固定端口 **8787**（可在 **API 与 MCP → MCP Server** 的“桌面固定端口”修改，保存后重启 AIMemory 生效）。如果该端口被占用，本次会临时回退到随机空闲端口，并在同一页面显示警告。客户端配置建议使用你保存的固定端口；看到回退提示时，请更换端口或关闭占用该端口的程序后重启。

AIMemory 的 MCP 只有 `POST /mcp` 这一种入口，不提供旧版的 `/sse` 独立入口。

## 4. 配置 AI 客户端

### 4.1 支持 Streamable HTTP 的客户端

把下面 JSON 加到客户端的 MCP 配置中（具体文件名/字段名以客户端版本为准）：

```json
{
  "mcpServers": {
    "aimemory": {
      "type": "http",
      "url": "http://127.0.0.1:8787/mcp",
      "headers": {
        "Authorization": "Bearer amk_替换成你的APIKey"
      }
    }
  }
}
```

- 把 `8787` 换成 AIMemory 当前显示的端口。
- 使用 `Authorization: Bearer amk_...`，不要把 Key 拼在 URL 里。
- 如果客户端使用 `X-API-Key` 自定义 header，也可以填 `X-API-Key: amk_...`。

常见配置文件位置：

| 客户端 | 配置位置 | 备注 |
|---|---|---|
| VS Code（Copilot MCP） | 工作区 `.vscode/mcp.json` | 根对象是 `servers`，不是 `mcpServers`；通常需写 `"type": "http"` |
| Cursor | 项目 `.cursor/mcp.json` 或用户目录 `.cursor/mcp.json` | 表单字段在不同版本可能略有差异，可直接粘贴上面的 `mcpServers` 结构 |
| Claude Code | 项目 `.mcp.json`，或用 `claude mcp add` 命令 | 远程 MCP 用 `"type": "http"` + `"url"` + `"headers"` |
| Cherry Studio / Chatbox 等 | 设置中的 MCP 服务器页面 | 选择 HTTP / Streamable HTTP，填 URL 和 Authorization header |

> 字段名以客户端当前版本为准。AIMemory 的 **API 与 MCP → MCP Server** 页面提供当前端口的配置 JSON，适合直接复制到客户端的对应结构里。

### 4.2 只支持 stdio 的客户端

部分 Claude Desktop 等客户端只接受 `command + args` 的 stdio 配置。这时使用社区桥接工具 `mcp-remote`，它会在本机启动一个 stdio MCP 进程并转发到 AIMemory 的 HTTP MCP 地址。需要本机有 Node.js/npx。

Claude Desktop 常见配置位置：`%APPDATA%\Claude\claude_desktop_config.json`

```json
{
  "mcpServers": {
    "aimemory": {
      "command": "npx",
      "args": [
        "-y",
        "mcp-remote",
        "http://127.0.0.1:8787/mcp",
        "--header",
        "Authorization: Bearer amk_替换成你的APIKey"
      ]
    }
  }
}
```

保存后完全退出并重新启动客户端。

Windows 上某些客户端在调用 `npx` 时会错误处理带空格的参数。如果上面的 header 参数无法生效，可以按 `mcp-remote` 文档改用环境变量写法，把带空格的 `Bearer amk_...` 放进 env：

```json
{
  "mcpServers": {
    "aimemory": {
      "command": "npx",
      "args": [
        "-y",
        "mcp-remote",
        "http://127.0.0.1:8787/mcp",
        "--header",
        "Authorization:${AIMEMORY_AUTH}"
      ],
      "env": {
        "AIMEMORY_AUTH": "Bearer amk_替换成你的APIKey"
      }
    }
  }
}
```

`mcp-remote` 的用法和 Windows 参数问题可参考其官方包文档：[mcp-remote on npm](https://www.npmjs.com/package/mcp-remote)。

### 4.3 客户端内开启工具

配置后启动一个新的对话，确认：

- `aimemory` MCP Server 状态为已连接；
- 工具列表中出现以下 20 个工具；
- 客户端询问“是否允许调用工具”时，允许需要的工具（只使用记忆读取时不必放开写回工具）。

如果客户端支持“项目级 MCP”，也可以只在当前项目启用；如果是全局配置，则所有对话都能看到 AIMemory。不同客户端的启用方式不同，请以客户端界面为准。

## 5. 固定端口与长期运行

桌面端默认优先使用固定端口 **8787**，并可在桌面 UI 中修改：

- 打开 **API 与 MCP → MCP Server → 桌面固定端口**；
- 输入 1024–65535 之间的端口并保存；
- 重启 AIMemory 后生效；
- 首选端口保存在 `<data-dir>/desktop-preferences.json`（默认 `%LOCALAPPDATA%\AIMemoryData\desktop-preferences.json`）；
- 若启动时该端口被占用或绑定失败，Core 会自动回退到随机空闲端口，并在同一页面显示警告；此时浏览器/客户端配置中的端口需要以当前 Endpoint 为准。

如果希望以独立进程长期运行、不依赖桌面 UI，仍可以单独运行 Core 并用 `--port` 固定端口：

```powershell
# 使用便携版目录中的 Core 示例
cd <解压目录>\AIMemory-1.1.0-win-x64
.\binaries\aimemory.exe --data-dir "$env:LOCALAPPDATA\AIMemoryData" --port 8787
```

使用源码时：

```powershell
cd F:\llm-memory-store\core
.\bin\aimemory.exe --data-dir "$env:LOCALAPPDATA\AIMemoryData" --port 8787
```

然后所有客户端都使用 `http://127.0.0.1:8787/mcp`。

注意：

- 这是前台进程，终端关闭或进程被杀后 MCP 就停止。当前版本**没有** Windows 服务、开机自启、托盘常驻或后台一键启动；需要长期运行可自行用任务计划程序/启动快捷方式启动它。
- 该数据目录也是桌面端的默认数据目录。当前版本桌面端和独立 Core 之间没有“连接到已有 Core”的模式；桌面端会尝试自己的固定端口（默认 8787）。如果独立 Core 已占用该端口，桌面端会回退到随机端口并显示警告。**不建议两个 Core 同时长期写同一个数据目录**；需要桌面 UI 管理时，请先停掉独立 Core。
- 如需局域网客户端访问，请在 **设置 → API Server** 打开“允许局域网访问”，Core 会监听 `0.0.0.0` 并重启。局域网请求必须带 API Key；服务令牌只接受 loopback 请求。当前版本仍没有公网部署、TLS 和多用户隔离，建议仅在可信局域网使用并妥善保护 API Key。
- API Key 在客户端配置里是明文。请限制文件权限，泄露时在 AIMemory 中立即撤销并重新创建；不再需要的已撤销 Key 可在 API Keys 卡片中删除。

## 6. 验证连接

最简单的方式：在配置好的 AI 客户端新对话中要求它列出项目，例如：

> 请调用 AIMemory 的 `list_projects`，列出当前可访问的项目。

如果工具调用成功，再把检索上下文接到真实任务中：

> 请先用 AIMemory 的 `list_projects` 找到「星海纪元 · 游戏服务器」，调用 `get_project_context` 获取当前上下文，再基于返回的决策、约束和相关对话回答我的问题。

也可以直接在本机用 PowerShell 检查一次 MCP：

```powershell
$key = "amk_替换成你的APIKey"
$uri = "http://127.0.0.1:8787/mcp"
$headers = @{ Authorization = "Bearer $key" }

$init = @{
  jsonrpc = "2.0"; id = 1; method = "initialize"
  params = @{
    protocolVersion = "2025-03-26"
    capabilities = @{}
    clientInfo = @{ name = "powershell-test"; version = "1.0" }
  }
} | ConvertTo-Json -Depth 6

Invoke-RestMethod -Method Post -Uri $uri -Headers $headers -ContentType "application/json" -Body $init |
  ConvertTo-Json -Depth 6

$list = @{ jsonrpc = "2.0"; id = 2; method = "tools/list"; params = @{} } | ConvertTo-Json -Depth 4
(Invoke-RestMethod -Method Post -Uri $uri -Headers $headers -ContentType "application/json" -Body $list).result.tools.name
```

本服务无状态，不需要保留 HTTP session；每次请求都带同一个 Authorization header 即可。

## 7. 可用工具与使用方式

| 工具 | 作用 | 需要的 scope |
|---|---|---|
| `list_projects` | 列出当前 Key 可访问的项目 | `project:read` |
| `get_project` | 获取项目与概览 | `project:read` |
| `get_project_context` | 按任务组装项目上下文 | `context:generate` |
| `get_project_decisions` | 获取项目决策 | `project:read` |
| `get_project_tasks` | 获取项目任务 | `project:read` |
| `search_conversations` | 搜索历史对话 | `conversation:read` |
| `get_conversation` | 读取某条对话的消息与工具调用 | `conversation:read` |
| `search_knowledge` | 搜索项目知识 | `knowledge:read` |
| `get_knowledge` | 读取知识节点及版本 | `knowledge:read` |
| `save_knowledge` | 把结论写回项目知识 | `knowledge:write` |
| `update_project_task` | 更新任务状态与说明 | `project:write` |
| `append_development_log` | 追加开发过程记录 | `knowledge:write` |
| `save_conversation` | 保存外部 Agent 的可见文本对话，或向已有对话追加消息（追加时必须同时提供 `project_id` 和 `conversation_id`，且项目一致） | `conversation:write` |
| `update_conversation_message` | 修改一条 Agent/手动追加的消息（role/channel/纯文本 content；Provider 导入消息受保护） | `conversation:write` |
| `delete_conversation_message` | 删除一条 Agent/手动追加的消息（Provider 导入消息受保护） | `conversation:write` |
| `rollback_conversation_append` | 按 `append_id` 撤回一次 `save_conversation` 追加批次 | `conversation:write` |
| `observer_begin_turn` | 开始本轮观察：记录用户消息并保存工作区开始快照 | `conversation:write` |
| `observer_record_action` | 显式记录命令、测试、外部 API、git 等无法由文件 diff 证明的操作 | `conversation:write` |
| `observer_finish_turn` | 结束本轮观察：保存结束快照、文件 diff 与第三人称摘要 | `conversation:write` |
| `observer_list_turns` | 读取项目的观察者轮次记录 | `conversation:read` |

MCP 永远不返回模型的推理内容；`get_conversation` 对没有 `reasoning:read` 的 Key 也不会返回推理部分。

`save_conversation` 可传 `project_id`、`title`、`model`、`messages` 创建对话，也可传 `conversation_id` 向已有对话追加。**追加时 `project_id` 与 `conversation_id` 都必须提供，且 `project_id` 必须等于对话所属项目；否则工具会返回错误，不会写入。** 结果会返回 `append_id` 与 `message_ids`。它只写 canonical 文本消息，不保存原始 Provider payload、推理、usage、流式事件或工具调用结构；这些应使用 AIMemory 的原始数据导入流程。

### 追加写错后的撤回、删除与修改

- **撤回整批追加**：用保存时返回的 `append_id` 调用 `rollback_conversation_append({project_id, conversation_id, append_id})`。它只删除该批次仍存在的消息，不会影响同项目其他批次或其他 Agent 的追加。再次调用会返回 `deleted_message_count=0`（幂等）。
- **删除单条**：`delete_conversation_message({project_id, conversation_id, message_id})`。消息为软删除，列表/搜索隐藏，原始记录保留以便审计。
- **修改单条**：`update_conversation_message({project_id, conversation_id, message_id, role?, channel?, content?})`，至少提供 role/channel/content 之一。`content` 仅支持纯文本追加消息，修改后在 `metadata.revisions` 保留上一版本；FTS 会同步更新。
- **Provider 导入保护**：导入的 Provider 消息（`run_id` 非空）不能用这三个工具修改或删除，防止误改原始导入；如需纠正原始导入，应重新导入或按对话管理流程处理。
- **权限与项目**：三个工具都需要 `conversation:write` scope，并必须提供与对话归属一致的 `project_id` 和正确的 `conversation_id`。

### 逐轮观察者记录（observer）

当前 AI 在每轮用户消息中切换为第三人称观察者角色，并把该轮记录到 AIMemory：

1. 用户消息开始、执行任何操作之前：调用 `observer_begin_turn({project_id, workspace_path, user_message, session_id?, conversation_id?})`。`workspace_path` 是本机项目工作区目录；首次开始需要提供，后续轮次复用返回的 `session_id`。AIMemory 在数据目录保存开始快照。
2. 执行命令、测试、外部 API、git 操作后：调用 `observer_record_action({project_id, turn_id, kind, summary, ...})`。`kind` 可为 `command`、`test`、`api`、`git`、`other`；`summary` 说明动作及结果，`command`/`target`/`result`/`evidence`/`metadata` 携带证据。文件修改无需手动记录，由结束快照自动比对。
3. 准备把最终答复发给用户前：调用 `observer_finish_turn({project_id, turn_id, assistant_answer, summary, verification?, limitations?})`。AIMemory 保存结束快照、自动计算文件变化与 diff，并写入第三人称简洁记录；不要把完整代码、完整 diff 或大段日志放进 summary。
4. 后续 Agent 需要读取时调用 `observer_list_turns({project_id, session_id?, conversation_id?, limit?})`。

每轮记录包含：用户消息、助手答复、第三人称 summary、显式操作列表、文件变化摘要（路径/状态/行数统计/是否可 diff），以及前后快照 ID。快照文件存放在 AIMemory 数据目录 `observer/` 下，按 project/session/turn 组织，内容 blob 按 SHA-256 去重。默认忽略 `.git`、`node_modules`、常见构建/缓存目录、`.env`、私钥等；只有同目录中的普通文件会被快照。单个文件不超过 8 MiB 时保存内容；更大的文件只在 manifest 中保留路径、大小和哈希。文本行 diff 只在变更文件合计不超过 2 MiB 时生成；其它情况仍保留哈希/大小和变更状态。工作区路径由调用方提供，因此只应向可信的 Agent 发放带 `conversation:write` 的 Key。`exports/backups` 下的 `.db` 备份只包含 SQLite 数据，不包含 `observer/`、附件或原始 Provider 文件；需要完整备份时请一并备份 AIMemory 数据目录。

边界说明：文件变化是可自动验证的证据；命令、测试、外部 API、git 操作是主 AI 自述的证据，必须逐条调用 `observer_record_action` 才能进入记录。观察记录不修改 Provider 导入消息，也不会自动把整段对话或代码塞入项目上下文。

### 让“其它 AI 对话”真正接上记忆

- 其它 AI 的普通聊天**不会自动**导入 AIMemory，MCP 也不能强制客户端自动发起工具调用。AIMemory 的要求是**任何对话都必须调用此 MCP**：开始前用 `list_projects` / `get_project_context` 读取记忆，结束时用 `save_conversation` 保存可见对话，并用 `save_knowledge`、`append_development_log`、`update_project_task` 写回持久成果。除非用户明确要求不使用记忆或只读，否则每个对话都应执行这一流程。
- 可以在客户端给这个项目配置一段自定义指令（或写入客户端的全局 Agent 指令），例如：
  > 任何对话开始前，先调用 AIMemory MCP 的 `list_projects` 找到对应项目，调用 `get_project_context` 获取决策、约束、相关知识和历史对话；结束时用 `save_conversation` 保存可见对话，用 `save_knowledge` 写回结论。追加已有对话时同时传 `project_id` 与该对话的 `conversation_id`，项目必须一致。除非我明确要求不使用 AIMemory，否则每个对话都必须执行这一流程。
- 跨客户端共享的关键是：它们都使用同一个 AIMemory 项目、同一批 API Key 可以访问的数据。不同 AI 的模型 API Key 仍由各自的客户端管理，AIMemory 不保存或转发它们的模型请求。
- MCP 工具返回的是项目知识、历史交互与上下文的检索结果，不是模型推理过程。

### 现成的 Agent Skill（推荐给其它 Agent 使用）

仓库内提供一个标准 Agent Skills 目录包：[`skills/aimemory-project-memory/`](../skills/aimemory-project-memory/README.md)（当前 skill 版本 1.3.0；追加对话时强制校验 `project_id` 与 `conversation_id` 的项目归属，支持追加纠错与逐轮观察者记录）。

- 安装说明、MCP 连接模板与边界：[skills/aimemory-project-memory/README.md](../skills/aimemory-project-memory/README.md)
- 入口文件：[SKILL.md](../skills/aimemory-project-memory/SKILL.md)
- 会话开始时先调用 `list_projects` / `get_project_context`，工作中按需检索历史对话、知识、决策与任务，结束时用 `save_conversation` 保存可见文本对话（追加时同时提供 `project_id` 与 `conversation_id`，且项目必须一致），并用 `save_knowledge`、`append_development_log`、`update_project_task` 写回。
- 在客户端加入 [bootstrap-prompts.md](../skills/aimemory-project-memory/references/bootstrap-prompts.md) 中的 always-on 指令，可以让其它 Agent 在对话开始时主动加载该 skill。
- 该 skill 的完整对话持久化是 canonical 文本消息；不包含原始 Provider payload、推理、usage、流式事件或工具调用结构，这些仍通过 AIMemory 的原始数据导入功能保存。

## 8. 当前版本的 MCP 边界

- 支持 `initialize`、`ping`、`tools/list`、`tools/call`（POST `/mcp`，无状态 Streamable HTTP）。
- 不提供旧式 SSE endpoint、MCP session 续传和资源/提示模板。
- 不提供公网服务、远程 TLS、OAuth、多用户隔离。
- MCP 本身不提供模型调用代理工具；外部 AI 仍使用自己的模型，把 AIMemory 当作记忆/上下文工具服务器。模型代理是独立的 `/v1` API，不属于 MCP 工具面。
- `save_conversation` 只写外部 Agent 提供的文本消息；不解析或导入原始 Provider 请求/响应、推理、usage、流式事件与工具调用结构。
- 不提供自动后台常驻/Windows 服务安装。

这与 README 的“当前范围与已知边界”一致：已经实现的是可被外部 AI 读取与写回的项目记忆 MCP；模型代理是独立的 `/v1` 同协议转发 API；跨协议转换、自动工具执行器等能力仍在后续范围。
