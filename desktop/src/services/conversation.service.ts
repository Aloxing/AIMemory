import { http, downloadApiFile } from './http'
import type { Conversation, Message } from '@/types/canonical'

export interface ConversationListParams {
  project_id?: string
  origin?: 'model_proxy' | 'standard'
  q?: string
  status?: string
  limit?: number
  offset?: number
  order?: 'asc' | 'desc'
}

export interface ImportInput {
  project_id: string
  title: string
  format: string
  data: any
}

export const conversationService = {
  async list(params: ConversationListParams = {}) {
    return (await http.get<{ items: Conversation[]; total: number }>('/conversations', { params })).data
  },
  async get(id: string) {
    return (await http.get<Conversation>(`/conversations/${id}`)).data
  },
  async create(input: { project_id?: string; title: string; status?: string; tags?: string[] }) {
    return (await http.post<Conversation>('/conversations', input)).data
  },
  async update(id: string, input: Partial<{ title: string; project_id: string | null; status: string; tags: string[] }>) {
    return (await http.patch<Conversation>(`/conversations/${id}`, input)).data
  },
  async remove(id: string) {
    await http.delete(`/conversations/${id}`)
  },
  async messages(id: string) {
    return (await http.get<{ items: Message[] }>(`/conversations/${id}/messages`)).data.items
  },
  async messagesPage(id: string, limit = 50, offset = 0, order: 'asc' | 'desc' = 'desc') {
    return (await http.get<{ items: Message[]; total: number }>(`/conversations/${id}/messages`, {
      params: { limit, offset, order },
    })).data
  },
  async addMessage(conversationId: string, input: any) {
    return (await http.post<Message>(`/conversations/${conversationId}/messages`, input)).data
  },
  async removeMessage(conversationId: string, messageId: string, projectId: string) {
    await http.delete(`/conversations/${conversationId}/messages/${messageId}`, { data: { project_id: projectId } })
  },
  async import(input: ImportInput) {
    return (
      await http.post<{ conversation: Conversation; run: any; warnings: string[] }>('/conversations/import', input, {
        timeout: 120000,
      })
    ).data
  },
  async exportFile(id: string, format: 'json' | 'markdown', includeReasoning = false) {
    return downloadApiFile(
      `/conversations/${id}/export`,
      `aimemory-conversation-${id}.${format === 'markdown' ? 'md' : 'json'}`,
      { format, include_reasoning: includeReasoning ? 'true' : 'false' },
    )
  },
}
