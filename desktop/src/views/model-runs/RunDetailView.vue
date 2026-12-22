<script setup lang="ts">
import { t } from '@/i18n'

import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseTabs from '@/components/base/BaseTabs.vue'
import BasePagination from '@/components/base/BasePagination.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import KeyValueViewer from '@/components/data-view/KeyValueViewer.vue'
import JsonViewer from '@/components/data-view/JsonViewer.vue'
import DiffViewer from '@/components/data-view/DiffViewer.vue'
import CopyButton from '@/components/common/CopyButton.vue'
import MarkdownView from '@/components/common/MarkdownView.vue'
import MessageTimeline from '@/components/conversation/MessageTimeline.vue'
import ToolCallBlock from '@/components/conversation/ToolCallBlock.vue'
import { runService } from '@/services/run.service'
import { apiErrorMessage } from '@/services/http'
import { useAppStore } from '@/stores/app'
import { useToastStore } from '@/stores/toast'
import type {
  CanonicalItem,
  Message,
  ModelRequestRecord,
  ModelResponseRecord,
  ModelRun,
  ReasoningRecord,
  StreamEvent,
  ToolCall,
  UsageRecord,
} from '@/types/canonical'
import { REASONING_EFFORT_LABELS, REASONING_MODE_LABELS } from '@/types/reasoning'
import { formatDateTime, formatDuration, formatNumber, prettyJson } from '@/utils/format'
import { RUN_STATUS_LABELS, RUN_STATUS_TONE, roleLabel, channelLabel } from '@/utils/labels'

const route = useRoute()
const router = useRouter()
const app = useAppStore()
const toast = useToastStore()

const run = ref<ModelRun | null>(null)
const loading = ref(true)
const error = ref('')
const tabCache = reactive<Record<string, boolean>>({})
const loadingTab = ref('')
const tabError = ref('')
const requestRecord = ref<ModelRequestRecord | null>(null)
const responseRecord = ref<ModelResponseRecord | null>(null)
const items = ref<CanonicalItem[]>([])
const messages = ref<Message[]>([])
const reasoning = ref<ReasoningRecord[]>([])
const toolCalls = ref<ToolCall[]>([])
const events = ref<StreamEvent[]>([])
const eventsPage = ref(1)
const eventsPageSize = 32
const eventsTotal = ref(0)
const usage = ref<UsageRecord[]>([])
const requestMode = ref<'diff' | 'raw' | 'normalized'>('diff')
const responseMode = ref<'diff' | 'raw' | 'normalized'>('diff')
const selectedMessage = ref<Message | null>(null)

const allowedTabs = ['overview', 'request', 'response', 'items', 'messages', 'reasoning', 'tool-calls', 'events', 'usage', 'errors']

const activeTab = computed({
  get: () => {
    const tab = String(route.query.tab || 'overview')
    return allowedTabs.includes(tab) ? tab : 'overview'
  },
  set: (value: string) => {
    void router.replace({ query: { ...route.query, tab: value } })
  },
})

function tabCount(key: string): number | undefined {
  if (!tabCache[key]) return undefined
  if (key === 'items') return items.value.length
  if (key === 'messages') return messages.value.length
  if (key === 'reasoning') return reasoning.value.length
  if (key === 'tool-calls') return toolCalls.value.length
  if (key === 'events') return eventsTotal.value || events.value.length
  if (key === 'usage') return usage.value.length
  return undefined
}

const tabs = computed(() => [
  { key: 'overview', label: t('Overview') },
  { key: 'request', label: t('Request') },
  { key: 'response', label: t('Response') },
  { key: 'items', label: t('Items'), count: tabCount('items') },
  { key: 'messages', label: t('Messages'), count: tabCount('messages') },
  { key: 'reasoning', label: t('Reasoning'), count: tabCount('reasoning') },
  { key: 'tool-calls', label: t('Tool Calls'), count: tabCount('tool-calls') },
  { key: 'events', label: t('Stream Events'), count: tabCount('events') },
  { key: 'usage', label: t('Usage'), count: tabCount('usage') },
  { key: 'errors', label: t('Errors') },
])

const callMap = computed<Record<string, ToolCall>>(() => {
  const map: Record<string, ToolCall> = {}
  for (const call of toolCalls.value) map[call.call_id] = call
  return map
})

const reasoningConfig = computed(() => run.value?.reasoning_configuration || null)
const callCountText = computed(() => t('{0} 个 Tool Call', toolCalls.value.length))

const overviewItems = computed(() => {
  const r = run.value
  if (!r) return []
  return [
    { label: t('Run ID'), value: r.id, mono: true },
    { label: t('Status'), value: RUN_STATUS_LABELS[r.status] || r.status, tone: r.status === 'completed' ? 'success' : r.status === 'failed' ? 'danger' : 'muted' },
    { label: t('Provider'), value: r.provider_name || r.provider_id || '—' },
    { label: t('Model'), value: r.model_name || r.model_id || t('未登记模型') },
    { label: t('Protocol'), value: r.protocol || '—', mono: true },
    { label: t('Conversation'), value: r.conversation_title || r.conversation_id || '—' },
    { label: t('Finish reason'), value: r.finish_reason || '—', mono: true },
    { label: t('Created'), value: formatDateTime(r.created_at, { seconds: true }) },
    { label: t('Completed'), value: r.completed_at ? formatDateTime(r.completed_at, { seconds: true }) : '—' },
    { label: t('Latency'), value: formatDuration(r.latency_ms) },
    { label: t('Input tokens'), value: r.input_tokens === null ? '—' : formatNumber(r.input_tokens) },
    { label: t('Output tokens'), value: r.output_tokens === null ? '—' : formatNumber(r.output_tokens) },
    { label: t('Reasoning tokens'), value: r.reasoning_tokens === null ? '—' : formatNumber(r.reasoning_tokens) },
    { label: t('Cached tokens'), value: r.cached_tokens === null ? '—' : formatNumber(r.cached_tokens) },
    { label: t('Total tokens'), value: r.total_tokens === null ? '—' : formatNumber(r.total_tokens) },
  ]
})

async function loadRun(showSpinner = true) {
  if (showSpinner) loading.value = true
  error.value = ''
  try {
    const r = await runService.get(String(route.params.id))
    run.value = r
    app.setTabTitle(route.path, t('运行 · {0}', r.model_name || r.protocol || r.id))
    setRunInspector(r)
    await loadTab(activeTab.value, false)
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
}

function setRunInspector(r: ModelRun) {
  app.setInspector({
    kind: 'Model Run',
    title: r.model_name || r.protocol || 'Model Run',
    subtitle: t('{0} · {1}', r.provider_name || r.provider_id || '—', r.protocol || '—'),
    properties: [
      { label: t('ID'), value: r.id, mono: true },
      { label: t('Status'), value: RUN_STATUS_LABELS[r.status] || r.status, tone: r.status === 'completed' ? 'success' : r.status === 'failed' ? 'danger' : 'muted' },
      { label: t('Total tokens'), value: r.total_tokens === null ? '—' : formatNumber(r.total_tokens) },
      { label: t('Reasoning'), value: r.reasoning_configuration?.configured ? `${r.reasoning_configuration.mode} / ${r.reasoning_configuration.effort}` : t('未显式配置') },
      { label: t('Latency'), value: formatDuration(r.latency_ms) },
      { label: t('Finish reason'), value: r.finish_reason || '—' },
    ],
    raw: r,
    rawLabel: t('Model Run JSON'),
  })
}

async function loadTab(tab: string, trackLoading = true) {
  if (!run.value) return
  if (tabCache[tab]) return
  if (loadingTab.value === tab) return
  if (trackLoading) tabError.value = ''
  if (tab !== 'overview' && tab !== 'request' && tab !== 'response' && tab !== 'errors' && tab !== 'messages') {
    if (tab !== 'messages') loadingTab.value = tab
  }
  try {
    if (tab === 'overview') {
      // no extra request
    } else if (tab === 'request') {
      if (!requestRecord.value) {
        requestRecord.value = await runService.request(run.value.id).catch(() => null)
      }
    } else if (tab === 'response') {
      if (!responseRecord.value) {
        responseRecord.value = await runService.response(run.value.id).catch(() => null)
      }
    } else if (tab === 'errors') {
      if (!requestRecord.value) requestRecord.value = await runService.request(run.value.id).catch(() => null)
      if (!responseRecord.value) responseRecord.value = await runService.response(run.value.id).catch(() => null)
    } else if (tab === 'items') {
      items.value = await runService.items(run.value.id)
    } else if (tab === 'messages') {
      loadingTab.value = 'messages'
      if (!toolCalls.value.length || !tabCache['tool-calls']) {
        const [msgs, calls] = await Promise.all([
          runService.messages(run.value.id),
          tabCache['tool-calls'] ? Promise.resolve(toolCalls.value) : runService.toolCalls(run.value.id),
        ])
        messages.value = msgs
        if (!tabCache['tool-calls']) {
          toolCalls.value = calls
          tabCache['tool-calls'] = true
        }
      } else {
        messages.value = await runService.messages(run.value.id)
      }
    } else if (tab === 'reasoning') {
      reasoning.value = await runService.reasoning(run.value.id)
    } else if (tab === 'tool-calls') {
      toolCalls.value = await runService.toolCalls(run.value.id)
    } else if (tab === 'events') {
      await loadEventsPage(1)
    } else if (tab === 'usage') {
      usage.value = await runService.usage(run.value.id)
    }
    tabCache[tab] = true
  } catch (err) {
    tabError.value = apiErrorMessage(err)
  } finally {
    if (loadingTab.value === tab) loadingTab.value = ''
  }
  await nextTick()
}

async function loadEventsPage(nextPage: number) {
  if (!run.value) return
  loadingTab.value = 'events'
  tabError.value = ''
  try {
    const res = await runService.eventsPage(run.value.id, eventsPageSize, (nextPage - 1) * eventsPageSize)
    events.value = res.items
    eventsTotal.value = res.total ?? res.items.length
    eventsPage.value = nextPage
    if (!res.items.length && nextPage > 1 && eventsTotal.value > 0) {
      await loadEventsPage(Math.max(1, Math.ceil(eventsTotal.value / eventsPageSize)))
    }
  } catch (err) {
    tabError.value = apiErrorMessage(err)
  } finally {
    if (loadingTab.value === 'events') loadingTab.value = ''
  }
}

function changeEventsPage(next: number) {
  void loadEventsPage(next)
}

watch(activeTab, (tab) => {
  if (run.value) void loadTab(tab)
})

onMounted(() => loadRun())

function inspectMessage(msg: Message) {
  selectedMessage.value = msg
  const reasoningCount = (msg.content || []).filter((p) => p.type === 'reasoning' || p.type === 'reasoning_summary').length
  app.layout.inspectorVisible = true
  app.persistLayout()
  app.setInspector({
    kind: 'Message',
    title: t('{0} / {1} · #{2}', roleLabel(msg.role), channelLabel(msg.channel), msg.sequence),
    subtitle: (msg.content || []).find((p) => p.type === 'text')?.text?.slice(0, 120) || t('（无文本内容）'),
    properties: [
      { label: t('ID'), value: msg.id, mono: true },
      { label: t('Role'), value: msg.role },
      { label: t('Channel'), value: msg.channel },
      { label: t('Phase'), value: String(msg.metadata?.phase || '—') },
      { label: t('Reasoning parts'), value: reasoningCount, tone: reasoningCount ? 'purple' : 'muted' },
      { label: t('Parts'), value: (msg.content || []).length },
      { label: t('Tool call IDs'), value: msg.tool_call_ids?.join(', ') || '—', mono: true },
    ],
    raw: msg,
    rawLabel: t('Canonical Message JSON'),
  })
}

function reasoningKindLabel(kind: string): string {
  switch (kind) {
    case 'provider_content': return t('Provider 返回内容')
    case 'summary': return t('推理摘要')
    case 'opaque_state': return t('不透明状态')
    default: return kind
  }
}

function reasoningKindTone(kind: string): any {
  if (kind === 'summary') return 'warning'
  if (kind === 'opaque_state') return 'muted'
  return 'purple'
}

function reasoningConfigRows(): { label: string; value: string; tone?: any }[] {
  const cfg = reasoningConfig.value
  if (!cfg) return []
  return [
    { label: t('Enabled'), value: cfg.enabled ? 'true' : 'false', tone: cfg.enabled ? 'success' : 'muted' },
    { label: t('Mode'), value: `${REASONING_MODE_LABELS[cfg.mode] || cfg.mode} (${cfg.mode})` },
    { label: t('Effort'), value: `${REASONING_EFFORT_LABELS[cfg.effort] || cfg.effort} (${cfg.effort})` },
    { label: t('Budget tokens'), value: cfg.budget_tokens === null ? '—' : formatNumber(cfg.budget_tokens) },
    { label: t('Summary'), value: cfg.summary || 'none' },
    { label: t('Visibility'), value: cfg.visibility || 'provider_dependent' },
  ]
}

const requestWarnings = computed(() => requestRecord.value?.warnings || [])
const responseWarnings = computed(() => responseRecord.value?.warnings || [])
const rawRequest = computed(() => requestRecord.value?.raw_payload ?? run.value?.request_payload ?? {})
const normalizedRequest = computed(() => requestRecord.value?.normalized_payload ?? run.value?.normalized_request ?? {})
const rawResponse = computed(() => responseRecord.value?.raw_payload ?? run.value?.response_payload ?? {})
const normalizedResponse = computed(() => responseRecord.value?.normalized_payload ?? run.value?.normalized_response ?? {})

const reasoningErrorStatus = computed(() => tabError.value)

function openConversation() {
  if (run.value?.conversation_id) void router.push(`/conversations/${run.value.conversation_id}`)
}

function refresh() {
  for (const key of Object.keys(tabCache)) tabCache[key] = false
  void loadRun()
}

useLiveRefresh(() => refresh(), { enabled: () => !loading.value && !loadingTab.value })
</script>

<template>
  <div class="page">
    <button type="button" class="back-link" @click="router.push('/runs')">
      <Icon name="arrow-left" :size="13" /> {{ t("模型运行") }} </button>

    <div v-if="loading && !run" class="panel" style="padding: 28px">
      <div class="loading-line"><span class="spinner" /> {{ t("正在加载模型运行…") }}</div>
    </div>

    <template v-else>
      <PageHeader
        v-if="run"
        :title="run.model_name || t('未登记模型')"
        :subtitle="`${run.provider_name || run.provider_id || '—'} / ${run.protocol || '—'} · ${run.id}`"
      >
        <template #actions>
          <BaseButton v-if="run.conversation_id" icon="message" @click="openConversation">{{ t("打开对话") }}</BaseButton>
          <BaseButton icon="refresh" :loading="loading" @click="refresh">{{ t("刷新") }}</BaseButton>
        </template>
      </PageHeader>
      <ErrorBanner v-if="error" :message="error" @retry="loadRun()" />

      <template v-if="run">
        <div class="run-meta">
          <BaseBadge :tone="(RUN_STATUS_TONE[run.status] as any) || 'muted'" dot>{{ RUN_STATUS_LABELS[run.status] || run.status }}</BaseBadge>
          <span v-if="run.protocol" class="chip chip--mono">{{ run.protocol }}</span>
          <span v-if="run.finish_reason" class="chip">{{ t("finish:") }} {{ run.finish_reason }}</span>
          <span class="chip chip--purple">{{ reasoningConfig?.configured ? `${REASONING_MODE_LABELS[reasoningConfig.mode] || reasoningConfig.mode} · ${REASONING_EFFORT_LABELS[reasoningConfig.effort] || reasoningConfig.effort}` : t('未显式配置推理') }}</span>
          <div class="grow" />
          <CopyButton :text="run.id" :label='t("复制 Run ID")' :tooltip='t("复制运行 ID")' />
        </div>

        <div class="run-tabs">
          <BaseTabs v-model="activeTab" :tabs="tabs" />
        </div>

        <!-- Overview -->
        <div v-if="activeTab === 'overview'" class="tab-body">
          <div class="overview-grid">
            <section class="panel">
              <div class="panel-header"><span class="panel-title"><Icon name="play2" :size="14" /> {{ t("调用记录") }}</span></div>
              <div class="panel-body">
                <KeyValueViewer :items="overviewItems" />
              </div>
            </section>
            <section class="panel">
              <div class="panel-header">
                <span class="panel-title"><Icon name="brain" :size="14" /> {{ t("推理配置") }}</span>
                <BaseBadge :tone="reasoningConfig?.configured ? 'purple' : 'muted'">{{ reasoningConfig?.configured ? t('已显式配置') : t('未显式配置') }}</BaseBadge>
              </div>
              <div class="panel-body">
                <div v-if="reasoningConfig" class="reasoning-config-box">
                  <div v-for="row in reasoningConfigRows()" :key="row.label" class="cfg-row">
                    <span class="cfg-row__label">{{ row.label }}</span>
                    <span class="cfg-row__value" :class="row.tone ? `${row.tone}-text` : ''">{{ row.value }}</span>
                  </div>
                  <details v-if="reasoningConfig.provider_state" class="mt-12">
                    <summary class="details-summary">{{ t("Provider reasoning state（原始请求字段）") }}</summary>
                    <pre class="code-block mt-4">{{ prettyJson(JSON.parse(reasoningConfig.provider_state)) }}</pre>
                  </details>
                </div>
                <div v-if="!run.reasoning_configuration?.configured" class="callout callout--info mt-12">
                  <Icon name="info" :size="14" />
                  <span>{{ t("请求中没有显式 reasoning 配置。这既不代表开启，也不代表关闭；显示为供应商默认，且不能推断模型实际采用的推理程度。") }}</span>
                </div>
                <div class="callout callout--warning mt-12">
                  <Icon name="alert" :size="14" />
                  <span>{{ t("配置与返回内容严格分离。即使配置为 high，也不代表模型返回了完整推理过程；Reasoning 标签页只展示 Provider 实际返回的内容。") }}</span>
                </div>
              </div>
            </section>
            <section v-if="run.error" class="panel span-all error-panel">
              <div class="panel-header"><span class="panel-title"><Icon name="alert" :size="14" class="danger-text" /> {{ t("Error") }}</span></div>
              <div class="panel-body"><pre class="code-block">{{ run.error }}</pre></div>
            </section>
          </div>
        </div>

        <!-- Request -->
        <div v-else-if="activeTab === 'request'" class="tab-body">
          <div class="tab-toolbar">
            <div>
              <div class="eyebrow">{{ t("Request Payload") }}</div>
              <h2 class="tab-title">{{ t("原始请求 vs 标准化请求") }}</h2>
            </div>
            <div class="segmented">
              <button type="button" :class="{ active: requestMode === 'diff' }" @click="requestMode = 'diff'">{{ t("对比") }}</button>
              <button type="button" :class="{ active: requestMode === 'raw' }" @click="requestMode = 'raw'">{{ t("原始请求") }}</button>
              <button type="button" :class="{ active: requestMode === 'normalized' }" @click="requestMode = 'normalized'">{{ t("标准化请求") }}</button>
            </div>
          </div>
          <div v-if="requestWarnings.length" class="callout callout--warning mb-12">
            <Icon name="alert" :size="14" />
            <span>{{ t("适配器提示：") }}{{ requestWarnings.join('；') }}</span>
          </div>
          <div v-if="loadingTab === 'request'" class="loading-line"><span class="spinner" /> {{ t("加载请求记录…") }}</div>
          <div v-else-if="tabError && loadingTab === '' && !requestRecord" class="callout callout--danger mb-12"><Icon name="alert" :size="14" /><span>{{ tabError }}</span></div>
          <DiffViewer v-if="requestMode === 'diff'" :left="rawRequest" :right="normalizedRequest" :left-label="t('Raw Request')" :right-label="t('Normalized Request')" />
          <JsonViewer v-else-if="requestMode === 'raw'" :value="rawRequest" :default-depth="1" max-height="620px" />
          <JsonViewer v-else :value="normalizedRequest" :default-depth="1" max-height="620px" />
          <div class="field-hint mt-8">{{ t("原始请求不会被标准化结果覆盖。归一化后的消息与 items 由 Protocol Adapter 从原始数据生成。") }}</div>
          <details class="mt-12">
            <summary class="details-summary">{{ t("查看 ModelRequest 数据库记录") }}</summary>
            <JsonViewer :value="requestRecord || {}" :default-depth="1" max-height="360px" class="mt-8" />
          </details>
        </div>

        <!-- Response -->
        <div v-else-if="activeTab === 'response'" class="tab-body">
          <div class="tab-toolbar">
            <div>
              <div class="eyebrow">{{ t("Response Payload") }}</div>
              <h2 class="tab-title">{{ t("原始响应 vs 标准化响应") }}</h2>
            </div>
            <div class="segmented">
              <button type="button" :class="{ active: responseMode === 'diff' }" @click="responseMode = 'diff'">{{ t("对比") }}</button>
              <button type="button" :class="{ active: responseMode === 'raw' }" @click="responseMode = 'raw'">{{ t("原始响应") }}</button>
              <button type="button" :class="{ active: responseMode === 'normalized' }" @click="responseMode = 'normalized'">{{ t("标准化响应") }}</button>
            </div>
          </div>
          <div v-if="responseWarnings.length" class="callout callout--warning mb-12">
            <Icon name="alert" :size="14" />
            <span>{{ t("适配器提示：") }}{{ responseWarnings.join('；') }}</span>
          </div>
          <DiffViewer v-if="responseMode === 'diff'" :left="rawResponse" :right="normalizedResponse" :left-label="t('Raw Response')" :right-label="t('Normalized Response')" />
          <JsonViewer v-else-if="responseMode === 'raw'" :value="rawResponse" :default-depth="1" max-height="620px" />
          <JsonViewer v-else :value="normalizedResponse" :default-depth="1" max-height="620px" />
          <div class="field-hint mt-8">{{ t("Provider 返回的 usage、finish reason、原始未知字段都保留在 raw 文件中；标准化响应不会伪造缺失字段。") }}</div>
          <details class="mt-12">
            <summary class="details-summary">{{ t("查看 ModelResponse 数据库记录") }}</summary>
            <JsonViewer :value="responseRecord || {}" :default-depth="1" max-height="360px" class="mt-8" />
          </details>
        </div>

        <!-- Items -->
        <div v-else-if="activeTab === 'items'" class="tab-body">
          <div class="loading-line" v-if="loadingTab === 'items'"><span class="spinner" /> {{ t("加载 Canonical Items…") }}</div>
          <ErrorBanner v-else-if="tabError" :message="tabError" @retry="tabCache.items = false; loadTab('items')" />
          <div v-else-if="!items.length" class="panel"><EmptyState icon="list" :title='t("没有 Canonical Items")' :description='t("该运行没有生成交互项目。自定义协议或只请求运行可能出现这种情况。")' compact /></div>
          <div v-else class="item-list">
            <details v-for="(item, idx) in items" :key="item.id" class="item-row panel" :open="idx < 2">
              <summary class="item-row__head">
                <span class="item-row__seq mono">#{{ item.sequence }}</span>
                <BaseBadge tone="accent" mono>{{ item.item_type }}</BaseBadge>
                <span class="chip chip--muted">{{ item.metadata?.phase || '—' }}</span>
                <span v-if="item.provider_type" class="chip chip--mono">{{ item.provider_type }}</span>
                <span class="item-row__id mono">{{ item.id }}</span>
                <span class="grow" />
                <span class="item-row__provider">{{ t("provider_type:") }} {{ item.provider_type || '—' }}</span>
              </summary>
              <div class="item-row__body">
                <div class="item-col">
                  <div class="eyebrow">{{ t("payload") }}</div>
                  <JsonViewer :value="item.payload" :default-depth="1" max-height="280px" />
                </div>
                <div class="item-col">
                  <div class="eyebrow">{{ t("raw_payload") }}</div>
                  <JsonViewer :value="item.raw_payload" :default-depth="1" max-height="280px" />
                </div>
              </div>
            </details>
          </div>
        </div>

        <!-- Messages -->
        <div v-else-if="activeTab === 'messages'" class="tab-body tab-body--full">
          <div class="loading-line" v-if="loadingTab === 'messages'"><span class="spinner" /> {{ t("加载运行消息…") }}</div>
          <ErrorBanner v-else-if="tabError" :message="tabError" @retry="tabCache.messages = false; loadTab('messages')" />
          <MessageTimeline
            v-else
            class="run-message-timeline"
            :messages="messages"
            :calls="callMap"
            :selected-id="selectedMessage?.id || ''"
            :target-id="''"
            :empty-title='t("这次运行没有关联消息")'
            :empty-description='t("运行仍然可能保存了原始请求/响应与流式事件。")'
            @select="inspectMessage"
          />
        </div>

        <!-- Reasoning -->
        <div v-else-if="activeTab === 'reasoning'" class="tab-body">
          <div class="loading-line" v-if="loadingTab === 'reasoning'"><span class="spinner" /> {{ t("加载推理记录…") }}</div>
          <ErrorBanner v-else-if="tabError" :message="tabError" @retry="tabCache.reasoning = false; loadTab('reasoning')" />
          <template v-else>
            <section class="panel mb-12">
              <div class="panel-header">
                <span class="panel-title"><Icon name="brain" :size="14" /> {{ t("Reasoning Configuration") }}</span>
                <BaseBadge :tone="reasoningConfig?.configured ? 'purple' : 'muted'">{{ reasoningConfig?.configured ? t('来自请求配置') : t('未显式配置') }}</BaseBadge>
              </div>
              <div class="panel-body">
                <div class="reasoning-config-box">
                  <div v-for="row in reasoningConfigRows()" :key="row.label" class="cfg-row">
                    <span class="cfg-row__label">{{ row.label }}</span>
                    <span class="cfg-row__value">{{ row.value }}</span>
                  </div>
                </div>
                <div v-if="!reasoningConfig?.configured" class="field-hint mt-8">{{ t("请求未包含 reasoning 相关字段，因此配置状态为未显式配置。") }}</div>
              </div>
            </section>

            <div class="section-heading">
              <h2>{{ t("Provider Returned Content") }}</h2>
              <span class="meta">{{ reasoning.length }} {{ t("条记录 · 仅保存 Provider 实际返回的内容") }}</span>
            </div>
            <div v-if="!reasoning.length" class="panel">
              <EmptyState icon="brain" :title='t("模型未返回推理数据")' :description='t("这并不表示模型没有进行内部推理，只表示该 Provider 响应中没有返回可见的推理内容、摘要或不透明状态。")' compact />
            </div>
            <div v-else class="reasoning-records">
              <article v-for="rec in reasoning" :key="rec.id" class="reasoning-record panel">
                <header class="reasoning-record__head">
                  <BaseBadge :tone="reasoningKindTone(rec.kind)" dot>{{ reasoningKindLabel(rec.kind) }}</BaseBadge>
                  <span v-if="rec.metadata?.reasoning_kind" class="chip chip--mono">{{ t("reasoning_kind:") }} {{ rec.metadata.reasoning_kind }}</span>
                  <span v-if="rec.metadata?.phase" class="chip chip--muted">{{ rec.metadata.phase }}</span>
                  <span class="grow" />
                  <span class="dim" style="font-size: 10.5px">{{ rec.message_id ? `message: ${rec.message_id.slice(0, 14)}…` : t('未关联消息') }}</span>
                </header>
                <div class="reasoning-record__body">
                  <div v-if="rec.kind === 'summary'" class="callout callout--warning mb-8">
                    <Icon name="alert" :size="13" />
                    <span>{{ t("这是供应商提供的推理摘要，不是完整推理过程，不能据此声称看到了模型的全部思考。") }}</span>
                  </div>
                  <template v-if="rec.kind === 'opaque_state'">
                    <div class="callout callout--info">
                      <Icon name="shield" :size="13" />
                      <span>{{ t("不透明推理状态（如 encrypted_content / redacted_thinking / signature）按原样保留，供协议适配器回传，不展示为可读推理。") }}</span>
                    </div>
                  </template>
                  <MarkdownView v-else :source="rec.content || ''" :empty-text="t('（Provider 返回空内容）')" />
                  <details class="mt-8">
                    <summary class="details-summary">{{ t("查看原始 payload 与 metadata") }}</summary>
                    <div class="reasoning-raw-grid mt-8">
                      <JsonViewer :value="rec.raw_payload" :default-depth="1" max-height="240px" />
                      <JsonViewer :value="rec.metadata" :default-depth="1" max-height="240px" />
                    </div>
                  </details>
                </div>
              </article>
            </div>
          </template>
        </div>

        <!-- Tool calls -->
        <div v-else-if="activeTab === 'tool-calls'" class="tab-body">
          <div class="loading-line" v-if="loadingTab === 'tool-calls'"><span class="spinner" /> {{ t("加载工具调用…") }}</div>
          <ErrorBanner v-else-if="tabError" :message="tabError" @retry="tabCache['tool-calls'] = false; loadTab('tool-calls')" />
          <EmptyState v-else-if="!toolCalls.length" icon="wrench" :title='t("没有工具调用")' :description='t("该 Model Run 未触发或被记录工具调用。")' compact />
          <template v-else>
            <div class="section-heading">
              <h2>{{ t("Tool Call Inspector") }}</h2>
              <span class="meta">{{ callCountText }} {{ t("· 保留 call_id 与完整生命周期") }}</span>
            </div>
            <div class="tool-call-stack">
              <ToolCallBlock v-for="call in toolCalls" :key="call.id" :call="call" />
            </div>
          </template>
        </div>

        <!-- Stream events -->
        <div v-else-if="activeTab === 'events'" class="tab-body">
          <div class="loading-line" v-if="loadingTab === 'events'"><span class="spinner" /> {{ t("加载流式事件…") }}</div>
          <ErrorBanner v-else-if="tabError" :message="tabError" @retry="tabCache.events = false; loadTab('events')" />
          <EmptyState v-else-if="!events.length" icon="terminal" :title='t("没有 Stream Events")' :description='t("该运行未记录流式事件，或者 Provider 的响应是完整 JSON 而非流式输出。")' compact />
          <div v-else class="event-list">
            <details v-for="ev in events" :key="ev.id" class="event-row panel">
              <summary class="event-row__head">
                <span class="event-row__seq mono">#{{ ev.sequence }}</span>
                <span class="event-row__provider mono">{{ ev.provider_event_type || '—' }}</span>
                <span class="event-row__arrow">→</span>
                <BaseBadge tone="info" mono>{{ ev.canonical_event_type || 'message_delta' }}</BaseBadge>
                <span class="grow" />
                <span class="dim" style="font-size: 10.5px">{{ formatDateTime(ev.created_at, { seconds: true }) }}</span>
              </summary>
              <div class="event-row__body">
                <JsonViewer :value="ev.payload" :default-depth="1" max-height="280px" />
              </div>
            </details>
          </div>
          <div v-if="tabCache.events && eventsTotal > 0" class="row-between mt-8">
            <span class="field-hint">{{ t("共") }} {{ eventsTotal }} {{ t("条 · 当前第") }} {{ eventsPage }} {{ t("页") }}</span>
          </div>
          <BasePagination v-if="tabCache.events" :page="eventsPage" :total="eventsTotal" :page-size="eventsPageSize" @update:page="changeEventsPage" />
        </div>

        <!-- Usage -->
        <div v-else-if="activeTab === 'usage'" class="tab-body">
          <div class="loading-line" v-if="loadingTab === 'usage'"><span class="spinner" /> {{ t("加载 Usage 记录…") }}</div>
          <ErrorBanner v-else-if="tabError" :message="tabError" @retry="tabCache.usage = false; loadTab('usage')" />
          <template v-else>
            <div class="token-cards">
              <div class="token-card panel"><span class="kv__label">{{ t("Input") }}</span><strong>{{ run.input_tokens === null ? '—' : formatNumber(run.input_tokens) }}</strong></div>
              <div class="token-card panel"><span class="kv__label">{{ t("Output") }}</span><strong>{{ run.output_tokens === null ? '—' : formatNumber(run.output_tokens) }}</strong></div>
              <div class="token-card panel"><span class="kv__label">{{ t("Reasoning") }}</span><strong>{{ run.reasoning_tokens === null ? '—' : formatNumber(run.reasoning_tokens) }}</strong></div>
              <div class="token-card panel"><span class="kv__label">{{ t("Cached") }}</span><strong>{{ run.cached_tokens === null ? '—' : formatNumber(run.cached_tokens) }}</strong></div>
              <div class="token-card panel"><span class="kv__label">{{ t("Total") }}</span><strong>{{ run.total_tokens === null ? '—' : formatNumber(run.total_tokens) }}</strong></div>
            </div>
            <div class="callout callout--info mb-12">
              <Icon name="info" :size="14" />
              <span>{{ t("Token 字段允许为空。Provider 没有返回的字段保持 NULL，系统不会自动补算。不同协议的 cached/reasoning 口径可能不同，AIMemory 原样记录并保留原始 usage。") }}</span>
            </div>
            <EmptyState v-if="!usage.length" icon="sparkles" :title='t("没有 Usage 记录")' :description='t("Provider 响应中未包含 usage 对象。")' compact />
            <div v-else class="usage-list">
              <section v-for="u in usage" :key="u.id" class="panel usage-card">
                <div class="panel-header"><span class="panel-title"><Icon name="database" :size="14" /> {{ t("Usage Record") }}</span></div>
                <div class="panel-body">
                  <div class="usage-fields">
                    <div><span class="kv__label">{{ t("input") }}</span><strong>{{ u.input_tokens === null ? '—' : formatNumber(u.input_tokens) }}</strong></div>
                    <div><span class="kv__label">{{ t("output") }}</span><strong>{{ u.output_tokens === null ? '—' : formatNumber(u.output_tokens) }}</strong></div>
                    <div><span class="kv__label">{{ t("reasoning") }}</span><strong>{{ u.reasoning_tokens === null ? '—' : formatNumber(u.reasoning_tokens) }}</strong></div>
                    <div><span class="kv__label">{{ t("cached") }}</span><strong>{{ u.cached_tokens === null ? '—' : formatNumber(u.cached_tokens) }}</strong></div>
                    <div><span class="kv__label">{{ t("total") }}</span><strong>{{ u.total_tokens === null ? '—' : formatNumber(u.total_tokens) }}</strong></div>
                  </div>
                  <details class="mt-12">
                    <summary class="details-summary">{{ t("原始 usage") }}</summary>
                    <JsonViewer :value="u.raw_payload" :default-depth="1" max-height="240px" class="mt-8" />
                  </details>
                </div>
              </section>
            </div>
          </template>
        </div>

        <!-- Errors -->
        <div v-else-if="activeTab === 'errors'" class="tab-body">
          <div v-if="run.error" class="callout callout--danger mb-12">
            <Icon name="alert" :size="14" />
            <span><strong>{{ t("Error：") }}</strong>{{ run.error }}</span>
          </div>
          <div v-if="requestWarnings.length || responseWarnings.length" class="callout callout--warning mb-12">
            <Icon name="alert" :size="14" />
            <div>
              <div v-for="w in requestWarnings" :key="`req-${w}`">{{ t("Request:") }} {{ w }}</div>
              <div v-for="w in responseWarnings" :key="`resp-${w}`">{{ t("Response:") }} {{ w }}</div>
            </div>
          </div>
          <KeyValueViewer :items="[
            { label: t('Status'), value: RUN_STATUS_LABELS[run.status] || run.status, tone: run.status === 'failed' ? 'danger' : 'default' },
            { label: t('Finish reason'), value: run.finish_reason || '—', mono: true },
            { label: t('Error'), value: run.error || t('无'), tone: run.error ? 'danger' : 'muted' },
            { label: t('Request warnings'), value: requestWarnings.length },
            { label: t('Response warnings'), value: responseWarnings.length },
          ]" />
          <div v-if="!run.error && !requestWarnings.length && !responseWarnings.length" class="panel mt-12">
            <EmptyState icon="check" :title='t("没有错误或适配器警告")' :description='t("Run 成功完成，原始数据与标准化转换均未报告问题。")' compact />
          </div>
          <div class="callout callout--info mt-12">
            <Icon name="info" :size="14" />
            <span>{{ t("模型代理调用使用同一导入管线记录请求、响应、usage、推理与 stream_events；网络重试和失败重试记录尚未实现。") }}</span>
          </div>
        </div>
      </template>
      <div v-else class="panel"><EmptyState icon="alert" :title='t("无法加载运行记录")' :description="error || t('记录不存在或已被删除')" compact /></div>
    </template>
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

.run-meta {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.run-tabs {
  margin-bottom: 14px;
}

.tab-body {
  min-height: 250px;
  padding-bottom: 12px;
}

.tab-body--full {
  height: min(70vh, 680px);
  min-height: 360px;
  display: flex;
  flex-direction: column;
  padding-bottom: 0;
}

.overview-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
  gap: 12px;
}

.span-all {
  grid-column: 1 / -1;
}

.reasoning-config-box {
  background: var(--surface-inset);
  border: 1px solid var(--border-subtle);
  border-radius: 6px;
  padding: 4px 10px;
}

.cfg-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 7px 0;
  border-bottom: 1px dashed var(--border-subtle);
  font-size: 12px;
}

.cfg-row:last-child {
  border-bottom: none;
}

.cfg-row__label {
  color: var(--text-3);
  font-size: 11px;
}

.cfg-row__value {
  color: var(--text-1);
  font-family: var(--font-mono);
  font-size: 11px;
  text-align: right;
  overflow-wrap: anywhere;
}

.tab-toolbar {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.tab-title {
  font-size: 15px;
  font-weight: 650;
  margin-top: 3px;
}

.details-summary {
  cursor: pointer;
  font-size: 11.5px;
  color: var(--text-3);
}

.item-list,
.tool-call-stack,
.event-list,
.reasoning-records,
.usage-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.item-row__head,
.event-row__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
  padding: 9px 11px;
  cursor: pointer;
  min-height: 38px;
  font-size: 11.5px;
  color: var(--text-2);
}

.item-row__seq,
.event-row__seq {
  color: var(--text-4);
  font-size: 10px;
}

.item-row__id {
  color: var(--text-4);
  font-size: 10px;
}

.item-row__provider {
  color: var(--text-4);
  font-size: 10px;
}

.item-row__body {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(290px, 1fr));
  gap: 10px;
  padding: 0 11px 11px;
  border-top: 1px solid var(--border-subtle);
  padding-top: 10px;
}

.item-col .eyebrow,
.event-row__body .eyebrow {
  margin-bottom: 5px;
}

.event-row__body {
  padding: 0 11px 11px;
  border-top: 1px solid var(--border-subtle);
  padding-top: 10px;
}

.event-row__provider {
  color: var(--accent-strong);
  font-size: 10.5px;
  overflow-wrap: anywhere;
}

.event-row__arrow {
  color: var(--text-4);
}

.run-message-timeline {
  flex: 1;
  min-height: 0;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--bg-main);
}

.reasoning-record {
  min-width: 0;
}

.reasoning-record__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  padding: 9px 11px;
  border-bottom: 1px solid var(--border-subtle);
}

.reasoning-record__body {
  padding: 11px;
}

.reasoning-raw-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
  gap: 8px;
}

.token-cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(130px, 1fr));
  gap: 8px;
  margin-bottom: 12px;
}

.token-card {
  padding: 11px 13px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.token-card strong {
  font-size: 20px;
  font-weight: 650;
  letter-spacing: -0.02em;
  font-variant-numeric: tabular-nums;
}

.usage-card .usage-fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(90px, 1fr));
  gap: 10px;
}

.usage-fields > div {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.usage-fields strong {
  font-size: 15px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.error-panel {
  border-color: var(--danger-border);
}
</style>
