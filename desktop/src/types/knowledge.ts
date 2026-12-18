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
  fact: '事实',
  decision: '决策',
  architecture: '架构',
  database: '数据库',
  api: 'API',
  code: '代码',
  solution: '解决方案',
  issue: '问题',
  task: '任务',
  requirement: '需求',
  constraint: '约束',
  summary: '摘要',
  pending: '待定',
  custom: '自定义',
}

export const KNOWLEDGE_STATUSES: Record<string, string> = {
  active: '有效',
  pending: '待确认',
  deprecated: '已弃用',
  conflict: '冲突',
  archived: '已归档',
}
