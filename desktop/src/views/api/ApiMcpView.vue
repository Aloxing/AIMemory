<script setup lang="ts">
import { t } from '@/i18n'

import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseDatePicker from '@/components/base/BaseDatePicker.vue'
import BaseInput from '@/components/base/BaseInput.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseTabs from '@/components/base/BaseTabs.vue'
import BasePagination from '@/components/base/BasePagination.vue'
import BaseDialog from '@/components/base/BaseDialog.vue'
import BaseCheckbox from '@/components/base/BaseCheckbox.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import JsonViewer from '@/components/data-view/JsonViewer.vue'
import CopyButton from '@/components/common/CopyButton.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { systemService } from '@/services/system.service'
import { projectService } from '@/services/project.service'
import { apiBaseUrl, apiErrorMessage, copyText, getPublicJson, isTauriRuntime, openApiUrl, runtimeInfo, setCorePort } from '@/services/http'
import { useToastStore } from '@/stores/toast'
import type { APIAccessLog, APIKey, MCPInfo } from '@/types/api'
import type { Project } from '@/types/project'
import { formatDateTime, formatDuration, formatNumber, formatPercent, prettyJson, relativeTime } from '@/utils/format'
import { CACHE_HIT_RATE_HINT } from '@/utils/cache'

const route = useRoute()
const router = useRouter()
const toast = useToastStore()

const apiKeys = ref<APIKey[]>([])
const scopesAvailable = ref<string[]>([])
const projects = ref<Project[]>([])
const mcpInfo = ref<MCPInfo | null>(null)
const loading = ref(true)
const error = ref('')
const logs = ref<APIAccessLog[]>([])
const logsTotal = ref(0)
const logsPage = ref(1)
const logsPageSize = 32
const logsLoading = ref(false)
const logsError = ref('')
const logsLoaded = ref(false)
const logsCleanupOpen = ref(false)
const logsCleanupDate = ref('')
const logsCleanupLoading = ref(false)
const logsClearOpen = ref(false)
const logsClearing = ref(false)
let logsSearchTimer: number | undefined
const openapiSpec = ref<any | null>(null)
const openapiLoading = ref(false)
const openapiError = ref('')
const openapiLoaded = ref(false)
const docsQuery = ref('')
const docsRawOpen = ref(false)
const baseUrl = ref('')
const logsFilter = ref('')

const isDesktop = isTauriRuntime()
const desktopRuntime = isDesktop ? runtimeInfo() : null
const preferredPort = ref<number | null>(desktopRuntime?.preferred_port ?? null)
const fallbackPreferredPort = ref<number | null>(desktopRuntime?.preferred_port ?? null)
const currentPort = ref<number | null>(desktopRuntime?.port ?? null)
const portFallback = ref(!!desktopRuntime?.port_fallback)
const portInput = ref(String(desktopRuntime?.preferred_port ?? 8787))
const portSaving = ref(false)
const portError = ref('')
const portMessage = ref('')

const allowedTabs = ['keys', 'mcp', 'proxy', 'openapi', 'logs']
const activeTab = computed({
  get: () => {
    const tab = String(route.query.tab || 'keys')
    return allowedTabs.includes(tab) ? tab : 'keys'
  },
  set: (value: string) => {
    void router.replace({ query: { ...route.query, tab: value } })
  },
})

const tabs = computed(() => [
  { key: 'keys', label: t('API Keys'), count: apiKeys.value.filter((k) => !k.revoked_at).length },
  { key: 'mcp', label: t('MCP Server'), count: mcpInfo.value?.tools.length },
  { key: 'proxy', label: t('模型代理') },
  { key: 'openapi', label: t('OpenAPI') },
  { key: 'logs', label: t('访问日志'), count: logsLoaded.value ? logsTotal.value : undefined },
])

const scopeLabels: Record<string, string> = {
  'project:read': t('读取项目'), 'project:write': t('修改项目'),
  'conversation:read': t('读取对话'), 'conversation:write': t('创建/修改对话'),
  'knowledge:read': t('读取知识'), 'knowledge:write': t('写入知识'),
  'context:read': t('读取上下文快照'), 'context:write': t('保存上下文'), 'context:generate': t('组装上下文'),
  'model:read': t('读取模型目录'), 'model:write': t('管理模型'), 'model:invoke': t('调用模型代理'),
  'tool:read': t('读取工具'), 'tool:write': t('管理工具定义'), 'tool:execute': t('执行工具（预留）'),
  'reasoning:read': t('读取推理内容'), 'settings:admin': t('管理 API Key / 系统设置'),
}

const mcpScopes: Record<string, string> = {
  list_projects: 'project:read', get_project: 'project:read', get_project_context: 'context:generate',
  search_conversations: 'conversation:read', get_conversation: 'conversation:read',
  search_knowledge: 'knowledge:read', get_knowledge: 'knowledge:read',
  get_project_decisions: 'project:read', get_project_tasks: 'project:read',
  save_knowledge: 'knowledge:write', update_project_task: 'project:write', append_development_log: 'knowledge:write', save_conversation: 'conversation:write',
  update_conversation_message: 'conversation:write', delete_conversation_message: 'conversation:write', rollback_conversation_append: 'conversation:write',
  observer_begin_turn: 'conversation:write', observer_record_action: 'conversation:write', observer_finish_turn: 'conversation:write', observer_list_turns: 'conversation:read',
}

const defaultScopes = ['project:read', 'project:write', 'conversation:read', 'conversation:write', 'knowledge:read', 'knowledge:write', 'context:read', 'context:generate', 'tool:read']

const projectName = computed(() => new Map(projects.value.map((p) => [p.id, p.name])))
const projectGrantText = (key: APIKey): string => {
  if (!key.project_ids?.length) return t('全部项目')
  return key.project_ids.map((id) => projectName.value.get(id) || id).join(', ')
}
const keyState = (key: APIKey): { label: string; tone: any } => {
  if (key.revoked_at) return { label: t('已撤销'), tone: 'muted' }
  if (!key.enabled) return { label: t('已停用'), tone: 'muted' }
  if (key.expires_at && new Date(key.expires_at).getTime() < Date.now()) return { label: t('已过期'), tone: 'warning' }
  return { label: t('有效'), tone: 'success' }
}
function openKeyUsage(key: APIKey) {
  void router.push(`/api/keys/${key.id}/usage`)
}

const docsOperations = computed(() => {
  const spec = openapiSpec.value
  if (!spec?.paths) return []
  const out: Array<{ method: string; path: string; tag: string; summary: string; scope: string; operationId: string }> = []
  for (const [path, methods] of Object.entries<any>(spec.paths)) {
    for (const method of ['get', 'post', 'put', 'patch', 'delete']) {
      const op = methods?.[method]
      if (!op) continue
      out.push({
        method: method.toUpperCase(), path, tag: op.tags?.[0] || '', summary: op.summary || '',
        scope: op['x-required-scope'] || '—', operationId: op.operationId || '',
      })
    }
  }
  return out.sort((a, b) => a.path.localeCompare(b.path) || a.method.localeCompare(b.method))
})

const filteredOperations = computed(() => {
  const q = docsQuery.value.trim().toLowerCase()
  if (!q) return docsOperations.value
  return docsOperations.value.filter((o) => `${o.method} ${o.path} ${o.tag} ${o.summary} ${o.scope}`.toLowerCase().includes(q))
})

const mcpConfigSample = computed(() => {
  const endpoint = mcpInfo.value?.endpoint || `${baseUrl.value}/mcp`
  return prettyJson({
    mcpServers: {
      aimemory: {
        type: 'http',
        url: endpoint,
        headers: { Authorization: 'Bearer <AIMEMORY_API_KEY>' },
      },
    },
  })
})

const proxyChatExample = computed(() => {
  const base = baseUrl.value || 'http://127.0.0.1:8787'
  return [
    `POST ${base}/v1/chat/completions`,
    'Authorization: Bearer <AIMEMORY_API_KEY>',
    'Content-Type: application/json',
    '',
    '{"model":"<model-name>","messages":[{"role":"user","content":"Hello"}],"stream":true}',
  ].join('\n')
})

const proxyResponsesExample = computed(() => {
  const base = baseUrl.value || 'http://127.0.0.1:8787'
  return [
    `POST ${base}/v1/responses`,
    'Authorization: Bearer <AIMEMORY_API_KEY>',
    'Content-Type: application/json',
    '',
    '{"model":"<model-name>","input":"Hello","stream":true}',
  ].join('\n')
})

const proxyControlsExample = computed(() => [
  'X-AIMemory-Context-Length: 128000',
  'X-AIMemory-Reasoning-Effort: high',
].join('\n'))

const openapiUrl = computed(() => openApiUrl())

async function loadBase(showSpinner = true) {
  if (showSpinner) loading.value = true
  error.value = ''
  try {
    baseUrl.value = apiBaseUrl()
    const [keysRes, projRes, info] = await Promise.all([
      systemService.apiKeys(), projectService.list(), systemService.mcpInfo(),
    ])
    apiKeys.value = keysRes.items
    scopesAvailable.value = keysRes.scopes_available || []
    projects.value = projRes.items
    mcpInfo.value = info
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  await loadBase()
  if (activeTab.value === 'logs') await loadLogs()
  if (activeTab.value === 'openapi') await loadOpenApi()
})

watch(activeTab, async (tab) => {
  if (tab === 'logs' && !logsLoaded.value) await loadLogs()
  if (tab === 'openapi' && !openapiLoaded.value) await loadOpenApi()
})

watch([logsFilter], () => {
  if (logsSearchTimer) window.clearTimeout(logsSearchTimer)
  logsPage.value = 1
  logsSearchTimer = window.setTimeout(() => void loadLogs(false), 260)
})

async function loadLogs(resetPage = true) {
  logsLoading.value = true
  logsError.value = ''
  try {
    if (resetPage) logsPage.value = 1
    const res = await systemService.accessLogs(logsPageSize, (logsPage.value - 1) * logsPageSize, logsFilter.value)
    logs.value = res.items
    logsTotal.value = res.total
    logsLoaded.value = true
    if (!res.items.length && logsPage.value > 1 && res.total > 0) {
      logsPage.value = Math.max(1, Math.ceil(res.total / logsPageSize))
      return loadLogs(false)
    }
  } catch (err) {
    logsError.value = apiErrorMessage(err)
  } finally {
    logsLoading.value = false
  }
}

function changeLogsPage(next: number) {
  logsPage.value = next
  void loadLogs(false)
}

function localDateKey(value = new Date()): string {
  const pad = (part: number) => String(part).padStart(2, '0')
  return `${value.getFullYear()}-${pad(value.getMonth() + 1)}-${pad(value.getDate())}`
}

function openLogsCleanup() {
  if (!logsCleanupDate.value) logsCleanupDate.value = localDateKey()
  logsCleanupOpen.value = true
}

async function runLogsDateCleanup() {
  if (!logsCleanupDate.value) {
    toast.error(t('请选择清理日期'))
    return
  }
  logsCleanupLoading.value = true
  try {
    const res = await systemService.deleteAccessLogsBeforeDate(logsCleanupDate.value)
    toast.success(t('访问日志已清理'), t('删除 {0} 条早于 {1} 的日志', formatNumber(res.deleted), logsCleanupDate.value))
    logsCleanupOpen.value = false
    logsPage.value = 1
    await loadLogs(true)
  } catch (err) {
    toast.error(t('清理访问日志失败'), apiErrorMessage(err))
  } finally {
    logsCleanupLoading.value = false
  }
}

async function runClearLogs() {
  logsClearing.value = true
  try {
    const res = await systemService.clearAccessLogs()
    toast.success(t('访问日志已清空'), t('删除 {0} 条记录', formatNumber(res.deleted)))
    logsClearOpen.value = false
    logsPage.value = 1
    await loadLogs(true)
  } catch (err) {
    toast.error(t('清空访问日志失败'), apiErrorMessage(err))
  } finally {
    logsClearing.value = false
  }
}

watch(portInput, () => {
  portError.value = ''
  portMessage.value = ''
})

async function saveFixedPort() {
  portError.value = ''
  portMessage.value = ''
  if (!isDesktop) {
    portError.value = t('固定端口仅在桌面应用中可配置')
    return
  }
  const port = Number(String(portInput.value).trim())
  if (!Number.isInteger(port) || port < 1024 || port > 65535) {
    portError.value = t('请输入 1024–65535 之间的整数端口')
    return
  }
  portSaving.value = true
  try {
    const result = await setCorePort(port)
    preferredPort.value = result.preferred_port
    portInput.value = String(result.preferred_port)
    portMessage.value = t('已保存固定端口 {0}；重启 AIMemory 后生效（当前实际端口 {1}）。', result.preferred_port, currentPort.value ?? '—')
  } catch (err) {
    portError.value = typeof err === 'string' ? err : apiErrorMessage(err)
  } finally {
    portSaving.value = false
  }
}

async function loadOpenApi() {
  openapiLoading.value = true
  openapiError.value = ''
  try {
    openapiSpec.value = await getPublicJson('/openapi.json')
    openapiLoaded.value = true
  } catch (err) {
    openapiError.value = apiErrorMessage(err)
  } finally {
    openapiLoading.value = false
  }
}

// ---------------------------------------------------------------------------
// Create key
// ---------------------------------------------------------------------------
const keyDialog = ref(false)
const keySaving = ref(false)
const keyError = ref('')
const keyForm = reactive({ name: '', scopes: [] as string[], project_ids: [] as string[], expires_at: '' })
const plaintextDialog = ref(false)
const plaintextKey = ref('')

function openCreateKey() {
  keyForm.name = ''
  keyForm.scopes = [...defaultScopes].filter((s) => scopesAvailable.value.length === 0 || scopesAvailable.value.includes(s))
  keyForm.project_ids = []
  keyForm.expires_at = ''
  keyError.value = ''
  keyDialog.value = true
}

function openProxyKey() {
  openCreateKey()
  if (!keyForm.scopes.includes('model:invoke')) {
    keyForm.scopes = [...keyForm.scopes, 'model:invoke']
  }
}

function toggleScope(scope: string) {
  keyForm.scopes = keyForm.scopes.includes(scope) ? keyForm.scopes.filter((s) => s !== scope) : [...keyForm.scopes, scope]
}

function toggleProject(id: string) {
  keyForm.project_ids = keyForm.project_ids.includes(id) ? keyForm.project_ids.filter((p) => p !== id) : [...keyForm.project_ids, id]
}

async function createKey() {
  if (!keyForm.name.trim()) {
    keyError.value = t('请填写 API Key 名称')
    return
  }
  if (!keyForm.scopes.length) {
    keyError.value = t('至少选择一项权限')
    return
  }
  let expires = ''
  if (keyForm.expires_at) {
    const d = new Date(keyForm.expires_at)
    if (Number.isNaN(d.getTime())) {
      keyError.value = t('过期时间无效')
      return
    }
    expires = d.toISOString()
  }
  keySaving.value = true
  keyError.value = ''
  try {
    const res = await systemService.createApiKey({
      name: keyForm.name.trim(), scopes: keyForm.scopes, project_ids: keyForm.project_ids, expires_at: expires || undefined,
    })
    keyDialog.value = false
    plaintextKey.value = res.plaintext
    plaintextDialog.value = true
    await loadBase(false)
  } catch (err) {
    keyError.value = apiErrorMessage(err)
  } finally {
    keySaving.value = false
  }
}

function closePlaintext() {
  plaintextDialog.value = false
  plaintextKey.value = ''
}

async function copyPlaintext() {
  const ok = await copyText(plaintextKey.value)
  toast[ok ? 'success' : 'error'](ok ? t('API Key 已复制') : t('复制失败，请手动选择复制'))
}

// ---------------------------------------------------------------------------
// Revoke / purge
// ---------------------------------------------------------------------------
const revokeTarget = ref<APIKey | null>(null)
const revoking = ref(false)
const purgeTarget = ref<APIKey | null>(null)
const purging = ref(false)

async function confirmRevoke() {
  if (!revokeTarget.value) return
  revoking.value = true
  try {
    await systemService.revokeApiKey(revokeTarget.value.id)
    toast.success(t('API Key 已撤销'), revokeTarget.value.name)
    revokeTarget.value = null
    await loadBase(false)
  } catch (err) {
    toast.error(t('撤销 API Key 失败'), apiErrorMessage(err))
  } finally {
    revoking.value = false
  }
}

async function confirmPurge() {
  if (!purgeTarget.value) return
  purging.value = true
  try {
    await systemService.purgeApiKey(purgeTarget.value.id)
    toast.success(t('已删除已撤销的 API Key'), purgeTarget.value.name)
    purgeTarget.value = null
    await loadBase(false)
  } catch (err) {
    toast.error(t('删除 API Key 失败'), apiErrorMessage(err))
  } finally {
    purging.value = false
  }
}

function routeScopeLabel(scope: string): string {
  return scopeLabels[scope] || scope
}

function copySample() {
  void copyText(mcpConfigSample.value).then((ok) => toast[ok ? 'success' : 'error'](ok ? t('MCP 配置示例已复制') : t('复制失败')))
}

function copyEndpoint() {
  const endpoint = mcpInfo.value?.endpoint || ''
  if (!endpoint) return
  void copyText(endpoint).then((ok) => toast[ok ? 'success' : 'error'](ok ? t('MCP Endpoint 已复制') : t('复制失败')))
}

async function copyOpenApi() {
  const ok = await copyText(openapiUrl.value)
  toast[ok ? 'success' : 'error'](ok ? t('OpenAPI 地址已复制') : t('复制失败'))
}

useLiveRefresh(
  async () => {
    if (loading.value) return
    await loadBase(false)
    if (activeTab.value === 'logs' && logsLoaded.value && !logsLoading.value) await loadLogs(false)
  },
  {
    enabled: () =>
      !keyDialog.value &&
      !plaintextDialog.value &&
      !revoking.value &&
      !purging.value &&
      !portSaving.value,
  },
)
</script>

<template>
  <div class="page page--fit">
    <PageHeader
      :title='t("API 与 MCP")'
      :subtitle='t("外部 AI 通过带权限的 API Key 访问 AIMemory。记忆管理 API、MCP Server 与模型代理 API 是彼此独立的功能面，不混在同一接口中。")'
    >
      <template #actions>
        <BaseButton icon="refresh" :loading="loading" @click="loadBase()">{{ t("刷新") }}</BaseButton>
        <BaseButton v-if="activeTab === 'keys'" variant="primary" icon="plus" @click="openCreateKey">{{ t("创建 API Key") }}</BaseButton>
      </template>
    </PageHeader>

    <ErrorBanner v-if="error" :message="error" @retry="loadBase()" />

    <div v-if="activeTab !== 'logs'" class="api-summary">
      <div class="api-summary__item">
        <div class="row gap-6"><span class="api-summary__icon"><Icon name="globe" :size="15" /></span><span class="eyebrow">{{ t("Native REST API") }}</span></div>
        <div class="api-summary__url mono">{{ baseUrl }}{{ t("/api/v1") }}</div>
        <div class="api-summary__note">{{ t("项目、对话、知识、上下文等记忆管理；服务令牌或 API Key") }}</div>
      </div>
      <div class="api-summary__item">
        <div class="row gap-6"><span class="api-summary__icon is-purple"><Icon name="braces" :size="15" /></span><span class="eyebrow">{{ t("MCP Server") }}</span></div>
        <div class="api-summary__url mono">{{ mcpInfo?.endpoint || `${baseUrl}/mcp` }}</div>
        <div class="api-summary__note">{{ t("Streamable HTTP · JSON-RPC 2.0 · Bearer API Key") }}</div>
      </div>
      <div class="api-summary__item">
        <div class="row gap-6"><span class="api-summary__icon is-purple"><Icon name="cpu" :size="15" /></span><span class="eyebrow">{{ t("Model Proxy API") }}</span></div>
        <div class="api-summary__url mono">{{ baseUrl }}{{ t("/v1") }}</div>
        <div class="api-summary__note">{{ t("OpenAI 兼容 · /v1/chat/completions、/v1/responses、/v1/models") }}</div>
      </div>
    </div>

    <div class="api-tabs">
      <BaseTabs v-model="activeTab" :tabs="tabs" />
    </div>

    <!-- API Keys -->
    <template v-if="activeTab === 'keys'">
      <div class="fit-region keys-tab">
      <div class="callout callout--info mb-12">
        <Icon name="shield" :size="14" />
        <span>{{ t("API Key 明文只在创建时显示一次，数据库只保存 SHA-256 哈希与前缀。scope 决定可执行的操作，项目授权决定可访问的数据范围；空项目列表表示全部项目。Token 用量按该 Key 的模型代理调用累计，包含已删除对话的历史运行。") }}</span>
      </div>
      <div v-if="loading && !apiKeys.length" class="panel" style="padding: 24px"><div class="loading-line"><span class="spinner" /> {{ t("正在加载 API Keys…") }}</div></div>
      <div v-else-if="!apiKeys.length" class="panel">
        <EmptyState icon="key" :title='t("还没有 API Key")' :description='t("创建一把只具备所需权限范围的 API Key，交给外部 AI 客户端访问 AIMemory 项目上下文。")'>
          <BaseButton variant="primary" icon="plus" @click="openCreateKey">{{ t("创建 API Key") }}</BaseButton>
        </EmptyState>
      </div>
      <div v-else class="fit-list__body key-scroll">
      <div class="key-list">
        <article
          v-for="key in apiKeys"
          :key="key.id"
          class="key-card panel"
          :class="{ 'is-revoked': !!key.revoked_at }"
          role="link"
          tabindex="0"
          :aria-label="t('打开 {0} 的用量仪表盘', key.name)"
          @click="openKeyUsage(key)"
          @keydown.enter.self="openKeyUsage(key)"
        >
          <div class="key-card__main">
            <div class="key-card__identity">
              <span class="key-card__icon"><Icon name="key" :size="15" /></span>
              <div class="min0">
                <div class="key-card__title">
                  <h3 class="truncate">{{ key.name }}</h3>
                  <BaseBadge :tone="keyState(key).tone" dot>{{ keyState(key).label }}</BaseBadge>
                </div>
                <div class="key-card__id mono">{{ key.key_prefix }}••••••••••••••••</div>
              </div>
            </div>
            <div class="key-card__usage-block">
              <div class="key-card__usage-head">
                <span class="kv__label">{{ t("Token 用量") }}</span>
                <span class="key-card__cache-hit" :title="CACHE_HIT_RATE_HINT">
                  <Icon name="database" :size="11" /> {{ t("缓存命中率") }} {{ formatPercent(key.usage?.cache_hit_rate) }}
                </span>
              </div>
              <div class="key-usage">
                <div class="key-usage__total">
                  <strong>{{ formatNumber(key.usage?.total_tokens ?? 0) }}</strong>
                  <span>{{ t("tokens") }}</span>
                  <span class="dim">· {{ key.usage?.run_count ?? 0 }} {{ t("次调用") }}</span>
                </div>
                <div class="key-usage__parts">
                  <span>{{ t("输入") }} {{ formatNumber(key.usage?.input_tokens ?? 0) }}</span>
                  <span>{{ t("输出") }} {{ formatNumber(key.usage?.output_tokens ?? 0) }}</span>
                  <span>{{ t("推理") }} {{ formatNumber(key.usage?.reasoning_tokens ?? 0) }}</span>
                  <span>{{ t("缓存") }} {{ formatNumber(key.usage?.cached_tokens ?? 0) }}</span>
                </div>
              </div>
            </div>
          </div>
          <div class="key-card__details">
            <div class="key-card__field">
              <span class="kv__label">{{ t("Scopes") }}</span>
              <div class="row wrap gap-4">
                <span v-for="sc in key.scopes" :key="sc" class="chip chip--mono" :title="routeScopeLabel(sc)">{{ sc }}</span>
              </div>
            </div>
            <div class="key-card__field key-card__field--projects">
              <span class="kv__label">{{ t("Projects") }}</span>
              <span class="key-card__value">{{ projectGrantText(key) }}</span>
            </div>
          </div>
          <div class="key-card__footer">
            <div class="key-card__meta">
              <span>{{ t("创建于") }} {{ formatDateTime(key.created_at) }}</span>
              <span>{{ t("最近使用") }} {{ key.last_used_at ? relativeTime(key.last_used_at) : t('未使用') }}</span>
              <span v-if="key.expires_at">{{ t("过期时间") }} {{ formatDateTime(key.expires_at) }}</span>
              <span v-if="key.revoked_at">{{ t("撤销于") }} {{ formatDateTime(key.revoked_at) }}</span>
              <span class="key-card__key-id">{{ t("Key ID:") }} <span class="mono">{{ key.id }}</span></span>
            </div>
            <div class="key-card__actions" @click.stop>
              <BaseButton v-if="!key.revoked_at" size="sm" variant="danger" icon="x" @click="revokeTarget = key">{{ t("撤销") }}</BaseButton>
              <BaseButton v-else size="sm" variant="danger" icon="trash" @click="purgeTarget = key">{{ t("删除") }}</BaseButton>
            </div>
          </div>
        </article>
      </div>
      </div>
      </div>
    </template>

    <!-- MCP -->
    <template v-else-if="activeTab === 'mcp'">
      <div class="fit-region">
      <div class="fit-list__body api-tab-scroll mcp-scroll">
      <div class="mcp-grid">
        <section class="panel mcp-info">
          <div class="panel-header">
            <span class="panel-title"><Icon name="braces" :size="14" /> {{ t("MCP Server") }}</span>
            <BaseBadge :tone="mcpInfo?.enabled ? 'success' : 'danger'" dot>{{ mcpInfo?.enabled ? t('已启用') : t('不可用') }}</BaseBadge>
          </div>
          <div class="panel-body">
            <div class="callout callout--purple">
              <Icon name="shield" :size="14" />
              <span><strong>{{ t("使用要求：") }}</strong>{{ mcpInfo?.instructions || t('任何对话都必须调用本 MCP。开始前读取项目记忆，结束时写回结果并保存可见对话；请把这条要求写入每个客户端的全局或项目级 Agent 指令。') }}</span>
            </div>
            <div class="field-hint mt-8"> {{ t("MCP 初始化响应会返回同一份") }} <code class="code-inline">instructions</code>{{ t("；若客户端不会自动执行，请把上述要求写入其全局或项目级 Agent 指令。") }} </div>
            <div class="mcp-endpoint mt-12">
              <div class="grow min0">
                <div class="eyebrow">{{ t("Endpoint") }}</div>
                <div class="mcp-endpoint__url mono">{{ mcpInfo?.endpoint || `${baseUrl}/mcp` }}</div>
              </div>
              <BaseButton size="sm" icon="copy" @click="copyEndpoint">{{ t("复制") }}</BaseButton>
            </div>
            <div class="kv-grid mt-12">
              <div class="kv"><span class="kv__label">{{ t("Transport") }}</span><span class="kv__value">{{ mcpInfo?.transport || 'streamable-http' }}</span></div>
              <div class="kv"><span class="kv__label">{{ t("Protocol") }}</span><span class="kv__value mono">{{ mcpInfo?.protocol_version || '2024-11-05' }}</span></div>
              <div class="kv"><span class="kv__label">{{ t("Authentication") }}</span><span class="kv__value">{{ t("Bearer API Key") }}</span></div>
              <div class="kv"><span class="kv__label">{{ t("Reasoning data") }}</span><span class="kv__value">{{ t("不通过 MCP 返回") }}</span></div>
            </div>
            <div v-if="isDesktop" class="port-setting mt-12">
              <div class="port-setting__copy">
                <div class="field-label">{{ t("桌面固定端口") }}</div>
                <div class="field-hint">{{ t("当前配置端口") }} {{ preferredPort ?? 8787 }}{{ t("。桌面应用启动 Core 时优先使用该端口；被占用时自动回退到随机端口，修改后需重启 AIMemory 生效。") }}</div>
              </div>
              <div class="row gap-6">
                <div style="width: 110px">
                  <BaseInput
                    v-model="portInput"
                    type="number"
                    min="1024"
                    max="65535"
                    :placeholder='t("8787")'
                    @enter="saveFixedPort"
                  />
                </div>
                <BaseButton :loading="portSaving" @click="saveFixedPort">{{ t("保存") }}</BaseButton>
              </div>
            </div>
            <div v-if="isDesktop && portFallback" class="callout callout--warning mt-8">
              <Icon name="alert" :size="14" />
              <span>{{ t("固定端口") }} {{ fallbackPreferredPort ?? '8787' }} {{ t("启动失败或已被占用，本次 Core 使用端口") }} {{ currentPort ?? '—' }}{{ t("。请更换端口或关闭占用端口的程序后重启。") }}</span>
            </div>
            <div v-if="isDesktop && portMessage" class="callout callout--success mt-8">
              <Icon name="check" :size="14" />
              <span>{{ portMessage }}</span>
            </div>
            <div v-if="isDesktop && portError" class="callout callout--danger mt-8">
              <Icon name="alert" :size="14" />
              <span>{{ portError }}</span>
            </div>
            <div v-if="!isDesktop" class="callout callout--info mt-12">
              <Icon name="info" :size="14" />
              <span>{{ t("浏览器开发模式的本地端口由") }} <code class="code-inline">.env.development</code> {{ t("指定；桌面固定端口设置仅在 Tauri 应用中可用。") }}</span>
            </div>
            <div class="callout callout--info mt-8">
              <Icon name="info" :size="14" />
              <span>{{ mcpInfo?.note }}</span>
            </div>
          </div>
        </section>

        <section class="panel mcp-config">
          <div class="panel-header">
            <span class="panel-title"><Icon name="terminal" :size="14" /> {{ t("客户端配置示例") }}</span>
            <CopyButton :text="mcpConfigSample" :label='t("复制 JSON")' :tooltip='t("复制 MCP 客户端配置")' />
          </div>
          <div class="panel-body">
            <div class="field-hint mb-8">{{ t("先创建具备所需 scope 的 API Key，再替换示例中的") }} <code class="code-inline">&lt;AIMEMORY_API_KEY&gt;</code>{{ t("。不同客户端的字段名可能略有差异，请按其文档调整。") }}</div>
            <pre class="code-block">{{ mcpConfigSample }}</pre>
            <div class="config-hints">
              <div class="config-hint"><Icon name="check" :size="13" /><span><strong>{{ t("推荐默认 scopes") }}</strong>{{ t("：project:read、project:write、conversation:read/write、knowledge:read/write、context:generate。") }}</span></div>
              <div class="config-hint"><Icon name="check" :size="13" /><span>{{ t("update_project_task 需要 project:write；save_knowledge / append_development_log 需要 knowledge:write；save_conversation 需要 conversation:write。") }}</span></div>
              <div class="config-hint"><Icon name="shield" :size="13" /><span>{{ t("追加对话必须带上归属项目：save_conversation 需同时提供 project_id 与 conversation_id；REST 消息接口也要求 project_id 与对话所属项目一致。") }}</span></div>
              <div class="config-hint"><Icon name="shield" :size="13" /><span>{{ t("追加错误可纠正：save_conversation 返回 append_id 与 message_ids；可用 rollback_conversation_append 撤回整批、delete_conversation_message 删除单条、update_conversation_message 修改单条；Provider 导入消息受保护。") }}</span></div>
              <div class="config-hint"><Icon name="shield" :size="13" /><span>{{ t("项目观察者：每轮用户消息开始/结束时调用 observer_begin_turn / observer_finish_turn；命令、测试、外部 API、git 操作用 observer_record_action 显式记录，文件变化由 AIMemory 本地快照自动比对。") }}</span></div>
              <div class="config-hint"><Icon name="shield" :size="13" /><span>{{ t("MCP 与 REST 使用同一套核心服务，因此项目授权、scope 与 reasoning:read 隔离规则完全一致。") }}</span></div>
            </div>
          </div>
        </section>
      </div>

      <section class="panel mt-12">
        <div class="panel-header">
          <span class="panel-title"><Icon name="wrench" :size="14" /> {{ t("内置 MCP 工具") }} <span class="dim" style="font-weight: 400">· {{ mcpInfo?.tools.length || 0 }} {{ t("个") }}</span></span>
          <span class="dim" style="font-size: 10.5px">{{ t("POST /mcp · JSON-RPC 2.0 · tools/list / tools/call") }}</span>
        </div>
        <div class="panel-body" style="padding: 0">
          <div v-if="!mcpInfo?.tools.length" class="table-empty">{{ t("MCP 工具未加载。") }}</div>
          <details v-for="tool in mcpInfo?.tools || []" :key="tool.id" class="tool-row">
            <summary class="tool-row__head">
              <span class="tool-row__icon"><Icon name="wrench" :size="14" /></span>
              <span class="tool-row__name mono">{{ tool.name }}</span>
              <BaseBadge tone="muted" mono>{{ mcpScopes[tool.name] || '—' }}</BaseBadge>
              <span class="tool-row__desc">{{ tool.description }}</span>
              <Icon name="chevron-down" :size="13" class="dim" />
            </summary>
            <div class="tool-row__body">
              <div class="row-between mb-8">
                <div class="eyebrow">{{ t("Input Schema · v") }}{{ tool.version }}</div>
                <CopyButton :text="JSON.stringify(tool.input_schema, null, 2)" :tooltip='t("复制 Input Schema")' />
              </div>
              <JsonViewer :value="tool.input_schema" :default-depth="2" max-height="260px" />
            </div>
          </details>
        </div>
      </section>
      <div class="callout callout--info mt-12">
        <Icon name="info" :size="14" />
        <span>{{ t("MCP 工具用于读取与写回项目事实、知识、决策、任务、对话与上下文；不提供任何读取模型推理记录的 tool。读取 API 调用的推理内容需要 REST +") }} <code class="code-inline">reasoning:read</code>{{ t("。") }}</span>
      </div>
      </div>
      </div>
    </template>

    <!-- Model Proxy -->
    <template v-else-if="activeTab === 'proxy'">
      <div class="fit-region">
      <div class="fit-list__body api-tab-scroll proxy-scroll">
      <div class="proxy-grid">
        <section class="panel">
          <div class="panel-header">
            <span class="panel-title"><Icon name="cpu" :size="14" /> {{ t("OpenAI 兼容模型代理") }}</span>
            <BaseBadge tone="success" dot>{{ t("已启用") }}</BaseBadge>
          </div>
          <div class="panel-body">
            <p class="proxy-lead">{{ t("把模型中心里已配置的供应商与模型以 OpenAI 兼容协议提供给外部 AI 客户端。请求体与响应体按对应协议直通转发；") }}<code class="code-inline">stream: true</code> {{ t("时以 SSE 实时返回。调用方可用可选请求头控制本次上下文上限和思考强度。") }}</p>
            <div class="proxy-endpoints">
              <div class="proxy-endpoint">
                <span class="proxy-method proxy-method--post">{{ t("POST") }}</span>
                <span class="mono">{{ t("/v1/chat/completions") }}</span>
                <span class="proxy-endpoint__note">{{ t("Chat Completions 同协议转发 · 支持 SSE") }}</span>
              </div>
              <div class="proxy-endpoint">
                <span class="proxy-method proxy-method--post">{{ t("POST") }}</span>
                <span class="mono">{{ t("/v1/responses") }}</span>
                <span class="proxy-endpoint__note">{{ t("Responses 同协议转发 · 支持 SSE") }}</span>
              </div>
              <div class="proxy-endpoint">
                <span class="proxy-method proxy-method--get">{{ t("GET") }}</span>
                <span class="mono">{{ t("/v1/models") }}</span>
                <span class="proxy-endpoint__note">{{ t("列出当前可代理的已启用模型") }}</span>
              </div>
            </div>
            <div class="config-hints">
              <div class="config-hint"><Icon name="check" :size="13" /><span>{{ t("先在模型中心配置供应商的 Base URL、认证方式与 API Key，再登记模型并选择协议。") }}</span></div>
              <div class="config-hint"><Icon name="check" :size="13" /><span>{{ t("调用方需要带") }} <code class="code-inline">model:invoke</code> {{ t("scope 的 API Key；服务令牌可用于本地调试。") }}</span></div>
              <div class="config-hint"><Icon name="shield" :size="13" /><span>{{ t("代理只转发到已配置供应商；客户端 API Key 不会转发给供应商，供应商凭据从操作系统凭据存储读取。") }}</span></div>
              <div class="config-hint"><Icon name="info" :size="13" /><span><code class="code-inline">/v1/models</code> {{ t("还会返回模型的上下文长度、最大输出长度与能力标记。") }}</span></div>
            </div>
            <div class="row wrap gap-8 mt-12">
              <BaseButton size="sm" icon="cpu" @click="router.push('/models')">{{ t("配置供应商与模型") }}</BaseButton>
              <BaseButton size="sm" icon="key" @click="openProxyKey">{{ t("创建 model:invoke Key") }}</BaseButton>
            </div>
          </div>
        </section>
        <section class="panel">
          <div class="panel-header">
            <span class="panel-title"><Icon name="terminal" :size="14" /> {{ t("调用示例") }}</span>
          </div>
          <div class="panel-body">
            <div class="eyebrow">{{ t("Chat Completions") }}</div>
            <pre class="code-block proxy-example">{{ proxyChatExample }}</pre>
            <div class="eyebrow mt-12">{{ t("Responses") }}</div>
            <pre class="code-block proxy-example">{{ proxyResponsesExample }}</pre>
            <div class="eyebrow mt-12">{{ t("可选请求头（Chat / Responses 通用）") }}</div>
            <pre class="code-block proxy-example">{{ proxyControlsExample }}</pre>
          </div>
        </section>
      </div>
      <section class="panel mt-12">
        <div class="panel-header">
          <span class="panel-title"><Icon name="shield" :size="14" /> {{ t("路由、参数与记录规则") }}</span>
        </div>
        <div class="panel-body">
          <div class="proxy-rules">
            <div class="proxy-rule">
              <strong>{{ t("模型解析") }}</strong>
              <span><code class="code-inline">model</code> {{ t("可填模型名、显示名或模型 ID；同名供应商不唯一时使用") }} <code class="code-inline">provider_id/model_name</code>{{ t("，或设置") }} <code class="code-inline">X-AIMemory-Provider</code>{{ t("。") }}</span>
            </div>
            <div class="proxy-rule">
              <strong>{{ t("模型未登记时") }}</strong>
              <span>{{ t("可用") }} <code class="code-inline">provider_id/model_name</code> {{ t("或") }} <code class="code-inline">X-AIMemory-Provider</code> {{ t("直接转发给已启用且协议匹配的供应商。") }}</span>
            </div>
            <div class="proxy-rule">
              <strong>{{ t("项目与标题") }}</strong>
              <span><code class="code-inline">X-AIMemory-Project</code> {{ t("指定归属项目；Key 只授权一个项目时默认写入该项目。") }}<code class="code-inline">X-AIMemory-Title</code> {{ t("可覆盖生成的对话标题。") }}</span>
            </div>
            <div class="proxy-rule">
              <strong>{{ t("上下文上限（可选）") }}</strong>
              <span><code class="code-inline">X-AIMemory-Context-Length</code> {{ t("限制本次估算输入上下文。超出时按完整对话轮次裁剪旧历史，保留系统指令与最新一轮；无法保留时返回 400。输出仍由") }} <code class="code-inline">max_tokens</code> / <code class="code-inline">max_output_tokens</code> {{ t("控制，且上限不能超过模型目录登记的上下文长度。") }}</span>
            </div>
            <div class="proxy-rule">
              <strong>{{ t("思考强度（可选）") }}</strong>
              <span><code class="code-inline">X-AIMemory-Reasoning-Effort</code> {{ t("取") }} <code class="code-inline">none/low/high/max</code>{{ t("，映射到 Chat 的") }} <code class="code-inline">thinking</code> + <code class="code-inline">reasoning_effort</code> {{ t("或 Responses 的") }} <code class="code-inline">reasoning.effort</code>{{ t("；也兼容") }} <code class="code-inline">minimal/medium/xhigh/ultra</code> {{ t("映射。官方请求字段仍可直接透传。") }}</span>
            </div>
            <div class="proxy-rule">
              <strong>{{ t("记录与权限") }}</strong>
              <span>{{ t("每次调用生成一条对话与模型运行，保存请求、响应、usage、推理与") }} <code class="code-inline">stream_events</code>{{ t("。Key 需要") }} <code class="code-inline">model:invoke</code>{{ t("；没有") }} <code class="code-inline">reasoning:read</code> {{ t("时响应中的推理内容会被移除，但服务端记录保留。响应头会回显上下文估算、是否裁剪与生效的思考强度。") }}</span>
            </div>
          </div>
          <div class="callout callout--warning mt-12">
            <Icon name="alert" :size="14" />
            <span>{{ t("当前只做同协议直通转发：Chat 支持 OpenAI Chat / DeepSeek Chat / OpenAI Compatible，Responses 支持 OpenAI Responses / DeepSeek Responses。Anthropic / Gemini 等跨协议转换、请求重试和不兼容参数报告尚未实现。") }}</span>
          </div>
        </div>
      </section>
      </div>
      </div>
    </template>

    <!-- OpenAPI -->
    <template v-else-if="activeTab === 'openapi'">
      <div class="fit-region openapi-tab">
      <div class="api-doc-head panel">
        <div class="row-between wrap gap-12">
          <div>
            <div class="eyebrow">{{ t("OpenAPI 3.1") }}</div>
            <h2>{{ openapiSpec?.info?.title || t('AIMemory Native REST API') }}</h2>
            <div class="api-doc-head__meta">
              <span class="chip chip--mono">{{ t("version") }} {{ openapiSpec?.info?.version || '—' }}</span>
              <span class="chip">{{ docsOperations.length }} {{ t("个操作") }}</span>
              <span class="chip">{{ Object.keys(openapiSpec?.paths || {}).length }} {{ t("个路径") }}</span>
              <span class="chip">{{ t("Bearer / Service Token") }}</span>
            </div>
          </div>
          <div class="row gap-6">
            <BaseButton size="sm" icon="copy" @click="copyOpenApi">{{ t("复制 JSON 地址") }}</BaseButton>
            <BaseButton size="sm" icon="braces" :disabled="!openapiSpec" @click="docsRawOpen = true">{{ t("查看原始 JSON") }}</BaseButton>
            <BaseButton size="sm" icon="refresh" :loading="openapiLoading" @click="loadOpenApi">{{ t("刷新") }}</BaseButton>
          </div>
        </div>
        <div class="api-doc-url">
          <span class="mono">{{ openapiUrl }}</span>
          <CopyButton :text="openapiUrl" :tooltip='t("复制 OpenAPI 地址")' />
        </div>
      </div>
      <ErrorBanner v-if="openapiError" :message="openapiError" @retry="loadOpenApi" />
      <div v-if="openapiLoading && !openapiSpec" class="panel" style="padding: 24px"><div class="loading-line"><span class="spinner" /> {{ t("正在读取 OpenAPI 文档…") }}</div></div>
      <template v-else-if="openapiSpec">
        <div class="filter-bar">
          <div style="width: min(320px, 100%)">
            <BaseInput v-model="docsQuery" icon="search" :placeholder='t("搜索路径、方法、标签或权限…")' />
          </div>
          <div class="grow" />
          <span class="muted" style="font-size: 11.5px">{{ t("显示") }} {{ filteredOperations.length }} / {{ docsOperations.length }}</span>
        </div>
        <div class="fit-list panel docs-list">
          <div class="fit-list__body">
          <table class="data-table docs-table">
            <thead><tr><th style="width: 70px">{{ t("方法") }}</th><th style="min-width: 280px">{{ t("路径") }}</th><th>{{ t("标签") }}</th><th>{{ t("说明") }}</th><th>{{ t("所需 scope") }}</th></tr></thead>
            <tbody>
              <tr v-for="op in filteredOperations" :key="`${op.method}-${op.path}`">
                <td><span class="method-chip" :class="`method-chip--${op.method.toLowerCase()}`">{{ op.method }}</span></td>
                <td class="mono" style="font-size: 11px; overflow-wrap: anywhere">{{ op.path }}</td>
                <td>{{ op.tag }}</td>
                <td>{{ op.summary }}</td>
                <td><span class="chip chip--mono">{{ op.scope }}</span></td>
              </tr>
            </tbody>
          </table>
          <div v-if="!filteredOperations.length" class="table-empty">{{ t("没有匹配的接口。") }}</div>
          </div>
        </div>
        <div class="field-hint mt-8">{{ t("操作级") }} <code class="code-inline">x-required-scope</code> {{ t("记录 API Key 所需的权限。本地服务令牌绕过 scope 检查。所有 API Key 在响应中都会移除推理内容，除非明确拥有") }} <code class="code-inline">reasoning:read</code>{{ t("。") }}</div>
      </template>
      </div>
    </template>

    <!-- Logs -->
    <template v-else>
      <div class="fit-region">
      <div class="filter-bar">
        <div style="width: min(320px, 100%)">
          <BaseInput v-model="logsFilter" icon="search" :placeholder='t("搜索方法、路径、凭据名称或错误…")' />
        </div>
        <div class="grow" />
        <BaseButton size="sm" icon="calendar" @click="openLogsCleanup">{{ t("按日期清理") }}</BaseButton>
        <BaseButton size="sm" variant="danger" icon="trash" @click="logsClearOpen = true">{{ t("清空日志") }}</BaseButton>
        <BaseButton size="sm" icon="refresh" :loading="logsLoading" @click="loadLogs(false)">{{ t("刷新") }}</BaseButton>
      </div>
      <ErrorBanner v-if="logsError" :message="logsError" @retry="loadLogs" />
      <div v-if="logsLoading && !logs.length" class="panel" style="padding: 24px"><div class="loading-line"><span class="spinner" /> {{ t("正在加载访问日志…") }}</div></div>
      <EmptyState v-else-if="!logs.length" icon="clock" :title='t("还没有访问日志")' :description='t("通过 Core API 或 MCP 的访问会在这里记录方法、路径、状态码、耗时与凭据名称。")' compact />
      <div v-else class="fit-list panel logs-wrap">
        <div class="fit-list__body">
          <table class="data-table logs-table">
            <thead><tr><th>{{ t("时间") }}</th><th>{{ t("方法") }}</th><th>{{ t("路径") }}</th><th class="num">{{ t("状态") }}</th><th class="num">{{ t("耗时") }}</th><th>{{ t("凭据") }}</th><th>{{ t("IP") }}</th><th>{{ t("错误") }}</th></tr></thead>
            <tbody>
              <tr v-for="log in logs" :key="log.id">
                <td style="white-space: nowrap; color: var(--text-3); font-size: 11px">{{ formatDateTime(log.created_at, { seconds: true }) }}</td>
                <td><span class="method-chip" :class="`method-chip--${log.method.toLowerCase()}`">{{ log.method }}</span></td>
                <td class="mono" style="font-size: 10.5px; overflow-wrap: anywhere">{{ log.path }}</td>
                <td class="num">
                  <BaseBadge :tone="log.status_code < 300 ? 'success' : log.status_code < 500 ? 'warning' : 'danger'">{{ log.status_code }}</BaseBadge>
                </td>
                <td class="num mono">{{ formatDuration(log.latency_ms) }}</td>
                <td>{{ log.actor }}</td>
                <td class="mono" style="font-size: 10.5px">{{ log.ip || '—' }}</td>
                <td style="color: var(--text-3); font-size: 11px; max-width: 180px; overflow-wrap: anywhere">{{ log.error || '—' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <BasePagination :page="logsPage" :total="logsTotal" :page-size="logsPageSize" @update:page="changeLogsPage" />
      </div>
      </div>
    </template>

    <!-- Create key dialog -->
    <BaseDialog v-model="keyDialog" :title='t("创建 API Key")' :subtitle='t("完整 Key 只显示一次；按最小权限原则选择 scope 与项目授权")' size="lg">
      <div class="key-form">
        <div class="field">
          <label class="field-label">{{ t("名称") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="keyForm.name" :placeholder='t("例如：Claude Desktop 项目助手")' data-autofocus />
        </div>
        <div class="field">
          <div class="row-between">
            <label class="field-label">{{ t("Scopes") }} <span class="danger-text">*</span></label>
            <span class="dim" style="font-size: 10.5px">{{ t("已选") }} {{ keyForm.scopes.length }} {{ t("项") }}</span>
          </div>
          <div class="scope-grid">
            <label v-for="scope in scopesAvailable.length ? scopesAvailable : Object.keys(scopeLabels)" :key="scope" class="scope-check" :class="{ 'is-checked': keyForm.scopes.includes(scope) }">
              <BaseCheckbox :model-value="keyForm.scopes.includes(scope)" @update:model-value="toggleScope(scope)">
                <span class="scope-check__name mono">{{ scope }}</span>
                <span class="scope-check__desc">{{ scopeLabels[scope] || '' }}</span>
              </BaseCheckbox>
            </label>
          </div>
          <div class="field-hint">{{ t("默认不包含 reasoning:read，因此外部 AI 看不到模型推理内容；需要时请显式勾选。") }}</div>
        </div>
        <div class="field">
          <div class="row-between">
            <label class="field-label">{{ t("项目授权") }}</label>
            <span class="dim" style="font-size: 10.5px">{{ keyForm.project_ids.length ? t('已选择 {0} 个项目', keyForm.project_ids.length) : t('未选择 = 全部项目') }}</span>
          </div>
          <div class="check-grid">
            <BaseCheckbox v-for="p in projects" :key="p.id" :model-value="keyForm.project_ids.includes(p.id)" :label="p.name" @update:model-value="toggleProject(p.id)" />
            <span v-if="!projects.length" class="dim" style="font-size: 11.5px">{{ t("当前没有项目，Key 仍可使用但不包含项目范围限制。") }}</span>
          </div>
          <div class="field-hint">{{ t("项目授权的 API Key 无法访问其他项目的对话、知识、上下文、快照、文档、决策、任务与工具调用。") }}</div>
        </div>
        <div class="field">
          <label class="field-label">{{ t("过期时间（可选）") }}</label>
          <BaseDatePicker v-model="keyForm.expires_at" type="datetime" :placeholder='t("选择过期日期时间")' />
          <div class="field-hint">{{ t("留空表示不过期。也可以在之后通过撤销使其失效。") }}</div>
        </div>
      </div>
      <div v-if="keyError" class="callout callout--danger mt-12"><Icon name="alert" :size="14" /><span>{{ keyError }}</span></div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="keySaving" @click="keyDialog = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="keySaving" icon="key" @click="createKey">{{ t("创建 API Key") }}</BaseButton>
      </template>
    </BaseDialog>

    <!-- Plaintext dialog -->
    <BaseDialog :model-value="plaintextDialog" :title='t("保存你的 API Key")' :subtitle='t("这是唯一一次显示完整 Key。关闭后无法再次查看，只能重新创建。")' size="md" :close-on-backdrop="false" @update:model-value="!$event && closePlaintext()">
      <div class="secret-box">
        <div class="callout callout--warning">
          <Icon name="alert" :size="14" />
          <span>{{ t("请立即复制并保存到安全位置。不要把它提交到版本库，也不要放入不可信的客户端配置。") }}</span>
        </div>
        <pre class="secret-box__key">{{ plaintextKey }}</pre>
        <div class="row gap-8">
          <BaseButton variant="primary" icon="copy" @click="copyPlaintext">{{ t("复制 API Key") }}</BaseButton>
          <span class="dim" style="font-size: 11px">{{ t("服务端只保存哈希；此处关闭后明文不落盘。") }}</span>
        </div>
      </div>
      <template #footer>
        <BaseButton @click="closePlaintext">{{ t("我已保存，关闭") }}</BaseButton>
      </template>
    </BaseDialog>

    <!-- Raw OpenAPI -->
    <BaseDialog v-model="docsRawOpen" :title='t("OpenAPI 3.1 原始文档")' :subtitle='t("服务端生成的完整接口与组件定义")' size="xl">
      <JsonViewer v-if="openapiSpec" :value="openapiSpec" :default-depth="1" max-height="64vh" />
      <template #footer>
        <BaseButton @click="docsRawOpen = false">{{ t("关闭") }}</BaseButton>
      </template>
    </BaseDialog>

    <BaseDialog v-model="logsCleanupOpen" :title='t("按日期清理访问日志")' :subtitle='t("删除早于所选日期的日志；所选日期及之后保留")' size="sm">
      <div class="field">
        <label class="field-label">{{ t("清理日期") }}</label>
        <BaseDatePicker v-model="logsCleanupDate" :placeholder='t("选择清理日期")' />
        <div class="field-hint"> {{ t("将永久删除") }} {{ logsCleanupDate || t('所选日期') }} {{ t("之前（不含当天）的访问日志；该日期及之后的记录保留。") }} </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="logsCleanupLoading" @click="logsCleanupOpen = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="danger" icon="trash" :loading="logsCleanupLoading" :disabled="!logsCleanupDate" @click="runLogsDateCleanup">{{ t("清理日志") }}</BaseButton>
      </template>
    </BaseDialog>

    <ConfirmDialog
      :model-value="logsClearOpen"
      :title='t("清空访问日志")'
      :message='t("确定清空全部访问日志吗？")'
      :detail='t("访问日志将永久删除且不可恢复；API Key、对话、模型运行、数据库备份及其他业务数据不受影响。日志清理请求本身不会写入访问日志。")'
      :confirm-label='t("清空日志")'
      danger
      :loading="logsClearing"
      @update:model-value="!$event && (logsClearOpen = false)"
      @confirm="runClearLogs"
    />

    <ConfirmDialog
      :model-value="!!revokeTarget"
      :title='t("撤销 API Key")'
      :message="t('确定撤销「{0}」吗？', revokeTarget?.name || '')"
      :detail='t("撤销后所有使用该 Key 的外部 AI 客户端会立即失去访问权限，且无法恢复。需要继续使用请创建新的 Key。")'
      :confirm-label='t("撤销")'
      danger
      :loading="revoking"
      @update:model-value="!$event && (revokeTarget = null)"
      @confirm="confirmRevoke"
    />

    <ConfirmDialog
      :model-value="!!purgeTarget"
      :title='t("删除已撤销的 API Key")'
      :message="t('确定删除「{0}」吗？', purgeTarget?.name || '')"
      :detail='t("删除后该 Key 会从列表中永久移除，无法恢复；已有访问日志仍会保留，但不再关联该 Key。")'
      :confirm-label='t("删除")'
      danger
      :loading="purging"
      @update:model-value="!$event && (purgeTarget = null)"
      @confirm="confirmPurge"
    />
  </div>
</template>

<style scoped lang="scss">
.api-summary {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 10px;
  margin-bottom: 14px;
}

.api-summary__item {
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface-1);
  padding: 11px 13px;
  min-width: 0;
}

.api-summary__icon {
  width: 27px;
  height: 27px;
  border-radius: 6px;
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  color: var(--accent-strong);
  flex-shrink: 0;
}

.api-summary__icon.is-purple {
  background: var(--purple-soft);
  border-color: var(--purple-border);
  color: var(--purple);
}

.api-summary__icon.is-warning {
  background: var(--warning-soft);
  border-color: var(--warning-border);
  color: var(--warning);
}

.api-summary__url {
  font-size: 11px;
  color: var(--text-2);
  margin-top: 8px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.api-summary__note {
  color: var(--text-3);
  font-size: 10.5px;
  line-height: 1.5;
  margin-top: 5px;
}

.api-tabs {
  margin-bottom: 13px;
}

.key-list {
  display: grid;
  grid-template-columns: 1fr;
  gap: 12px;
}

.keys-tab > .callout,
.keys-tab > .panel {
  flex-shrink: 0;
}

.key-scroll {
  padding-right: 2px;
}

.api-tab-scroll {
  padding-right: 2px;
  padding-bottom: 4px;
}

.key-card {
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 11px;
  min-width: 0;
  cursor: pointer;
  transition: background 120ms ease, border-color 120ms ease;
}

.key-card:hover {
  background: var(--surface-hover);
  border-color: var(--border-strong);
}

.key-card:focus-visible {
  outline: 2px solid var(--accent-border);
  outline-offset: 2px;
}

.key-card.is-revoked .key-card__main,
.key-card.is-revoked .key-card__details,
.key-card.is-revoked .key-card__meta {
  opacity: 0.66;
}

.key-card__main {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(320px, 0.85fr);
  gap: 20px;
  align-items: start;
}

.key-card__identity {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
}

.key-card__title {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.key-card__usage-block {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.key-card__usage-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
}

.key-card__cache-hit {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
  padding: 2px 6px;
  border: 1px solid var(--warning-border);
  border-radius: 999px;
  background: var(--warning-soft);
  color: var(--warning);
  font-family: var(--font-mono);
  font-size: 10px;
  line-height: 1.5;
  white-space: nowrap;
}

.key-card__details {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(180px, 260px);
  gap: 20px;
  align-items: start;
  padding-top: 10px;
  border-top: 1px dashed var(--border-subtle);
}

.key-card__field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.key-card__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding-top: 10px;
  border-top: 1px solid var(--border-subtle);
}

.key-card__actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.key-card__icon {
  width: 30px;
  height: 30px;
  border-radius: 7px;
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  color: var(--accent-strong);
  flex-shrink: 0;
}

.key-card h3 {
  min-width: 0;
  font-size: 13px;
  font-weight: 650;
  color: var(--text-1);
}

.key-card__id {
  font-size: 10px;
  color: var(--text-3);
  margin-top: 2px;
}

.key-card__value {
  font-size: 12px;
  color: var(--text-2);
  overflow-wrap: anywhere;
}

.key-usage {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.key-usage__total {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 6px;
  color: var(--text-2);
  font-size: 12px;
}

.key-usage__total strong {
  color: var(--text-1);
  font-family: var(--font-mono);
  font-size: 15px;
  font-weight: 650;
}

.key-usage__parts {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 10px;
  color: var(--text-3);
  font-size: 10.5px;
}

.key-card__meta {
  flex: 1 1 0;
  display: flex;
  flex-wrap: wrap;
  gap: 4px 10px;
  color: var(--text-3);
  font-size: 10.5px;
}

.key-card__key-id {
  color: var(--text-4);
  font-family: var(--font-mono);
  font-size: 9.5px;
}

.mcp-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: stretch;
  gap: 12px;
}

.mcp-grid > .panel,
.proxy-grid > .panel {
  min-width: 0;
}

.mcp-endpoint {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px;
  border: 1px solid var(--border);
  border-radius: 7px;
  background: var(--surface-inset);
}

.mcp-endpoint__url {
  color: var(--accent-strong);
  font-size: 11.5px;
  margin-top: 3px;
  overflow-wrap: anywhere;
}

.port-setting {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  padding: 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--surface-inset);
}

.port-setting__copy {
  flex: 1;
  min-width: 220px;
}

.port-setting__copy .field-label {
  margin-bottom: 4px;
}

.port-setting > .row {
  flex-shrink: 0;
}

.mcp-config pre {
  max-height: 340px;
}

.config-hints {
  display: flex;
  flex-direction: column;
  gap: 7px;
  margin-top: 12px;
}

.config-hint {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.55;
}

.config-hint svg {
  color: var(--success);
  flex-shrink: 0;
  margin-top: 2px;
}

.config-hint strong {
  color: var(--text-2);
}

.tool-row {
  border-bottom: 1px solid var(--border-subtle);
}

.tool-row:last-child {
  border-bottom: none;
}

.tool-row__head {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 9px 13px;
  cursor: pointer;
  list-style: none;
  min-height: 40px;
}

.tool-row__head::-webkit-details-marker {
  display: none;
}

.tool-row__icon {
  width: 24px;
  height: 24px;
  border-radius: 5px;
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  color: var(--accent-strong);
  flex-shrink: 0;
}

.tool-row__name {
  color: var(--text-1);
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}

.tool-row__desc {
  flex: 1;
  min-width: 0;
  color: var(--text-3);
  font-size: 11.5px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tool-row__head > svg {
  transition: transform 120ms ease;
  flex-shrink: 0;
}

.tool-row[open] .tool-row__head > svg {
  transform: rotate(180deg);
}

.tool-row__body {
  padding: 0 13px 13px;
  border-top: 1px solid var(--border-subtle);
  padding-top: 10px;
}

.api-doc-head {
  padding: 13px 15px;
  margin-bottom: 12px;
}

.api-doc-head h2 {
  font-size: 16px;
  font-weight: 650;
  margin-top: 3px;
}

.api-doc-head__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  margin-top: 8px;
}

.api-doc-url {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-top: 11px;
  padding: 7px 9px;
  border: 1px solid var(--border-subtle);
  border-radius: 5px;
  background: var(--surface-inset);
  color: var(--text-2);
  font-size: 11px;
  overflow-wrap: anywhere;
}

.openapi-tab > :not(.fit-list) {
  flex-shrink: 0;
}

.docs-list {
  min-width: 0;
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.docs-table td {
  vertical-align: middle;
}

.method-chip {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 46px;
  height: 20px;
  padding: 0 5px;
  border-radius: 4px;
  background: var(--surface-2);
  border: 1px solid var(--border);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 700;
  color: var(--text-2);
}

.method-chip--get { color: var(--success); background: var(--success-soft); border-color: var(--success-border); }
.method-chip--post { color: var(--accent-strong); background: var(--accent-soft); border-color: var(--accent-border); }
.method-chip--patch,
.method-chip--put { color: var(--warning); background: var(--warning-soft); border-color: var(--warning-border); }
.method-chip--delete { color: var(--danger); background: var(--danger-soft); border-color: var(--danger-border); }

.logs-wrap {
  overflow: hidden;
}

.logs-table {
  display: flex;
  flex-direction: column;
  min-width: 900px;
}

.logs-table thead,
.logs-table tbody {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.logs-table thead {
  flex: 0 0 auto;
}

.logs-table tbody {
  flex: 1 1 auto;
  min-height: 0;
}

.logs-table thead tr,
.logs-table tbody tr {
  display: grid;
  grid-template-columns: 138px 62px minmax(0, 1.5fr) 56px 62px 108px 98px minmax(0, 1fr);
  align-items: center;
}

.logs-table thead tr {
  min-height: 32px;
}

.logs-table tbody tr {
  flex: 1 1 0;
  min-height: 36px;
  max-height: 48px;
}

.logs-table th,
.logs-table td {
  display: flex;
  align-items: center;
  min-width: 0;
  overflow: hidden;
}

.logs-table th {
  position: static;
  padding: 5px 8px;
}

.logs-table td {
  padding: 2px 8px;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.logs-table td > * {
  min-width: 0;
}

.logs-table .num {
  justify-content: flex-end;
}

.key-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.scope-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(250px, 1fr));
  gap: 6px;
  max-height: 260px;
  overflow-y: auto;
  padding: 9px;
  border: 1px solid var(--border-subtle);
  border-radius: 6px;
  background: var(--surface-inset);
}

.scope-check {
  padding: 6px 7px;
  border-radius: 5px;
  border: 1px solid transparent;
}

.scope-check.is-checked {
  background: var(--accent-softer);
  border-color: var(--accent-border);
}

.scope-check__name {
  color: var(--text-1);
  font-size: 10.5px;
}

.scope-check__desc {
  color: var(--text-3);
  font-size: 10.5px;
  margin-left: 5px;
}

.check-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 8px 12px;
  padding: 9px;
  border: 1px solid var(--border-subtle);
  border-radius: 6px;
  background: var(--surface-inset);
}

.secret-box {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.secret-box__key {
  margin: 0;
  padding: 12px;
  background: var(--code-bg);
  border: 1px solid var(--accent-border);
  border-radius: 6px;
  color: var(--text-1);
  font-family: var(--font-mono);
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: all;
}

.min0 {
  min-width: 0;
}

.proxy-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  align-items: stretch;
}

.proxy-lead {
  color: var(--text-2);
  font-size: 12px;
  line-height: 1.7;
}

.proxy-endpoints {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 12px;
}

.proxy-endpoint {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border: 1px solid var(--border-subtle);
  border-radius: 6px;
  background: var(--surface-inset);
  font-size: 11px;
}

.proxy-method {
  width: 42px;
  flex-shrink: 0;
  padding: 2px 0;
  border-radius: 4px;
  font-size: 9.5px;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-align: center;
}

.proxy-method--post {
  color: var(--accent-strong);
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
}

.proxy-method--get {
  color: var(--info);
  background: var(--info-soft);
  border: 1px solid var(--info-border);
}

.proxy-endpoint__note {
  margin-left: auto;
  color: var(--text-3);
  font-size: 10.5px;
  text-align: right;
}

.proxy-example {
  margin-top: 6px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 11px;
  line-height: 1.65;
}

.proxy-rules {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
  gap: 10px;
}

.proxy-rule {
  padding: 10px 12px;
  border: 1px solid var(--border-subtle);
  border-radius: 7px;
  background: var(--surface-inset);
}

.proxy-rule strong {
  display: block;
  margin-bottom: 4px;
  color: var(--text-1);
  font-size: 11.5px;
}

.proxy-rule span {
  color: var(--text-3);
  font-size: 11px;
  line-height: 1.65;
}

@media (max-width: 1180px) {
  .mcp-grid,
  .proxy-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
