import { http } from './http'
import type {
  APIAccessLog,
  APIKey,
  APIKeyUsageDetail,
  BackupInfo,
  DashboardStats,
  GlobalSearch,
  HealthResponse,
  MaintenanceResult,
  MCPInfo,
  SettingItem,
  SystemStatus,
} from '@/types/api'

export const systemService = {
  async health() {
    return (await http.get<HealthResponse>('/health')).data
  },
  async dashboard() {
    return (await http.get<DashboardStats>('/dashboard')).data
  },
  async status() {
    return (await http.get<SystemStatus>('/system/status')).data
  },
  async dataVersion() {
    return (await http.get<{ version: number }>('/system/version')).data.version
  },
  async backups() {
    return (await http.get<{ items: BackupInfo[] }>('/system/backups')).data.items
  },
  async createBackup() {
    return (await http.post<BackupInfo>('/system/backups')).data
  },
  async deleteBackup(name: string) {
    return (await http.delete(`/system/backups/${encodeURIComponent(name)}`)).data
  },
  async cleanupCache() {
    return (await http.post<MaintenanceResult>('/system/maintenance/cleanup-cache', null, { timeout: 180000 })).data
  },
  async cleanupJunk() {
    return (await http.post<MaintenanceResult>('/system/maintenance/cleanup-junk', null, { timeout: 300000 })).data
  },
  async pruneModelProxy() {
    return (await http.post<MaintenanceResult>('/system/maintenance/prune-model-proxy', null, { timeout: 900000 })).data
  },
  async clearData(confirm: string) {
    return (await http.post<MaintenanceResult>('/system/maintenance/clear-data', { confirm }, { timeout: 300000 })).data
  },
  async settings() {
    return (await http.get<{ items: SettingItem[] }>('/system/settings')).data.items
  },
  async updateSetting(key: string, value: any) {
    return (await http.put(`/system/settings/${key}`, { value })).data
  },
  async search(q: string, limit = 8) {
    return (await http.get<GlobalSearch>('/search', { params: { q, limit } })).data
  },
  async apiKeys() {
    return (await http.get<{ items: APIKey[]; scopes_available: string[] }>('/api-keys')).data
  },
  async apiKeyUsage(id: string, params: { from?: string; to?: string; bucket?: 'hour' | 'day' } = {}) {
    return (await http.get<APIKeyUsageDetail>(`/api-keys/${id}/usage`, { params })).data
  },
  async createApiKey(input: { name: string; scopes: string[]; project_ids: string[]; expires_at?: string }) {
    return (await http.post<{ key: APIKey; plaintext: string; notice: string }>('/api-keys', input)).data
  },
  async revokeApiKey(id: string) {
    await http.delete(`/api-keys/${id}`)
  },
  async purgeApiKey(id: string) {
    await http.delete(`/api-keys/${id}/purge`)
  },
  async mcpInfo() {
    return (await http.get<MCPInfo>('/mcp/info')).data
  },
  async accessLogs(limit = 100, offset = 0, q = '') {
    return (await http.get<{ items: APIAccessLog[]; total: number }>('/logs/access', {
      params: { limit, offset, q: q.trim() || undefined },
    })).data
  },
  async deleteAccessLogsBeforeDate(date: string) {
    return (await http.delete<{ deleted: number; scope: 'before'; date: string }>(`/logs/access/before/${encodeURIComponent(date)}`)).data
  },
  async clearAccessLogs() {
    return (await http.delete<{ deleted: number; scope: 'all' }>('/logs/access')).data
  },
}
