<script setup lang="ts">
import { t } from '@/i18n'

import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseInput from '@/components/base/BaseInput.vue'
import BaseTextarea from '@/components/base/BaseTextarea.vue'
import BaseSelect from '@/components/base/BaseSelect.vue'
import BaseCheckbox from '@/components/base/BaseCheckbox.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseTabs from '@/components/base/BaseTabs.vue'
import BaseDialog from '@/components/base/BaseDialog.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import JsonViewer from '@/components/data-view/JsonViewer.vue'
import KeyValueViewer from '@/components/data-view/KeyValueViewer.vue'
import CapabilityMatrix from '@/components/model/CapabilityMatrix.vue'
import { useToastStore } from '@/stores/toast'
import { useAppStore } from '@/stores/app'
import { modelService } from '@/services/model.service'
import { protocolService } from '@/services/protocol.service'
import { toolService } from '@/services/tool.service'
import { apiErrorMessage } from '@/services/http'
import type { CapabilityDetailInput, Model, ModelCapability, ModelConnectionTestResult, ModelProfile, Provider } from '@/types/model'
import type { ProtocolDefinition, Registry } from '@/types/protocol'
import type { ToolDefinition } from '@/types/tool'
import { CAPABILITY_STATUS_LABELS, CAPABILITY_STATUS_TONE } from '@/utils/labels'
import { CAPABILITY_KEYS } from '@/types/model'
import { REASONING_EFFORT_LABELS, REASONING_MODE_LABELS, REASONING_SUMMARIES } from '@/types/reasoning'
import { formatDateTime, formatDuration, formatNumber, prettyJson } from '@/utils/format'

const route = useRoute()
const router = useRouter()
const toast = useToastStore()
const app = useAppStore()

const allowedTabs = ['overview', 'capabilities', 'parameters', 'reasoning', 'tools', 'multimodal', 'protocols', 'profiles', 'test']
const loading = ref(true)
const error = ref('')
const model = ref<Model | null>(null)
const provider = ref<Provider | null>(null)
const providers = ref<Provider[]>([])
const capabilities = ref<ModelCapability[]>([])
const allProtocols = ref<ProtocolDefinition[]>([])
const registry = ref<Registry | null>(null)
const profiles = ref<ModelProfile[]>([])
const toolDefs = ref<ToolDefinition[]>([])
const testProtocol = ref('')
const testingConnection = ref(false)
const connectionResult = ref<ModelConnectionTestResult | null>(null)
const connectionError = ref('')

const activeTab = computed({
  get: () => {
    const tab = String(route.query.tab || 'overview')
    return allowedTabs.includes(tab) ? tab : 'overview'
  },
  set: (value: string) => {
    void router.replace({ query: { ...route.query, tab: value } })
  },
})

const tabs = computed(() => [
  { key: 'overview', label: t('概览') },
  { key: 'capabilities', label: t('能力 Capabilities'), count: capabilities.value.length },
  { key: 'parameters', label: t('参数 Parameters') },
  { key: 'reasoning', label: t('推理 Reasoning') },
  { key: 'tools', label: t('工具 Tools') },
  { key: 'multimodal', label: t('多模态') },
  { key: 'protocols', label: t('协议') },
  { key: 'profiles', label: t('Profiles'), count: profiles.value.length },
  { key: 'test', label: t('连接测试') },
])

const protocolMap = computed(() => new Map(allProtocols.value.map((p) => [p.id, p])))
const modelProtocolDefs = computed(() => (model.value?.protocols || []).map((id) => protocolMap.value.get(id)).filter(Boolean) as ProtocolDefinition[])
const protocolOptions = computed(() => allProtocols.value.map((p) => ({ value: p.id, label: p.display_name })))
const providerOptions = computed(() => providers.value.map((p) => ({ value: p.id, label: p.name })))
const testProtocolOptions = computed(() => {
  const providerProtocols = new Set(provider.value?.supported_protocols || [])
  const testable = new Set([
    'openai_chat_completions',
    'deepseek_chat_completions',
    'openai_compatible',
    'openai_responses',
    'deepseek_responses',
    'anthropic_messages',
  ])
  return (model.value?.protocols || [])
    .filter((id) => providerProtocols.has(id) && testable.has(id))
    .map((id) => ({ value: id, label: protocolMap.value.get(id)?.display_name || id }))
})
const testProtocolLabel = computed(() => protocolMap.value.get(testProtocol.value)?.display_name || testProtocol.value || '—')
const canTestConnection = computed(() => Boolean(model.value && testProtocol.value && testProtocolOptions.value.length))

const overviewItems = computed(() => {
  const m = model.value
  if (!m) return []
  return [
    { label: t('Provider'), value: provider.value?.name || m.provider_id, mono: false },
    { label: t('model_name'), value: m.model_name, mono: true },
    { label: t('Status'), value: m.status === 'enabled' ? t('启用') : t('停用'), tone: m.status === 'enabled' ? 'success' : 'muted' },
    { label: t('Protocols'), value: m.protocols.length ? m.protocols.join(', ') : t('未声明'), mono: true },
    { label: t('Context length'), value: m.context_length === null ? '—' : `${formatNumber(m.context_length)} tokens` },
    { label: t('Max output'), value: m.max_output_tokens === null ? '—' : `${formatNumber(m.max_output_tokens)} tokens` },
    { label: t('Created'), value: formatDateTime(m.created_at) },
    { label: t('Updated'), value: formatDateTime(m.updated_at) },
  ]
})

async function load(showSpinner = true) {
  if (showSpinner) loading.value = true
  error.value = ''
  try {
    const m = await modelService.getModel(String(route.params.id))
    model.value = m
    const [caps, protocols, reg, profs, ps, tools] = await Promise.all([
      modelService.capabilities(m.id),
      protocolService.list(),
      protocolService.registry().catch(() => null),
      modelService.profiles(),
      modelService.providers(),
      toolService.definitions().catch(() => []),
    ])
    capabilities.value = caps
    allProtocols.value = protocols
    registry.value = reg
    profiles.value = profs
    providers.value = ps
    provider.value = ps.find((p) => p.id === m.provider_id) || null
    toolDefs.value = tools
    app.setTabTitle(route.path, t('模型 · {0}', m.display_name))
    app.setInspector({
      kind: 'Model',
      title: m.display_name,
      subtitle: t('{0} · {1}', provider.value?.name || m.provider_id, m.model_name),
      properties: [
        { label: t('Status'), value: m.status, tone: m.status === 'enabled' ? 'success' : 'muted' },
        { label: t('Protocols'), value: m.protocols.join(', ') || '—', mono: true },
        { label: t('Reasoning'), value: m.capabilities.reasoning || 'unknown' },
        { label: t('Tool calling'), value: m.capabilities.tool_calling || 'unknown' },
        { label: t('Vision'), value: m.capabilities.vision || 'unknown' },
        { label: t('Context'), value: m.context_length === null ? '—' : formatNumber(m.context_length) },
      ],
      raw: m,
      rawLabel: t('Model JSON'),
    })
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
}

onMounted(() => load())

// ---------------------------------------------------------------------------
// Basic edit
// ---------------------------------------------------------------------------
const editDialog = ref(false)
const savingEdit = ref(false)
const editForm = reactive({ provider_id: '', model_name: '', display_name: '', protocols: [] as string[], status: 'enabled', context_length: '', max_output_tokens: '' })

function openEdit() {
  const m = model.value
  if (!m) return
  editForm.provider_id = m.provider_id
  editForm.model_name = m.model_name
  editForm.display_name = m.display_name
  editForm.protocols = [...m.protocols]
  editForm.status = m.status
  editForm.context_length = m.context_length === null ? '' : String(m.context_length)
  editForm.max_output_tokens = m.max_output_tokens === null ? '' : String(m.max_output_tokens)
  editDialog.value = true
}

function toggleEditProtocol(id: string) {
  editForm.protocols = editForm.protocols.includes(id) ? editForm.protocols.filter((p) => p !== id) : [...editForm.protocols, id]
}

function optionalInt(value: string): number | null {
  if (value.trim() === '') return null
  const n = Number(value)
  return Number.isFinite(n) ? Math.round(n) : null
}

async function saveEdit() {
  if (!model.value) return
  if (!editForm.model_name.trim()) {
    toast.error(t('模型名称不能为空'))
    return
  }
  savingEdit.value = true
  try {
    await modelService.updateModel(model.value.id, {
      provider_id: editForm.provider_id, model_name: editForm.model_name.trim(),
      display_name: editForm.display_name.trim() || editForm.model_name.trim(),
      protocols: editForm.protocols, status: editForm.status,
      context_length: optionalInt(editForm.context_length), max_output_tokens: optionalInt(editForm.max_output_tokens),
    })
    editDialog.value = false
    toast.success(t('模型信息已更新'))
    await load(false)
  } catch (err) {
    toast.error(t('保存模型失败'), apiErrorMessage(err))
  } finally {
    savingEdit.value = false
  }
}

// ---------------------------------------------------------------------------
// Capability detail editing
// ---------------------------------------------------------------------------
const capDialog = ref(false)
const capJson = ref('[]')
const capSaving = ref(false)
const capError = ref('')

function openCapabilityEdit() {
  capJson.value = prettyJson(
    capabilities.value.map((c) => ({
      protocol: c.protocol, capability: c.capability, status: c.status, api_version: c.api_version || '',
      supported_parameters: c.supported_parameters || [], supported_values: c.supported_values || [],
      documentation_url: c.documentation_url || '', verified_at: c.verified_at || '', test_status: c.test_status,
    })),
  )
  capError.value = ''
  capDialog.value = true
}

async function saveCapabilities() {
  if (!model.value) return
  let parsed: unknown
  try {
    parsed = JSON.parse(capJson.value)
  } catch (err) {
    capError.value = t('不是合法 JSON：{0}', (err as Error).message)
    return
  }
  if (!Array.isArray(parsed)) {
    capError.value = t('能力明细必须是 JSON 数组')
    return
  }
  const keys = new Set<string>(CAPABILITY_KEYS)
  for (const [idx, item] of parsed.entries()) {
    if (!item || typeof item !== 'object' || !('protocol' in item) || !('capability' in item)) {
      capError.value = t('第 {0} 项需要 protocol 与 capability 字段', idx + 1)
      return
    }
    if (!keys.has((item as any).capability)) {
      capError.value = t('第 {0} 项 capability 不在统一定义中', idx + 1)
      return
    }
    if (!['supported', 'unsupported', 'unknown'].includes((item as any).status)) {
      capError.value = t('第 {0} 项 status 必须是 supported / unsupported / unknown', idx + 1)
      return
    }
  }
  capSaving.value = true
  capError.value = ''
  try {
    await modelService.setCapabilities(model.value.id, parsed as CapabilityDetailInput[])
    capDialog.value = false
    toast.success(t('能力明细已更新'))
    await load(false)
  } catch (err) {
    capError.value = apiErrorMessage(err)
  } finally {
    capSaving.value = false
  }
}

function capabilityRows(protocol: string) {
  return capabilities.value.filter((c) => c.protocol === protocol)
}

const protocolsWithCapabilities = computed(() => {
  const set = new Set(capabilities.value.map((c) => c.protocol))
  for (const p of model.value?.protocols || []) set.add(p)
  return Array.from(set)
})

// ---------------------------------------------------------------------------
// Reasoning / tools helpers
// ---------------------------------------------------------------------------
function reasoningStatus(): string {
  return model.value?.capabilities.reasoning || 'unknown'
}

const reasoningProfiles = computed(() =>
  profiles.value.filter((p) => p.config && typeof p.config === 'object' && p.config.reasoning),
)

function profileReasoningSummary(p: ModelProfile): string {
  const r = p.config?.reasoning || {}
  if (!r || Object.keys(r).length === 0) return t('未配置推理')
  const mode = REASONING_MODE_LABELS[r.mode] || r.mode || '—'
  const effort = REASONING_EFFORT_LABELS[r.effort] || r.effort || '—'
  return `${mode} · ${effort}`
}

const reasoningDetailRows = computed(() => capabilities.value.filter((c) => c.capability === 'reasoning' || c.capability === 'reasoning_effort'))
const toolDetailRows = computed(() => capabilities.value.filter((c) => c.capability === 'tool_calling' || c.capability === 'parallel_tool_calls'))
const multimodalDetailRows = computed(() =>
  capabilities.value.filter((c) => ['vision', 'audio_input', 'audio_output', 'video_input'].includes(c.capability)),
)

const relevantParameters = computed(() =>
  (registry.value?.parameters || []).map((p) => ({
    ...p,
    relevant: p.protocols.includes('*') || p.protocols.some((proto) => (model.value?.protocols || []).includes(proto)),
  })),
)

const profileParams = computed(() => {
  const m = model.value
  if (!m) return []
  return profiles.value.map((p) => ({
    id: p.id,
    name: p.name,
    protocol: p.protocol,
    description: p.description,
    config: p.config,
    protocolMatch: !p.protocol || m.protocols.includes(p.protocol),
    reasoning: profileReasoningSummary(p),
  }))
})

function adapterFor(protocolId: string) {
  return registry.value?.adapters.find((a) => a.protocol === protocolId)
}

function featureEntries(protocol: ProtocolDefinition) {
  return Object.entries(protocol.features || {}).slice(0, 10)
}

function featureText(value: unknown): string {
  if (Array.isArray(value)) return value.slice(0, 4).join(', ')
  if (typeof value === 'object' && value !== null) return JSON.stringify(value)
  return String(value)
}

// ---------------------------------------------------------------------------
// Configuration checks (offline; no fake model request)
// ---------------------------------------------------------------------------
interface CheckItem { key: string; label: string; status: 'pass' | 'warn' | 'fail' | 'info'; detail: string }
const checkNonce = ref(0)

const checks = computed<CheckItem[]>(() => {
  void checkNonce.value
  const m = model.value
  const p = provider.value
  if (!m) return []
  const list: CheckItem[] = []
  list.push({
    key: 'provider', label: t('供应商存在并启用'),
    status: p ? (p.enabled ? 'pass' : 'fail') : 'fail',
    detail: p ? (p.enabled ? t('{0} 已启用', p.name) : t('{0} 当前处于停用状态', p.name)) : t('未找到供应商记录'),
  })
  const protos = m.protocols
  list.push({
    key: 'protocols', label: t('模型已声明协议'),
    status: protos.length ? 'pass' : 'warn',
    detail: protos.length ? protos.join(', ') : t('未声明协议时无法执行能力校验与协议映射'),
  })
  if (p && protos.length) {
    const unsupported = protos.filter((id) => !(p.supported_protocols || []).includes(id))
    list.push({
      key: 'provider-protocols', label: t('协议在供应商支持范围内'),
      status: unsupported.length ? 'fail' : 'pass',
      detail: unsupported.length ? t('供应商未声明支持：{0}', unsupported.join(', ')) : t('模型协议均被供应商声明支持'),
    })
  }
  const unknowns = CAPABILITY_KEYS.filter((k) => (m.capabilities?.[k] || 'unknown') === 'unknown')
  list.push({
    key: 'capabilities', label: t('能力矩阵完整'),
    status: unknowns.length ? 'warn' : 'pass',
    detail: unknowns.length ? t('{0} 项能力仍为 unknown：{1}', unknowns.length, unknowns.join(', ')) : t('所有统一能力均已标记 supported / unsupported'),
  })
  list.push({
    key: 'context', label: t('上下文与最大输出长度'),
    status: m.context_length && m.max_output_tokens ? 'pass' : 'warn',
    detail: m.context_length && m.max_output_tokens ? `${formatNumber(m.context_length)} / ${formatNumber(m.max_output_tokens)} tokens` : t('缺失上下文或输出上限；参数预算无法可靠校验'),
  })
  list.push({
    key: 'credential', label: t('供应商凭据'),
    status: p?.has_credential ? 'pass' : 'warn',
    detail: p?.has_credential ? t('已配置操作系统凭据引用') : t('未配置 API Key；本地兼容服务可能不需要鉴权，请按实际验证'),
  })
  list.push({
    key: 'adapters', label: t('协议适配器覆盖'),
    status: protos.every((id) => {
      const a = adapterFor(id)
      return a && a.request_conversion === 'implemented'
    }) ? 'pass' : 'info',
    detail: t('导入规范化已实现；同协议模型代理 API 可从 /v1 调用。本检查仍是离线配置检查，不会发起外部请求。'),
  })
  return list
})

function checkTone(status: string): string {
  if (status === 'pass') return 'success'
  if (status === 'fail') return 'danger'
  if (status === 'warn') return 'warning'
  return 'info'
}

function checkIcon(status: string): string {
  if (status === 'pass') return 'check'
  if (status === 'fail') return 'x'
  if (status === 'warn') return 'alert'
  return 'info'
}

function rerunChecks() {
  checkNonce.value++
  toast.info(t('已基于当前配置重新计算检查结果'), t('离线检查不会发起外部网络请求'))
}

function goProtocols() {
  void router.push({ path: '/protocols', query: { section: 'adapters', protocol: model.value?.protocols[0] || '' } })
}

function goProfiles() {
  void router.push({ path: '/models', query: { tab: 'profiles' } })
}

function goTools() {
  void router.push('/tools')
}

watch(
  testProtocolOptions,
  (options) => {
    if (!options.some((option) => option.value === testProtocol.value)) {
      testProtocol.value = options[0]?.value || ''
    }
  },
  { immediate: true },
)

watch(testProtocol, () => {
  connectionResult.value = null
  connectionError.value = ''
})

async function runConnectionTest() {
  if (!model.value || !testProtocol.value || testingConnection.value) return
  testingConnection.value = true
  connectionResult.value = null
  connectionError.value = ''
  try {
    const result = await modelService.testConnection(model.value.id, testProtocol.value)
    connectionResult.value = result
    if (result.ok) {
      toast.success(t('API 连接测试成功'), `${testProtocolLabel.value} · ${formatDuration(result.latency_ms)}`)
    } else {
      toast.error(t('API 连接测试失败'), result.error || result.message)
    }
  } catch (err) {
    connectionError.value = apiErrorMessage(err)
    toast.error(t('API 连接测试失败'), connectionError.value)
  } finally {
    testingConnection.value = false
  }
}

async function testConnectionFromHeader() {
  activeTab.value = 'test'
  await nextTick()
  await runConnectionTest()
}

function capabilityTone(status: string): any {
  return (CAPABILITY_STATUS_TONE[status] as any) || 'muted'
}

useLiveRefresh(() => load(false), {
  enabled: () => !loading.value && !editDialog.value && !capDialog.value && !savingEdit.value && !capSaving.value,
})
</script>

<template>
  <div class="page">
    <button type="button" class="back-link" @click="router.push('/models')">
      <Icon name="arrow-left" :size="13" /> {{ t("模型中心") }} </button>

    <div v-if="loading && !model" class="panel" style="padding: 28px">
      <div class="loading-line"><span class="spinner" /> {{ t("正在加载模型信息…") }}</div>
    </div>

    <template v-else>
      <PageHeader
        v-if="model"
        :title="model.display_name"
        :subtitle="`${provider?.name || model.provider_id} / ${model.model_name}`"
      >
        <template #actions>
          <BaseButton icon="refresh" :loading="loading" @click="load(false)">{{ t("刷新") }}</BaseButton>
          <BaseButton
            icon="link"
            :loading="testingConnection"
            :disabled="!canTestConnection"
            :title="canTestConnection ? t('发送一次最小真实请求测试 API 连接') : t('没有可在线测试的协议')"
            @click="testConnectionFromHeader"
          > {{ t("测试连接") }} </BaseButton>
          <BaseButton variant="primary" icon="edit" @click="openEdit">{{ t("编辑基础信息") }}</BaseButton>
        </template>
      </PageHeader>
      <ErrorBanner v-if="error" :message="error" @retry="load()" />

      <template v-if="model">
        <div class="detail-meta">
          <BaseBadge :tone="model.status === 'enabled' ? 'success' : 'muted'" dot>{{ model.status === 'enabled' ? t('启用') : t('停用') }}</BaseBadge>
          <BaseBadge v-for="p in model.protocols" :key="p" tone="info" mono>{{ p }}</BaseBadge>
          <span class="dim" style="font-size: 11px">{{ t("ID:") }} {{ model.id }}</span>
        </div>

        <div class="detail-tabs">
          <BaseTabs v-model="activeTab" :tabs="tabs" />
        </div>

        <!-- Overview -->
        <div v-if="activeTab === 'overview'" class="tab-body">
          <div class="detail-grid">
            <section class="panel">
              <div class="panel-header"><span class="panel-title"><Icon name="cpu" :size="14" /> {{ t("基础信息") }}</span></div>
              <div class="panel-body">
                <KeyValueViewer :items="overviewItems" />
              </div>
            </section>
            <section class="panel">
              <div class="panel-header"><span class="panel-title"><Icon name="shield" :size="14" /> {{ t("能力矩阵") }}</span></div>
              <div class="panel-body">
                <CapabilityMatrix :capabilities="model.capabilities" />
              </div>
            </section>
            <section v-if="modelProtocolDefs.length" class="panel span-all">
              <div class="panel-header">
                <span class="panel-title"><Icon name="braces" :size="14" /> {{ t("协议概览") }}</span>
                <BaseButton variant="ghost" size="sm" @click="goProtocols">{{ t("协议浏览器") }}</BaseButton>
              </div>
              <div class="panel-body protocol-mini-grid">
                <div v-for="p in modelProtocolDefs" :key="p.id" class="protocol-mini">
                  <div class="row-between">
                    <strong>{{ p.display_name }}</strong>
                    <span class="chip chip--mono">{{ p.api_version || 'v?' }}</span>
                  </div>
                  <div class="protocol-mini__endpoint mono">{{ p.endpoint || t('(custom endpoint)') }}</div>
                  <p>{{ p.description }}</p>
                </div>
              </div>
            </section>
            <section class="panel">
              <div class="panel-header"><span class="panel-title"><Icon name="braces" :size="14" /> {{ t("Pricing JSON") }}</span></div>
              <div class="panel-body">
                <JsonViewer :value="model.pricing" :default-depth="1" max-height="180px" />
              </div>
            </section>
            <section class="panel">
              <div class="panel-header"><span class="panel-title"><Icon name="terminal" :size="14" /> {{ t("Metadata JSON") }}</span></div>
              <div class="panel-body">
                <JsonViewer :value="model.metadata" :default-depth="1" max-height="180px" />
              </div>
            </section>
          </div>
        </div>

        <!-- Capabilities -->
        <div v-else-if="activeTab === 'capabilities'" class="tab-body">
          <div class="tab-toolbar">
            <div>
              <div class="eyebrow">{{ t("Capability Registry") }}</div>
              <h2 class="tab-title">{{ t("能力明细") }} <span class="count">{{ capabilities.length }}</span></h2>
            </div>
            <BaseButton variant="primary" icon="edit" size="sm" @click="openCapabilityEdit">{{ t("编辑能力明细 (JSON)") }}</BaseButton>
          </div>
          <div class="callout callout--info mb-12">
            <Icon name="info" :size="14" />
            <span>{{ t("每一项能力记录必须能追溯到具体模型、协议、API 版本、支持参数/值、文档来源与验证时间。修改能力状态会通过") }} <code class="code-inline">PUT /models/{id}/capabilities</code> {{ t("持久化。") }}</span>
          </div>
          <div v-if="capabilities.length" class="table-wrap">
            <table class="data-table">
              <thead>
                <tr>
                  <th>{{ t("协议") }}</th>
                  <th>{{ t("能力") }}</th>
                  <th>{{ t("状态") }}</th>
                  <th>{{ t("API Version") }}</th>
                  <th>{{ t("支持参数 / 值") }}</th>
                  <th>{{ t("来源与验证") }}</th>
                  <th>{{ t("Test Status") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="c in capabilities" :key="c.id">
                  <td class="mono">{{ c.protocol || '—' }}</td>
                  <td>
                    <div style="font-weight: 550">{{ c.capability }}</div>
                    <div class="dim" style="font-size: 10.5px">{{ (model && model.capabilities[c.capability]) || '' }}</div>
                  </td>
                  <td>
                    <BaseBadge :tone="capabilityTone(c.status)">{{ CAPABILITY_STATUS_LABELS[c.status] || c.status }}</BaseBadge>
                  </td>
                  <td class="mono">{{ c.api_version || '—' }}</td>
                  <td>
                    <div v-if="c.supported_parameters?.length" class="row wrap gap-4">
                      <span v-for="param in c.supported_parameters" :key="param" class="chip chip--mono">{{ param }}</span>
                    </div>
                    <div v-if="c.supported_values?.length" class="meta-line">{{ t("值：") }}{{ c.supported_values.join(', ') }}</div>
                    <span v-if="!c.supported_parameters?.length && !c.supported_values?.length" class="dim">—</span>
                  </td>
                  <td>
                    <a v-if="c.documentation_url" :href="c.documentation_url" target="_blank" rel="noopener noreferrer" class="doc-link">{{ t("文档") }} <Icon name="external" :size="11" /></a>
                    <div class="meta-line">{{ c.verified_at ? t('验证于 {0}', formatDateTime(c.verified_at)) : t('尚未验证') }}</div>
                  </td>
                  <td><span class="chip">{{ c.test_status || 'untested' }}</span></td>
                </tr>
              </tbody>
            </table>
          </div>
          <EmptyState v-else icon="shield" :title='t("尚未记录能力明细")' :description='t("通过 JSON 编辑器添加每项能力的 API 版本、支持参数与文档来源。未知能力不能被假定为支持。")' compact />
        </div>

        <!-- Parameters -->
        <div v-else-if="activeTab === 'parameters'" class="tab-body">
          <div class="callout callout--info mb-12">
            <Icon name="info" :size="14" />
            <span>{{ t("统一参数分为基础、消息、采样、输出、推理、工具、流式、多模态与供应商扩展。Profile 参数必须结合模型能力与协议适配器校验；本版本尚未实现模型与 Profile 的持久绑定。") }}</span>
            <BaseButton size="sm" variant="ghost" @click="goProfiles">{{ t("管理 Profiles") }}</BaseButton>
          </div>
          <div class="detail-grid">
            <section class="panel span-all">
              <div class="panel-header">
                <span class="panel-title"><Icon name="list" :size="14" /> {{ t("统一参数定义") }} <span class="dim" style="font-weight: 400">{{ t("· 标注与当前模型协议的相关性") }}</span></span>
              </div>
              <div class="panel-body" style="padding: 0">
                <div class="table-wrap" style="border: none; border-radius: 0">
                  <table class="data-table">
                    <thead>
                      <tr><th>{{ t("参数") }}</th><th>{{ t("分类") }}</th><th>{{ t("Canonical 字段") }}</th><th>{{ t("适用协议") }}</th><th>{{ t("相关") }}</th><th>{{ t("说明") }}</th></tr>
                    </thead>
                    <tbody>
                      <tr v-for="param in relevantParameters" :key="param.name">
                        <td class="mono">{{ param.name }}</td>
                        <td><span class="chip">{{ param.classification }}</span></td>
                        <td class="mono">{{ param.canonical_field }}</td>
                        <td class="mono" style="font-size: 10.5px">{{ param.protocols.join(', ') }}</td>
                        <td><BaseBadge :tone="param.relevant ? 'info' : 'muted'">{{ param.relevant ? t('相关') : '—' }}</BaseBadge></td>
                        <td style="font-size: 11.5px; color: var(--text-3); min-width: 200px">{{ param.description }}</td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>
            </section>
            <section class="panel span-all">
              <div class="panel-header">
                <span class="panel-title"><Icon name="sparkles" :size="14" /> {{ t("Profile 参数起点") }}</span>
              </div>
              <div class="panel-body" style="padding: 0">
                <table class="data-table">
                  <thead><tr><th>{{ t("Profile") }}</th><th>{{ t("协议匹配") }}</th><th>{{ t("推理配置") }}</th><th>{{ t("关键参数") }}</th></tr></thead>
                  <tbody>
                    <tr v-for="p in profileParams" :key="p.id">
                      <td>
                        <div style="font-weight: 550">{{ p.name }}</div>
                        <div class="dim" style="font-size: 10.5px">{{ p.description || '—' }}</div>
                      </td>
                      <td><BaseBadge :tone="p.protocolMatch ? 'success' : 'muted'">{{ p.protocolMatch ? t('匹配') : p.protocol || t('不匹配') }}</BaseBadge></td>
                      <td>{{ p.reasoning }}</td>
                      <td class="mono" style="font-size: 11px">{{ JSON.stringify({ temperature: p.config?.temperature, top_p: p.config?.top_p, max_tokens: p.config?.max_tokens }) }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </section>
          </div>
        </div>

        <!-- Reasoning -->
        <div v-else-if="activeTab === 'reasoning'" class="tab-body">
          <div class="detail-grid">
            <section class="panel">
              <div class="panel-header"><span class="panel-title"><Icon name="brain" :size="14" /> {{ t("推理能力") }}</span></div>
              <div class="panel-body">
                <div class="reasoning-state">
                  <div class="reasoning-state__icon"><Icon name="brain" :size="20" /></div>
                  <div>
                    <div class="eyebrow">{{ t("当前能力状态") }}</div>
                    <div class="reasoning-state__label">{{ CAPABILITY_STATUS_LABELS[reasoningStatus()] || reasoningStatus() }}</div>
                    <div class="field-hint">{{ t("Reasoning =") }} {{ model.capabilities.reasoning || 'unknown' }} {{ t("· Reasoning effort =") }} {{ model.capabilities.reasoning_effort || 'unknown' }}</div>
                  </div>
                </div>
                <div v-if="!reasoningDetailRows.length" class="field-hint mt-12">{{ t("尚无按协议细化的推理能力记录。") }}</div>
                <table v-else class="data-table mt-12">
                  <thead><tr><th>{{ t("协议") }}</th><th>{{ t("能力") }}</th><th>{{ t("状态") }}</th><th>{{ t("支持值") }}</th></tr></thead>
                  <tbody>
                    <tr v-for="c in reasoningDetailRows" :key="c.id">
                      <td class="mono">{{ c.protocol }}</td>
                      <td>{{ c.capability }}</td>
                      <td><BaseBadge :tone="capabilityTone(c.status)">{{ CAPABILITY_STATUS_LABELS[c.status] || c.status }}</BaseBadge></td>
                      <td class="mono" style="font-size: 10.5px">{{ c.supported_values?.length ? c.supported_values.join(', ') : '—' }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </section>
            <section class="panel">
              <div class="panel-header"><span class="panel-title"><Icon name="sparkles" :size="14" /> {{ t("推理模式与规则") }}</span></div>
              <div class="panel-body">
                <div class="label-line">{{ t("Mode") }}</div>
                <div class="row wrap gap-4">
                  <span v-for="v in registry?.reasoning.modes || []" :key="v.name" class="chip chip--purple">{{ v.name }} · {{ REASONING_MODE_LABELS[v.name] || v.display_name || v.name }}</span>
                </div>
                <div class="label-line">{{ t("Effort") }}</div>
                <div class="row wrap gap-4">
                  <span v-for="v in registry?.reasoning.efforts || []" :key="v.name" class="chip chip--mono">{{ v.name }}</span>
                </div>
                <div class="label-line">{{ t("Summary 策略") }}</div>
                <div class="row wrap gap-4">
                  <span v-for="s in REASONING_SUMMARIES" :key="s" class="chip">{{ s }}</span>
                </div>
                <div class="divider" />
                <ul class="rule-list">
                  <li v-for="rule in registry?.reasoning.rules || []" :key="rule"><Icon name="shield" :size="12" /> <span>{{ rule }}</span></li>
                </ul>
              </div>
            </section>
            <section class="panel span-all">
              <div class="panel-header">
                <span class="panel-title"><Icon name="list" :size="14" /> {{ t("推理相关 Profiles") }}</span>
                <BaseButton variant="ghost" size="sm" @click="goProfiles">{{ t("全部 Profiles") }}</BaseButton>
              </div>
              <div class="panel-body profile-mini-grid">
                <div v-for="p in reasoningProfiles" :key="p.id" class="profile-mini">
                  <div class="row-between">
                    <strong>{{ p.name }}</strong>
                    <BaseBadge tone="purple">{{ profileReasoningSummary(p) }}</BaseBadge>
                  </div>
                  <p>{{ p.description || t('无描述') }}</p>
                </div>
                <div v-if="!reasoningProfiles.length" class="muted" style="font-size: 12px">{{ t("没有包含 reasoning 配置的 Profile。") }}</div>
              </div>
            </section>
          </div>
        </div>

        <!-- Tools -->
        <div v-else-if="activeTab === 'tools'" class="tab-body">
          <div class="detail-grid">
            <section class="panel">
              <div class="panel-header"><span class="panel-title"><Icon name="wrench" :size="14" /> {{ t("工具调用能力") }}</span></div>
              <div class="panel-body">
                <CapabilityMatrix :capabilities="model.capabilities" :keys="['tool_calling', 'parallel_tool_calls']" />
                <table v-if="toolDetailRows.length" class="data-table mt-12">
                  <thead><tr><th>{{ t("协议") }}</th><th>{{ t("能力") }}</th><th>{{ t("状态") }}</th><th>{{ t("API Version") }}</th></tr></thead>
                  <tbody>
                    <tr v-for="c in toolDetailRows" :key="c.id">
                      <td class="mono">{{ c.protocol }}</td>
                      <td>{{ c.capability }}</td>
                      <td><BaseBadge :tone="capabilityTone(c.status)">{{ CAPABILITY_STATUS_LABELS[c.status] || c.status }}</BaseBadge></td>
                      <td class="mono">{{ c.api_version || '—' }}</td>
                    </tr>
                  </tbody>
                </table>
                <div class="callout callout--warning mt-12">
                  <Icon name="alert" :size="14" />
                  <span>{{ t("模型工具执行器尚未实现。当前版本可以保存与查看模型调用产生的 Tool Call / Tool Result，并通过 MCP 工具为外部 AI 提供服务，但不会自动代表模型执行本地工具。") }}</span>
                </div>
              </div>
            </section>
            <section class="panel">
              <div class="panel-header">
                <span class="panel-title"><Icon name="layers" :size="14" /> {{ t("协议中的工具特性") }}</span>
              </div>
              <div class="panel-body">
                <div v-for="p in modelProtocolDefs" :key="p.id" class="feature-row">
                  <div class="row-between">
                    <strong class="mono" style="font-size: 11.5px">{{ p.display_name }}</strong>
                    <BaseBadge :tone="p.features?.tools === true || p.features?.tools === 'unknown' ? (p.features?.tools === true ? 'success' : 'muted') : 'muted'">
                      {{ p.features?.tools === true ? t('声明支持工具') : p.features?.tools === 'unknown' ? t('未知，需验证') : t('未声明工具') }}
                    </BaseBadge>
                  </div>
                  <p class="field-hint">{{ p.description }}</p>
                </div>
                <div v-if="!modelProtocolDefs.length" class="field-hint">{{ t("未声明协议。") }}</div>
                <div class="divider" />
                <div class="row-between">
                  <div>
                    <div style="font-weight: 550; font-size: 12px">{{ t("Tool Manager 定义") }}</div>
                    <div class="field-hint">{{ t("内置 MCP 工具") }} {{ toolDefs.filter((t) => t.source === 'builtin').length }} {{ t("个 · 自定义") }} {{ toolDefs.filter((t) => t.source !== 'builtin').length }} {{ t("个") }}</div>
                  </div>
                  <BaseButton size="sm" icon="wrench" @click="goTools">{{ t("查看工具") }}</BaseButton>
                </div>
              </div>
            </section>
          </div>
        </div>

        <!-- Multimodal -->
        <div v-else-if="activeTab === 'multimodal'" class="tab-body">
          <div class="detail-grid">
            <section class="panel">
              <div class="panel-header"><span class="panel-title"><Icon name="sparkles" :size="14" /> {{ t("多模态能力") }}</span></div>
              <div class="panel-body">
                <CapabilityMatrix :capabilities="model.capabilities" :keys="['vision', 'audio_input', 'audio_output', 'video_input']" />
                <table v-if="multimodalDetailRows.length" class="data-table mt-12">
                  <thead><tr><th>{{ t("协议") }}</th><th>{{ t("能力") }}</th><th>{{ t("状态") }}</th><th>{{ t("来源") }}</th></tr></thead>
                  <tbody>
                    <tr v-for="c in multimodalDetailRows" :key="c.id">
                      <td class="mono">{{ c.protocol }}</td>
                      <td>{{ c.capability }}</td>
                      <td><BaseBadge :tone="capabilityTone(c.status)">{{ CAPABILITY_STATUS_LABELS[c.status] || c.status }}</BaseBadge></td>
                      <td>
                        <a v-if="c.documentation_url" :href="c.documentation_url" target="_blank" rel="noopener noreferrer" class="doc-link">{{ c.documentation_url }}</a>
                        <span v-else class="dim">{{ t("未提供") }}</span>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </section>
            <section class="panel">
              <div class="panel-header"><span class="panel-title"><Icon name="database" :size="14" /> {{ t("多模态内容存储") }}</span></div>
              <div class="panel-body">
                <div v-for="m in registry?.multimodal || []" :key="m.name" class="feature-row">
                  <div class="row-between">
                    <strong>{{ m.display_name || m.name }}</strong>
                    <span class="chip chip--mono">{{ m.storage || 'attachments' }}</span>
                  </div>
                  <p class="field-hint">{{ m.description }}</p>
                </div>
                <div class="callout callout--info mt-12">
                  <Icon name="info" :size="14" />
                  <span>{{ t("附件二进制保存于文件系统，消息 JSON 只保存元数据与引用。导入包含 data URL / base64 的图像时会写入 attachments 并生成附件记录。") }}</span>
                </div>
              </div>
            </section>
          </div>
        </div>

        <!-- Protocols -->
        <div v-else-if="activeTab === 'protocols'" class="tab-body">
          <div v-if="modelProtocolDefs.length" class="protocol-detail-grid">
            <section v-for="p in modelProtocolDefs" :key="p.id" class="panel protocol-detail">
              <div class="panel-header">
                <span class="panel-title"><Icon name="braces" :size="14" /> {{ p.display_name }}</span>
                <span class="chip chip--mono">{{ p.api_version || 'v?' }}</span>
              </div>
              <div class="panel-body">
                <p class="protocol-detail__desc">{{ p.description }}</p>
                <div class="kv-grid mt-8">
                  <div class="kv"><span class="kv__label">{{ t("Endpoint") }}</span><span class="kv__value mono">{{ p.endpoint || '—' }}</span></div>
                  <div class="kv"><span class="kv__label">{{ t("Auth") }}</span><span class="kv__value mono">{{ p.authentication_type || '—' }}</span></div>
                </div>
                <div class="row wrap gap-4 mt-12">
                  <span v-for="([k, v]) in featureEntries(p)" :key="k" class="chip" :title="String(v)">{{ k }}: {{ featureText(v) }}</span>
                </div>
                <div v-if="adapterFor(p.id)" class="adapter-box mt-12">
                  <div class="row-between">
                    <span class="eyebrow">{{ t("Adapter") }}</span>
                    <BaseBadge :tone="adapterFor(p.id)?.import_status === 'implemented' ? 'success' : 'muted'"> {{ t("导入") }} {{ adapterFor(p.id)?.import_status }}
                    </BaseBadge>
                  </div>
                  <div class="field-hint mt-4">{{ t("请求形状：") }}{{ adapterFor(p.id)?.request_shape }}</div>
                  <div class="field-hint">{{ t("反向请求转换：") }}{{ adapterFor(p.id)?.request_conversion === 'implemented' ? t('已实现') : t('未实现') }} {{ t("· 流式转换：") }}{{ adapterFor(p.id)?.stream_conversion === 'implemented' ? t('已实现') : t('未实现') }}</div>
                </div>
                <details class="schema-details mt-12">
                  <summary>{{ t("查看 Request Schema") }}</summary>
                  <JsonViewer :value="p.request_schema" :default-depth="1" max-height="260px" />
                </details>
              </div>
            </section>
          </div>
          <EmptyState v-else icon="braces" :title='t("模型未声明协议")' :description='t("在编辑基础信息中为模型选择协议，才能进行参数映射与能力校验。")' compact />
        </div>

        <!-- Profiles -->
        <div v-else-if="activeTab === 'profiles'" class="tab-body">
          <div class="tab-toolbar">
            <div>
              <div class="eyebrow">{{ t("Model Profiles") }}</div>
              <h2 class="tab-title">{{ t("可复用配置起点") }} <span class="count">{{ profileParams.length }}</span></h2>
            </div>
            <BaseButton size="sm" icon="sparkles" @click="goProfiles">{{ t("管理 Profiles") }}</BaseButton>
          </div>
          <div class="profile-detail-grid">
            <article v-for="p in profileParams" :key="p.id" class="panel profile-detail">
              <div class="row-between">
                <div class="row gap-6 min0">
                  <h3 class="truncate">{{ p.name }}</h3>
                  <BaseBadge :tone="p.protocolMatch ? 'success' : 'muted'">{{ p.protocolMatch ? t('与模型协议匹配') : t('协议不同，需要转换校验') }}</BaseBadge>
                </div>
                <span class="chip chip--purple">{{ p.reasoning }}</span>
              </div>
              <p class="field-hint mt-8">{{ p.description || t('暂无描述') }}</p>
              <JsonViewer :value="p.config" :default-depth="1" max-height="230px" class="mt-12" />
            </article>
          </div>
          <div v-if="!profileParams.length" class="panel"><EmptyState icon="sparkles" :title='t("尚无 Profile")' compact /></div>
        </div>

        <!-- Configuration checks -->
        <div v-else-if="activeTab === 'test'" class="tab-body">
          <section class="panel connection-test">
            <div class="panel-header">
              <span class="panel-title"><Icon name="link" :size="14" /> {{ t("在线 API 连接测试") }}</span>
            </div>
            <div class="panel-body">
              <div class="callout callout--warning mb-12">
                <Icon name="alert" :size="14" />
                <span>{{ t("将向供应商发送一次真实的最小请求（输出限制为 1 个 Token），用于验证 Base URL、凭据、协议端点和模型名；部分推理模型可能仍会产生少量推理 Token 费用。测试请求不写入对话或 API Key 用量统计。") }}</span>
              </div>
              <div class="connection-controls">
                <div class="field connection-controls__protocol">
                  <label class="field-label">{{ t("测试协议") }}</label>
                  <BaseSelect
                    v-model="testProtocol"
                    :options="testProtocolOptions"
                    :placeholder='t("没有可测试协议")'
                    :disabled="!testProtocolOptions.length"
                  />
                </div>
                <BaseButton
                  variant="primary"
                  icon="play2"
                  :loading="testingConnection"
                  :disabled="!canTestConnection"
                  @click="runConnectionTest"
                > {{ t("发送测试请求") }} </BaseButton>
              </div>
              <div v-if="!testProtocolOptions.length" class="callout callout--info mt-12">
                <Icon name="info" :size="14" />
                <span>{{ t("该模型与供应商没有共同的在线可测试协议（支持 Chat Completions、Responses、Anthropic Messages、OpenAI Compatible）。") }}</span>
              </div>
              <ErrorBanner v-if="connectionError" :message="connectionError" class="mt-12" />
              <div v-if="connectionResult" class="connection-result mt-12" :class="{ 'is-ok': connectionResult.ok, 'is-fail': !connectionResult.ok }">
                <div class="connection-result__head">
                  <BaseBadge :tone="connectionResult.ok ? 'success' : 'danger'" dot>{{ connectionResult.ok ? t('连接成功') : t('连接失败') }}</BaseBadge>
                  <span class="chip chip--mono">{{ testProtocolLabel }}</span>
                  <span class="connection-result__stat">{{ connectionResult.http_status ? `HTTP ${connectionResult.http_status}` : t('无 HTTP 响应') }}</span>
                  <span class="connection-result__stat">{{ formatDuration(connectionResult.latency_ms) }}</span>
                </div>
                <div class="connection-result__endpoint mono">{{ connectionResult.endpoint }}</div>
                <div class="connection-result__message">{{ connectionResult.message }}</div>
                <div v-if="connectionResult.error" class="connection-result__error">{{ connectionResult.error }}</div>
                <div v-if="connectionResult.usage" class="connection-result__usage">
                  <span>{{ t("输入") }} {{ formatNumber(connectionResult.usage.input_tokens) }}</span>
                  <span>{{ t("输出") }} {{ formatNumber(connectionResult.usage.output_tokens) }}</span>
                  <span>{{ t("推理") }} {{ formatNumber(connectionResult.usage.reasoning_tokens) }}</span>
                  <span>{{ t("缓存") }} {{ formatNumber(connectionResult.usage.cached_tokens) }}</span>
                  <span>{{ t("总 Token") }} {{ formatNumber(connectionResult.usage.total_tokens) }}</span>
                </div>
                <div class="connection-result__meta">
                  <span>{{ t("测试时间") }} {{ formatDateTime(connectionResult.tested_at, { seconds: true }) }}</span>
                  <span>{{ t("模型") }} {{ connectionResult.model_name }}</span>
                  <span v-if="connectionResult.request_id">{{ t("Request ID") }} <span class="mono">{{ connectionResult.request_id }}</span></span>
                </div>
              </div>
            </div>
          </section>
          <div class="callout callout--info mt-12 mb-12">
            <Icon name="info" :size="14" />
            <span><strong>{{ t("以下为离线配置检查。") }}</strong> {{ t("不会向供应商发送网络请求；在线连接测试见上方。") }}</span>
          </div>
          <div class="tab-toolbar">
            <div>
              <div class="eyebrow">{{ t("Offline Validation") }}</div>
              <h2 class="tab-title">{{ t("配置完整性检查") }}</h2>
            </div>
            <BaseButton size="sm" icon="refresh" @click="rerunChecks">{{ t("重新检查") }}</BaseButton>
          </div>
          <div class="check-list">
            <div v-for="check in checks" :key="check.key" class="check-row panel">
              <span class="check-row__icon" :class="`is-${check.status}`">
                <Icon :name="checkIcon(check.status)" :size="14" />
              </span>
              <div class="grow">
                <div class="check-row__label">{{ check.label }} <BaseBadge :tone="(checkTone(check.status) as any)">{{ check.status }}</BaseBadge></div>
                <div class="check-row__detail">{{ check.detail }}</div>
              </div>
            </div>
          </div>
          <div class="callout callout--info mt-12">
            <Icon name="info" :size="14" />
            <span>{{ t("当前能力：同协议模型代理、SSE 流式转发与 usage/推理/stream_events 记录已实现。下一步实现计划：Reverse Request Adapter → 跨协议转换 → 工具执行闭环。") }}</span>
          </div>
        </div>
      </template>
      <div v-else class="panel"><EmptyState icon="alert" :title='t("无法加载模型")' :description="error || t('模型不存在或已被删除')" compact /></div>
    </template>

    <!-- Edit basic model -->
    <BaseDialog v-model="editDialog" :title='t("编辑模型基础信息")' :subtitle='t("能力明细请在 Capabilities 标签中通过 JSON 编辑器维护")' size="lg">
      <div class="form-grid">
        <div class="field">
          <label class="field-label">{{ t("供应商") }}</label>
          <BaseSelect v-model="editForm.provider_id" :options="providerOptions" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("状态") }}</label>
          <BaseSelect v-model="editForm.status" :options="[{ value: 'enabled', label: t('启用') }, { value: 'disabled', label: t('停用') }]" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("模型名 (model_name)") }}</label>
          <BaseInput v-model="editForm.model_name" mono />
        </div>
        <div class="field">
          <label class="field-label">{{ t("显示名称") }}</label>
          <BaseInput v-model="editForm.display_name" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("上下文长度") }}</label>
          <BaseInput v-model="editForm.context_length" type="number" min="0" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("最大输出长度") }}</label>
          <BaseInput v-model="editForm.max_output_tokens" type="number" min="0" />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("支持的协议") }}</label>
          <div class="check-grid">
            <BaseCheckbox
              v-for="p in allProtocols"
              :key="p.id"
              :model-value="editForm.protocols.includes(p.id)"
              :label="p.display_name"
              @update:model-value="toggleEditProtocol(p.id)"
            />
          </div>
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="savingEdit" @click="editDialog = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="savingEdit" icon="save" @click="saveEdit">{{ t("保存修改") }}</BaseButton>
      </template>
    </BaseDialog>

    <!-- Capability JSON dialog -->
    <BaseDialog v-model="capDialog" :title='t("编辑能力明细")' :subtitle='t("数组元素：protocol, capability, status, api_version, supported_parameters[], supported_values[], documentation_url, verified_at, test_status")' size="xl">
      <div class="callout callout--info mb-12">
        <Icon name="info" :size="14" />
        <span>{{ t("请只把经过官方文档或实际测试确认的能力标记为") }} <code class="code-inline">supported</code>{{ t("。无法确认时保持") }} <code class="code-inline">unknown</code>{{ t("；明确不支持时使用") }} <code class="code-inline">unsupported</code>{{ t("。") }}</span>
      </div>
      <div class="field">
        <label class="field-label">{{ t("Capabilities JSON") }}</label>
        <BaseTextarea v-model="capJson" :rows="18" mono />
      </div>
      <div v-if="capError" class="field-error mt-8">{{ capError }}</div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="capSaving" @click="capDialog = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="capSaving" icon="save" @click="saveCapabilities">{{ t("保存能力明细") }}</BaseButton>
      </template>
    </BaseDialog>
  </div>
</template>

<style scoped lang="scss">
.back-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--text-3);
  font-size: 11.5px;
  margin-bottom: 12px;
  padding: 3px 4px;
  border-radius: 4px;
}

.back-link:hover {
  color: var(--text-1);
  background: var(--surface-2);
}

.detail-meta {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.detail-tabs {
  margin-bottom: 14px;
}

.tab-body {
  min-height: 250px;
  padding-bottom: 12px;
}

/* Full-row cards avoid auto-fit leaving empty tracks next to span-all panels. */
.detail-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}

.detail-grid > * {
  min-width: 0;
}

.detail-grid .panel-body {
  overflow-x: auto;
}

.span-all {
  grid-column: 1 / -1;
}

.protocol-mini-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(250px, 1fr));
  gap: 9px;
}

.protocol-mini {
  padding: 10px;
  border: 1px solid var(--border-subtle);
  border-radius: 6px;
  background: var(--surface-inset);
}

.protocol-mini strong {
  font-size: 12.5px;
}

.protocol-mini__endpoint {
  color: var(--accent-strong);
  font-size: 11px;
  margin-top: 5px;
  overflow-wrap: anywhere;
}

.protocol-mini p {
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.55;
  margin-top: 4px;
}

.tab-toolbar {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 12px;
  flex-wrap: wrap;
}

.connection-controls {
  display: flex;
  align-items: flex-end;
  flex-wrap: wrap;
  gap: 10px;
}

.connection-controls__protocol {
  width: min(360px, 100%);
}

.connection-test .panel-body {
  padding-top: 12px;
}

.connection-result {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface-2);
}

.connection-result.is-ok {
  border-color: var(--success-border);
}

.connection-result.is-fail {
  border-color: var(--danger-border);
}

.connection-result__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.connection-result__stat {
  color: var(--text-3);
  font-size: 11px;
}

.connection-result__endpoint {
  color: var(--text-3);
  font-size: 11px;
  overflow-wrap: anywhere;
}

.connection-result__message {
  color: var(--text-1);
  font-size: 12.5px;
}

.connection-result__error {
  color: var(--danger);
  font-size: 11.5px;
  line-height: 1.55;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.connection-result__usage,
.connection-result__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  color: var(--text-3);
  font-size: 10.5px;
}

.connection-result__usage {
  color: var(--text-2);
  font-size: 11px;
}

.tab-title {
  font-size: 15px;
  font-weight: 650;
  margin-top: 3px;
  display: flex;
  align-items: center;
  gap: 8px;
}

.count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 22px;
  height: 19px;
  padding: 0 6px;
  border-radius: 5px;
  background: var(--surface-2);
  border: 1px solid var(--border);
  color: var(--text-3);
  font-size: 11px;
  font-weight: 550;
}

.meta-line {
  color: var(--text-3);
  font-size: 10.5px;
  margin-top: 3px;
}

.doc-link {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 11.5px;
}

.reasoning-state {
  display: flex;
  align-items: center;
  gap: 12px;
}

.reasoning-state__icon {
  width: 42px;
  height: 42px;
  border-radius: 10px;
  display: grid;
  place-items: center;
  background: var(--purple-soft);
  border: 1px solid var(--purple-border);
  color: var(--purple);
  flex-shrink: 0;
}

.reasoning-state__label {
  font-size: 18px;
  font-weight: 650;
  color: var(--text-1);
  margin-top: 2px;
}

.label-line {
  font-size: 10.5px;
  font-weight: 650;
  letter-spacing: 0.07em;
  text-transform: uppercase;
  color: var(--text-4);
  margin: 9px 0 6px;
}

.label-line:first-child {
  margin-top: 0;
}

.rule-list {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(360px, 1fr));
  gap: 8px 18px;
}

.rule-list li {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  color: var(--text-2);
  font-size: 11.5px;
  line-height: 1.6;
}

.rule-list li svg {
  flex-shrink: 0;
  margin-top: 2px;
  color: var(--purple);
}

.profile-mini-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 8px;
}

.profile-mini {
  padding: 10px;
  border: 1px solid var(--border-subtle);
  border-radius: 6px;
  background: var(--surface-inset);
}

.profile-mini strong {
  font-size: 12px;
}

.profile-mini p {
  color: var(--text-3);
  font-size: 11.5px;
  margin-top: 6px;
  line-height: 1.5;
}

.feature-row {
  padding: 9px 0;
  border-bottom: 1px dashed var(--border-subtle);
}

.feature-row:last-child {
  border-bottom: none;
}

.protocol-detail-grid,
.profile-detail-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(330px, 1fr));
  gap: 12px;
}

.protocol-detail,
.profile-detail {
  padding: 13px;
  min-width: 0;
}

.profile-detail h3 {
  font-size: 13px;
  font-weight: 650;
}

.protocol-detail__desc {
  color: var(--text-2);
  font-size: 12px;
  line-height: 1.65;
}

.adapter-box {
  padding: 9px;
  border: 1px solid var(--border-subtle);
  border-radius: 6px;
  background: var(--surface-inset);
}

.schema-details summary {
  cursor: pointer;
  color: var(--text-2);
  font-size: 12px;
  margin-bottom: 8px;
}

.check-list {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.check-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
}

.check-row__icon {
  width: 26px;
  height: 26px;
  border-radius: 6px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  border: 1px solid var(--border);
}

.check-row__icon.is-pass { color: var(--success); background: var(--success-soft); border-color: var(--success-border); }
.check-row__icon.is-warn { color: var(--warning); background: var(--warning-soft); border-color: var(--warning-border); }
.check-row__icon.is-fail { color: var(--danger); background: var(--danger-soft); border-color: var(--danger-border); }
.check-row__icon.is-info { color: var(--info); background: var(--info-soft); border-color: var(--info-border); }

.check-row__label {
  display: flex;
  align-items: center;
  gap: 7px;
  color: var(--text-1);
  font-size: 12.5px;
  font-weight: 600;
}

.check-row__detail {
  margin-top: 3px;
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.55;
}

.check-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(165px, 1fr));
  gap: 8px 14px;
  padding: 10px;
  background: var(--surface-inset);
  border: 1px solid var(--border-subtle);
  border-radius: 6px;
}

.min0 {
  min-width: 0;
}
</style>
