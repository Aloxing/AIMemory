import { t } from '@/i18n'
import axios, { AxiosError, type AxiosRequestConfig } from 'axios'
import { invoke } from '@tauri-apps/api/core'

export interface RuntimeInfo {
  base_url: string
  token: string
  host?: string
  port?: number
  preferred_port?: number
  port_fallback?: boolean
  version?: string
  data_dir?: string
}

export interface CorePortUpdate {
  preferred_port: number
  restart_required: boolean
}

let runtime: RuntimeInfo | null = null

export function isTauriRuntime(): boolean {
  return typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window
}

export async function initRuntime(): Promise<RuntimeInfo> {
  if (runtime) return runtime
  if (isTauriRuntime()) {
    const info = await invoke<RuntimeInfo>('service_info')
    if (!info?.base_url || !info?.token) {
      throw new Error(t('桌面服务未返回有效的本地 API 信息'))
    }
    runtime = { ...info, base_url: info.base_url.replace(/\/$/, '') }
    return runtime
  }
  const base = (import.meta.env.VITE_DEV_API_BASE || 'http://127.0.0.1:8787').replace(/\/$/, '')
  const token = import.meta.env.VITE_DEV_TOKEN || ''
  if (!token) {
    throw new Error(t('浏览器开发模式缺少 VITE_DEV_TOKEN。请参考 .env.example 配置后重新启动 Vite。'))
  }
  runtime = { base_url: base, token }
  return runtime
}

export function runtimeInfo(): RuntimeInfo {
  if (!runtime) throw new Error('AIMemory runtime has not been initialized')
  return runtime
}

export async function setCorePort(port: number): Promise<CorePortUpdate> {
  if (!isTauriRuntime()) throw new Error(t('固定端口仅在桌面应用中可配置'))
  const result = await invoke<CorePortUpdate>('set_core_port', { port })
  if (runtime) runtime.preferred_port = result.preferred_port
  return result
}

export async function clearWebviewCache(): Promise<boolean> {
  if (!isTauriRuntime()) return false
  await invoke('clear_webview_cache')
  return true
}

export interface RestoreOutcome {
  restored: boolean
  restarted: boolean
  service?: RuntimeInfo
  message: string
}

export interface DataMigrationOutcome {
  migrated: boolean
  restarted: boolean
  service?: RuntimeInfo
  message: string
  new_dir: string
  old_dir: string
  copied_files: number
  copied_bytes: number
  old_removed: boolean
  warnings: string[]
}

export async function restartCore(): Promise<RuntimeInfo> {
  if (!isTauriRuntime()) throw new Error(t('重启 Core 仅在桌面应用中可用'))
  const info = await invoke<RuntimeInfo>('restart_core')
  runtime = { ...info, base_url: info.base_url.replace(/\/$/, '') }
  return runtime
}

export async function saveBackupAs(name: string): Promise<string | null> {
  if (!isTauriRuntime()) throw new Error(t('另存为仅在桌面应用中可用'))
  return await invoke<string | null>('save_backup_as', { name })
}

export async function pickBackupFile(): Promise<string | null> {
  if (!isTauriRuntime()) throw new Error(t('选择数据库备份仅在桌面应用中可用'))
  return await invoke<string | null>('pick_backup_file')
}

export async function pickDataDirectory(): Promise<string | null> {
  if (!isTauriRuntime()) throw new Error(t('数据目录迁移仅在桌面应用中可用'))
  return await invoke<string | null>('pick_data_directory')
}

export async function migrateDataDirectory(target: string): Promise<DataMigrationOutcome> {
  if (!isTauriRuntime()) throw new Error(t('数据目录迁移仅在桌面应用中可用'))
  const outcome = await invoke<DataMigrationOutcome>('migrate_data_directory', { target })
  if (outcome.service) {
    runtime = { ...outcome.service, base_url: outcome.service.base_url.replace(/\/$/, '') }
  }
  return outcome
}

export async function restoreBackup(source: string, safety: string): Promise<RestoreOutcome> {
  if (!isTauriRuntime()) throw new Error(t('恢复数据库仅在桌面应用中可用'))
  return await invoke<RestoreOutcome>('restore_backup', { source, safety })
}

export function apiBaseUrl(): string {
  return runtimeInfo().base_url
}

export function serviceToken(): string {
  return runtimeInfo().token
}

export const http = axios.create({ timeout: 30000 })

let pendingHttpRequests = 0
let lastHttpActivity = Date.now()

function markHttpStart() {
  pendingHttpRequests += 1
  lastHttpActivity = Date.now()
}

function markHttpEnd() {
  pendingHttpRequests = Math.max(0, pendingHttpRequests - 1)
  lastHttpActivity = Date.now()
}

http.interceptors.request.use((config) => {
  const info = runtimeInfo()
  config.baseURL = `${info.base_url}/api/v1`
  config.headers = config.headers ?? {}
  config.headers['X-AIMemory-Token'] = info.token
  markHttpStart()
  return config
})

http.interceptors.response.use(
  (response) => {
    markHttpEnd()
    return response
  },
  (error) => {
    markHttpEnd()
    return Promise.reject(error)
  },
)

/**
 * Used by the boot-screen page warm-up. Resolves once all tracked Core calls
 * have finished and the connection has stayed quiet for a short window.
 */
export async function waitForNetworkIdle(quietMs = 450, timeoutMs = 15000): Promise<void> {
  const started = Date.now()
  while (Date.now() - started < timeoutMs) {
    if (pendingHttpRequests === 0 && Date.now() - lastHttpActivity >= quietMs) return
    await new Promise((resolve) => window.setTimeout(resolve, 60))
  }
}

export function apiErrorMessage(err: unknown): string {
  if (axios.isAxiosError(err)) {
    const ax = err as AxiosError<any>
    const payload = ax.response?.data
    if (payload?.error?.message) return payload.error.message
    if (typeof payload === 'string' && payload) return payload.slice(0, 300)
    if (ax.code === 'ECONNABORTED') return t('请求超时，Core Service 可能正忙或未响应。')
    if (!ax.response) return t('无法连接本地 Core Service，请确认服务已启动。')
    return t('请求失败（HTTP {0}）', ax.response.status)
  }
  if (err instanceof Error) return err.message
  if (typeof err === 'string' && err.trim()) return err
  return t('发生未知错误')
}

export async function fetchAttachmentBlob(attachmentId: string): Promise<Blob> {
  const res = await http.get(`/attachments/${attachmentId}/content`, { responseType: 'blob' })
  return res.data as Blob
}

function filenameFromDisposition(header: unknown, fallback: string): string {
  if (typeof header !== 'string') return fallback
  const utf8 = /filename\*=UTF-8''([^;]+)/i.exec(header)
  if (utf8?.[1]) {
    try {
      return decodeURIComponent(utf8[1])
    } catch {
      /* ignore malformed filename* */
    }
  }
  const plain = /filename="?([^";]+)"?/i.exec(header)
  return plain?.[1] ?? fallback
}

interface SaveFilePickerOptions {
  suggestedName?: string
  types?: Array<{ description?: string; accept: Record<string, string[]> }>
  excludeAcceptAllOption?: boolean
}

type SaveFilePicker = (options?: SaveFilePickerOptions) => Promise<FileSystemFileHandle>

interface PickResult {
  supported: boolean
  handle: FileSystemFileHandle | null
}

function getSaveFilePicker(): SaveFilePicker | null {
  if (typeof window === 'undefined') return null
  const picker = (window as unknown as { showSaveFilePicker?: SaveFilePicker }).showSaveFilePicker
  return typeof picker === 'function' ? picker : null
}

function saveFileTypes(name: string): SaveFilePickerOptions['types'] {
  const lower = name.toLowerCase()
  if (lower.endsWith('.json')) {
    return [{ description: t('JSON 文件'), accept: { 'application/json': ['.json'] } }]
  }
  if (lower.endsWith('.md')) {
    return [{ description: t('Markdown 文件'), accept: { 'text/markdown': ['.md'] } }]
  }
  return undefined
}

function isAbortError(err: unknown): boolean {
  return typeof err === 'object' && err !== null && 'name' in err && (err as { name?: string }).name === 'AbortError'
}

async function pickSaveHandle(name: string): Promise<PickResult> {
  const picker = getSaveFilePicker()
  if (!picker) return { supported: false, handle: null }
  try {
    const handle = await picker({
      suggestedName: name,
      types: saveFileTypes(name),
      excludeAcceptAllOption: false,
    })
    return { supported: true, handle }
  } catch (err) {
    if (isAbortError(err)) return { supported: true, handle: null }
    throw err
  }
}

async function writeBlobToHandle(handle: FileSystemFileHandle, blob: Blob): Promise<string> {
  const writable = await handle.createWritable()
  try {
    await writable.write(blob)
    await writable.close()
  } catch (err) {
    await writable.abort().catch(() => {})
    throw err
  }
  return handle.name || 'file'
}

function fallbackBlobDownload(blob: Blob, name: string): string {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.style.display = 'none'
  document.body.appendChild(a)
  a.click()
  a.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 1500)
  return name
}

/**
 * Save a blob through the OS "Save As" dialog when File System Access is
 * available, otherwise fall back to the browser download directory.
 * Returns null when the user cancels the dialog.
 */
export async function saveBlobFile(blob: Blob, suggestedName: string): Promise<string | null> {
  const picked = await pickSaveHandle(suggestedName)
  if (picked.supported) {
    if (!picked.handle) return null
    return writeBlobToHandle(picked.handle, blob)
  }
  return fallbackBlobDownload(blob, suggestedName)
}

export async function downloadApiFile(path: string, fallbackName: string, params?: Record<string, any>): Promise<string | null> {
  // Ask for the location before fetching so the picker still runs inside the
  // button click's user activation window.
  const picked = await pickSaveHandle(fallbackName)
  if (picked.supported && !picked.handle) return null

  const res = await http.get(path, { params, responseType: 'blob', timeout: 120000 })
  const blob = res.data as Blob
  const name = filenameFromDisposition(res.headers['content-disposition'], fallbackName)
  if (picked.handle) return writeBlobToHandle(picked.handle, blob)
  return fallbackBlobDownload(blob, name)
}

export async function getPublicJson<T = any>(path: string): Promise<T> {
  const info = runtimeInfo()
  const res = await axios.get<T>(`${info.base_url}${path}`, {
    headers: { 'X-AIMemory-Token': info.token },
    timeout: 30000,
  })
  return res.data
}

export function openApiUrl(): string {
  return `${apiBaseUrl()}/openapi.json`
}

export function apiRequest<T = any>(config: AxiosRequestConfig): Promise<T> {
  return http.request(config).then((r) => r.data as T)
}

export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    /* fall back below */
  }
  try {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    const ok = document.execCommand('copy')
    ta.remove()
    return ok
  } catch {
    return false
  }
}
