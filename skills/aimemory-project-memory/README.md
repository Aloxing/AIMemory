# AIMemory Project Memory — Agent Skill

这是一份标准 **Agent Skills** 目录包，入口为 [`SKILL.md`](SKILL.md)。它让其它 Agent 在对话开始时先通过 AIMemory MCP 读取项目记忆，在对话过程中使用项目知识/决策/任务，在会话结束时用 `save_conversation` 保存可见对话，并在产生持久成果时写回 AIMemory。它还可以在每轮用户消息中切换为第三人称观察者，记录文件快照、命令/测试/外部 API/git 操作和简洁的轮次总结，从而让不同 Agent、不同会话共享同一份项目记忆。

它遵循 Agent Skills 的目录形式：`SKILL.md` + `references/` + 可选资源；frontmatter 只使用标准字段（`name`、`description`、`compatibility`、`metadata`），目录名与 `name` 一致。Skill 本体是**指令与工作流**，不会自动启动服务，也不会替代 MCP 客户端配置。

## 它做什么 / 不做什么

**能做：**

- 在项目对话开始时调用 `list_projects` → `get_project_context`，先加载项目上下文再回答；
- 需要时读取历史对话、知识、决策、任务；
- 会话结束时用 `save_conversation` 把可见的用户/助手对话保存为项目内的 canonical 文本消息，并支持后续追加；追加时必须同时提供 `project_id` 与 `conversation_id`，且项目必须与对话归属一致；
- 追加写错时可用 `rollback_conversation_append` 按 `append_id` 撤回整批，`delete_conversation_message` 删除单条，`update_conversation_message` 修改单条；Provider 导入消息受保护；
- 每轮用户消息可切换为第三人称观察者：调用 `observer_begin_turn` / `observer_finish_turn` 保存前后工作区快照和简洁轮次记录，用 `observer_record_action` 显式记录命令、测试、外部 API 与 git 操作；
- 会话中/结束时用 `save_knowledge`、`append_development_log`、`update_project_task` 写回持久成果；
- 通过写回对话、知识、开发日志和任务状态，让下一个 Agent 继续同一项目。

**不做：**

- 不会自动配置其它 Agent 的 MCP 连接：需要先按下面步骤配置；
- 不会自动启动 AIMemory Core：需要 AIMemory 正在运行；
- `save_conversation` 只通过 MCP 保存 canonical 文本消息，不保存原始 Provider 请求/响应、推理记录、usage、流式事件或工具调用结构；完整原始数据仍需使用 AIMemory 现有导入功能；
- 不会读取或写回模型推理内容；外部 Key 不需要 `reasoning:read`。
- 观察者快照保存在 AIMemory 数据目录，不自动作为模型上下文发送；只快照工作区的普通文件，默认忽略依赖/构建缓存/`.env`/私钥等；

## 1. 前置条件：连接 AIMemory MCP

1. 启动 AIMemory 桌面应用（或固定端口运行 Go Core）。
2. 在 AIMemory **API 与 MCP → API Keys** 创建给其它 Agent 使用的 API Key：
   - 只读用途：`project:read`、`conversation:read`、`knowledge:read`、`context:generate`、`tool:read`；
   - 需要写回知识/任务：再增加 `project:write`、`knowledge:write`；
   - 需要在会话结束时保存对话：再增加 `conversation:write`；
   - 不勾选 `reasoning:read`；
   - 项目授权建议限定到实际项目，或使用独立 Key 区分不同 Agent。
3. 在目标 Agent 中配置 AIMemory MCP Server。支持 Streamable HTTP 的客户端示例：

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

- 端口以 AIMemory **API 与 MCP → MCP Server** 当前显示的为准。桌面端默认首选固定端口 8787（可在 API & MCP → MCP Server 修改，重启生效）；若该端口被占用会回退到随机端口并在页面提示。需要完全可控的长期服务时，仍可用固定 `--port` 启动独立 Core。
- 不同客户端的配置文件名和字段名不同，以客户端版本为准。只支持 stdio 的客户端可使用 `mcp-remote` 桥接。
- 本地地址是回环地址；云端网页版对话无法直接访问。请使用本地 MCP 客户端，或在真实远程部署后再接入。

配置资产模板：[assets/mcp-client-config.example.json](assets/mcp-client-config.example.json)。

## 2. 安装 Skill

将整个 `aimemory-project-memory/` 目录放到客户端支持的位置：

- **Claude Code**：常见位置为个人 `~/.claude/skills/aimemory-project-memory/` 或项目 `.claude/skills/aimemory-project-memory/`（以当前版本文档为准）。
- **支持 Agent Skills 的其它客户端**：使用其“导入 skill/上传 skill 包”功能，或复制到其 skills 目录。
- **不支持 skill 的 Agent**：把 `SKILL.md` 内容、或 `references/bootstrap-prompts.md` 中的“always-on instruction”粘贴到项目指令/系统指令中。仍然需要为该 Agent 配置 AIMemory MCP。

本目录也可以整体压缩后分发；入口始终是 `SKILL.md`。

## 3. 让它在其它 Agent 对话开始前生效

Skill 由 Agent 加载，标准本身不提供“会话开始前自动运行”的后台钩子。要让它尽量在第一时间生效，推荐做两件事：

1. 安装 skill；
2. 在该 Agent 的项目指令/全局指令中加入 [bootstrap-prompts.md](references/bootstrap-prompts.md) 里的 **always-on instruction**（可填写默认项目名称或 ID），或每次新对话首条消息发送其中的 bootstrap prompt。

没有 always-on 指令时，Agent 只有在判断“与 AIMemory 项目记忆相关”时才可能自动加载这个 skill。需要强制每次会话读取数据的场景，请显式把启动提示词加入客户端指令。

## 4. 使用示例

第一次连接时可以这样验证：

```text
请调用 AIMemory 的 list_projects，列出当前可访问的项目。
```

然后在新对话中这样使用：

```text
请先用 AIMemory 找到项目「星海纪元 · 游戏服务器」，调用 get_project_context，再根据返回的决策、约束和历史对话回答我的问题。
```

保存成果：

```text
请把这次已经确认的结论用 save_knowledge 写入该项目（category: decision，status: active），并告诉我返回的 knowledge ID。
```

保存会话与交接：

```text
请在结束前用 save_conversation 把这次对话的可见 user/assistant 消息保存到项目「...」；如果本次会话已经保存过，请同时传入 project_id 与该对话的 conversation_id，只追加新消息。随后用 append_development_log 写入交接摘要，并用 update_project_task 更新相关任务。
```

`save_conversation` 的返回包含 `conversation.id`、`saved_message_count`、`appended`、`append_id` 与 `message_ids`；保存后应复用该 `conversation.id` 追加，避免重复写入整段对话。追加时每次都要同时传 `project_id` 与该 `conversation.id`，且 `project_id` 必须是该对话所属项目；缺失或不一致会被 MCP 服务拒绝。请保留 `append_id` 与 `message_ids`：追加写错时用 `rollback_conversation_append` 撤回整批，或用 `delete_conversation_message` / `update_conversation_message` 处理单条；这些操作同样需要 `project_id` 与 `conversation_id`，且不能修改 Provider 导入的消息。

更多中文/英文提示词见 [references/bootstrap-prompts.md](references/bootstrap-prompts.md)。

### 每轮观察者记录

当项目有本机工作区并且客户端允许文件访问时，当前 AI 在每轮用户消息中执行：

1. 开始时调用 `observer_begin_turn`，提供 `project_id`、`workspace_path`、用户消息；后续轮次复用返回的 `session_id`。
2. 执行命令、测试、外部 API 或 git 操作后调用 `observer_record_action`，写入 `kind`、简短 `summary` 和证据字段。
3. 最终答复前调用 `observer_finish_turn`，传入即将发给用户的答复、第三人称短总结、验证与未完成事项。
4. 文件修改由开始/结束快照自动比对；`observer_list_turns` 可读取历史轮次记录。

观察者记录与普通对话分开存储；不要把大段代码、完整 diff 或密钥写进总结。`observer_*` 写工具需要 `conversation:write`，读取需要 `conversation:read`。

## 5. 文件说明

| 文件 | 用途 |
|---|---|
| [`SKILL.md`](SKILL.md) | 标准 skill 入口：会话开始读取、过程使用、写回与安全规则 |
| [`references/mcp-tools.md`](references/mcp-tools.md) | 20 个 MCP 工具的参数、scope、合法值、限制与结果形态 |
| [`references/bootstrap-prompts.md`](references/bootstrap-prompts.md) | 中英文启动提示词、只用只读、交接与保存模板 |
| [`assets/mcp-client-config.example.json`](assets/mcp-client-config.example.json) | 客户端 MCP 配置模板（需要替换 URL/API Key） |
| `README.md` | 本安装与限制说明 |

## 6. 版本与边界

- 针对 AIMemory **v1.1.0** 的 20 个 MCP 工具；端口和 API Key 由用户配置。Skill 自身版本为 `1.3.0`（支持 `save_conversation`、追加纠错与逐轮观察者记录，桌面固定端口说明）。
- `save_conversation` 保存的是带 `project_id` 的项目对话；新建后可传 `conversation_id` 追加。**追加时 `project_id` 与 `conversation_id` 必须同时提供，且 `project_id` 必须等于对话所属项目。** 结果返回 `append_id` 与 `message_ids`；可用 `rollback_conversation_append` 整批撤回、`delete_conversation_message` 删除单条、`update_conversation_message` 修改单条（修改会把上一版本保留在 `metadata.revisions`）。该工具只写 canonical 文本消息，使用 `source_provider=source_protocol=mcp` 标记来源，不会保存原始 Provider payload、推理、usage、流式事件或工具调用结构；Provider 导入的消息不能通过这些纠错工具修改或删除。
- `save_knowledge` 通过 MCP 创建新节点，不提供更新已有节点的 MCP 工具。写入前先搜索避免重复；修改已有知识请在 AIMemory 桌面 UI 中完成。
- 完整原始对话（含 Provider 原始请求/响应、推理、usage 等）仍使用 AIMemory 现有导入功能保存；`save_conversation` 不等同于原始数据导入。
- API Key 在客户端配置中是明文，请限制文件权限；泄露时在 AIMemory 中撤销。不要把本地 `service-token` 交给其它 Agent。
