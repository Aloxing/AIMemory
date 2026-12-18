import { http } from './http'
import type { KnowledgeNode, KnowledgeRelation, KnowledgeVersion } from '@/types/knowledge'

export interface KnowledgeListParams {
  project_id?: string
  category?: string
  status?: string
  q?: string
  limit?: number
  offset?: number
  order?: 'asc' | 'desc'
}

export interface KnowledgeInput {
  project_id: string
  title: string
  content: string
  category?: string
  status?: string
  confidence?: number | null
  tags?: string[]
  source_conversation_id?: string
  source_message_ids?: string[]
}

export const knowledgeService = {
  async list(params: KnowledgeListParams = {}) {
    return (await http.get<{ items: KnowledgeNode[]; total: number }>('/knowledge', { params })).data
  },
  async get(id: string) {
    return (await http.get<KnowledgeNode>(`/knowledge/${id}`)).data
  },
  async create(input: KnowledgeInput) {
    return (await http.post<KnowledgeNode>('/knowledge', input)).data
  },
  async update(id: string, input: Partial<KnowledgeInput>) {
    return (await http.patch<KnowledgeNode>(`/knowledge/${id}`, input)).data
  },
  async remove(id: string) {
    await http.delete(`/knowledge/${id}`)
  },
  async search(input: { query: string; project_id?: string; category?: string; status?: string; limit?: number }) {
    return (await http.post<{ items: KnowledgeNode[]; total: number }>('/knowledge/search', input)).data
  },
  async versions(id: string) {
    return (await http.get<{ items: KnowledgeVersion[] }>(`/knowledge/${id}/versions`)).data.items
  },
  async relations(id: string) {
    return (await http.get<{ items: KnowledgeRelation[] }>(`/knowledge/${id}/relations`)).data.items
  },
  async createRelation(id: string, input: { to_knowledge_id: string; relation_type: string }) {
    return (await http.post<KnowledgeRelation>(`/knowledge/${id}/relations`, input)).data
  },
  async removeRelation(relationId: string) {
    await http.delete(`/knowledge/relations/${relationId}`)
  },
}
