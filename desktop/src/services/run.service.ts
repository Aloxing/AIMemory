import { http } from './http'
import type {
  CanonicalItem,
  Conversation,
  Message,
  ModelRequestRecord,
  ModelResponseRecord,
  ModelRun,
  ReasoningRecord,
  StreamEvent,
  ToolCall,
  UsageRecord,
} from '@/types/canonical'

export const runService = {
  async list(params: { conversation_id?: string; project_id?: string; status?: string; q?: string; limit?: number; offset?: number; order?: 'asc' | 'desc' } = {}) {
    return (await http.get<{ items: ModelRun[]; total: number }>('/runs', { params })).data
  },
  async get(id: string) {
    return (await http.get<ModelRun>(`/runs/${id}`)).data
  },
  async events(id: string) {
    return (await http.get<{ items: StreamEvent[] }>(`/runs/${id}/events`)).data.items
  },
  async eventsPage(id: string, limit = 50, offset = 0) {
    return (await http.get<{ items: StreamEvent[]; total: number }>(`/runs/${id}/events`, { params: { limit, offset } })).data
  },
  async items(id: string) {
    return (await http.get<{ items: CanonicalItem[] }>(`/runs/${id}/items`)).data.items
  },
  async messages(id: string) {
    return (await http.get<{ items: Message[] }>(`/runs/${id}/messages`)).data.items
  },
  async reasoning(id: string) {
    return (await http.get<{ items: ReasoningRecord[] }>(`/runs/${id}/reasoning`)).data.items
  },
  async toolCalls(id: string) {
    return (await http.get<{ items: ToolCall[] }>(`/runs/${id}/tool-calls`)).data.items
  },
  async usage(id: string) {
    return (await http.get<{ items: UsageRecord[] }>(`/runs/${id}/usage`)).data.items
  },
  async request(id: string) {
    return (await http.get<ModelRequestRecord>(`/runs/${id}/request`)).data
  },
  async response(id: string) {
    return (await http.get<ModelResponseRecord>(`/runs/${id}/response`)).data
  },
  async conversation(id: string) {
    return (await http.get<Conversation>(`/conversations/${id}`)).data
  },
}
