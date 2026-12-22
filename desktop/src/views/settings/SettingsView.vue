<script setup lang="ts">
import { language, setLanguage, t } from '@/i18n'

import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseSelect from '@/components/base/BaseSelect.vue'
import BaseCheckbox from '@/components/base/BaseCheckbox.vue'
import BaseInput from '@/components/base/BaseInput.vue'
import BaseDialog from '@/components/base/BaseDialog.vue'
import BaseSwitch from '@/components/base/BaseSwitch.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import JsonViewer from '@/components/data-view/JsonViewer.vue'
import KeyValueViewer from '@/components/data-view/KeyValueViewer.vue'
import CopyButton from '@/components/common/CopyButton.vue'
import { useTheme } from '@/composables/useTheme'
import { useSettingsStore, type ThemeMode } from '@/stores/settings'
import { useToastStore } from '@/stores/toast'
import { useAppStore } from '@/stores/app'
import { systemService } from '@/services/system.service'
import { projectService } from '@/services/project.service'
import { modelService } from '@/services/model.service'
import {
  apiErrorMessage,
  apiBaseUrl,
  clearWebviewCache,
  isTauriRuntime,
  migrateDataDirectory,
  openApiUrl,
  pickBackupFile,
  pickDataDirectory,
  restartCore,
  restoreBackup,
  runtimeInfo,
  saveBackupAs,
} from '@/services/http'
import type { APIAccessLog, BackupInfo, MaintenanceResult, MCPInfo, SettingItem, SystemStatus } from '@/types/api'
import type { Project } from '@/types/project'
import type { Provider } from '@/types/model'
import { formatBytes, formatDateTime, formatDuration, formatNumber, relativeTime } from '@/utils/format'

const route = useRoute()
const router = useRouter()
const toast = useToastStore()
const app = useAppStore()
const settingsStore = useSettingsStore()
const { theme, setTheme } = useTheme()

const sections = [
  { key: 'general', label: t('General'), icon: 'settings', hint: t('通用信息') },
  { key: 'appearance', label: t('Appearance'), icon: 'sun', hint: t('外观主题') },
  { key: 'database', label: t('Database'), icon: 'database', hint: t('SQLite 状态') },
  { key: 'storage', label: t('Storage'), icon: 'folder', hint: t('本地数据目录') },
  { key: 'security', label: t('Security'), icon: 'shield', hint: t('认证与权限') },
  { key: 'providers', label: t('Model Providers'), icon: 'cpu', hint: t('供应商概览') },
  { key: 'api', label: t('API Server'), icon: 'globe', hint: t('本地 HTTP API') },
  { key: 'mcp', label: t('MCP Server'), icon: 'braces', hint: t('外部 AI 接入') },
  { key: 'backup', label: t('Backup'), icon: 'archive', hint: t('数据库备份') },
  { key: 'import-export', label: t('Import / Export'), icon: 'upload', hint: t('数据迁移') },
  { key: 'maintenance', label: t('Maintenance'), icon: 'trash', hint: t('缓存、垃圾与业务数据') },
  { key: 'logs', label: t('Logs'), icon: 'terminal', hint: t('访问日志') },
  { key: 'about', label: t('About'), icon: 'info', hint: t('版本与状态') },
]
const quickSettings = [
  { key: 'appearance', label: t('外观主题'), hint: t('深色 / 浅色 / 跟随系统'), icon: 'sun' },
  { key: 'backup', label: t('数据库备份'), hint: t('创建、恢复与删除'), icon: 'archive' },
  { key: 'maintenance', label: t('数据维护'), hint: t('缓存、垃圾与业务数据'), icon: 'trash' },
  { key: 'logs', label: t('访问日志'), hint: t('Core API / MCP 请求记录'), icon: 'terminal' },
]
const allowedSections = sections.map((s) => s.key)
const activeSection = computed({
  get: () => {
    const q = String(route.query.section || 'general')
    return allowedSections.includes(q) ? q : 'general'
  },
  set: (value: string) => {
    void router.replace({ query: { ...route.query, section: value } })
  },
})
const activeMeta = computed(() => sections.find((s) => s.key === activeSection.value) || sections[0])

const loading = ref(false)
const error = ref('')
const status = ref<SystemStatus | null>(null)
const settingsItems = ref<SettingItem[]>([])
const providers = ref<Provider[]>([])
const projects = ref<Project[]>([])
const backups = ref<BackupInfo[]>([])
const mcpInfo = ref<MCPInfo | null>(null)
const accessLogs = ref<APIAccessLog[]>([])
const accessTotal = ref(0)
const backupsError = ref('')
const logsError = ref('')
const creatingBackup = ref(false)
const exporting = ref(false)
const exportProjectId = ref('')
const includeReasoning = ref(false)
const cacheCleanOpen = ref(false)
const junkCleanOpen = ref(false)
const clearDataOpen = ref(false)
const cleaningCache = ref(false)
const cleaningJunk = ref(false)
const clearingData = ref(false)
const clearConfirm = ref('')
const maintenanceResult = ref<MaintenanceResult | null>(null)
const restoreDialogOpen = ref(false)
const restoringDatabase = ref(false)
const pendingRestoreSource = ref('')
const pendingRestoreLabel = ref('')
const backupDeleteTarget = ref<BackupInfo | null>(null)
const deletingBackup = ref(false)
const lanSwitchOpen = ref(false)
const pendingLanEnabled = ref(false)
const switchingNetwork = ref(false)
const migrateDialogOpen = ref(false)
const migrateTarget = ref('')
const migratingData = ref(false)
const proxyLimitMb = ref('1024')
const proxyMaxRecords = ref('2000')
const savingRetention = ref(false)
const pruningProxy = ref(false)
let retentionHydrated = false

const projectOptions = computed(() => projects.value.map((p) => ({ value: p.id, label: p.name })))
const canClearData = computed(() => clearConfirm.value.trim() === 'DELETE')
const desktopRuntime = isTauriRuntime() ? runtimeInfo() : null
const generalSettings = computed(() => settingsItems.value.find((s) => s.key === 'general')?.value || null)
const securitySettings = computed(() => settingsItems.value.find((s) => s.key === 'security')?.value || null)
const retentionSettings = computed(() => settingsItems.value.find((s) => s.key === 'retention')?.value || null)
const lanAccessEnabled = computed(() => securitySettings.value?.bind_loopback_only === false)
const apiBase = computed(() => apiBaseUrl())

const themeOptions: Array<{ value: ThemeMode; label: string; description: string; icon: string }> = [
  { value: 'dark', label: t('深色主题'), description: t('默认主题。近黑画布、石墨面板与翠绿强调，适合长时间使用。'), icon: 'moon' },
  { value: 'light', label: t('浅色主题'), description: t('中性浅色面板与深绿强调，适合明亮环境。'), icon: 'sun' },
  { value: 'system', label: t('跟随系统'), description: t('随 Windows 应用/系统主题自动切换深色与浅色。'), icon: 'monitor' },
]

const languageOptions = [
  { value: 'zh', label: t('简体中文') },
  { value: 'en', label: t('英文') },
]

function changeLanguage(value: string) {
  if ((value !== 'zh' && value !== 'en') || value === language.value) return
  setLanguage(value)
  window.location.reload()
}

async function loadAll(showSpinner = true) {
  if (showSpinner) loading.value = true
  error.value = ''
  try {
    const [st, sets, provs, projs, mcp] = await Promise.all([
      systemService.status(),
      systemService.settings().catch(() => []),
      modelService.providers().catch(() => []),
      projectService.list().catch(() => ({ items: [], total: 0 })),
      systemService.mcpInfo().catch(() => null),
    ])
    status.value = st
    app.serviceStatus = st
    settingsItems.value = sets
    hydrateRetentionSettings()
    providers.value = provs
    projects.value = projs.items
    mcpInfo.value = mcp
    if (!exportProjectId.value) exportProjectId.value = projects.value[0]?.id || ''
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
  await Promise.all([loadBackups(), loadLogs()])
}

async function loadBackups() {
  backupsError.value = ''
  try {
    backups.value = await systemService.backups()
  } catch (err) {
    backupsError.value = apiErrorMessage(err)
  }
}

async function loadLogs() {
  logsError.value = ''
  try {
    const res = await systemService.accessLogs(20, 0)
    accessLogs.value = res.items
    accessTotal.value = res.total
  } catch (err) {
    logsError.value = apiErrorMessage(err)
  }
}

function hydrateRetentionSettings() {
  if (retentionHydrated) return
  const settings = retentionSettings.value || {}
  proxyLimitMb.value = String(settings.model_proxy_max_mb ?? 1024)
  proxyMaxRecords.value = String(settings.model_proxy_max_records ?? 2000)
  retentionHydrated = true
}

function parseNonNegativeInteger(value: string): number | null {
  const trimmed = value.trim()
  if (!/^\d+$/.test(trimmed)) return null
  const parsed = Number(trimmed)
  return Number.isSafeInteger(parsed) ? parsed : null
}

async function saveRetention() {
  const maxMB = parseNonNegativeInteger(proxyLimitMb.value)
  const maxRecords = parseNonNegativeInteger(proxyMaxRecords.value)
  if (maxMB === null || maxRecords === null) {
    toast.error(t('保存失败'), t('请输入不小于 0 的整数'))
    return
  }
  savingRetention.value = true
  try {
    await systemService.updateSetting('retention', {
      model_proxy_max_mb: maxMB,
      model_proxy_max_records: maxRecords,
    })
    toast.success(t('保留策略已保存'), t('超出上限的旧模型代理记录内容已清理，Token 用量统计保留；可执行“立即清理并压缩”回收磁盘空间'))
    retentionHydrated = false
    await loadAll(false)
  } catch (err) {
    toast.error(t('保存保留策略失败'), apiErrorMessage(err))
  } finally {
    savingRetention.value = false
  }
}

async function runProxyRetention() {
  if (pruningProxy.value) return
  pruningProxy.value = true
  try {
    const result = await systemService.pruneModelProxy()
    maintenanceResult.value = result
    if (result.warnings?.length) {
      toast.warning(t('模型代理记录已清理，但存在提示'), result.warnings.join('；'))
    } else {
      toast.success(
        t('模型代理记录已清理'),
        t('{0} 条记录内容 · 数据库已压缩 · 历史用量统计已保留', result.model_proxy_conversations_compacted || 0),
      )
    }
    await loadAll(false)
  } catch (err) {
    toast.error(t('清理模型代理记录失败'), apiErrorMessage(err))
  } finally {
    pruningProxy.value = false
  }
}

onMounted(() => {
  void settingsStore.loadBackendSettings()
  void loadAll()
})

watch(activeSection, (section) => {
  if (section === 'logs') void loadLogs()
  if (section === 'backup') void loadBackups()
})

async function createBackup() {
  creatingBackup.value = true
  try {
    const info = await systemService.createBackup()
    toast.success(t('数据库备份已创建'), info.name)
    await loadBackups()
  } catch (err) {
    toast.error(t('创建备份失败'), apiErrorMessage(err))
  } finally {
    creatingBackup.value = false
  }
}

async function handleSaveBackupAs(backup: BackupInfo) {
  if (!desktopRuntime) {
    toast.error(t('另存为不可用'), t('请在桌面应用中操作'))
    return
  }
  try {
    const savedPath = await saveBackupAs(backup.name)
    if (savedPath) toast.success(t('备份已另存为'), savedPath)
  } catch (err) {
    toast.error(t('另存为失败'), apiErrorMessage(err))
  }
}

function requestRestoreBackup(source: string, label?: string) {
  pendingRestoreSource.value = source
  pendingRestoreLabel.value = label || source.split(/[\\/]/).pop() || source
  restoreDialogOpen.value = true
}

async function chooseBackupFile() {
  if (!desktopRuntime) {
    toast.error(t('从文件恢复不可用'), t('请在桌面应用中操作'))
    return
  }
  try {
    const path = await pickBackupFile()
    if (path) requestRestoreBackup(path)
  } catch (err) {
    toast.error(t('选择备份文件失败'), apiErrorMessage(err))
  }
}

function reloadAfterCoreRestart(delayMs: number) {
  window.setTimeout(() => window.location.reload(), delayMs)
}

async function confirmRestoreBackup() {
  if (restoringDatabase.value || !pendingRestoreSource.value) return
  restoringDatabase.value = true
  const source = pendingRestoreSource.value
  try {
    const safety = await systemService.createBackup()
    const outcome = await restoreBackup(source, safety.name)
    if (outcome.restored) {
      restoreDialogOpen.value = false
      toast.success(t('数据库已恢复'), t('Core 已重启；恢复前安全备份：{0}', safety.name))
      reloadAfterCoreRestart(900)
      return
    }
    restoreDialogOpen.value = false
    toast.error(t('数据库恢复失败'), outcome.message)
    if (outcome.restarted) reloadAfterCoreRestart(1800)
  } catch (err) {
    toast.error(t('数据库恢复失败'), apiErrorMessage(err))
  } finally {
    restoringDatabase.value = false
  }
}

async function chooseDataDirectory() {
  if (!desktopRuntime) {
    toast.error(t('数据迁移不可用'), t('数据目录迁移仅支持桌面应用'))
    return
  }
  try {
    const target = await pickDataDirectory()
    if (!target) return
    const normalize = (value: string) => value.replace(/[\\/]+$/, '').toLowerCase()
    if (status.value?.data_dir && normalize(target) === normalize(status.value.data_dir)) {
      toast.error(t('目录无效'), t('请选择一个不同于当前数据目录的空文件夹'))
      return
    }
    migrateTarget.value = target
    migrateDialogOpen.value = true
  } catch (err) {
    toast.error(t('选择数据目录失败'), apiErrorMessage(err))
  }
}

async function confirmMigrateData() {
  if (!migrateTarget.value || migratingData.value) return
  migratingData.value = true
  try {
    const outcome = await migrateDataDirectory(migrateTarget.value)
    migrateDialogOpen.value = false
    if (outcome.migrated) {
      toast.success(t('数据迁移完成'), outcome.message)
      if (outcome.warnings?.length) {
        toast.warning(t('迁移已完成，但存在提示'), outcome.warnings.join('；'))
      }
      reloadAfterCoreRestart(1000)
      return
    }
    toast.error(t('数据迁移失败'), outcome.message)
    if (outcome.warnings?.length) {
      toast.warning(t('迁移失败提示'), outcome.warnings.join('；'))
    }
    if (outcome.restarted) {
      reloadAfterCoreRestart(1400)
    } else {
      await refreshStatus()
    }
  } catch (err) {
    toast.error(t('数据迁移失败'), apiErrorMessage(err))
  } finally {
    migratingData.value = false
  }
}

async function confirmDeleteBackup() {
  const target = backupDeleteTarget.value
  if (!target || deletingBackup.value) return
  deletingBackup.value = true
  try {
    await systemService.deleteBackup(target.name)
    backupDeleteTarget.value = null
    toast.success(t('备份已删除'), target.name)
    await loadBackups()
  } catch (err) {
    toast.error(t('删除备份失败'), apiErrorMessage(err))
  } finally {
    deletingBackup.value = false
  }
}

function requestLanToggle(enabled: boolean) {
  if (switchingNetwork.value) return
  pendingLanEnabled.value = enabled
  lanSwitchOpen.value = true
}

async function applyLanAccess() {
  if (switchingNetwork.value) return
  if (!securitySettings.value) {
    toast.error(t('切换局域网访问失败'), t('安全设置尚未加载，请刷新后重试'))
    return
  }
  switchingNetwork.value = true
  try {
    const next = { ...securitySettings.value, bind_loopback_only: !pendingLanEnabled.value }
    await systemService.updateSetting('security', next)
    await restartCore()
    lanSwitchOpen.value = false
    toast.success(
      pendingLanEnabled.value ? t('局域网访问已启用') : t('局域网访问已关闭'),
      pendingLanEnabled.value ? t('Core 已重启并监听所有网卡；请为局域网客户端配置 API Key。') : t('Core 已重启并仅监听 127.0.0.1。'),
    )
    reloadAfterCoreRestart(900)
  } catch (err) {
    toast.error(t('切换局域网访问失败'), apiErrorMessage(err))
  } finally {
    switchingNetwork.value = false
  }
}

async function exportProject() {
  if (!exportProjectId.value) return
  exporting.value = true
  try {
    const name = await projectService.exportProject(exportProjectId.value, includeReasoning.value)
    if (name) toast.success(t('项目已导出'), name)
  } catch (err) {
    toast.error(t('导出项目失败'), apiErrorMessage(err))
  } finally {
    exporting.value = false
  }
}

function snapshotLocalStorage(): Array<[string, string]> {
  try {
    return Object.keys(window.localStorage).map((key) => [key, window.localStorage.getItem(key) || ''])
  } catch {
    return []
  }
}

function restoreLocalStorage(snapshot: Array<[string, string]>) {
  try {
    for (const [key, value] of snapshot) window.localStorage.setItem(key, value)
  } catch {
    // Cache clearing can continue even when storage access is unavailable.
  }
}

function wait(ms: number): Promise<void> {
  return new Promise((resolve) => window.setTimeout(resolve, ms))
}

async function refreshStatus() {
  try {
    const st = await systemService.status()
    status.value = st
    app.serviceStatus = st
  } catch {
    // The cleanup result is already available; status will refresh on the next visit.
  }
}

async function runCacheCleanup() {
  if (cleaningCache.value) return
  cleaningCache.value = true
  const snapshot = snapshotLocalStorage()
  try {
    const result = await systemService.cleanupCache()
    let webviewCleared = false
    let webviewError = ''
    try {
      webviewCleared = await clearWebviewCache()
    } catch (err) {
      webviewError = apiErrorMessage(err)
    }
    if (webviewCleared) await wait(2500)
    const warnings = [...(result.warnings || [])]
    if (webviewError) warnings.push(t('WebView 缓存清理失败: {0}', webviewError))
    maintenanceResult.value = {
      ...result,
      message: webviewCleared ? t('Core 缓存与 WebView 缓存已清理') : t('缓存目录已清理'),
      warnings,
    }
    cacheCleanOpen.value = false
    if (webviewError) {
      toast.error(t('WebView 缓存清理失败'), webviewError)
    } else {
      toast.success(t('缓存已清理'), webviewCleared ? t('Core cache 与 WebView 缓存已清理') : result.message)
    }
  } catch (err) {
    toast.error(t('清理缓存失败'), apiErrorMessage(err))
  } finally {
    restoreLocalStorage(snapshot)
    cleaningCache.value = false
  }
}

async function runJunkCleanup() {
  if (cleaningJunk.value) return
  cleaningJunk.value = true
  try {
    const result = await systemService.cleanupJunk()
    maintenanceResult.value = result
    junkCleanOpen.value = false
    const parts: string[] = []
    if (result.files_removed) parts.push(t('{0} 个文件 · {1}', formatNumber(result.files_removed), formatBytes(result.bytes_freed)))
    if (result.vacuumed) parts.push(t('SQLite 已压缩'))
    if (!parts.length) parts.push(result.message)
    if (result.warnings?.length) {
      toast.warning(t('垃圾已清理，但存在提示'), result.warnings.join('；'))
    } else {
      toast.success(t('垃圾已清理'), parts.join(' · '))
    }
    await refreshStatus()
  } catch (err) {
    toast.error(t('清理垃圾失败'), apiErrorMessage(err))
  } finally {
    cleaningJunk.value = false
  }
}

function openClearDataDialog() {
  clearConfirm.value = ''
  clearDataOpen.value = true
}

async function runClearData() {
  if (!canClearData.value || clearingData.value) return
  clearingData.value = true
  try {
    const result = await systemService.clearData(clearConfirm.value.trim())
    maintenanceResult.value = result
    clearDataOpen.value = false
    toast.success(t('业务数据已清除'), t('应用将重新加载'))
    window.setTimeout(() => {
      window.location.hash = '#/'
      window.location.reload()
    }, 900)
  } catch (err) {
    toast.error(t('清除数据失败'), apiErrorMessage(err))
  } finally {
    clearingData.value = false
  }
}

function generalRows() {
  const s = status.value
  if (!s) return []
  return [
    { label: t('产品'), value: 'AIMemory' },
    { label: t('Core Service 版本'), value: `v${s.version}` },
    { label: t('API 版本'), value: 'v1' },
    { label: t('Schema 版本'), value: `v${s.schema_version}` },
    { label: t('服务启动时间'), value: formatDateTime(s.started_at, { seconds: true }) },
    { label: t('认证模式'), value: s.auth_mode },
    { label: t('默认数据目录'), value: s.data_dir, mono: true },
    { label: t('本地优先策略'), value: s.bind_loopback_only ? t('仅监听回环地址') : t('主动监听 {0}', s.host) },
  ]
}

function dbRows() {
  const s = status.value
  if (!s) return []
  return [
    { label: t('数据库'), value: 'SQLite' },
    { label: t('Schema 版本'), value: String(s.schema_version) },
    { label: t('数据库文件'), value: s.database_path, mono: true },
    { label: t('数据库大小'), value: formatBytes(s.database_size_bytes) },
    { label: t('Journal mode'), value: 'WAL' },
    { label: t('全文检索'), value: 'SQLite FTS5 (trigram)' },
    { label: t('迁移管理'), value: t('schema_migrations · 启动时自动执行') },
    { label: t('备份方式'), value: t('VACUUM INTO 一致性快照') },
  ]
}

function storageRows() {
  const s = status.value
  if (!s) return []
  return [
    { label: t('数据根目录'), value: s.data_dir, mono: true },
    { label: t('总占用'), value: formatBytes(s.storage_bytes) },
    { label: t('数据库占用'), value: formatBytes(s.database_size_bytes) },
    { label: t('附件数量'), value: formatNumber(s.attachment_count) },
    { label: t('附件目录'), value: 'attachments/{images,audio,video,documents}', mono: true },
    { label: t('原始数据目录'), value: 'raw/{requests,responses,stream-events}', mono: true },
    { label: t('导出方式'), value: t('系统“另存为”对话框，由用户选择位置') },
    { label: t('备份目录'), value: 'exports/backups', mono: true },
    { label: t('缓存/日志'), value: 'cache/ · logs/', mono: true },
  ]
}

function securityRows() {
  const s = status.value
  if (!s) return []
  return [
    { label: t('监听地址'), value: `${s.host}:${s.port}` },
    { label: t('仅本机监听'), value: s.bind_loopback_only ? t('是（推荐）') : t('否 - 用户已主动开放') },
    { label: t('内部认证'), value: t('每次安装持久化服务令牌 + Tauri 内存传递') },
    { label: t('外部认证'), value: t('API Key（amk_ 前缀，SHA-256 哈希存储，scope + 项目授权）') },
    { label: t('供应商密钥'), value: t('操作系统凭据存储，仅数据库保存 credential_ref') },
    { label: t('推理数据访问'), value: t('默认从 API 响应与上下文中移除，需要 reasoning:read') },
    { label: t('CORS'), value: s.bind_loopback_only ? t('仅允许 loopback 与 Tauri WebView origin') : t('局域网模式：允许任意 http(s) origin') },
  ]
}

function apiRows() {
  const s = status.value
  if (!s) return []
  return [
    { label: t('Base URL'), value: apiBase.value, mono: true },
    { label: t('Bind Host'), value: s.host, mono: true },
    { label: t('当前端口'), value: s.port ? String(s.port) : '—', mono: true },
    { label: t('固定端口'), value: desktopRuntime?.preferred_port ? `${desktopRuntime.preferred_port}${desktopRuntime.port_fallback ? t('（本次已回退）') : ''}` : '—', mono: true },
    { label: t('OpenAPI 3.1'), value: openApiUrl(), mono: true },
    { label: t('健康检查'), value: `${apiBase.value}/api/v1/health`, mono: true },
    { label: t('MCP Endpoint'), value: `${apiBase.value}/mcp` },
  ]
}

const limitations = [
  { title: t('反向协议转换'), detail: t('已实现 Provider → Canonical 的导入规范化与同协议模型代理；尚未实现向目标 Provider 的跨协议请求转换与响应重组。') },
  { title: t('模型工具执行器'), detail: t('Tool Call / Tool Result 可完整保存与查看，MCP 工具可执行；模型发起的本地工具不会自动运行或自动审批。') },
  { title: t('模型代理范围'), detail: t('已提供 /v1/chat/completions、/v1/responses、/v1/models 的同协议转发与 SSE 透传；Anthropic / Gemini 等跨协议转换、请求重试尚未实现。') },
  { title: t('项目完整导入'), detail: t('当前支持导入 Provider 对话 JSON；尚未实现把导出的 project JSON 一键还原为项目。') },
  { title: t('流式 SSE 原始文本导入'), detail: t('导入页面直接解析原始 SSE 文本流尚未实现；模型代理的实时 SSE 转发会保存 stream_events。') },
  { title: t('模型与 Profile 持久绑定'), detail: t('Profile 目前是可复用配置起点；模型详情可查看匹配情况，但尚未保存模型级 profile_id 绑定。') },
  { title: t('PostgreSQL / pgvector / 向量检索'), detail: t('第一版使用 SQLite + FTS5；高级向量检索、知识图谱、多设备同步与远程部署属于后续阶段。') },
]

const capabilities = [
  { title: t('统一 Canonical Schema'), detail: t('Role、Channel、Content Parts、Canonical Items、Messages、Model Runs、流式事件、推理记录、工具调用与原始 payload。'), tone: 'success' },
  { title: t('协议导入适配器'), detail: 'OpenAI Chat Completions / Responses、Anthropic Messages、DeepSeek Chat / Responses、OpenAI Compatible、Custom Raw。', tone: 'success' },
  { title: t('推理配置分离'), detail: t('mode / effort / budget / summary / visibility / configured 与 Provider 返回内容、摘要、不透明状态分开保存。'), tone: 'success' },
  { title: t('模型目录与能力'), detail: t('Provider、Model、能力明细（状态、API 版本、支持参数/值、来源、验证时间）与 Model Profiles。'), tone: 'success' },
  { title: t('模型代理 API'), detail: t('OpenAI 兼容 /v1/chat/completions、/v1/responses 与 /v1/models；同协议转发、SSE 实时返回、逐请求上下文上限与思考强度控制，调用写入对话与模型运行记录。'), tone: 'success' },
  { title: t('知识与上下文'), detail: t('项目知识、版本、来源、关系；按任务组装上下文，预算控制、来源追溯、快照与 Markdown 导出。'), tone: 'success' },
  { title: t('开放 API / MCP'), detail: t('OpenAPI 3.1、API Key、scope、项目授权、访问日志；20 个 MCP 工具（含 save_conversation、追加纠错与逐轮观察者记录）与 REST 共用核心服务。'), tone: 'success' },
  { title: t('本地优先与备份'), detail: t('SQLite + 文件存储目录、WAL、备份（VACUUM INTO）、Tauri 进程生命周期管理。'), tone: 'success' },
  { title: t('Tauri 2 Windows 桌面'), detail: t('总览仪表盘、快速创建、可拖拽数据详情面板、多标签、主题切换与底部实时服务状态。'), tone: 'success' },
]

useLiveRefresh(() => loadAll(false), {
  enabled: () =>
    !loading.value &&
    !creatingBackup.value &&
    !exporting.value &&
    !restoringDatabase.value &&
    !deletingBackup.value &&
    !switchingNetwork.value &&
    !migratingData.value,
})
</script>

<template>
  <div class="page page--fit">
    <PageHeader
      :title='t("设置")'
      :subtitle='t("查看本地 Core Service、数据库、存储、安全策略与导出备份。主题与外观只保存在本机 WebView 的 localStorage。")'
    >
      <template #actions>
        <BaseButton icon="refresh" :loading="loading" @click="loadAll()">{{ t("刷新") }}</BaseButton>
      </template>
    </PageHeader>

    <ErrorBanner v-if="error" :message="error" @retry="loadAll()" />

    <div v-if="status" class="settings-summary">
      <button
        type="button"
        class="settings-summary__card panel"
        :class="{ 'is-active': activeSection === 'general' }"
        @click="activeSection = 'general'"
      >
        <span class="settings-summary__icon"><Icon name="play2" :size="15" /></span>
        <span class="settings-summary__copy">
          <span class="settings-summary__label">{{ t("Core Service") }}</span>
          <strong>{{ t("v") }}{{ status.version }}</strong>
          <span class="settings-summary__hint">{{ status.host }}:{{ status.port }} {{ t("· 运行中") }}</span>
        </span>
      </button>
      <button
        type="button"
        class="settings-summary__card panel"
        :class="{ 'is-active': activeSection === 'database' }"
        @click="activeSection = 'database'"
      >
        <span class="settings-summary__icon"><Icon name="database" :size="15" /></span>
        <span class="settings-summary__copy">
          <span class="settings-summary__label">{{ t("Database") }}</span>
          <strong>{{ formatBytes(status.database_size_bytes) }}</strong>
          <span class="settings-summary__hint">{{ t("SQLite · schema v") }}{{ status.schema_version }}</span>
        </span>
      </button>
      <button
        type="button"
        class="settings-summary__card panel"
        :class="{ 'is-active': activeSection === 'storage' }"
        @click="activeSection = 'storage'"
      >
        <span class="settings-summary__icon"><Icon name="folder" :size="15" /></span>
        <span class="settings-summary__copy">
          <span class="settings-summary__label">{{ t("Storage") }}</span>
          <strong>{{ formatBytes(status.storage_bytes) }}</strong>
          <span class="settings-summary__hint">{{ formatNumber(status.attachment_count) }} {{ t("个附件") }}</span>
        </span>
      </button>
      <button
        type="button"
        class="settings-summary__card panel"
        :class="{ 'is-active': activeSection === 'security' }"
        @click="activeSection = 'security'"
      >
        <span class="settings-summary__icon"><Icon name="shield" :size="15" /></span>
        <span class="settings-summary__copy">
          <span class="settings-summary__label">{{ t("Security") }}</span>
          <strong>{{ status.bind_loopback_only ? t('仅本机') : t('局域网') }}</strong>
          <span class="settings-summary__hint">{{ status.auth_mode }}</span>
        </span>
      </button>
    </div>

    <div class="fit-region">
    <div class="settings-layout">
      <aside class="settings-nav panel">
        <button
          v-for="s in sections"
          :key="s.key"
          type="button"
          class="settings-nav__item"
          :class="{ 'is-active': activeSection === s.key }"
          @click="activeSection = s.key"
        >
          <Icon :name="s.icon" :size="15" />
          <span class="grow">
            <span class="settings-nav__label">{{ s.label }}</span>
            <span class="settings-nav__hint">{{ s.hint }}</span>
          </span>
          <Icon v-if="activeSection === s.key" name="chevron-right" :size="12" />
        </button>
      </aside>

      <section class="settings-content panel">
        <header class="settings-content__head">
          <div class="eyebrow">{{ activeMeta.label }}</div>
          <h2>{{ activeMeta.hint }}</h2>
        </header>

        <div class="settings-body">
          <div v-if="loading && !status" class="loading-line"><span class="spinner" /> {{ t("正在读取服务状态…") }}</div>

          <!-- General -->
          <template v-else-if="activeSection === 'general'">
            <div v-if="status" class="detail-block">
              <KeyValueViewer :items="generalRows()" />
              <div class="divider" />
              <div class="section-heading"><h2>{{ t("后端应用设置") }}</h2><span class="meta">{{ t("app_settings · 可通过 /api/v1/system/settings 更新") }}</span></div>
              <div class="two-col">
                <div class="panel inset-card">
                  <div class="inset-card__head">{{ t("general") }}</div>
                  <JsonViewer :value="generalSettings || {}" :default-depth="2" max-height="220px" />
                </div>
                <div class="callout callout--info">
                  <Icon name="info" :size="14" />
                  <span>{{ t("主题偏好存储在浏览器 localStorage，不写入 SQLite；模型、API Key、知识、对话等业务数据全部保存在本地数据目录。") }}</span>
                </div>
              </div>
              <div class="divider" />
              <div class="section-heading"><h2>{{ t("快捷入口") }}</h2><span class="meta">{{ t("常用设置与维护") }}</span></div>
              <div class="settings-shortcuts">
                <button
                  v-for="item in quickSettings"
                  :key="item.key"
                  type="button"
                  class="settings-shortcut panel"
                  @click="activeSection = item.key"
                >
                  <span class="settings-shortcut__icon"><Icon :name="item.icon" :size="15" /></span>
                  <span class="settings-shortcut__copy">
                    <strong>{{ item.label }}</strong>
                    <span>{{ item.hint }}</span>
                  </span>
                </button>
              </div>
            </div>
            <EmptyState v-else icon="alert" :title='t("无法读取状态")' compact />
          </template>

          <!-- Appearance -->
          <template v-else-if="activeSection === 'appearance'">
            <div class="theme-grid">
              <button
                v-for="opt in themeOptions"
                :key="opt.value"
                type="button"
                class="theme-card"
                :class="{ 'is-active': theme === opt.value }"
                @click="setTheme(opt.value)"
              >
                <div class="theme-card__preview" :class="`theme-card__preview--${opt.value}`">
                  <div class="theme-card__preview-top" />
                  <div class="theme-card__preview-body">
                    <div class="theme-card__preview-side" />
                    <div class="theme-card__preview-main">
                      <span /><span /><span />
                    </div>
                  </div>
                </div>
                <div class="row gap-6 mt-12">
                  <Icon :name="opt.icon" :size="15" />
                  <strong>{{ opt.label }}</strong>
                  <BaseBadge v-if="theme === opt.value" tone="accent">{{ t("当前") }}</BaseBadge>
                </div>
                <p>{{ opt.description }}</p>
              </button>
            </div>
            <section class="panel inset-card mt-16">
              <div class="row-between wrap gap-12">
                <div>
                  <div class="section-heading" style="margin-bottom: 2px"><h2>{{ t('界面语言') }}</h2></div>
                  <div class="field-hint">{{ t('选择界面语言。切换后应用会自动重新加载。') }}</div>
                </div>
                <BaseSelect
                  :model-value="language"
                  :options="languageOptions"
                  style="width: 200px"
                  @update:model-value="changeLanguage"
                />
              </div>
            </section>
            <div class="callout callout--info mt-16">
              <Icon name="info" :size="14" />
              <span>{{ t("主题使用 CSS Variables 切换。ECharts 图表会随 resolved theme 重建配色；不需要重启应用。当前解析为：") }}{{ settingsStore.resolvedTheme === 'dark' ? t('深色 Dark') : t('浅色 Light') }}{{ t("。") }}</span>
            </div>
          </template>

          <!-- Database -->
          <template v-else-if="activeSection === 'database'">
            <KeyValueViewer :items="dbRows()" />
            <div class="callout callout--info mt-16">
              <Icon name="info" :size="14" />
              <span>{{ t("数据库迁移文件嵌入在 Go Core Service 中，启动时自动执行未应用的迁移。SQLite 启用 WAL；FTS5 trigram 索引用于对话全文搜索。存储层通过 Repository/Service 边界隔离，为后续 PostgreSQL 适配预留结构。") }}</span>
            </div>
          </template>

          <!-- Storage -->
          <template v-else-if="activeSection === 'storage'">
            <KeyValueViewer :items="storageRows()" />
            <section class="inset-card panel mt-16">
              <div class="row-between wrap gap-12">
                <div>
                  <div class="section-heading" style="margin-bottom: 2px"><h2>{{ t("数据目录迁移") }}</h2></div>
                  <div class="field-hint"> {{ t("将数据库、附件、raw 文件、快照、备份与本地配置整体迁移到其他磁盘或空文件夹。") }} </div>
                </div>
                <BaseButton
                  icon="folder"
                  :disabled="!desktopRuntime || migratingData"
                  @click="chooseDataDirectory"
                > {{ t("选择新位置并迁移") }} </BaseButton>
              </div>
              <div class="callout callout--warning mt-12">
                <Icon name="alert" :size="14" />
                <span v-if="!desktopRuntime">{{ t("数据目录迁移仅支持桌面应用。") }}</span>
                <span v-else> {{ t("迁移期间 Core Service 会停止并重启，页面会自动重新加载；目标文件夹必须为空，迁移成功后原位置数据会被清理。建议先创建数据库备份。") }} </span>
              </div>
            </section>
            <div class="callout callout--info mt-16">
              <Icon name="info" :size="14" />
              <span>{{ t("附件原始字节保存在文件系统，数据库只存 metadata 与引用；Provider 的原始请求、响应与 stream-events JSON 保存在 raw/ 目录；备份保存在 exports/backups/，项目/对话/上下文导出通过系统“另存为”保存到你选择的位置。可使用上方“数据目录迁移”整体迁移到其他位置。") }}</span>
            </div>
          </template>

          <!-- Security -->
          <template v-else-if="activeSection === 'security'">
            <KeyValueViewer :items="securityRows()" />
            <div class="divider" />
            <div class="section-heading"><h2>{{ t("安全策略") }}</h2><span class="meta">{{ t("只读展示") }}</span></div>
            <JsonViewer :value="securitySettings || {}" :default-depth="2" max-height="200px" />
            <div class="callout callout--warning mt-16">
              <Icon name="alert" :size="14" />
              <span>{{ t("默认只监听回环地址。可在 API Server 中开启局域网访问；开启后 Core 监听所有网卡，局域网客户端必须使用 API Key，本机服务令牌只接受 loopback 请求，CORS 会允许任意 http(s) origin。若以 --host 手动启动，也会覆盖该设置。") }}</span>
            </div>
          </template>

          <!-- Providers -->
          <template v-else-if="activeSection === 'providers'">
            <div v-if="providers.length" class="provider-mini-list">
              <article v-for="p in providers" :key="p.id" class="provider-mini panel">
                <div class="row-between">
                  <div class="row gap-8 min0">
                    <span class="provider-mini__icon"><Icon name="cpu" :size="15" /></span>
                    <div class="min0">
                      <strong>{{ p.name }}</strong>
                      <div class="mono provider-mini__url">{{ p.base_url || t('未配置 Base URL') }}</div>
                    </div>
                  </div>
                  <BaseBadge :tone="p.enabled ? 'success' : 'muted'" dot>{{ p.enabled ? t('启用') : t('停用') }}</BaseBadge>
                </div>
                <div class="row wrap gap-4 mt-8">
                  <span v-for="proto in p.supported_protocols" :key="proto" class="chip chip--mono">{{ proto }}</span>
                  <span v-if="!p.supported_protocols.length" class="dim">—</span>
                </div>
                <div class="provider-mini__foot">
                  <span>{{ p.model_count ?? 0 }} {{ t("个模型 ·") }} {{ p.has_credential ? t('已配置 Key 引用') : t('未配置 API Key') }}</span>
                  <BaseBadge :tone="p.has_credential ? 'success' : 'muted'">{{ p.has_credential ? t('Credential OK') : t('No Credential') }}</BaseBadge>
                </div>
              </article>
            </div>
            <EmptyState v-else icon="cpu" :title='t("还没有供应商")' :description='t("在模型中心添加 Provider 并配置到 Credential Store 的密钥引用。")' compact />
            <div class="mt-16">
              <BaseButton icon="cpu" @click="router.push({ path: '/models', query: { tab: 'providers' } })">{{ t("打开模型中心 · 供应商") }}</BaseButton>
            </div>
          </template>

          <!-- API Server -->
          <template v-else-if="activeSection === 'api'">
            <KeyValueViewer :items="apiRows()" />
            <div class="panel inset-card mt-16">
              <div class="row-between gap-12">
                <div>
                  <div class="inset-card__head">{{ t("局域网访问") }}</div>
                  <div class="field-hint"> {{ t("开启后 Core 监听所有网卡，局域网客户端可使用 API Key 访问 API 与") }} <code class="code-inline">/v1</code> {{ t("模型代理；关闭后锁定") }} <code class="code-inline">127.0.0.1</code>{{ t("。") }}
                  </div>
                </div>
                <BaseSwitch
                  :model-value="lanAccessEnabled"
                  :disabled="switchingNetwork || restoringDatabase"
                  :label='t("允许局域网访问")'
                  @update:model-value="requestLanToggle"
                />
              </div>
              <div v-if="status && !status.bind_loopback_only" class="row wrap gap-4 mt-12">
                <span class="chip">{{ t("当前监听") }} {{ status.host }}:{{ status.port }}</span>
                <span v-for="url in status.lan_urls || []" :key="url" class="chip chip--mono">{{ url }}</span>
                <span v-if="!(status.lan_urls || []).length" class="chip chip--muted">{{ t("未检测到私有 IPv4 地址") }}</span>
              </div>
              <div class="callout callout--warning mt-12">
                <Icon name="alert" :size="14" />
                <span>{{ t("局域网模式只允许 API Key 访问；本机服务令牌在非 loopback 请求中会被拒绝。开启或关闭都会重启 Core，当前请求会短暂中断。") }}</span>
              </div>
            </div>
            <div class="row wrap gap-8 mt-16">
              <BaseButton icon="key" @click="router.push({ path: '/api', query: { tab: 'keys' } })">{{ t("管理 API Keys") }}</BaseButton>
              <BaseButton icon="braces" @click="router.push({ path: '/api', query: { tab: 'mcp' } })">{{ t("MCP 与固定端口") }}</BaseButton>
              <BaseButton icon="braces" @click="router.push({ path: '/api', query: { tab: 'openapi' } })">{{ t("查看 OpenAPI 接口") }}</BaseButton>
              <BaseButton icon="terminal" @click="router.push({ path: '/api', query: { tab: 'logs' } })">{{ t("访问日志") }}</BaseButton>
            </div>
            <div class="callout callout--info mt-16">
              <Icon name="info" :size="14" />
              <span>{{ t("桌面模式启动 Core 时优先使用固定端口（默认 8787），可在") }} <strong>{{ t("API 与 MCP → MCP Server") }}</strong> {{ t("修改；被占用时会自动回退到随机端口。浏览器开发模式使用") }} <code class="code-inline">.env.development</code> {{ t("指定端口；独立部署可运行") }} <code class="code-inline">aimemory --port 8787</code>{{ t("。") }}</span>
            </div>
          </template>

          <!-- MCP -->
          <template v-else-if="activeSection === 'mcp'">
            <div v-if="mcpInfo" class="detail-block">
              <div class="callout callout--purple mb-12">
                <Icon name="shield" :size="14" />
                <span><strong>{{ t("使用要求：") }}</strong>{{ mcpInfo.instructions }}</span>
              </div>
              <KeyValueViewer :items="[
                { label: t('状态'), value: mcpInfo.enabled ? t('已启用') : t('不可用'), tone: mcpInfo.enabled ? 'success' : 'danger' },
                { label: t('传输'), value: mcpInfo.transport },
                { label: t('协议版本'), value: mcpInfo.protocol_version },
                { label: t('Endpoint'), value: mcpInfo.endpoint || status?.mcp_url || '—', mono: true },
                { label: t('认证'), value: t('Bearer API Key') },
                { label: t('内置工具'), value: t('{0} 个', mcpInfo.tools.length) },
              ]" />
              <div class="row wrap gap-4 mt-12">
                <span v-for="tool in mcpInfo.tools" :key="tool.id" class="chip chip--mono">{{ tool.name }}</span>
              </div>
              <div class="mt-16">
                <BaseButton icon="braces" @click="router.push({ path: '/api', query: { tab: 'mcp' } })">{{ t("查看 MCP 配置与工具 Schema") }}</BaseButton>
              </div>
            </div>
            <EmptyState v-else icon="braces" :title='t("MCP 信息不可用")' compact />
          </template>

          <!-- Backup -->
          <template v-else-if="activeSection === 'backup'">
            <div class="row-between wrap mb-12">
              <div>
                <div class="section-heading" style="margin-bottom: 2px"><h2>{{ t("SQLite 备份") }}</h2></div>
                <div class="field-hint">{{ t("使用 VACUUM INTO 生成一致性快照，保存到 exports/backups/。") }}</div>
              </div>
              <div class="row gap-8">
                <BaseButton icon="refresh" @click="loadBackups">{{ t("刷新") }}</BaseButton>
                <BaseButton icon="upload" :disabled="restoringDatabase" @click="chooseBackupFile">{{ t("从文件恢复") }}</BaseButton>
                <BaseButton variant="primary" icon="archive" :loading="creatingBackup" @click="createBackup">{{ t("立即备份") }}</BaseButton>
              </div>
            </div>
            <ErrorBanner v-if="backupsError" :message="backupsError" @retry="loadBackups" />
            <EmptyState v-else-if="!backups.length" icon="archive" :title='t("还没有数据库备份")' :description='t("备份文件是完整的 SQLite 数据库副本，可离线保存。")' compact />
            <div v-else class="table-wrap">
              <table class="data-table">
                <thead><tr><th>{{ t("文件名") }}</th><th>{{ t("创建时间") }}</th><th class="num">{{ t("大小") }}</th><th>{{ t("相对路径") }}</th><th class="num">{{ t("操作") }}</th></tr></thead>
                <tbody>
                  <tr v-for="b in backups" :key="b.path">
                    <td class="mono">{{ b.name }}</td>
                    <td>{{ formatDateTime(b.created_at, { seconds: true }) }}</td>
                    <td class="num mono">{{ formatBytes(b.size_bytes) }}</td>
                    <td class="mono" style="font-size: 10.5px; color: var(--text-3)">{{ b.path }}</td>
                    <td class="num">
                      <div class="row gap-4" style="justify-content: flex-end">
                        <BaseButton size="sm" variant="ghost" icon="download" :title='t("另存为")' :aria-label='t("另存为")' @click="handleSaveBackupAs(b)" />
                        <BaseButton size="sm" variant="ghost" icon="refresh" :title='t("恢复")' :aria-label='t("恢复")' :disabled="restoringDatabase" @click="requestRestoreBackup(b.name)" />
                        <BaseButton size="sm" variant="danger" icon="trash" :title='t("删除")' :aria-label='t("删除")' :disabled="restoringDatabase || deletingBackup" @click="backupDeleteTarget = b" />
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div class="callout callout--warning mt-12">
              <Icon name="alert" :size="14" />
              <span>{{ t("备份包含完整数据库（含工具调用、知识、上下文与密钥引用）；不包含附件二进制与原始 raw 文件。可通过“另存为”保存到任意位置；恢复时可选择列表中的备份或从文件导入，系统会自动创建恢复前安全备份、停止 Core、替换数据库并重启。") }}</span>
            </div>
          </template>

          <!-- Import / Export -->
          <template v-else-if="activeSection === 'import-export'">
            <div class="two-col">
              <section class="inset-card panel">
                <div class="inset-card__head">{{ t("导入对话") }}</div>
                <p class="field-hint">{{ t("支持 Paste 原始 JSON 或选择 JSON 文件；系统自动识别 OpenAI Chat、OpenAI Responses、Anthropic Messages、DeepSeek Chat/Responses 与 OpenAI Compatible，并保留 Custom Raw。") }}</p>
                <BaseButton class="mt-12" icon="upload" @click="router.push({ path: '/conversations', query: { import: '1' } })">{{ t("打开对话导入") }}</BaseButton>
              </section>
              <section class="inset-card panel">
                <div class="inset-card__head">{{ t("导出项目") }}</div>
                <div class="export-form">
                  <BaseSelect v-model="exportProjectId" :options="projectOptions" :placeholder='t("选择项目")' />
                  <BaseCheckbox v-model="includeReasoning" :label='t("包含推理记录（reasoning:read）")' />
                  <BaseButton variant="primary" icon="download" :loading="exporting" :disabled="!exportProjectId" @click="exportProject">{{ t("导出项目 JSON") }}</BaseButton>
                </div>
                <div class="field-hint mt-8">{{ t("导出包含项目、文档、决策、任务、知识、快照、完整对话与运行记录。项目导入（还原 JSON）当前尚未实现。") }}</div>
              </section>
            </div>
            <div class="callout callout--warning mt-16">
              <Icon name="alert" :size="14" />
              <span>{{ t("导出文件可能包含供应商原始 payload 与项目知识，请按数据敏感级别妥善保存。") }}</span>
            </div>
          </template>

          <!-- Maintenance -->
          <template v-else-if="activeSection === 'maintenance'">
            <div class="row-between wrap mb-12">
              <div>
                <div class="section-heading" style="margin-bottom: 2px"><h2>{{ t("数据维护") }}</h2></div>
                <div class="field-hint"> {{ t("本机数据目录：") }}<span class="mono">{{ status?.data_dir || '—' }}</span>
                  <template v-if="status"> {{ t("· 数据库") }} {{ formatBytes(status.database_size_bytes) }}</template>
                </div>
              </div>
              <BaseButton size="sm" icon="refresh" @click="loadAll(false)">{{ t("刷新状态") }}</BaseButton>
            </div>
            <section class="inset-card panel retention-card">
              <div class="row-between wrap gap-8">
                <div>
                  <div class="section-heading" style="margin-bottom: 2px"><h2>{{ t("模型代理记录保留") }}</h2></div>
                  <div class="field-hint"> {{ t("模型代理记录不保存附件内容；超过上限后自动清理最旧记录的请求/响应内容与 raw 文件。调用次数与 Token 用量统计按历史累计保留，不会清零。0 表示不限制。") }} </div>
                </div>
                <span class="chip"> {{ t("当前") }} {{ formatNumber(status?.model_proxy_records || 0) }} {{ t("条 · 估算") }} {{ formatBytes(status?.model_proxy_recorded_bytes || 0) }}
                </span>
              </div>
              <div class="retention-form">
                <label>
                  <span>{{ t("占用上限（MB）") }}</span>
                  <BaseInput v-model="proxyLimitMb" type="number" min="0" step="1" mono />
                </label>
                <label>
                  <span>{{ t("最多保留记录数") }}</span>
                  <BaseInput v-model="proxyMaxRecords" type="number" min="0" step="1" mono />
                </label>
                <BaseButton variant="primary" :loading="savingRetention" @click="saveRetention">{{ t("保存策略") }}</BaseButton>
                <BaseButton icon="trash" :loading="pruningProxy" @click="runProxyRetention">{{ t("立即清理并压缩") }}</BaseButton>
              </div>
            </section>
            <div class="maintenance-grid">
              <article class="maintenance-card panel inset-card">
                <div class="maintenance-card__head">
                  <span class="maintenance-card__icon"><Icon name="refresh" :size="15" /></span>
                  <div>
                    <h3>{{ t("清理缓存") }}</h3>
                    <p>{{ t("清空 Core cache 目录，并清理 WebView 浏览器缓存。") }}</p>
                  </div>
                </div>
                <div class="maintenance-card__meta">{{ t("不会删除项目、对话、知识、模型、API Key 或数据库记录；主题、布局、排序等界面偏好会尽量保留。") }}</div>
                <BaseButton icon="refresh" @click="cacheCleanOpen = true">{{ t("清理缓存") }}</BaseButton>
              </article>
              <article class="maintenance-card panel inset-card">
                <div class="maintenance-card__head">
                  <span class="maintenance-card__icon"><Icon name="trash" :size="15" /></span>
                  <div>
                    <h3>{{ t("清理垃圾") }}</h3>
                    <p>{{ t("删除孤立的 raw/附件文件与过期临时文件，并回收 SQLite WAL 和空闲页空间。") }}</p>
                  </div>
                </div>
                <div class="maintenance-card__meta">{{ t("不会删除当前业务记录；孤立文件判定依据数据库引用，最近 10 分钟内修改的文件会被保护。") }}</div>
                <BaseButton icon="trash" @click="junkCleanOpen = true">{{ t("清理垃圾") }}</BaseButton>
              </article>
              <article class="maintenance-card panel inset-card maintenance-card--danger">
                <div class="maintenance-card__head">
                  <span class="maintenance-card__icon"><Icon name="alert" :size="15" /></span>
                  <div>
                    <h3>{{ t("清除数据") }}</h3>
                    <p>{{ t("永久删除项目、对话、消息、知识、上下文、模型运行、工具调用、观察者记录和附件/raw 文件。") }}</p>
                  </div>
                </div>
                <div class="maintenance-card__meta">{{ t("同时清空 API 访问日志；保留供应商、模型、API Key、工具定义、协议注册、应用设置和数据库备份。") }}</div>
                <BaseButton variant="danger" icon="trash" @click="openClearDataDialog">{{ t("清除数据") }}</BaseButton>
              </article>
            </div>
            <div v-if="maintenanceResult" class="maintenance-result panel">
              <div class="maintenance-result__head">
                <span class="maintenance-result__title">
                  <Icon name="check" :size="14" />
                  <strong>{{ maintenanceResult.message }}</strong>
                </span>
                <span class="dim">{{ formatDateTime(maintenanceResult.finished_at, { seconds: true }) }}</span>
              </div>
              <div class="maintenance-result__stats">
                <span v-if="maintenanceResult.files_removed || maintenanceResult.bytes_freed"> {{ t("文件") }} {{ formatNumber(maintenanceResult.files_removed) }} {{ t("个 ·") }} {{ formatBytes(maintenanceResult.bytes_freed) }}
                </span>
                <span v-if="maintenanceResult.orphan_files_removed || maintenanceResult.orphan_bytes_removed"> {{ t("孤立文件") }} {{ formatNumber(maintenanceResult.orphan_files_removed) }} {{ t("个 ·") }} {{ formatBytes(maintenanceResult.orphan_bytes_removed) }}
                </span>
                <span v-if="maintenanceResult.temp_files_removed || maintenanceResult.temp_bytes_removed"> {{ t("临时文件") }} {{ formatNumber(maintenanceResult.temp_files_removed) }} {{ t("个 ·") }} {{ formatBytes(maintenanceResult.temp_bytes_removed) }}
                </span>
                <span v-if="maintenanceResult.records_deleted">{{ t("删除业务记录") }} {{ formatNumber(maintenanceResult.records_deleted) }} {{ t("条") }}</span>
                <span v-if="maintenanceResult.model_proxy_conversations_compacted"> {{ t("清理模型代理记录内容") }} {{ formatNumber(maintenanceResult.model_proxy_conversations_compacted) }} {{ t("条 ·") }} {{ formatBytes(maintenanceResult.model_proxy_recorded_bytes_freed || 0) }}
                </span>
                <span v-if="maintenanceResult.model_proxy_attachments_removed"> {{ t("清理模型代理附件") }} {{ formatNumber(maintenanceResult.model_proxy_attachments_removed) }} {{ t("个") }} </span>
                <span v-if="maintenanceResult.model_proxy_recorded_bytes_after != null"> {{ t("模型代理剩余估算") }} {{ formatBytes(maintenanceResult.model_proxy_recorded_bytes_after) }}
                </span>
                <span v-if="maintenanceResult.database_bytes_before || maintenanceResult.database_bytes_after"> {{ t("数据库") }} {{ formatBytes(maintenanceResult.database_bytes_before) }} → {{ formatBytes(maintenanceResult.database_bytes_after) }}
                </span>
                <span v-if="maintenanceResult.vacuumed">{{ t("SQLite 空间已回收") }}</span>
              </div>
              <div v-if="maintenanceResult.warnings?.length" class="maintenance-result__warnings">
                <div v-for="warning in maintenanceResult.warnings" :key="warning">{{ warning }}</div>
              </div>
            </div>
            <div class="callout callout--warning mt-16">
              <Icon name="alert" :size="14" />
              <span><strong>{{ t("清除数据不可恢复。") }}</strong> {{ t("会永久移除项目、对话、消息、知识、上下文、模型运行、工具调用、观察者数据、附件/raw 文件与 API 访问日志；不会移除供应商、模型、API Key、工具定义、协议注册、应用设置和") }} <code class="code-inline">exports/backups</code> {{ t("数据库备份。") }}</span>
            </div>
            <div class="callout callout--info mt-12">
              <Icon name="shield" :size="14" />
              <span>{{ t("清理操作只作用于本机 AIMemory 数据目录，不会上传到网络。建议在执行“清除数据”前，先在 Backup 页面创建数据库备份。") }}</span>
            </div>
          </template>

          <!-- Logs -->
          <template v-else-if="activeSection === 'logs'">
            <div class="row-between wrap mb-12">
              <div>
                <div class="section-heading" style="margin-bottom: 2px"><h2>{{ t("访问日志") }}</h2></div>
                <div class="field-hint">{{ t("记录所有带认证的 Core API / MCP 请求的方法、路径、状态码、耗时与凭据名称。") }}</div>
              </div>
              <BaseButton size="sm" icon="refresh" @click="loadLogs">{{ t("刷新") }}</BaseButton>
            </div>
            <ErrorBanner v-if="logsError" :message="logsError" @retry="loadLogs" />
            <EmptyState v-else-if="!accessLogs.length" icon="terminal" :title='t("没有访问日志")' compact />
            <div v-else class="table-wrap">
              <table class="data-table">
                <thead><tr><th>{{ t("时间") }}</th><th>{{ t("方法") }}</th><th>{{ t("路径") }}</th><th class="num">{{ t("状态") }}</th><th class="num">{{ t("耗时") }}</th><th>{{ t("凭据") }}</th></tr></thead>
                <tbody>
                  <tr v-for="log in accessLogs" :key="log.id">
                    <td style="white-space: nowrap; color: var(--text-3); font-size: 11px">{{ formatDateTime(log.created_at, { seconds: true }) }}</td>
                    <td><span class="chip chip--mono">{{ log.method }}</span></td>
                    <td class="mono" style="font-size: 10.5px">{{ log.path }}</td>
                    <td class="num"><BaseBadge :tone="log.status_code < 300 ? 'success' : log.status_code < 500 ? 'warning' : 'danger'">{{ log.status_code }}</BaseBadge></td>
                    <td class="num mono">{{ formatDuration(log.latency_ms) }}</td>
                    <td>{{ log.actor }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div class="row-between mt-8">
              <span class="field-hint">{{ t("共") }} {{ accessTotal }} {{ t("条记录 · 显示最近") }} {{ accessLogs.length }} {{ t("条") }}</span>
              <BaseButton size="sm" variant="ghost" icon-right="arrow-right" @click="router.push({ path: '/api', query: { tab: 'logs' } })">{{ t("完整日志") }}</BaseButton>
            </div>
          </template>

          <!-- About -->
          <template v-else-if="activeSection === 'about'">
            <div class="about-hero">
              <div class="about-hero__mark">
                <img src="/favicon.png" alt="" aria-hidden="true" />
              </div>
              <div>
                <h2>{{ t("AIMemory") }}</h2>
                <p>{{ t("跨大语言模型的统一交互协议、对话记忆与项目上下文管理平台。多模型接入 → 统一协议 → 完整存储 → 项目知识沉淀 → 上下文组装 → 外部 AI 读取 → 成果写回。") }}</p>
                <div class="row wrap gap-4 mt-8">
            <span class="chip chip--accent">{{ t("v") }}{{ status?.version || '1.1.0' }}</span>
                  <span class="chip">{{ t("Tauri 2") }}</span>
                  <span class="chip">{{ t("Vue 3 + TypeScript") }}</span>
                  <span class="chip">{{ t("Go") }}</span>
                  <span class="chip">{{ t("SQLite + FTS5") }}</span>
                  <span class="chip">{{ t("MCP") }}</span>
                </div>
              </div>
            </div>

            <div class="section-heading mt-20"><h2>{{ t("已实现状态") }}</h2><span class="meta">{{ t("与代码一致") }}</span></div>
            <div class="capability-grid">
              <article v-for="c in capabilities" :key="c.title" class="capability-row panel">
                <span class="capability-row__icon"><Icon name="check" :size="14" /></span>
                <div>
                  <strong>{{ c.title }}</strong>
                  <p>{{ c.detail }}</p>
                </div>
              </article>
            </div>

            <div class="section-heading mt-20"><h2>{{ t("已知边界与未实现") }}</h2><span class="meta">{{ t("不会用假功能冒充") }}</span></div>
            <div class="limitation-list">
              <div v-for="item in limitations" :key="item.title" class="limitation-row">
                <Icon name="alert" :size="14" class="warning-text" />
                <div><strong>{{ item.title }}</strong><p>{{ item.detail }}</p></div>
              </div>
            </div>

            <div class="callout callout--info mt-20">
              <Icon name="shield" :size="14" />
              <span>{{ t("核心设计原则：原始模型数据完整保留；统一结构供应商解耦；未知字段不丢弃；推理配置、摘要、不透明状态与最终回答分离；工具调用保留 call_id 与生命周期；外部访问必须经过认证和授权。") }}</span>
            </div>
          </template>
        </div>
      </section>
    </div>
    </div>

    <ConfirmDialog
      v-model="cacheCleanOpen"
      :title='t("清理缓存")'
      :message='t("将清空 Core cache 目录，并清理 WebView 浏览器缓存。")'
      :detail='t("不会删除项目、对话、知识、模型、API Key 或数据库记录；主题、布局、排序等界面偏好会尽量保留。")'
      :confirm-label='t("清理缓存")'
      :loading="cleaningCache"
      @confirm="runCacheCleanup"
    />

    <ConfirmDialog
      v-model="restoreDialogOpen"
      :title='t("恢复数据库备份")'
      :message="t('将用 {0} 覆盖当前数据库。', pendingRestoreLabel || '选中的备份')"
      :detail='t("恢复前会自动创建当前数据库的安全备份，然后停止 Core、替换数据库并重启。页面会重新加载，当前正在运行的任务会中断。")'
      :confirm-label='t("恢复并重启")'
      danger
      :loading="restoringDatabase"
      @confirm="confirmRestoreBackup"
    />

    <ConfirmDialog
      :model-value="!!backupDeleteTarget"
      :title='t("删除数据库备份")'
      :message="t('确定删除备份「{0}」吗？', backupDeleteTarget?.name || '')"
      :detail='t("只删除此备份文件，不影响当前数据库。删除后不可恢复。")'
      :confirm-label='t("删除备份")'
      danger
      :loading="deletingBackup"
      @update:model-value="!$event && (backupDeleteTarget = null)"
      @confirm="confirmDeleteBackup"
    />

    <ConfirmDialog
      v-model="junkCleanOpen"
      :title='t("清理垃圾")'
      :message='t("将删除孤立的 raw/附件文件和过期临时文件，并执行 SQLite WAL checkpoint 与 VACUUM。")'
      :detail='t("不会删除当前业务记录；孤立文件判定依据数据库引用，最近 10 分钟内修改的文件会被保护。")'
      :confirm-label='t("清理垃圾")'
      danger
      :loading="cleaningJunk"
      @confirm="runJunkCleanup"
    />

    <ConfirmDialog
      v-model="lanSwitchOpen"
      :title="pendingLanEnabled ? t('启用局域网访问') : t('关闭局域网访问')"
      :message="pendingLanEnabled ? t('将允许局域网内任何拥有有效 API Key 的设备访问 Core API 与 /v1 模型代理。') : t('将关闭局域网访问，Core 仅监听 127.0.0.1。')"
      :detail='t("切换会重启 Core，当前请求会短暂中断。开启后本机服务令牌在非 loopback 请求中会被拒绝；API Key 仍按原有 scope 与项目授权工作。")'
      :confirm-label="pendingLanEnabled ? t('启用并重启') : t('关闭并重启')"
      :danger="pendingLanEnabled"
      :loading="switchingNetwork"
      @confirm="applyLanAccess"
    />

    <BaseDialog
      v-model="migrateDialogOpen"
      :title='t("迁移数据目录")'
      :subtitle='t("将当前数据整体迁移到新的位置")'
      size="md"
      :close-on-backdrop="!migratingData"
    >
      <div class="migrate-confirm">
        <div class="migrate-path">
          <span class="kv__label">{{ t("当前数据目录") }}</span>
          <span class="mono">{{ status?.data_dir || '—' }}</span>
        </div>
        <div class="migrate-path">
          <span class="kv__label">{{ t("新的数据目录") }}</span>
          <span class="mono">{{ migrateTarget || '—' }}</span>
        </div>
        <div class="callout callout--warning">
          <Icon name="alert" :size="14" />
          <span> {{ t("迁移期间 Core Service 会停止，完成后应用会自动重新加载。目标文件夹必须为空；成功后原位置的数据会被清理。建议先创建数据库备份。") }} </span>
        </div>
        <div class="field-hint"> {{ t("当前数据占用约") }} {{ formatBytes(status?.storage_bytes || 0) }}{{ t("。迁移大量数据可能需要一些时间，请勿关闭应用。") }} </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="migratingData" @click="migrateDialogOpen = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" icon="folder" :loading="migratingData" @click="confirmMigrateData">{{ t("开始迁移") }}</BaseButton>
      </template>
    </BaseDialog>

    <BaseDialog v-model="clearDataOpen" :title='t("清除业务数据")' size="sm">
      <div class="clear-data-confirm">
        <p>{{ t("将永久删除：项目、对话、消息、知识、上下文快照、模型运行及原始 payload、工具调用、观察者记录、附件/raw 文件、API 访问日志。") }}</p>
        <p>{{ t("将保留：供应商、模型目录、API Key、工具定义、协议注册、应用设置，以及") }} <code class="code-inline">exports/backups</code> {{ t("中的数据库备份。") }}</p>
        <p class="clear-data-confirm__warning">{{ t("此操作不可恢复。请输入") }} <code class="code-inline">DELETE</code> {{ t("确认。") }}</p>
        <BaseInput v-model="clearConfirm" mono :placeholder='t("DELETE")' />
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="clearingData" @click="clearDataOpen = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="danger" :loading="clearingData" :disabled="!canClearData" @click="runClearData">{{ t("永久清除") }}</BaseButton>
      </template>
    </BaseDialog>
  </div>
</template>

<style scoped lang="scss">
.settings-summary {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 12px;
  flex-shrink: 0;
}

.settings-summary__card {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  text-align: left;
  border-radius: var(--radius-lg);
  transition: background 120ms ease, border-color 120ms ease;
}

.settings-summary__card:hover {
  background: var(--surface-2);
  border-color: var(--border-strong);
}

.settings-summary__card.is-active {
  background: var(--accent-soft);
  border-color: var(--accent-border);
}

.settings-summary__icon {
  width: 30px;
  height: 30px;
  border-radius: 8px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  color: var(--text-3);
  background: var(--surface-inset);
  border: 1px solid var(--border-subtle);
}

.settings-summary__card.is-active .settings-summary__icon {
  color: var(--accent-strong);
  border-color: var(--accent-border);
  background: var(--accent-soft);
}

.settings-summary__copy {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.settings-summary__label {
  color: var(--text-4);
  font-size: 9.5px;
  font-weight: 650;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.settings-summary__copy strong {
  color: var(--text-1);
  font-family: var(--font-mono);
  font-size: 15px;
  font-weight: 650;
  line-height: 1.2;
}

.settings-summary__hint {
  color: var(--text-3);
  font-size: 10.5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.settings-shortcuts {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 8px;
}

.settings-shortcut {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 9px 10px;
  text-align: left;
  border-radius: 10px;
  transition: background 120ms ease, border-color 120ms ease;
}

.settings-shortcut:hover {
  background: var(--surface-2);
  border-color: var(--border-strong);
}

.settings-shortcut__icon {
  width: 28px;
  height: 28px;
  border-radius: 7px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  color: var(--text-3);
  background: var(--surface-inset);
  border: 1px solid var(--border-subtle);
}

.settings-shortcut__copy {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.settings-shortcut__copy strong {
  color: var(--text-1);
  font-size: 11.5px;
  font-weight: 600;
}

.settings-shortcut__copy span {
  color: var(--text-3);
  font-size: 10px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.settings-layout {
  display: grid;
  grid-template-columns: 204px minmax(0, 1fr);
  gap: 12px;
  align-items: stretch;
  flex: 1 1 auto;
  min-height: 0;
  height: 100%;
}

.settings-nav {
  padding: 7px;
  height: 100%;
  min-height: 0;
  overflow: auto;
}

.settings-nav__item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 4px 8px;
  border-radius: 5px;
  text-align: left;
  color: var(--text-2);
  font-size: 12px;
  transition: background 110ms ease, color 110ms ease;
}

.settings-nav__item:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.settings-nav__item.is-active {
  background: var(--accent-soft);
  color: var(--accent-strong);
}

.settings-nav__label {
  display: block;
  font-weight: 550;
  line-height: 1.3;
}

.settings-nav__hint {
  display: block;
  color: var(--text-4);
  font-size: 9.5px;
  line-height: 1.3;
  margin-top: 0;
}

.settings-nav__item.is-active .settings-nav__hint {
  color: var(--accent-strong);
  opacity: 0.75;
}

.settings-content {
  min-width: 0;
  min-height: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.settings-content__head {
  padding: 13px 16px;
  border-bottom: 1px solid var(--border-subtle);
  flex-shrink: 0;
}

.settings-content__head h2 {
  font-size: 16px;
  font-weight: 650;
  margin-top: 2px;
}

.settings-body {
  padding: 15px 16px 14px;
  flex: 1 1 auto;
  min-height: 0;
  overflow: auto;
}

.detail-block {
  min-width: 0;
}

.two-col {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 12px;
  align-items: start;
}

.inset-card {
  padding: 12px;
  background: var(--surface-inset);
}

.inset-card__head {
  font-size: 11px;
  font-weight: 650;
  letter-spacing: 0.07em;
  text-transform: uppercase;
  color: var(--text-3);
  margin-bottom: 9px;
}

.theme-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
  gap: 11px;
}

.theme-card {
  text-align: left;
  padding: 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: var(--surface-1);
  color: var(--text-2);
  transition: border-color 120ms ease, background 120ms ease;
}

.theme-card:hover {
  border-color: var(--border-strong);
  background: var(--surface-2);
}

.theme-card.is-active {
  border-color: var(--accent-border);
  box-shadow: 0 0 0 1px var(--accent-border);
}

.theme-card__preview {
  height: 92px;
  border-radius: var(--radius-md);
  border: 1px solid var(--border);
  overflow: hidden;
  background: #0a0a0a;
}

.theme-card__preview--light {
  background: #f6f6f7;
  border-color: #e4e4e7;
}

.theme-card__preview--system {
  background: linear-gradient(120deg, #0a0a0a 0 50%, #f6f6f7 50% 100%);
}

.theme-card__preview-top {
  height: 14px;
  background: #0d0d0d;
  border-bottom: 1px solid #262626;
}

.theme-card__preview--light .theme-card__preview-top {
  background: #ffffff;
  border-bottom-color: #e4e4e7;
}

.theme-card__preview--system .theme-card__preview-top {
  background: linear-gradient(90deg, #0d0d0d 0 50%, #ffffff 50% 100%);
  border-bottom-color: #9ca3af;
}

.theme-card__preview-body {
  display: flex;
  height: calc(100% - 14px);
}

.theme-card__preview-side {
  width: 24%;
  background: #171717;
  border-right: 1px solid #262626;
}

.theme-card__preview--light .theme-card__preview-side {
  background: #fafafa;
  border-right-color: #e4e4e7;
}

.theme-card__preview--system .theme-card__preview-side {
  background: #171717;
}

.theme-card__preview-main {
  flex: 1;
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.theme-card__preview-main span {
  display: block;
  height: 7px;
  width: 72%;
  border-radius: 2px;
  background: #262626;
}

.theme-card__preview-main span:nth-child(2) {
  width: 48%;
  background: #00bc7d;
}

.theme-card__preview-main span:nth-child(3) {
  width: 84%;
}

.theme-card__preview--light .theme-card__preview-main span {
  background: #e4e4e7;
}

.theme-card__preview--light .theme-card__preview-main span:nth-child(2) {
  background: #047857;
}

.theme-card p {
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.6;
  margin-top: 6px;
}

.theme-card strong {
  font-size: 12.5px;
  color: var(--text-1);
}

.provider-mini-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(290px, 1fr));
  gap: 9px;
}

.provider-mini {
  padding: 11px;
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.provider-mini__icon {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  display: grid;
  place-items: center;
  background: var(--surface-2);
  border: 1px solid var(--border);
  color: var(--text-3);
  flex-shrink: 0;
}

.provider-mini strong {
  font-size: 12.5px;
  color: var(--text-1);
}

.provider-mini__url {
  color: var(--text-3);
  font-size: 10px;
  margin-top: 2px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.provider-mini__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 10px;
  padding-top: 8px;
  border-top: 1px solid var(--border-subtle);
  color: var(--text-3);
  font-size: 10.5px;
}

.export-form {
  display: flex;
  flex-direction: column;
  gap: 9px;
}

.about-hero {
  display: flex;
  gap: 14px;
  align-items: flex-start;
}

.about-hero__mark {
  width: 62px;
  height: 62px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
}

.about-hero__mark img {
  width: 100%;
  height: 100%;
  display: block;
  object-fit: contain;
}

.about-hero h2 {
  font-size: 18px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.about-hero p {
  color: var(--text-2);
  font-size: 12.5px;
  line-height: 1.7;
  margin-top: 4px;
  max-width: 78ch;
}

.capability-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
  gap: 8px;
}

.capability-row {
  display: flex;
  gap: 9px;
  align-items: flex-start;
  padding: 10px;
  background: var(--surface-2);
}

.capability-row__icon {
  width: 24px;
  height: 24px;
  border-radius: 5px;
  display: grid;
  place-items: center;
  color: var(--success);
  background: var(--success-soft);
  border: 1px solid var(--success-border);
  flex-shrink: 0;
}

.capability-row strong {
  font-size: 12px;
  color: var(--text-1);
}

.capability-row p {
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.55;
  margin-top: 2px;
}

.limitation-list {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
  gap: 8px;
}

.limitation-row {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  padding: 10px;
  border: 1px solid var(--warning-border);
  border-radius: 7px;
  background: var(--warning-soft);
}

.limitation-row svg {
  flex-shrink: 0;
  margin-top: 2px;
}

.limitation-row strong {
  font-size: 12px;
  color: var(--text-1);
}

.limitation-row p {
  color: var(--text-2);
  font-size: 11.5px;
  line-height: 1.55;
  margin-top: 2px;
}

.maintenance-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  gap: 12px;
}

.retention-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-bottom: 12px;
}

.retention-form {
  display: grid;
  grid-template-columns: minmax(150px, 220px) minmax(150px, 220px) auto auto;
  gap: 10px;
  align-items: end;
}

.retention-form label {
  display: flex;
  flex-direction: column;
  gap: 5px;
  color: var(--text-3);
  font-size: 11.5px;
}

@media (max-width: 1000px) {
  .retention-form {
    grid-template-columns: 1fr 1fr;
  }
}

.maintenance-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 190px;
}

.maintenance-card__head {
  display: flex;
  align-items: flex-start;
  gap: 10px;
}

.maintenance-card__icon {
  width: 30px;
  height: 30px;
  border-radius: 7px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  color: var(--text-2);
  background: var(--surface-2);
  border: 1px solid var(--border);
}

.maintenance-card--danger .maintenance-card__icon {
  color: var(--danger);
  background: var(--danger-soft);
  border-color: var(--danger-border);
}

.maintenance-card__head h3 {
  color: var(--text-1);
  font-size: 13px;
  font-weight: 650;
}

.maintenance-card__head p {
  margin-top: 4px;
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.55;
}

.maintenance-card__meta {
  color: var(--text-4);
  font-size: 10.5px;
  line-height: 1.55;
}

.maintenance-card .btn {
  align-self: flex-start;
  margin-top: auto;
}

.maintenance-result {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 14px;
  padding: 12px;
}

.maintenance-result__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
}

.maintenance-result__title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--text-1);
  font-size: 12.5px;
}

.maintenance-result__stats {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  color: var(--text-3);
  font-size: 11px;
}

.maintenance-result__warnings {
  color: var(--warning);
  font-size: 11px;
  line-height: 1.55;
  white-space: pre-wrap;
}

.clear-data-confirm {
  display: flex;
  flex-direction: column;
  gap: 10px;
  color: var(--text-2);
  font-size: 12px;
  line-height: 1.65;
}

.migrate-confirm {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.migrate-path {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  border: 1px solid var(--border-subtle);
  border-radius: 7px;
  background: var(--surface-inset);
}

.migrate-path .mono {
  color: var(--text-2);
  font-size: 11.5px;
  overflow-wrap: anywhere;
}

.clear-data-confirm__warning {
  color: var(--warning);
  font-weight: 600;
}

.min0 {
  min-width: 0;
}

@media (max-width: 1120px) {
  .settings-summary {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .settings-layout {
    grid-template-columns: 180px minmax(0, 1fr);
  }
}
</style>
