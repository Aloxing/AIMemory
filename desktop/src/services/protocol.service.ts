import { http } from './http'
import type { ChannelDefinition, ProtocolDefinition, Registry } from '@/types/protocol'

export const protocolService = {
  async list() {
    return (await http.get<{ items: ProtocolDefinition[] }>('/protocols')).data.items
  },
  async get(id: string) {
    return (await http.get<ProtocolDefinition>(`/protocols/${id}`)).data
  },
  async registry() {
    return (await http.get<Registry>('/registry')).data
  },
  async createChannel(input: { name: string; display_name: string; description: string; visibility: string; sort_order?: number; raw_provider_channels?: string[] }) {
    return (await http.post<ChannelDefinition>('/channels', input)).data
  },
  async updateChannel(id: string, input: Partial<{ display_name: string; description: string; visibility: string; sort_order: number }>) {
    return (await http.patch<ChannelDefinition>(`/channels/${id}`, input)).data
  },
}
