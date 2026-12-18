import { http, downloadApiFile } from './http'
import type { ContextInput, ContextResult, ContextSnapshot, ContextSource, SnapshotInput } from '@/types/context'

export const contextService = {
  async assemble(input: ContextInput) {
    return (await http.post<ContextResult>('/context/assemble', input)).data
  },
  async snapshots(projectId?: string) {
    return (await http.get<{ items: ContextSnapshot[] }>('/context/snapshots', { params: projectId ? { project_id: projectId } : {} })).data.items
  },
  async getSnapshot(id: string) {
    return (await http.get<ContextSnapshot>(`/context/snapshots/${id}`)).data
  },
  async saveSnapshot(input: SnapshotInput) {
    return (await http.post<ContextSnapshot>('/context/snapshots', input)).data
  },
  async updateSnapshot(id: string, input: { title?: string; content_markdown?: string; context?: Record<string, string> }) {
    return (await http.patch<ContextSnapshot>(`/context/snapshots/${id}`, input)).data
  },
  async removeSnapshot(id: string) {
    await http.delete(`/context/snapshots/${id}`)
  },
  async exportSnapshot(id: string) {
    return downloadApiFile(`/context/snapshots/${id}/markdown`, `aimemory-context-${id}.md`)
  },
  async sources(id: string): Promise<ContextSource[]> {
    return (await http.get<{ items: any[] }>(`/context/snapshots/${id}/sources`)).data.items.map((s) => {
      const meta = s.metadata ?? {}
      return {
        type: s.source_type,
        id: s.source_id,
        title: meta.title,
        category: meta.category,
        status: meta.status,
        conversation_id: meta.conversation_id,
        message_ids: meta.message_ids,
      }
    })
  },
}
