import { t } from '@/i18n'
export type CapabilityStatus = 'supported' | 'unsupported' | 'unknown'

export const CAPABILITY_KEYS = [
  'reasoning',
  'reasoning_effort',
  'tool_calling',
  'parallel_tool_calls',
  'vision',
  'audio_input',
  'audio_output',
  'video_input',
  'streaming',
  'structured_output',
] as const

export type CapabilityKey = (typeof CAPABILITY_KEYS)[number]

export const CAPABILITY_LABELS: Record<string, string> = {
  reasoning: t('思考模式'),
  reasoning_effort: t('思考强度'),
  tool_calling: t('工具调用'),
  parallel_tool_calls: t('并行工具调用'),
  vision: t('图像输入'),
  audio_input: t('音频输入'),
  audio_output: t('音频输出'),
  video_input: t('视频输入'),
  streaming: t('流式输出'),
  structured_output: t('结构化输出'),
}

export interface Provider {
  id: string
  name: string
  base_url: string
  authentication_type: string
  enabled: boolean
  supported_protocols: string[]
  credential_ref: string | null
  metadata: Record<string, any>
  created_at: string
  updated_at: string
  has_credential?: boolean
  model_count?: number
}

export interface Model {
  id: string
  provider_id: string
  model_name: string
  display_name: string
  protocols: string[]
  capabilities: Record<string, CapabilityStatus>
  context_length: number | null
  max_output_tokens: number | null
  pricing: Record<string, any>
  status: string
  metadata: Record<string, any>
  created_at: string
  updated_at: string
  provider_name?: string
}

export interface ModelConnectionTestUsage {
  input_tokens?: number
  output_tokens?: number
  reasoning_tokens?: number
  cached_tokens?: number
  total_tokens?: number
}

export interface ModelConnectionTestResult {
  ok: boolean
  model_id: string
  model_name: string
  provider_id: string
  provider_name: string
  protocol: string
  endpoint: string
  http_status: number
  latency_ms: number
  message: string
  error?: string
  tested_at: string
  request_id?: string
  usage?: ModelConnectionTestUsage
}

export interface ModelCapability {
  id: string
  model_id: string
  protocol: string
  capability: string
  status: CapabilityStatus
  api_version: string | null
  supported_parameters: string[]
  supported_values: string[]
  documentation_url: string | null
  verified_at: string | null
  test_status: string
  metadata: Record<string, any>
  created_at: string
  updated_at: string
}

export interface CapabilityDetailInput {
  protocol: string
  capability: string
  status: CapabilityStatus
  api_version?: string
  supported_parameters?: string[]
  supported_values?: string[]
  documentation_url?: string
  verified_at?: string
  test_status?: string
}

export interface ModelProfile {
  id: string
  name: string
  description: string
  protocol: string | null
  config: Record<string, any>
  is_system: boolean
  metadata: Record<string, any>
  created_at: string
  updated_at: string
}
