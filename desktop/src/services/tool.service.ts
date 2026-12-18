import { http } from './http'
import type { ToolCall } from '@/types/canonical'
import type { ToolDefinition } from '@/types/tool'

export const toolService = {
  async definitions(projectId?: string) {
    return (await http.get<{ items: ToolDefinition[] }>('/tools', { params: projectId ? { project_id: projectId } : {} })).data.items
  },
  async getDefinition(id: string) {
    return (await http.get<ToolDefinition>(`/tools/${id}`)).data
  },
  async createDefinition(input: { project_id?: string; name: string; description: string; input_schema: any; version?: number; enabled?: boolean }) {
    return (await http.post<ToolDefinition>('/tools', input)).data
  },
  async updateDefinition(id: string, input: Partial<{ name: string; description: string; input_schema: any; version: number; enabled: boolean }>) {
    return (await http.patch<ToolDefinition>(`/tools/${id}`, input)).data
  },
  async removeDefinition(id: string) {
    await http.delete(`/tools/${id}`)
  },
  async calls(params: { run_id?: string; conversation_id?: string; status?: string } = {}) {
    return (await http.get<{ items: ToolCall[] }>('/tool-calls', { params })).data.items
  },
  async getCall(id: string) {
    return (await http.get<ToolCall>(`/tool-calls/${id}`)).data
  },
}
