import { t } from '@/i18n'
export interface KnowledgeNode {
  id: string
  project_id: string | null
  title: string
  content: string
  category: string
  status: string
  confidence: number | null
  source_conversation_id: string | null
  source_message_ids: string[]
  version: number
  tags: string[]
  metadata: Record<string, any>
  created_at: string
  updated_at: string
  project_name?: string
}

export interface KnowledgeVersion {
  id: string
  knowledge_id: string
  version: number
  snapshot: any
  created_at: string
}

export interface KnowledgeRelation {
  id: string
  project_id: string | null
  from_knowledge_id: string
  to_knowledge_id: string
  relation_type: string
  metadata: Record<string, any>
  created_at: string
  to_title?: string
}

export const KNOWLEDGE_CATEGORIES: Record<string, string> = {
  fact: t('事实'),
  decision: t('决策'),
  architecture: t('架构'),
  database: t('数据库'),
  api: 'API',
  code: t('代码'),
  solution: t('解决方案'),
  issue: t('问题'),
  task: t('任务'),
  requirement: t('需求'),
  constraint: t('约束'),
  summary: t('摘要'),
  pending: t('待定'),
  custom: t('自定义'),
}

export const KNOWLEDGE_STATUSES: Record<string, string> = {
  active: t('有效'),
  pending: t('待确认'),
  deprecated: t('已弃用'),
  conflict: t('冲突'),
  archived: t('已归档'),
}
