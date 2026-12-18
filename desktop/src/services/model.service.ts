import { http } from './http'
import type { CapabilityDetailInput, Model, ModelCapability, ModelConnectionTestResult, ModelProfile, Provider } from '@/types/model'

export interface ProviderInput {
  name: string
  base_url: string
  authentication_type: string
  enabled?: boolean
  supported_protocols: string[]
  api_key?: string
  clear_credential?: boolean
}

export interface ModelInput {
  provider_id: string
  model_name: string
  display_name: string
  protocols: string[]
  capabilities: Record<string, string>
  context_length?: number | null
  max_output_tokens?: number | null
  pricing?: Record<string, any>
  status?: string
  metadata?: Record<string, any>
}

export interface ModelUpdateInput {
  provider_id?: string
  model_name?: string
  display_name?: string
  protocols?: string[]
  capabilities?: Record<string, string>
  context_length?: number | null
  max_output_tokens?: number | null
  pricing?: Record<string, any>
  status?: string
  metadata?: Record<string, any>
}

export const modelService = {
  async providers() {
    return (await http.get<{ items: Provider[] }>('/providers')).data.items
  },
  async createProvider(input: ProviderInput) {
    return (await http.post<Provider>('/providers', input)).data
  },
  async updateProvider(id: string, input: Partial<ProviderInput>) {
    return (await http.patch<Provider>(`/providers/${id}`, input)).data
  },
  async removeProvider(id: string) {
    await http.delete(`/providers/${id}`)
  },
  async models(providerId?: string) {
    return (await http.get<{ items: Model[] }>('/models', { params: providerId ? { provider_id: providerId } : {} })).data.items
  },
  async getModel(id: string) {
    return (await http.get<Model>(`/models/${id}`)).data
  },
  async createModel(input: ModelInput) {
    return (await http.post<Model>('/models', input)).data
  },
  async updateModel(id: string, input: ModelUpdateInput) {
    return (await http.patch<Model>(`/models/${id}`, input)).data
  },
  async removeModel(id: string) {
    await http.delete(`/models/${id}`)
  },
  async capabilities(id: string) {
    return (await http.get<{ items: ModelCapability[] }>(`/models/${id}/capabilities`)).data.items
  },
  async setCapabilities(id: string, capabilities: CapabilityDetailInput[]) {
    return (await http.put<Model>(`/models/${id}/capabilities`, { capabilities })).data
  },
  async testConnection(id: string, protocol: string) {
    return (await http.post<ModelConnectionTestResult>(`/models/${id}/test`, { protocol }, { timeout: 40000 })).data
  },
  async profiles() {
    return (await http.get<{ items: ModelProfile[] }>('/model-profiles')).data.items
  },
  async createProfile(input: { name: string; description?: string; protocol?: string | null; config: Record<string, any> }) {
    return (await http.post<ModelProfile>('/model-profiles', input)).data
  },
  async updateProfile(id: string, input: Partial<{ name: string; description: string; protocol: string | null; config: Record<string, any> }>) {
    return (await http.patch<ModelProfile>(`/model-profiles/${id}`, input)).data
  },
  async removeProfile(id: string) {
    await http.delete(`/model-profiles/${id}`)
  },
  async duplicateProfile(id: string) {
    return (await http.post<ModelProfile>(`/model-profiles/${id}/duplicate`)).data
  },
}
