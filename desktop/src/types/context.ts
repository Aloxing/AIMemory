import { t } from '@/i18n'
export interface ContextInput {
  project_id: string
  task: string
  include?: string[]
  exclude?: string[]
  max_tokens?: number
}

export interface ContextSource {
  type: string
  id?: string
  title?: string
  category?: string
  status?: string
  conversation_id?: string
  message_ids?: string[]
}

export interface ContextResult {
  project_id: string
  task: string
  context: Record<string, string>
  sources: ContextSource[]
  token_estimate: number
  max_tokens: number
  include: string[]
  exclude: string[]
  markdown: string
  warnings: string[]
}

export interface SnapshotInput {
  project_id: string
  title?: string
  task: string
  include?: string[]
  exclude?: string[]
  max_tokens?: number
  content_markdown?: string
  context?: Record<string, string>
  sources?: ContextSource[]
  token_estimate?: number
}

export interface ContextSnapshot {
  id: string
  project_id: string
  title: string
  task: string
  include: string[]
  exclude: string[]
  max_tokens: number
  context: Record<string, string>
  sources: ContextSource[]
  token_estimate: number
  content_markdown: string
  version: number
  created_at: string
  updated_at: string
}

export const CONTEXT_SECTIONS = [
  { key: 'project_overview', label: t('项目概览') },
  { key: 'decisions', label: t('技术决策') },
  { key: 'architecture', label: t('架构') },
  { key: 'database', label: t('数据库') },
  { key: 'api', label: t('API 设计') },
  { key: 'requirements', label: t('需求') },
  { key: 'constraints', label: t('约束') },
  { key: 'related_knowledge', label: t('相关知识') },
  { key: 'related_conversations', label: t('历史对话') },
  { key: 'documents', label: t('项目文档') },
  { key: 'tasks', label: t('任务与进度') },
] as const

export const DEFAULT_INCLUDE = [
  'project_overview',
  'architecture',
  'database',
  'decisions',
  'related_knowledge',
  'related_conversations',
]

export const SECTION_LABELS: Record<string, string> = {
  overview: t('项目概览'),
  project_overview: t('项目概览'),
  decisions: t('技术决策'),
  architecture: t('架构'),
  database: t('数据库'),
  api: t('API 设计'),
  requirements: t('需求'),
  constraints: t('约束'),
  related_knowledge: t('相关知识'),
  related_conversations: t('历史对话'),
  documents: t('项目文档'),
  tasks: t('任务与进度'),
}
