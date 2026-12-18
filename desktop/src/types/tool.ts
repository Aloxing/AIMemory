export interface ToolDefinition {
  id: string
  project_id: string | null
  name: string
  description: string
  input_schema: any
  version: number
  enabled: boolean
  metadata: Record<string, any>
  created_at: string
  updated_at: string
  source?: string
}

export type { ToolCall, ToolResult, ToolExecutionLog } from './canonical'

export const TOOL_LIFECYCLE = [
  'pending',
  'validated',
  'awaiting_approval',
  'running',
  'success',
  'failed',
  'timeout',
  'cancelled',
] as const
