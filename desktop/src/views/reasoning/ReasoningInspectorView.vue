<script setup lang="ts">
import { t } from '@/i18n'

import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import TimeOrderToggle from '@/components/common/TimeOrderToggle.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import { useTimeOrder, useTimeOrderPreference } from '@/composables/useTimeOrder'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseInput from '@/components/base/BaseInput.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseDialog from '@/components/base/BaseDialog.vue'
import BasePagination from '@/components/base/BasePagination.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import MarkdownView from '@/components/common/MarkdownView.vue'
import JsonViewer from '@/components/data-view/JsonViewer.vue'
import { runService } from '@/services/run.service'
import { modelService } from '@/services/model.service'
import { apiErrorMessage } from '@/services/http'
import { useAppStore } from '@/stores/app'
import type { Message, ModelRun, ReasoningRecord } from '@/types/canonical'
import type { Model } from '@/types/model'
import { REASONING_EFFORT_LABELS, REASONING_MODE_LABELS } from '@/types/reasoning'
import { formatDateTime, formatNumber, prettyJson, relativeTime } from '@/utils/format'
import { CAPABILITY_STATUS_LABELS, CAPABILITY_STATUS_TONE, RUN_STATUS_LABELS, RUN_STATUS_TONE } from '@/utils/labels'

const route = useRoute()
const router = useRouter()
const app = useAppStore()

const runs = ref<ModelRun[]>([])
const models = ref<Model[]>([])
const listLoading = ref(false)
const listError = ref('')
const listQuery = ref('')
const page = ref(1)
const pageSize = 32
const total = ref(0)
const selectedRunId = ref('')
const selectedRunOverride = ref<ModelRun | null>(null)
const records = ref<ReasoningRecord[]>([])
const messages = ref<Message[]>([])
const detailLoading = ref(false)
const detailError = ref('')
let searchTimer: number | undefined

const { timeOrder } = useTimeOrderPreference()
const selectedRun = computed(() => {
  const fromList = runs.value.find((r) => r.id === selectedRunId.value)
  if (fromList) return fromList
  const fallback = selectedRunOverride.value
  return fallback && fallback.id === selectedRunId.value ? fallback : null
})
const selectedModel = computed(() => {
  const run = selectedRun.value
  if (!run?.model_id) return null
  return models.value.find((m) => m.id === run.model_id) || null
})
const reasoningCapability = computed(() => selectedModel.value?.capabilities?.reasoning || 'unknown')
const capabilityKnown = computed(() => Boolean(selectedModel.value))
const config = computed(() => selectedRun.value?.reasoning_configuration || null)

const orderedFilteredRuns = useTimeOrder(runs, (run) => run.created_at)

const statusInfo = computed(() => {
  const run = selectedRun.value
  const cfg = config.value
  if (!run || !cfg) return { label: t('—'), tone: 'muted', detail: '' }
  // Capability constraints come first: a configured mode is not proof that the
  // model actually supports it.
  if (capabilityKnown.value && reasoningCapability.value === 'unsupported') {
    return {
      label: t('模型不支持推理'),
      tone: 'danger',
      detail: t('模型目录中该模型的 reasoning 能力标记为 unsupported。请求中的推理配置无法被确认已生效，系统不会假装开启或关闭。'),
    }
  }
  if (!capabilityKnown.value) {
    if (!cfg.configured) return { label: t('未显式配置'), tone: 'muted', detail: t('请求中未显式设置推理参数；该模型未在 Model Catalog 登记，无法确认能力。') }
    return {
      label: cfg.mode === 'off' ? t('请求关闭（能力未验证）') : cfg.mode === 'adaptive' ? t('自适应（能力未验证）') : t('请求开启（能力未验证）'),
      tone: 'warning',
      detail: t('模型未在 Model Catalog 中登记，无法依据能力注册表判断实际支持情况。'),
    }
  }
  if (!cfg.configured) {
    return { label: t('未显式配置'), tone: 'muted', detail: t('请求中未显式设置 reasoning 字段；配置为供应商默认，不能据此假设模型开启或关闭推理。') }
  }
  if (cfg.mode === 'off') {
    if (reasoningCapability.value === 'supported') {
      return { label: t('已请求关闭'), tone: 'info', detail: t('请求配置为 off / effort=none。模型目录标记支持 reasoning，但“是否支持关闭”仍需按具体模型验证；如模型无法关闭，适配器必须报告不支持。') }
    }
    return { label: t('已请求关闭'), tone: 'warning', detail: t('模型推理能力仍为 unknown，无法确认关闭指令会被目标模型接受。') }
  }
  if (cfg.mode === 'adaptive') return { label: t('自适应'), tone: 'purple', detail: t('模型根据任务复杂度与供应商规则决定推理程度；最终推理数据是否存在仍以 Provider 返回为准。') }
  if (cfg.mode === 'on') return { label: t('已开启'), tone: 'purple', detail: t('请求明确开启推理；实际返回内容取决于 Provider 是否公开推理数据。') }
  return { label: t('供应商默认'), tone: 'muted', detail: t('请求未明确指定 on/off/adaptive，由供应商默认策略决定。') }
})

const recordsByKind = computed(() => {
  const groups: Record<string, ReasoningRecord[]> = { provider_content: [], summary: [], opaque_state: [] }
  for (const rec of records.value) {
    const key = rec.kind === 'summary' ? 'summary' : rec.kind === 'opaque_state' ? 'opaque_state' : 'provider_content'
    groups[key].push(rec)
  }
  return groups
})

const returnState = computed(() => {
  const r = records.value
  if (!r.length) return { label: t('模型未返回推理数据'), tone: 'muted', detail: t('Provider 响应中没有可见推理内容、摘要或不透明状态。这不代表模型没有进行内部推理。') }
  const hasContent = r.some((x) => x.kind === 'provider_content')
  const hasSummary = r.some((x) => x.kind === 'summary')
  const hasOpaque = r.some((x) => x.kind === 'opaque_state')
  if (hasContent) return { label: t('包含 Provider 返回的推理内容'), tone: 'purple', detail: t('仅展示 Provider 实际返回的数据，AIMemory 没有生成或补写推理内容。') }
  if (hasSummary) return { label: t('仅提供推理摘要'), tone: 'warning', detail: t('模型只返回了摘要。摘要不是完整推理过程，不能标记或理解为完整 chain-of-thought。') }
  if (hasOpaque) return { label: t('仅保存不透明状态'), tone: 'muted', detail: t('Provider 只返回加密/脱敏的不透明推理状态，AIMemory 原样保存，不能将其当作可读推理。') }
  return { label: t('无推理数据'), tone: 'muted', detail: '' }
})

const finalAnswers = computed(() => {
  const out: { id: string; text: string; sequence: number }[] = []
  for (const msg of messages.value) {
    if (msg.role !== 'assistant' || msg.channel !== 'final') continue
    const text = (msg.content || []).filter((p) => p.type === 'text' || p.type === 'refusal').map((p) => p.text).join('\n\n').trim()
    if (text) out.push({ id: msg.id, text, sequence: msg.sequence })
  }
  return out
})

async function loadList(showSpinner = true) {
  if (showSpinner) listLoading.value = true
  listError.value = ''
  try {
    const [runRes, modelList] = await Promise.all([
      runService.list({
        q: listQuery.value.trim() || undefined,
        limit: pageSize,
        offset: (page.value - 1) * pageSize,
        order: timeOrder.value,
      }),
      modelService.models().catch(() => []),
    ])
    runs.value = runRes.items
    total.value = runRes.total ?? runRes.items.length
    models.value = modelList
    const pageCount = Math.max(1, Math.ceil(total.value / pageSize))
    if (page.value > pageCount) {
      page.value = pageCount
      return loadList(showSpinner)
    }
    if (!selectedRunId.value) {
      const queryId = typeof route.query.run === 'string' ? route.query.run : ''
      if (queryId) await chooseRun(queryId, false)
    } else if (!runs.value.some((r) => r.id === selectedRunId.value)) {
      if (selectedRunOverride.value?.id === selectedRunId.value) {
        await loadDetail(selectedRunId.value)
      } else {
        try {
          selectedRunOverride.value = await runService.get(selectedRunId.value)
          await loadDetail(selectedRunId.value)
        } catch {
          selectedRunId.value = ''
          selectedRunOverride.value = null
          records.value = []
          messages.value = []
          detailError.value = ''
          app.setInspector(null)
        }
      }
    } else {
      selectedRunOverride.value = null
      // onMounted pre-selects ?run=<id> before the run list arrives. In that
      // case the if/else-if branches above do not run, so load the detail
      // records now or the page would show an empty reasoning section.
      await loadDetail(selectedRunId.value)
    }
  } catch (err) {
    listError.value = apiErrorMessage(err)
  } finally {
    listLoading.value = false
  }
}

async function chooseRun(id: string, navigate = true) {
  selectedRunId.value = id
  if (!runs.value.some((r) => r.id === id)) {
    try {
      selectedRunOverride.value = await runService.get(id)
    } catch {
      selectedRunOverride.value = null
      selectedRunId.value = ''
      return
    }
  } else {
    selectedRunOverride.value = null
  }
  if (navigate) {
    void router.replace({ query: { ...route.query, run: id } })
  }
  await loadDetail(id)
}

function closeRunModal() {
  selectedRunId.value = ''
  selectedRunOverride.value = null
  records.value = []
  messages.value = []
  detailError.value = ''
  app.setInspector(null)
  if (typeof route.query.run === 'string') {
    const query = { ...route.query }
    delete query.run
    void router.replace({ query })
  }
}

function changeListPage(next: number) {
  page.value = next
  void loadList()
}

async function loadDetail(id: string) {
  detailLoading.value = true
  detailError.value = ''
  try {
    const [recs, msgs] = await Promise.all([
      runService.reasoning(id),
      runService.messages(id),
    ])
    records.value = recs
    messages.value = msgs
    setInspector()
  } catch (err) {
    detailError.value = apiErrorMessage(err)
    records.value = []
    messages.value = []
  } finally {
    detailLoading.value = false
  }
}

function setInspector() {
  const run = selectedRun.value
  if (!run) return
  app.setInspector({
    kind: 'Reasoning',
    title: run.model_name || run.protocol || 'Model Run',
    subtitle: statusInfo.value.label,
    properties: [
      { label: t('Run ID'), value: run.id, mono: true },
      { label: t('Mode'), value: config.value?.mode || '—', mono: true },
      { label: t('Effort'), value: config.value?.effort || '—', mono: true },
      { label: t('Configured'), value: config.value?.configured ? 'true' : 'false' },
      { label: t('Reasoning tokens'), value: run.reasoning_tokens === null ? '—' : formatNumber(run.reasoning_tokens) },
      { label: t('Returned records'), value: records.value.length },
    ],
    raw: { run, records: records.value },
    rawLabel: t('Reasoning Inspector JSON'),
  })
}

watch(
  () => route.query.run,
  (value) => {
    if (route.name !== 'reasoning') return
    const id = typeof value === 'string' ? value : ''
    if (id && id !== selectedRunId.value) void chooseRun(id, false)
    else if (!id && selectedRunId.value) closeRunModal()
  },
)

watch(listQuery, () => {
  if (searchTimer) window.clearTimeout(searchTimer)
  page.value = 1
  searchTimer = window.setTimeout(() => void loadList(), 260)
})

watch(timeOrder, () => {
  page.value = 1
  void loadList()
})

onMounted(() => {
  selectedRunId.value = typeof route.query.run === 'string' ? route.query.run : ''
  void loadList()
})

function modeLabel(mode: string | undefined): string {
  return mode ? (REASONING_MODE_LABELS[mode] || mode) : '—'
}

function effortLabel(effort: string | undefined): string {
  return effort ? (REASONING_EFFORT_LABELS[effort] || effort) : '—'
}

function recordSummary(run: ModelRun): string {
  const cfg = run.reasoning_configuration
  if (!cfg || !cfg.configured) return t('未显式配置')
  return `${modeLabel(cfg.mode)} · ${effortLabel(cfg.effort)}`
}

function providerStateText(): string {
  const state = config.value?.provider_state
  if (!state) return ''
  try {
    return prettyJson(JSON.parse(state))
  } catch {
    return state
  }
}

function openRun() {
  if (selectedRunId.value) void router.push(`/runs/${selectedRunId.value}`)
}

useLiveRefresh(() => loadList(false), {
  enabled: () => !listLoading.value && !detailLoading.value,
})
</script>

<template>
  <div class="page page--fit">
    <PageHeader
      :title='t("推理")'
      :subtitle='t("推理配置、Provider 返回内容、摘要、不透明状态与最终回答严格分开。AIMemory 不会生成模型未返回的推理内容，也不会把摘要标成完整推理过程。")'
    >
      <template #actions>
        <BaseButton icon="refresh" :loading="listLoading" @click="loadList()">{{ t("刷新") }}</BaseButton>
        <TimeOrderToggle />
        <BaseButton icon="play2" @click="router.push('/runs')">{{ t("Model Runs") }}</BaseButton>
      </template>
    </PageHeader>

    <ErrorBanner v-if="listError" :message="listError" @retry="loadList()" />

    <div v-if="!listLoading && !runs.length && !listQuery.trim()" class="panel">
      <EmptyState icon="brain" :title='t("还没有可以检查的模型运行")' :description='t("导入包含 thinking / reasoning 配置或返回内容的 Provider 请求与响应后，这里会展示推理配置与 Provider 实际返回的数据。")'>
        <BaseButton variant="primary" icon="upload" @click="router.push({ path: '/conversations', query: { import: '1' } })">{{ t("导入对话") }}</BaseButton>
      </EmptyState>
    </div>

    <div v-else class="reasoning-layout">
      <aside class="panel run-side">
        <div class="run-side__head">
          <div class="row-between">
            <strong>{{ t("Model Runs") }}</strong>
            <span class="dim" style="font-size: 10.5px">{{ total }} {{ t("条最近记录") }}</span>
          </div>
          <div class="run-side__search">
            <BaseInput v-model="listQuery" icon="search" size="sm" :placeholder='t("搜索模型或协议…")' />
          </div>
        </div>
        <div class="run-side__list scroll-y">
          <div v-if="listLoading && !runs.length" class="loading-line"><span class="spinner" /> {{ t("加载中…") }}</div>
          <EmptyState v-else-if="!orderedFilteredRuns.length" icon="search" :title='t("没有匹配的运行")' compact />
          <button
            v-for="run in orderedFilteredRuns"
            :key="run.id"
            type="button"
            class="run-side__item"
            :class="{ 'is-active': run.id === selectedRunId }"
            @click="chooseRun(run.id)"
          >
            <div class="row-between gap-8">
              <span class="run-side__name truncate">{{ run.model_name || t('未登记模型') }}</span>
              <span class="run-side__time">{{ relativeTime(run.created_at) }}</span>
            </div>
            <div class="run-side__meta">
              <span class="mono">{{ run.protocol || '—' }}</span>
              <BaseBadge :tone="(RUN_STATUS_TONE[run.status] as any) || 'muted'" dot>{{ RUN_STATUS_LABELS[run.status] || run.status }}</BaseBadge>
            </div>
            <div class="run-side__config">
              <Icon name="brain" :size="11" />
              <span>{{ recordSummary(run) }}</span>
              <span v-if="run.reasoning_tokens !== null" class="dim">· {{ formatNumber(run.reasoning_tokens) }} {{ t("reasoning tokens") }}</span>
            </div>
          </button>
        </div>
        <BasePagination :page="page" :total="total" :page-size="pageSize" show-single-page @update:page="changeListPage" />
      </aside>

      <BaseDialog
        :model-value="!!selectedRunId"
        :title='t("推理详情")'
        :subtitle='t("推理配置、Provider 返回内容、摘要与最终回答")'
        width="min(1280px, calc(100vw - 48px))"
        @update:model-value="!$event && closeRunModal()"
      >
      <div class="reasoning-modal">
      <section class="reasoning-main scroll-y">
        <div v-if="!selectedRun" class="panel"><EmptyState icon="brain" :title='t("选择一个运行查看推理细节")' compact /></div>
        <template v-else>
          <header class="detail-head panel">
            <div class="row-top detail-head__main">
              <div class="detail-head__icon"><Icon name="brain" :size="20" /></div>
              <div class="grow min0">
                <div class="row wrap gap-6">
                  <h2>{{ selectedRun.model_name || t('未登记模型') }}</h2>
                  <BaseBadge :tone="statusInfo.tone as any">{{ statusInfo.label }}</BaseBadge>
                  <BaseBadge v-if="config?.configured" tone="purple">{{ modeLabel(config.mode) }} · {{ effortLabel(config.effort) }}</BaseBadge>
                </div>
                <div class="detail-sub">
                  <span class="mono">{{ selectedRun.protocol || '—' }}</span>
                  <span class="dim">·</span>
                  <span>{{ selectedRun.provider_name || selectedRun.provider_id || '—' }}</span>
                  <span class="dim">·</span>
                  <span class="mono">{{ selectedRun.id }}</span>
                </div>
                <p class="detail-state-detail">{{ statusInfo.detail }}</p>
              </div>
              <BaseButton size="sm" icon="play2" @click="openRun">{{ t("打开 Run") }}</BaseButton>
            </div>
          </header>

          <ErrorBanner v-if="detailError" :message="detailError" @retry="loadDetail(selectedRunId)" />

          <div v-if="detailLoading" class="panel" style="padding: 20px; margin-top: 12px"><div class="loading-line"><span class="spinner" /> {{ t("加载推理记录…") }}</div></div>
          <template v-else>
            <div class="detail-grid mt-12">
              <section class="panel">
                <div class="panel-header">
                  <span class="panel-title"><Icon name="settings" :size="14" /> {{ t("Reasoning Configuration") }}</span>
                  <BaseBadge :tone="config?.configured ? 'purple' : 'muted'">{{ config?.configured ? t('来自请求') : t('未显式配置') }}</BaseBadge>
                </div>
                <div class="panel-body">
                  <div class="config-grid">
                    <div class="config-cell"><span class="kv__label">{{ t("Enabled") }}</span><strong>{{ config?.enabled ? 'true' : 'false' }}</strong></div>
                    <div class="config-cell"><span class="kv__label">{{ t("Mode") }}</span><strong>{{ config?.mode || '—' }}</strong><span>{{ modeLabel(config?.mode) }}</span></div>
                    <div class="config-cell"><span class="kv__label">{{ t("Effort") }}</span><strong>{{ config?.effort || '—' }}</strong><span>{{ effortLabel(config?.effort) }}</span></div>
                    <div class="config-cell"><span class="kv__label">{{ t("Budget tokens") }}</span><strong>{{ config?.budget_tokens === null || config?.budget_tokens === undefined ? '—' : formatNumber(config.budget_tokens) }}</strong></div>
                    <div class="config-cell"><span class="kv__label">{{ t("Summary") }}</span><strong>{{ config?.summary || '—' }}</strong></div>
                    <div class="config-cell"><span class="kv__label">{{ t("Visibility") }}</span><strong>{{ config?.visibility || '—' }}</strong></div>
                  </div>
                  <div v-if="!config?.configured" class="callout callout--info mt-12">
                    <Icon name="info" :size="14" />
                    <span>{{ t("请求没有显式设置推理参数。默认值可能因模型和 API 版本不同而变化；AIMemory 不会把默认值当作实际开启或关闭的证据。") }}</span>
                  </div>
                  <details v-if="providerStateText()" class="mt-12">
                    <summary class="details-summary">{{ t("Provider reasoning state（原始请求字段）") }}</summary>
                    <pre class="code-block mt-8">{{ providerStateText() }}</pre>
                  </details>
                </div>
              </section>

              <section class="panel">
                <div class="panel-header">
                  <span class="panel-title"><Icon name="shield" :size="14" /> {{ t("能力校验") }}</span>
                  <BaseBadge :tone="capabilityKnown ? ((CAPABILITY_STATUS_TONE[reasoningCapability] as any) || 'muted') : 'muted'">
                    {{ capabilityKnown ? (CAPABILITY_STATUS_LABELS[reasoningCapability] || reasoningCapability) : t('模型未登记') }}
                  </BaseBadge>
                </div>
                <div class="panel-body">
                  <div class="kv-grid">
                    <div class="kv"><span class="kv__label">{{ t("Model Catalog") }}</span><span class="kv__value">{{ selectedModel?.display_name || t('未登记（导入的模型名未必在目录中）') }}</span></div>
                    <div class="kv"><span class="kv__label">{{ t("reasoning") }}</span><span class="kv__value mono">{{ capabilityKnown ? reasoningCapability : 'unknown' }}</span></div>
                    <div class="kv"><span class="kv__label">{{ t("reasoning_effort") }}</span><span class="kv__value mono">{{ selectedModel?.capabilities?.reasoning_effort || 'unknown' }}</span></div>
                    <div class="kv"><span class="kv__label">{{ t("Provider / Model") }}</span><span class="kv__value">{{ selectedRun.provider_name || selectedRun.provider_id || '—' }} / {{ selectedRun.model_name || selectedModel?.model_name || '—' }}</span></div>
                  </div>
                  <div class="callout callout--warning mt-12">
                    <Icon name="alert" :size="14" />
                    <span>{{ t("配置不等于结果。即使模型目录显示支持 reasoning，也必须以 Provider 实际返回的内容为准；即使返回了内容，也不能假定它完整覆盖了模型的内部推理过程。") }}</span>
                  </div>
                </div>
              </section>
            </div>

            <section class="panel mt-12">
              <div class="panel-header">
                <span class="panel-title"><Icon name="brain" :size="14" /> {{ t("Provider Returned Content") }}</span>
                <BaseBadge :tone="returnState.tone as any">{{ returnState.label }}</BaseBadge>
              </div>
              <div class="panel-body">
                <div v-if="!records.length" class="empty-return">
                  <Icon name="brain" :size="18" />
                  <div>
                    <strong>{{ t("模型未返回推理数据") }}</strong>
                    <p>{{ returnState.detail }}</p>
                  </div>
                </div>
                <template v-else>
                  <div v-if="recordsByKind.summary.length && !recordsByKind.provider_content.length" class="callout callout--warning mb-12">
                    <Icon name="alert" :size="14" />
                    <span><strong>{{ t("仅提供推理摘要。") }}</strong> {{ t("摘要不等于完整推理过程，界面与导出的 Markdown 都会明确标注。") }}</span>
                  </div>
                  <div v-if="recordsByKind.provider_content.length" class="record-group">
                    <div class="record-group__title"><BaseBadge tone="purple" dot>{{ t("Provider 返回内容") }}</BaseBadge><span class="dim">{{ t("以下是供应商响应中实际返回的推理文本") }}</span></div>
                    <article v-for="rec in recordsByKind.provider_content" :key="rec.id" class="record-item">
                      <MarkdownView :source="rec.content" :empty-text="t('（Provider 返回空内容）')" />
                      <details class="mt-8"><summary class="details-summary">{{ t("原始 payload") }}</summary><JsonViewer :value="rec.raw_payload" :default-depth="1" max-height="200px" class="mt-4" /></details>
                    </article>
                  </div>
                  <div v-if="recordsByKind.summary.length" class="record-group">
                    <div class="record-group__title"><BaseBadge tone="warning" dot>{{ t("推理摘要（仅摘要）") }}</BaseBadge><span class="dim">{{ t("不是完整推理过程") }}</span></div>
                    <article v-for="rec in recordsByKind.summary" :key="rec.id" class="record-item record-item--summary">
                      <MarkdownView :source="rec.content" :empty-text="t('（空摘要）')" />
                      <details class="mt-8"><summary class="details-summary">{{ t("原始 payload") }}</summary><JsonViewer :value="rec.raw_payload" :default-depth="1" max-height="200px" class="mt-4" /></details>
                    </article>
                  </div>
                  <div v-if="recordsByKind.opaque_state.length" class="record-group">
                    <div class="record-group__title"><BaseBadge tone="muted" dot>{{ t("不透明状态 / Opaque State") }}</BaseBadge><span class="dim">{{ t("原样保存，不展示为可读推理") }}</span></div>
                    <article v-for="rec in recordsByKind.opaque_state" :key="rec.id" class="record-item record-item--opaque">
                      <div class="row gap-6">
                        <Icon name="shield" :size="14" />
                        <span>{{ t("Provider 返回了不透明推理状态") }}{{ rec.metadata?.signature ? t('（带签名）') : '' }}{{ t("。它应由对应协议适配器原样回传，而不是当作可读文本处理。") }}</span>
                      </div>
                      <details class="mt-8"><summary class="details-summary">{{ t("查看不透明 raw_payload") }}</summary><JsonViewer :value="rec.raw_payload" :default-depth="1" max-height="200px" class="mt-4" /></details>
                    </article>
                  </div>
                </template>
              </div>
            </section>

            <section class="panel mt-12">
              <div class="panel-header">
                <span class="panel-title"><Icon name="message" :size="14" /> {{ t("Final Answer") }}</span>
                <span class="chip chip--muted">{{ t("channel = final · role = assistant") }}</span>
              </div>
              <div class="panel-body">
                <div v-if="!finalAnswers.length" class="empty-return empty-return--muted">
                  <Icon name="message" :size="18" />
                  <div><strong>{{ t("未找到最终回答文本") }}</strong><p>{{ t("该运行的 assistant/final 消息为空，或者最终回答全部是工具调用、内容块或结构化项目。") }}</p></div>
                </div>
                <article v-for="ans in finalAnswers" :key="ans.id" class="final-answer">
                  <div class="row-between">
                    <span class="chip">{{ t("assistant / final · #") }}{{ ans.sequence }}</span>
                    <span class="dim mono" style="font-size: 10px">{{ ans.id }}</span>
                  </div>
                  <MarkdownView :source="ans.text" class="mt-8" />
                </article>
              </div>
            </section>
          </template>
        </template>
      </section>
      </div>
      </BaseDialog>
    </div>
  </div>
</template>

<style scoped lang="scss">
.reasoning-layout {
  display: grid;
  grid-template-columns: 1fr;
  gap: 12px;
  align-items: stretch;
  flex: 1 1 auto;
  min-height: 0;
  overflow: hidden;
}

.run-side {
  overflow: hidden;
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.run-side__head {
  padding: 12px 14px 10px;
  border-bottom: 1px solid var(--border-subtle);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.run-side__search {
  width: 100%;
  max-width: 460px;
}

.run-side__search > * {
  width: 100%;
}

.run-side__head strong {
  font-size: 12.5px;
  font-weight: 650;
}

.run-side__list {
  flex: 1 1 auto;
  min-height: 0;
  max-height: none;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.run-side__item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  grid-template-areas:
    "top top"
    "meta config";
  align-items: center;
  column-gap: 14px;
  row-gap: 6px;
  width: 100%;
  text-align: left;
  padding: 10px 12px;
  border: 1px solid var(--border-subtle);
  border-radius: 8px;
  background: var(--surface-1);
  color: var(--text-2);
  transition: background 110ms ease, border-color 110ms ease;
}

.run-side__item > .row-between {
  grid-area: top;
  min-width: 0;
}

.run-side__item:hover {
  background: var(--surface-hover);
  border-color: var(--border);
}

.run-side__item.is-active {
  background: var(--purple-soft);
  border-color: var(--purple-border);
}

.run-side__name {
  color: var(--text-1);
  font-size: 12.5px;
  font-weight: 600;
}

.run-side__item.is-active .run-side__name {
  color: var(--purple);
}

.run-side__time {
  color: var(--text-4);
  font-size: 10px;
  white-space: nowrap;
}

.run-side__meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  grid-area: meta;
  margin-top: 0;
  color: var(--text-3);
  font-size: 10.5px;
}

.run-side__config {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 4px;
  grid-area: config;
  margin-top: 0;
  color: var(--text-3);
  font-size: 10.5px;
  text-align: right;
}

.run-side__config svg {
  color: var(--purple);
}

.reasoning-main {
  min-width: 0;
  height: 100%;
  min-height: 0;
  overflow-y: auto;
  scrollbar-gutter: stable;
}

.reasoning-modal {
  height: min(74vh, 720px);
  min-height: 0;
  display: flex;
}

.reasoning-modal .reasoning-main {
  height: 100%;
}

.detail-head {
  padding: 14px;
}

.detail-head__main {
  align-items: flex-start;
}

.detail-head__icon {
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

.detail-head h2 {
  font-size: 15px;
  font-weight: 650;
}

.detail-sub {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  color: var(--text-3);
  font-size: 11px;
  margin-top: 6px;
}

.detail-state-detail {
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.6;
  margin-top: 8px;
}

.detail-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
  gap: 12px;
}

.config-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(125px, 1fr));
  gap: 8px;
}

.config-cell {
  padding: 9px;
  border: 1px solid var(--border-subtle);
  border-radius: 6px;
  background: var(--surface-inset);
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.config-cell strong {
  font-family: var(--font-mono);
  font-size: 12px;
  color: var(--text-1);
  overflow-wrap: anywhere;
}

.config-cell > span:last-child:not(.kv__label) {
  color: var(--text-3);
  font-size: 10.5px;
}

.empty-return {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  padding: 10px;
  border-radius: 7px;
  background: var(--surface-inset);
  border: 1px dashed var(--border);
  color: var(--purple);
}

.empty-return strong {
  color: var(--text-1);
  font-size: 12.5px;
}

.empty-return p {
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.55;
  margin-top: 3px;
}

.empty-return--muted {
  color: var(--text-3);
}

.record-group + .record-group {
  margin-top: 14px;
  padding-top: 14px;
  border-top: 1px dashed var(--border-subtle);
}

.record-group__title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
  font-size: 11px;
}

.record-item {
  padding: 10px 11px;
  border-radius: 6px;
  background: var(--purple-soft);
  border: 1px solid var(--purple-border);
  min-width: 0;
}

.record-item + .record-item {
  margin-top: 8px;
}

.record-item--summary {
  background: var(--warning-soft);
  border-color: var(--warning-border);
}

.record-item--opaque {
  background: var(--surface-inset);
  border-color: var(--border);
  color: var(--text-2);
  font-size: 11.5px;
  line-height: 1.55;
}

.final-answer {
  padding: 11px;
  border-radius: 7px;
  border: 1px solid var(--border-subtle);
  background: var(--surface-inset);
}

.final-answer + .final-answer {
  margin-top: 8px;
}

.details-summary {
  cursor: pointer;
  color: var(--text-3);
  font-size: 11px;
}

.min0 {
  min-width: 0;
}

@media (max-width: 1180px) {
  .reasoning-layout {
    grid-template-columns: 240px minmax(0, 1fr);
  }
}
</style>
