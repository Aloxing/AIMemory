import type { Conversation, ModelRun, SearchResult } from './canonical'
import type { KnowledgeNode } from './knowledge'
import type { Project } from './project'
import type { ToolDefinition } from './tool'

export interface SystemStatus {
  version: string
  started_at: string
  uptime_seconds: number
  host: string
  port: number
  api_base_url: string
  mcp_url: string
  data_dir: string
  database_path: string
  database_size_bytes: number
  storage_bytes: number
  schema_version: number
  bind_loopback_only: boolean
  lan_urls?: string[]
  attachment_count: number
  model_proxy_records: number
  model_proxy_recorded_bytes: number
  openapi_available: boolean
  mcp_available: boolean
  auth_mode: string
}

export interface DailyStat {
  date: string
  runs: number
  completed: number
  failed: number
  input_tokens: number
  output_tokens: number
  reasoning_tokens: number
  cached_tokens: number
  total_tokens: number
  has_token_data: boolean
}

export interface ModelUsageItem {
  provider_id: string
  model_id: string
  model_name: string
  provider_name: string
  runs: number
  total_tokens: number | null
  success_rate: number | null
}

export interface DashboardStats {
  project_count: number
  conversation_count: number
  message_count: number
  provider_count: number
  model_count: number
  run_count: number
  knowledge_count: number
  tool_call_count: number
  total_tokens: number | null
  input_tokens: number | null
  output_tokens: number | null
  reasoning_tokens: number | null
  cached_tokens: number | null
  success_rate: number | null
  completed_runs: number
  failed_runs: number
  pending_runs: number
  recent_projects: Project[]
  recent_conversations: Conversation[]
  recent_runs: ModelRun[]
  daily: DailyStat[]
  model_usage: ModelUsageItem[]
  service: SystemStatus | null
}

export interface APIKey {
  id: string
  name: string
  key_prefix: string
  scopes: string[]
  project_ids: string[]
  enabled: boolean
  metadata: Record<string, any>
  created_at: string
  last_used_at: string | null
  expires_at: string | null
  revoked_at: string | null
  usage?: APIKeyTokenUsage
}

export interface APIKeyTokenUsage {
  api_key_id: string
  api_key_name: string
  api_key_kind: string
  conversation_count: number
  run_count: number
  input_tokens: number
  output_tokens: number
  reasoning_tokens: number
  cached_tokens: number
  total_tokens: number
  total_input_tokens: number
  cache_hit_rate: number | null
}

export interface APIKeyUsageRange {
  from: string | null
  to: string | null
  bucket: 'hour' | 'day'
}

export interface APIKeyUsageSummary {
  conversation_count: number
  run_count: number
  completed_runs: number
  failed_runs: number
  pending_runs: number
  input_tokens: number
  output_tokens: number
  reasoning_tokens: number
  cached_tokens: number
  total_tokens: number
  total_input_tokens: number
  cache_hit_rate: number | null
  avg_latency_ms: number
  avg_tokens_per_run: number
  first_call_at: string | null
  last_call_at: string | null
}

export interface APIKeyUsagePoint {
  bucket: string
  runs: number
  completed: number
  failed: number
  pending: number
  input_tokens: number
  output_tokens: number
  reasoning_tokens: number
  cached_tokens: number
  total_tokens: number
  total_input_tokens: number
  cache_hit_rate: number | null
}

export interface APIKeyUsageType {
  call_type: string
  runs: number
  completed: number
  failed: number
  pending: number
  input_tokens: number
  output_tokens: number
  reasoning_tokens: number
  cached_tokens: number
  total_tokens: number
  total_input_tokens: number
  cache_hit_rate: number | null
  avg_latency_ms: number
}

export interface APIKeyUsageModel {
  model_id: string
  model_name: string
  provider_id: string
  provider_name: string
  runs: number
  completed: number
  failed: number
  pending: number
  input_tokens: number
  output_tokens: number
  reasoning_tokens: number
  cached_tokens: number
  total_tokens: number
  total_input_tokens: number
  cache_hit_rate: number | null
  avg_latency_ms: number
}

export interface APIKeyUsageRun {
  id: string
  conversation_id: string
  conversation_title: string
  created_at: string
  protocol: string
  call_type: string
  model_id: string
  model_name: string
  provider_id: string
  provider_name: string
  status: string
  input_tokens: number
  output_tokens: number
  reasoning_tokens: number
  cached_tokens: number
  total_tokens: number
  latency_ms: number | null
  finish_reason: string | null
  error: string | null
}

export interface APIKeyUsageDetail {
  key: APIKey
  range: APIKeyUsageRange
  summary: APIKeyUsageSummary
  series: APIKeyUsagePoint[]
  by_type: APIKeyUsageType[]
  by_model: APIKeyUsageModel[]
  recent_runs: APIKeyUsageRun[]
}

export interface MaintenanceResult {
  action: string
  message: string
  files_removed: number
  bytes_freed: number
  orphan_files_removed: number
  orphan_bytes_removed: number
  temp_files_removed: number
  temp_bytes_removed: number
  records_deleted: number
  deleted_by_table?: Record<string, number>
  model_proxy_conversations_compacted?: number
  model_proxy_attachments_removed?: number
  model_proxy_recorded_bytes_freed?: number
  model_proxy_recorded_bytes_after?: number
  vacuumed: boolean
  database_bytes_before: number
  database_bytes_after: number
  wal_bytes_before: number
  wal_bytes_after: number
  finished_at: string
  warnings?: string[]
}

export interface APIAccessLog {
  id: string
  method: string
  path: string
  status_code: number
  latency_ms: number
  actor: string
  api_key_id: string | null
  ip: string | null
  error: string | null
  created_at: string
}

export interface MCPInfo {
  enabled: boolean
  transport: string
  protocol_version: string
  endpoint: string
  bearer_auth: boolean
  tools: Array<Pick<ToolDefinition, 'id' | 'name' | 'description' | 'input_schema' | 'version'>>
  instructions: string
  note: string
}

export interface GlobalSearch {
  query: string
  conversations: SearchResult[]
  knowledge: KnowledgeNode[]
  projects: Project[]
}

export interface BackupInfo {
  name: string
  path: string
  size_bytes: number
  created_at: string
}

export interface SettingItem {
  key: string
  value: any
  updated_at: string
}

export interface HealthResponse {
  status: string
  name: string
  version: string
  api_version: string
  database: string
  uptime_seconds: number
  time: string
}

export interface ListResponse<T> {
  items: T[]
  total?: number
}
