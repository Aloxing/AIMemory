export interface Project {
  id: string
  name: string
  description: string
  status: string
  tech_stack: string[]
  tags: string[]
  metadata: Record<string, any>
  created_at: string
  updated_at: string
  deleted_at?: string | null
  conversation_count?: number
  knowledge_count?: number
}

export interface ProjectDocument {
  id: string
  project_id: string
  title: string
  content: string
  mime_type: string
  source_url: string | null
  attachment_id: string | null
  metadata: Record<string, any>
  created_at: string
  updated_at: string
}

export interface ProjectDecision {
  id: string
  project_id: string
  title: string
  content: string
  status: string
  source_knowledge_id: string | null
  decided_at: string | null
  metadata: Record<string, any>
  created_at: string
  updated_at: string
}

export interface ProjectTask {
  id: string
  project_id: string
  title: string
  description: string
  status: string
  priority: string
  source_knowledge_id: string | null
  metadata: Record<string, any>
  created_at: string
  updated_at: string
  completed_at: string | null
}

export interface ProjectInput {
  name: string
  description?: string
  status?: string
  tech_stack?: string[]
  tags?: string[]
}
