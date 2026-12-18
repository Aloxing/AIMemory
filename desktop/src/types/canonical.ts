export type JsonValue = Record<string, any> | any[] | string | number | boolean | null

export interface ReasoningConfig {
  enabled: boolean
  mode: string
  effort: string
  budget_tokens: number | null
  summary: string
  visibility: string
  configured: boolean
  provider_state?: string
}

export interface MessagePart {
  id: string
  message_id: string
  sequence: number
  type: string
  text: string
  mime_type: string | null
  attachment_id: string | null
  provider_type: string | null
  raw_payload: any
  metadata: Record<string, any> | null
  created_at: string
}

export interface Message {
  id: string
  conversation_id: string
  run_id: string | null
  parent_message_id: string | null
  sequence: number
  role: string
  channel: string
  tool_call_ids: string[]
  source: Record<string, any>
  visibility: string
  raw_payload: any
  metadata: Record<string, any>
  created_at: string
  content?: MessagePart[]
}

export interface Conversation {
  id: string
  project_id: string | null
  title: string
  source_provider: string | null
  source_protocol: string | null
  source_model: string | null
  status: string
  tags: string[]
  metadata: Record<string, any>
  created_at: string
  updated_at: string
  deleted_at?: string | null
  message_count?: number
  run_count?: number
  project_name?: string
}

export interface CanonicalItem {
  id: string
  conversation_id: string | null
  run_id: string | null
  sequence: number
  item_type: string
  payload: any
  provider_type: string | null
  raw_payload: any
  metadata: Record<string, any>
  created_at: string
}

export interface ToolResult {
  id: string
  tool_call_id: string
  call_id: string
  status: string
  output: any
  error: string | null
  metadata: Record<string, any>
  created_at: string
}

export interface ToolExecutionLog {
  id: string
  tool_call_id: string
  event: string
  detail: any
  created_at: string
}

export interface ToolCall {
  id: string
  conversation_id: string | null
  run_id: string | null
  message_id: string | null
  call_id: string
  tool_name: string
  arguments: any
  status: string
  started_at: string | null
  completed_at: string | null
  metadata: Record<string, any>
  created_at: string
  updated_at: string
  result?: ToolResult | null
  logs?: ToolExecutionLog[]
}

export interface ModelRun {
  id: string
  conversation_id: string | null
  project_id: string | null
  provider_id: string | null
  model_id: string | null
  protocol: string | null
  profile_id: string | null
  request_payload: any
  response_payload: any
  normalized_request: any
  normalized_response: any
  reasoning_configuration: ReasoningConfig
  status: string
  input_tokens: number | null
  output_tokens: number | null
  reasoning_tokens: number | null
  cached_tokens: number | null
  total_tokens: number | null
  latency_ms: number | null
  finish_reason: string | null
  error: string | null
  metadata: Record<string, any>
  created_at: string
  completed_at: string | null
  provider_name?: string
  model_name?: string
  conversation_title?: string
}

export interface ModelRequestRecord {
  id: string
  run_id: string
  raw_payload: any
  normalized_payload: any
  transformed_payload: any
  warnings: string[]
  created_at: string
}

export interface ModelResponseRecord {
  id: string
  run_id: string
  raw_payload: any
  normalized_payload: any
  transformed_payload: any
  warnings: string[]
  created_at: string
}

export interface StreamEvent {
  id: string
  run_id: string
  sequence: number
  provider_event_type: string | null
  canonical_event_type: string | null
  payload: any
  created_at: string
}

export interface ReasoningRecord {
  id: string
  run_id: string
  message_id: string | null
  kind: string
  content: string
  raw_payload: any
  metadata: Record<string, any>
  created_at: string
}

export interface UsageRecord {
  id: string
  run_id: string
  input_tokens: number | null
  output_tokens: number | null
  reasoning_tokens: number | null
  cached_tokens: number | null
  total_tokens: number | null
  raw_payload: any
  created_at: string
}

export interface SearchResult {
  message_id: string
  conversation_id: string
  conversation_title: string
  project_id: string | null
  role: string
  channel: string
  sequence: number
  snippet: string
  content: string
  created_at: string
}

export interface GlobalSearchResult {
  query: string
  conversations: SearchResult[]
  knowledge: any[]
  projects: any[]
}

export interface Attachment {
  id: string
  project_id: string | null
  conversation_id: string | null
  message_id: string | null
  filename: string
  mime_type: string
  kind: string
  size_bytes: number
  sha256: string
  storage_path: string
  metadata: Record<string, any>
  created_at: string
}
