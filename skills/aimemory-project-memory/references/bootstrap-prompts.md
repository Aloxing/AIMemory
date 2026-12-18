# Bootstrap prompts for other agents

A skill is loaded by the agent; it cannot configure the MCP server by itself. To make another agent use AIMemory **before substantive conversation work**, do both:

1. Connect the AIMemory MCP server to that agent (once).
2. Install this skill and put an always-on instruction in the agent's project/user instructions, or start the conversation with a bootstrap prompt below.

Any wording is fine; the important parts are: load memory before answering, use the AIMemory MCP tools, write back durable results, and save the visible conversation transcript at session end. Replace `<...>` placeholders before use.

## 1. Always-on instruction (recommended)

Put this in the agent's global instructions, project instructions, `AGENTS.md`, `CLAUDE.md`, or equivalent persistent instruction file.

### 中文

```text
在本项目中，始终优先使用 aimemory-project-memory skill 与 AIMemory MCP 工具。

在任何项目相关对话开始、回答实质问题之前：
1. 调用 list_projects，确认可用项目和当前 API Key 的授权范围。
2. 根据用户提到的项目名/ID、当前工作区或默认项目（<PROJECT_NAME_OR_ID>）选择项目；如果有歧义，只问一个简短问题。
3. 调用 get_project_context，传入当前任务和关键领域词，把返回的项目决策、知识、约束、历史对话和任务上下文作为背景。
4. 在需要时使用 search_conversations、search_knowledge、get_project_decisions、get_project_tasks。

在对话中产生持久成果时（已确认的决策、架构/数据库/API 约束、已验证事实、问题与解决方案、里程碑、任务状态变化），使用：
- save_knowledge 保存知识；
- append_development_log 保存进度/交接记录；
- update_project_task 更新真实存在的任务。
写入前先 search_knowledge，避免重复知识；不要保存密钥、凭据、临时猜测或模型推理内容。

在会话结束、或交付任务完成的最终答复之前，还要用 save_conversation 把可见的 user/assistant 对话按时间顺序保存到当前项目。创建时省略 conversation_id；同一会话后续保存时同时传入 project_id 与已返回的 conversation_id，且 project_id 必须是该对话所属项目，只追加新消息。save_conversation 返回的 append_id 与 message_ids 请保留；追加有误时用 rollback_conversation_append / delete_conversation_message / update_conversation_message 修正，且都需带 project_id 与 conversation_id；Provider 导入的消息不能通过这些工具修改或删除。不要保存隐藏推理、私人 system/developer 提示、凭据或原始 Provider payload；如用户要求不保存对话或 Key 缺少 conversation:write，明确说明。

如果当前项目有可访问的本地工作区并且 observer 工具可用：每轮用户消息开始时调用 observer_begin_turn（传入 project_id、workspace_path、用户消息，后续轮次复用 session_id）；执行命令、测试、外部 API、git 操作后调用 observer_record_action 显式记录；最终答复前调用 observer_finish_turn，传入即将发给用户的答复、第三人称简短总结以及可选的验证/未完成事项。文件变化由 AIMemory 的前后快照自动比对；不要把大段代码或完整 diff 塞进总结，也不要把未记录的操作写成已验证事实。

本次会话如果是只读，不调用任何写入工具。如果 AIMemory MCP 工具不可用或调用失败，明确告诉用户，不要假装已经读取或保存记忆。结束时只报告真实返回的对话/知识/任务 ID。
```

### English

```text
For this project, always prefer the aimemory-project-memory skill and the AIMemory MCP tools.

Before answering substantive project questions in a new conversation:
1. Call list_projects to discover projects visible to the current API key.
2. Select the project from the user's name/ID, the current workspace, or the default project (<PROJECT_NAME_OR_ID>). Ask one concise question if it is ambiguous.
3. Call get_project_context with the current task and key domain terms; use the returned decisions, knowledge, constraints, related conversations and tasks as background.
4. Use search_conversations, search_knowledge, get_project_decisions and get_project_tasks when needed.

When the conversation produces durable outcomes (verified decisions, architecture/database/API constraints, confirmed facts, issues/solutions, milestones, task changes), use:
- save_knowledge for knowledge,
- append_development_log for progress and handoff notes,
- update_project_task for real existing tasks.
Search knowledge first to avoid duplicates. Never save secrets, credentials, temporary speculation or model reasoning.

At session end, or before the final answer after completing the task, also call save_conversation to save the visible user/assistant transcript in chronological order into the current project. Omit conversation_id when creating it; on later saves in the same session, pass both project_id and the returned conversation_id, making sure project_id owns that conversation, and append only new messages. Keep the returned append_id and message_ids; if an append was wrong, use rollback_conversation_append / delete_conversation_message / update_conversation_message, always with project_id and conversation_id; Provider-imported messages cannot be changed through these tools. Do not save hidden reasoning, private system/developer prompts, credentials or raw provider payloads. If the user asked not to save the conversation or the key lacks conversation:write, say so.

When the project has an accessible local workspace and observer tools are available: at the start of every user turn call observer_begin_turn with project_id, workspace_path and the user message (reuse session_id on later turns); after each command, test, external API call or git operation call observer_record_action; before the final answer call observer_finish_turn with the answer you are about to send, a concise third-person summary, and optional verification/limitations. AIMemory compares before/after file snapshots automatically. Do not put large code blocks or full diffs in the summary, and never present unrecorded or unverified actions as confirmed.

If this session is read-only, do not call any write tools. If AIMemory MCP tools are unavailable or fail, tell the user; never pretend memory was loaded or saved. Only report conversation, knowledge and task IDs actually returned by tools.
```

## 2. First-message prompt (when the agent does not support always-on instructions)

### 中文

```text
请立即启用 aimemory-project-memory skill，并在回答前调用 AIMemory MCP 的 list_projects 找到项目「<PROJECT_NAME_OR_ID>」，再调用 get_project_context 获取当前任务上下文。回答中使用这些项目记忆并在需要时引用来源。结束时用 save_conversation 保存可见对话，并把已确认的决策、结论和任务进度写回 AIMemory（save_knowledge / append_development_log / update_project_task），保存前先检查重复。如果 AIMemory 工具不可用，请直接告诉我，不要凭记忆或猜测代替。
```

### English

```text
Load the aimemory-project-memory skill now. Before answering, call the AIMemory MCP tools list_projects to find the project "<PROJECT_NAME_OR_ID>", then get_project_context for the current task. Use that project memory and cite sources when it materially affects the answer. Before finishing, save the visible conversation with save_conversation and persist verified decisions, findings and task progress with save_knowledge / append_development_log / update_project_task, checking for duplicates first. If AIMemory tools are unavailable, tell me; do not fabricate or substitute memory.
```

## 3. Project selection

- If the user names a project, match it against `list_projects`; use its ID, not just its display name.
- For a single-project workspace, the agent may bind that project once and reuse the ID for the rest of the session.
- For multi-project workspaces, set a default project in the always-on instruction above, or ask the user at the first turn. Do not mix two projects' memory in one context without saying so.
- Conversation appends are project-scoped: always send both `project_id` and `conversation_id`, and never append to a conversation owned by a different project. A missing or mismatched `project_id` is rejected.
- MCP cannot create projects. A missing project must be created in the AIMemory desktop app first.

## 4. Useful session controls

### Save a specific conclusion

```text
请把这次已确认的结论用 save_knowledge 写入项目「<PROJECT_NAME_OR_ID>」，分类为 decision，状态 active，标题为「<TITLE>」，并告诉我返回的知识 ID。
```

### Update a task

```text
请先用 get_project_tasks 找到项目「<PROJECT_NAME_OR_ID>」中的任务「<TASK_TITLE>」，再用 update_project_task 将状态改为 done，并说明返回结果。
```

### Save the visible conversation at session end

```text
请在结束前用 save_conversation 把这次可见的 user/assistant 对话保存到项目「<PROJECT_NAME_OR_ID>」，标题为「<TITLE>」；如果本次会话已经保存过，请同时传入 project_id 与该对话的 conversation_id，只追加新消息，避免重复；project_id 必须与该对话所属项目一致。
```

### Read-only session

```text
本次会话只读取 AIMemory，不要调用 save_conversation、save_knowledge、append_development_log、update_project_task、update_conversation_message、delete_conversation_message、rollback_conversation_append、observer_begin_turn、observer_record_action 或 observer_finish_turn，也不要修改项目任务。
```

### Correct a mistaken conversation append

```text
如果上次保存对话时追加错了，请用 AIMemory MCP 纠正：先确认项目「<PROJECT_NAME_OR_ID>」和 conversation_id，再根据情况调用 rollback_conversation_append（用 append_id 撤回整批）、delete_conversation_message（删除单条）或 update_conversation_message（修改单条）；都要带 project_id 与 conversation_id，且不要修改 Provider 导入的消息。完成后告诉我实际删除了多少条或返回的消息 ID。
```

### Handoff to the next agent

```text
请在结束前用 save_conversation 保存这次的可见对话，再用 append_development_log 写入一份交接记录，包含：当前目标、已确认的决策、未解决问题、下一步建议；如果关联任务状态发生变化，先查询任务再用 update_project_task 更新。
```

## 5. Agent-specific notes

- **Claude Code / Agent Skills-compatible IDEs:** place the skill directory under the skill location supported by the client (for personal Claude Code skills this is commonly `~/.claude/skills/`, or a project `.claude/skills/`). Put the always-on text above in the project/user instruction file if you need invocation on the first turn rather than model-based discovery.
- **Agents that read `AGENTS.md` or similar project instruction files:** add the always-on instruction there. The instruction file is read before the conversation; the skill itself is then loaded on the first appropriate turn.
- **Agents without skill support but with system prompts:** paste [SKILL.md](../SKILL.md) or the shorter always-on prompt above into the system/project instructions. The agent still needs the AIMemory MCP server configured.
- **Clients with hooks:** do not invent hook configurations. A standard skill does not run before the session starts; use client-native instructions to make it the first action.

## 6. Read-only and write permissions

- If the API key has only read scopes, the agent can still load memory and answer with it. It must report that write-back is unavailable.
- For automatic write-back, the key needs `knowledge:write` and `project:write` in addition to the read scopes. To save the visible conversation, it additionally needs `conversation:write`. Do not add `reasoning:read`.
- Do not let an agent change project authorization or API keys; that is an administrator/user action in the AIMemory desktop app.

## 7. What gets persisted

This skill persists **semantic project memory** and the **visible conversation transcript** through the AIMemory MCP tools:

- canonical text conversation messages (`save_conversation`; to append, use both `project_id` and `conversation_id` with matching project ownership, retaining `append_id`/`message_ids` for rollback or edits),
- per-turn observer records (`observer_begin_turn` / `observer_finish_turn`), explicit command/test/API/git actions (`observer_record_action`) and local file snapshots/diffs under the AIMemory data directory,
- knowledge nodes (`save_knowledge`),
- development logs / handoff notes (`append_development_log`),
- task updates (`update_project_task`).

`save_conversation` does not import raw provider request/response payloads, reasoning, usage, streaming events or structured tool calls. For those raw records, use AIMemory's conversation import workflow separately and provide the relevant provider-shaped JSON.
