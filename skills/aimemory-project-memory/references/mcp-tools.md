# AIMemory MCP tool reference

This reference matches AIMemory **v1.0.0** and its 20 MCP tools. The MCP endpoint is a stateless Streamable HTTP JSON-RPC server (`POST /mcp`) and uses Bearer API Key authentication. The tools operate on canonical project data; they never expose model reasoning content.

Tool names may be namespaced by the client. Match them by suffix, for example `list_projects` may appear as `aimemory__list_projects` or `mcp__aimemory__list_projects`.

## Read tools

| Tool | Arguments | Required scope | Result |
|---|---|---|---|
| `list_projects` | none | `project:read` | `{ projects, count }`; only projects visible to this key |
| `get_project` | `project_id` **required** | `project:read` | `{ project }` |
| `get_project_context` | `project_id`, `task` **required**; `include` string array, `max_tokens` integer optional | `context:generate` | `{ project_id, task, context, sources, markdown, token_estimate, max_tokens, include, exclude, warnings }` |
| `search_conversations` | `query` **required**; `project_id`, `limit` optional | `conversation:read` | `{ query, results, count }` |
| `get_conversation` | `conversation_id` **required** | `conversation:read` | `{ conversation, messages, runs }`; can be large |
| `search_knowledge` | `query` **required**; `project_id`, `limit` optional | `knowledge:read` | `{ query, knowledge, count }` |
| `get_knowledge` | `knowledge_id` **required** | `knowledge:read` | `{ knowledge, versions, relations }` |
| `get_project_decisions` | `project_id` **required**; `status` optional | `project:read` | `{ project_id, decisions }` |
| `get_project_tasks` | `project_id` **required**; `status` optional | `project:read` | `{ project_id, tasks }` |
| `observer_list_turns` | `project_id` **required**; `session_id`, `conversation_id`, `limit` optional | `conversation:read` | `{ turns, count }` |

### `get_project_context` details

- `task` is required by the MCP schema. Use the current task and key domain terms, not a generic string.
- `include` is optional. Valid section keys:
  `project_overview`, `decisions`, `architecture`, `database`, `api`, `requirements`, `constraints`, `related_knowledge`, `related_conversations`, `documents`, `tasks`.
- `max_tokens` is optional; omit it unless the user specifies a budget.
- The tool result text is JSON. `context` is the structured section map; `markdown` is a rendered version; `sources` carries provenance (project, knowledge, decisions, tasks, documents, conversations and message IDs).
- The MCP schema does **not** accept an `exclude` argument, even though the REST response contains an `exclude` field. Pass only documented parameters.
- Context is generated from active project data; provider reasoning is never included.

## Write tools

| Tool | Arguments | Required scope | Result |
|---|---|---|---|
| `save_knowledge` | `project_id`, `title`, `content` **required**; `category`, `status`, `tags` string array optional | `knowledge:write` | `{ knowledge }` (new knowledge node) |
| `append_development_log` | `project_id`, `title`, `content` **required**; `tags` string array optional | `knowledge:write` | `{ knowledge }` (category `summary`, status `active`) |
| `update_project_task` | `task_id` **required**; `status`, `priority`, `description` at least one optional | `project:write` | `{ task }` |
| `save_conversation` | `project_id`, `messages` **required**; `conversation_id`, `title`, `model` optional (append requires `conversation_id`, and `project_id` must own it) | `conversation:write` | `{ conversation, saved_message_count, appended, append_id, message_ids }` |
| `update_conversation_message` | `project_id`, `conversation_id`, `message_id` **required**; `role`, `channel`, `content` optional (at least one) | `conversation:write` | `{ message }`; records `metadata.revisions` |
| `delete_conversation_message` | `project_id`, `conversation_id`, `message_id` **required** | `conversation:write` | `{ deleted, message_id, conversation_id }` |
| `rollback_conversation_append` | `project_id`, `conversation_id`, `append_id` **required** | `conversation:write` | `{ append_id, conversation_id, deleted_message_ids, deleted_message_count }` |
| `observer_begin_turn` | `project_id`, `workspace_path`, `user_message` **required**; `session_id`, `conversation_id` optional | `conversation:write` | `{ session_id, turn_id, turn_index, before_snapshot_id, file_count, total_bytes, ... }` |
| `observer_record_action` | `project_id`, `turn_id`, `kind`, `summary` **required**; `target`, `command`, `detail`, `result`, `evidence`, `metadata` optional | `conversation:write` | recorded action object |
| `observer_finish_turn` | `project_id`, `turn_id`, `assistant_answer`, `summary` **required**; `verification`, `limitations` optional | `conversation:write` | `{ id, session_id, project_id, user_message, assistant_answer, summary, status, file_changes, actions, before_snapshot_id, after_snapshot_id, evidence_dir, ... }` |

### `save_knowledge` values

- Valid `category` examples: `fact`, `decision`, `architecture`, `database`, `api`, `code`, `solution`, `issue`, `task`, `requirement`, `constraint`, `summary`, `pending`, `custom`.
- Valid `status` values: `active`, `pending`, `deprecated`, `conflict`, `archived`.
- Use `active` only for verified, current knowledge. Use `pending` for unverified claims.
- The MCP tool creates a new node. It does not update an existing node; search first and avoid duplicates. Revisions to an existing knowledge node must be made in the AIMemory desktop UI (or another explicit versioning workflow).
- `append_development_log` is the recommended tool for progress notes, session summaries and handoff notes. It produces a knowledge node with category `summary` and status `active`.

### `update_project_task` values

- `status`: `todo`, `in_progress`, `blocked`, `done`, `cancelled`.
- `priority`: `low`, `medium`, `high`, `urgent`.
- `task_id` must come from the current project's task list (`get_project_tasks`). There is no MCP tool to create tasks.
- At least one of `status`, `priority` or `description` must be provided.

### `save_conversation` behavior

- `project_id` is required for both creation and append. `messages` is a non-empty chronological array. Each item needs `role` and `content` (non-empty text); `channel` defaults to `final`. Valid roles: `system`, `developer`, `user`, `assistant`, `tool`, `function_legacy`, `custom`. Common channels: `final`, `commentary`, `summary`, etc.
- Omit `conversation_id` to create a new conversation. To append, pass an existing conversation ID **and** its owning `project_id`. The server rejects a missing or mismatched `project_id`, and rejects appending to a conversation that has no project; nothing is written on rejection.
- `title` is optional for creation and is generated from the first user message when omitted. Providing `title` on append updates the conversation title. `model` is optional metadata stored as the source model.
- All messages are inserted atomically with one text content part each, indexed for search, and returned via the normal conversation endpoints. The conversation source provider/protocol is marked `mcp`.
- The tool stores canonical text messages only. It does not store raw provider request/response payloads, reasoning, usage, streaming events or structured tool calls.
- The result's `saved_message_count` is the number of messages sent in this call; `appended` indicates append mode. It also returns `append_id` (the batch identifier) and `message_ids` (the inserted message IDs). Use the returned `conversation.id` for later appends; append only unsaved messages to avoid duplication.
- For every append call, send the pair `{project_id, conversation_id}` again on the request; do not rely on state from a previous call. The pair must remain identical to the conversation's project ownership.

Example create:

```json
{
  "project_id": "prj_...",
  "title": "Agent 会话：分片方案讨论",
  "model": "claude-sonnet",
  "messages": [
    {"role": "user", "content": "请基于项目历史评审这个分片方案"},
    {"role": "assistant", "content": "根据项目决策，需要先确认幂等键..."}
  ]
}
```

Example append:

```json
{
  "project_id": "prj_...",
  "conversation_id": "conv_...",
  "messages": [
    {"role": "assistant", "content": "补充：已确认消费者组方案。"}
  ]
}
```

### Conversation correction tools

- `update_conversation_message`: edits one Agent/manual appended message. Pass `project_id`, `conversation_id`, `message_id` and at least one of `role`, `channel`, `content`. `content` is allowed only when the message contains pure-text parts; it replaces the message content with one text part. The response wraps the updated message as `{ message }`; previous role/channel/text are stored in `metadata.revisions`, and FTS is updated.
- `delete_conversation_message`: soft-deletes one Agent/manual appended message and removes it from list/search. The row and parts remain for audit. Provider-imported messages (`run_id` non-empty) are rejected.
- `rollback_conversation_append`: deletes all still-active messages from one `save_conversation` batch, identified by its `append_id`. It only affects that batch inside the given conversation and project and leaves other appends and imported messages untouched. Repeating the same rollback is an idempotent success with `deleted_message_count: 0`; if the batch never existed, the call returns an error.
- Use `get_conversation` to read message IDs and `metadata.append_id` when the saved IDs from `save_conversation` were lost. All three tools require `conversation:write`, project access, a matching `project_id`, and the correct `conversation_id`.
- Only messages with `run_id` empty are correctable. Do not use these tools to alter Provider-imported canonical messages; manage raw imports through the import/conversation workflow instead.

### Observer tools

The current AI switches to a third-person observer role for each user turn in a project with a local workspace:

1. `observer_begin_turn`: before making changes, pass `project_id`, `workspace_path`, the full `user_message`, `session_id` from the previous turn (omit on the first turn), and `conversation_id` when known. It creates/reuses the observation session and stores the before snapshot. Keep the returned `session_id` and `turn_id`.
2. `observer_record_action`: after each command, test, external API call or git operation, record `kind` (`command`, `test`, `api`, `git`, `other`), a short `summary` of what was done and achieved, and relevant evidence fields (`target`, `command`, `result`, `evidence`, `metadata`). File edits need no manual action entry; the after snapshot detects them. Example metadata: `{"exit_code": 0}`, `{"method": "POST", "status_code": 200}`, `{"commit": "a1b2c3", "branch": "main"}`.
3. `observer_finish_turn`: before sending the final answer, pass the exact visible `assistant_answer`, a concise third-person `summary`, and optional `verification` / `limitations`. It takes the after snapshot, computes file changes and `diff.patch`, and stores the turn record. Do not paste large code or complete diffs into `summary`.
4. `observer_list_turns`: retrieve recent records filtered by project, session and/or conversation.

- Snapshot manifests, content blobs and diff patches live under the AIMemory data directory (`observer/`). File changes are auto-detected and structurally verified; commands/tests/API/git are self-reported and must be logged when they occur.
- `observer_begin_turn`/`observer_record_action`/`observer_finish_turn` require `conversation:write`; `observer_list_turns` requires `conversation:read`. All require project access and a matching project ID.
- Default snapshot exclusions include `.git`, `node_modules`, common build/cache directories, `.env*` and private-key files. Only regular files inside `workspace_path` are captured; snapshot contents are local evidence and are not automatically injected into LLM context.
- An observer session should be continued with the same `session_id`. An open turn blocks a new begin on that session until it is finished. An observer record failure must be reported; never invent a start/end snapshot or completed action.

## Permissions

Recommended write-capable API key scopes for this skill:

```text
project:read
project:write
conversation:read
conversation:write
knowledge:read
knowledge:write
context:read
context:generate
tool:read
```

- Read-only use needs only: `project:read`, `conversation:read`, `knowledge:read`, `context:read`, `context:generate`, `tool:read`.
- `save_conversation` requires `conversation:write` in addition to project access. The normal read tools do not need it.
- `update_conversation_message`, `delete_conversation_message` and `rollback_conversation_append` also require `conversation:write` and project access.
- `observer_begin_turn`, `observer_record_action` and `observer_finish_turn` require `conversation:write`; `observer_list_turns` requires `conversation:read`.
- Do **not** add `reasoning:read` for external agents; they do not need reasoning content.
- `project_ids` on the API key restricts all operations to those projects. A key with an empty project list can access all projects.
- Permission errors are returned as tool results with `isError: true` (for example `权限不足：API Key 缺少 knowledge:write scope`). Report the missing scope; do not retry through another transport to bypass it.

## Error and result handling

- MCP JSON-RPC errors include invalid tool names, invalid arguments and malformed requests. Tool-level failures arrive as normalized tool results with `isError: true` and a text message. Both mean the operation did not succeed.
- Tool success results contain a text item whose body is JSON. Parse it for IDs and values; do not fabricate IDs.
- A missing/mismatched `project_id` or a conversation outside the supplied project is a tool error. Report it, correct the pair, and do not try another project or transport.
- A correction targeting a Provider-imported message is also a tool error; report it instead of bypassing the guard.
- Observer errors (invalid workspace, open turn already active, missing session/turn, or invalid metadata) are real tool errors; report them rather than inventing a successful snapshot or action.
- Do not claim a write succeeded until the tool result returns the created/updated object.
- A stateless endpoint needs no session ID; each call must carry the configured Authorization header, which the MCP client handles.

## What is not available via MCP in v1.0.0

- No raw provider request/response import or conversation export tool. `save_conversation` writes canonical text messages only.
- No MCP tool to create or delete projects.
- No MCP tool to create/delete tasks or to update/delete existing knowledge nodes.
- No reasoning records; no prompt to request `reasoning:read`.
- No structured tool-call, usage or streaming-event persistence through `save_conversation`.
- Correction tools never modify Provider-imported messages; they only operate on Agent/manual appended messages.

For raw provider records, use AIMemory's existing conversation import feature (REST `POST /api/v1/conversations/import` or the desktop import dialog); it requires a key with `conversation:write` and provider-shaped request/response JSON. That workflow is separate from this MCP memory skill.

## Reference request flow

```text
1. list_projects()
2. get_project_context({ project_id: "prj_...", task: "..." })
3. search_knowledge({ query: "...", project_id: "prj_..." })   # only when needed
4. save_knowledge({ project_id: "prj_...", title: "...", content: "...", category: "decision", status: "active", tags: ["agent"] })
5. append_development_log({ project_id: "prj_...", title: "...", content: "..." })
6. update_project_task({ task_id: "task_...", status: "done" })
7. save_conversation({ project_id: "prj_...", title: "...", messages: [{ role: "user", content: "..." }, { role: "assistant", content: "..." }] })
8. save_conversation({ project_id: "prj_...", conversation_id: "conv_...", messages: [{ role: "assistant", content: "..." }] })  # append: both IDs required
9. rollback_conversation_append({ project_id: "prj_...", conversation_id: "conv_...", append_id: "apd_..." })  # retract one append batch
10. update_conversation_message({ project_id: "prj_...", conversation_id: "conv_...", message_id: "msg_...", content: "corrected text" })
11. observer_begin_turn({ project_id: "prj_...", workspace_path: "<local workspace>", user_message: "..." })
12. observer_record_action({ project_id: "prj_...", turn_id: "trn_...", kind: "test", summary: "unit tests passed", command: "npm test", metadata: { exit_code: 0 } })
13. observer_finish_turn({ project_id: "prj_...", turn_id: "trn_...", assistant_answer: "...", summary: "..." })
```

The conversation save is expected at session end as well as the knowledge/task writes; it remains separate from raw provider import.

The exact JSON-RPC transport is handled by the agent's MCP client; this skill uses the exposed tools, not direct HTTP calls.
