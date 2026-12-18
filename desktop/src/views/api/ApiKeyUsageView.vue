<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseTabs from '@/components/base/BaseTabs.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import ApiKeyCallTrendChart from '@/components/charts/ApiKeyCallTrendChart.vue'
import ApiKeyTokenTrendChart from '@/components/charts/ApiKeyTokenTrendChart.vue'
import ApiKeyTypeShareChart from '@/components/charts/ApiKeyTypeShareChart.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import { systemService } from '@/services/system.service'
import { apiErrorMessage } from '@/services/http'
import { useAppStore } from '@/stores/app'
import type { APIKeyUsageDetail, APIKeyUsageRun } from '@/types/api'
import { formatDateTime, formatDuration, formatNumber, formatPercent, relativeTime } from '@/utils/format'
import { RUN_STATUS_LABELS, RUN_STATUS_TONE } from '@/utils/labels'
import { usageBucketLongLabel, usageCallTypeLabel, type UsageBucket } from '@/utils/usage'
import { CACHE_HIT_RATE_HINT } from '@/utils/cache'

type UsageRange = '24h' | '7d' | '30d' | 'all'

const route = useRoute()
const router = useRouter()
const app = useAppStore()
const keyId = computed(() => String(route.params.id || ''))
const range = ref<UsageRange>('all')
const detail = ref<APIKeyUsageDetail | null>(null)
const loading = ref(false)
const error = ref('')
let loadSequence = 0

const rangeTabs = [
  { key: '24h', label: '24 小时' },
  { key: '7d', label: '7 天' },
  { key: '30d', label: '30 天' },
  { key: 'all', label: '全部' },
]

function rangeQuery(): { from?: string; to?: string; bucket: UsageBucket } {
  const now = new Date()
  if (range.value === 'all') return { bucket: 'day' }
  if (range.value === '24h') {
    return {
      from: new Date(now.getTime() - 24 * 60 * 60 * 1000).toISOString(),
      to: now.toISOString(),
      bucket: 'hour',
    }
  }
  const days = range.value === '7d' ? 7 : 30
  const start = new Date(now)
  start.setHours(0, 0, 0, 0)
  start.setDate(start.getDate() - (days - 1))
  return { from: start.toISOString(), to: now.toISOString(), bucket: 'day' }
}

async function load(showSpinner = true) {
  if (!keyId.value) return
  if (showSpinner) loading.value = true
  error.value = ''
  const sequence = ++loadSequence
  try {
    const data = await systemService.apiKeyUsage(keyId.value, rangeQuery())
    if (sequence !== loadSequence) return
    detail.value = data
    app.setTabTitle(route.path, `API Key · ${data.key.name}`)
  } catch (err) {
    if (sequence === loadSequence) error.value = apiErrorMessage(err)
  } finally {
    if (sequence === loadSequence) loading.value = false
  }
}

function setRange(value: string) {
  const next: UsageRange = value === '24h' || value === '7d' || value === '30d' ? value : 'all'
  if (next !== range.value) range.value = next
}

watch(range, () => void load(true))
watch(keyId, () => {
  detail.value = null
  void load(true)
})
onMounted(() => void load(true))
useLiveRefresh(() => load(false), { enabled: () => !loading.value && Boolean(keyId.value) })

const summary = computed(() => detail.value?.summary || null)
const key = computed(() => detail.value?.key || null)
const bucket = computed<UsageBucket>(() => detail.value?.range.bucket || (range.value === '24h' ? 'hour' : 'day'))
const bucketLabel = computed(() => (bucket.value === 'hour' ? '按小时聚合' : '按天聚合'))
const keyState = computed(() => {
  const current = key.value
  if (!current) return { label: '—', tone: 'muted' }
  if (current.revoked_at) return { label: '已撤销', tone: 'muted' }
  if (!current.enabled) return { label: '已停用', tone: 'muted' }
  if (current.expires_at && new Date(current.expires_at).getTime() < Date.now()) return { label: '已过期', tone: 'warning' }
  return { label: '有效', tone: 'success' }
})
const successRate = computed(() => {
  const current = summary.value
  if (!current) return '—'
  const total = current.completed_runs + current.failed_runs
  if (!total) return '—'
  return `${((current.completed_runs / total) * 100).toFixed(1)}%`
})
const windowText = computed(() => {
  const current = detail.value
  if (!current) return ''
  if (!current.range.from || !current.range.to) return `全部历史 · ${bucketLabel.value} · 本机时间`
  return `${formatDateTime(current.range.from)} — ${formatDateTime(current.range.to)} · ${bucketLabel.value} · 本机时间`
})

function ratio(part: number, total: number): string {
  if (!total) return '—'
  return `${((part / total) * 100).toFixed(1)}%`
}

const kpis = computed(() => {
  const current = summary.value
  if (!current) return []
  const pending = current.pending_runs > 0 ? ` · 处理中 ${formatNumber(current.pending_runs)}` : ''
  return [
    {
      label: '总 Token',
      value: formatNumber(current.total_tokens),
      hint: `平均 ${formatNumber(Math.round(current.avg_tokens_per_run))} / 次`,
      tone: 'accent',
    },
    {
      label: '调用次数',
      value: formatNumber(current.run_count),
      hint: `完成 ${formatNumber(current.completed_runs)} · 失败 ${formatNumber(current.failed_runs)}${pending}`,
      tone: 'info',
    },
    {
      label: '对话数',
      value: formatNumber(current.conversation_count),
      hint: current.last_call_at ? `最近 ${relativeTime(current.last_call_at)}` : '暂无调用',
      tone: 'purple',
    },
    {
      label: '成功率',
      value: successRate.value,
      hint: `平均耗时 ${formatDuration(current.avg_latency_ms)}`,
      tone: 'success',
    },
    {
      label: '输入 Token',
      value: formatNumber(current.input_tokens),
      hint: `占总量 ${ratio(current.input_tokens, current.total_tokens)}`,
      tone: 'accent',
    },
    {
      label: '输出 Token',
      value: formatNumber(current.output_tokens),
      hint: `占总量 ${ratio(current.output_tokens, current.total_tokens)}`,
      tone: 'success',
    },
    {
      label: '推理 Token',
      value: formatNumber(current.reasoning_tokens),
      hint: `占输出 ${ratio(current.reasoning_tokens, current.output_tokens)}`,
      tone: 'purple',
    },
    {
      label: '缓存命中率',
      value: formatPercent(current.cache_hit_rate),
      hint: `缓存读取 ${formatNumber(current.cached_tokens)} · 总输入 ${formatNumber(current.total_input_tokens)}`,
      tone: 'warning',
      title: CACHE_HIT_RATE_HINT,
    },
  ]
})

function runStatusLabel(status: string): string {
  return RUN_STATUS_LABELS[status] || status || '—'
}

function runStatusTone(status: string): any {
  return RUN_STATUS_TONE[status] || 'muted'
}

function runModelName(run: APIKeyUsageRun): string {
  return run.model_name || run.model_id || '未知模型'
}

function runProviderName(run: APIKeyUsageRun): string {
  return run.provider_name || run.provider_id || '未知供应商'
}

function pointLabel(value: string): string {
  return usageBucketLongLabel(value, bucket.value)
}
</script>

<template>
  <div class="page api-usage-page">
    <PageHeader
      title="API Key 用量"
      subtitle="模型代理调用仪表盘：按调用类型、模型与时间区间查看 Token、调用次数、状态和耗时。"
    >
      <template #actions>
        <BaseButton icon="arrow-left" @click="router.push({ path: '/api', query: { tab: 'keys' } })">返回 API Keys</BaseButton>
        <BaseButton icon="refresh" :loading="loading" @click="load()">刷新</BaseButton>
      </template>
    </PageHeader>

    <ErrorBanner v-if="error" :message="error" @retry="load()" />

    <div v-if="!detail && loading" class="panel" style="padding: 28px">
      <div class="loading-line"><span class="spinner" /> 正在加载 API Key 用量…</div>
    </div>

    <template v-else-if="detail">
      <div class="usage-key panel">
        <span class="usage-key__icon"><Icon name="key" :size="15" /></span>
        <div class="min0">
          <div class="row wrap gap-8">
            <strong class="usage-key__name">{{ detail.key.name }}</strong>
            <BaseBadge :tone="keyState.tone as any" dot>{{ keyState.label }}</BaseBadge>
          </div>
          <div class="usage-key__sub mono">{{ detail.key.key_prefix }}•••••••••••••••• · {{ detail.key.scopes.length }} 个 Scope</div>
        </div>
        <div class="usage-key__meta">
          <span>创建于 {{ formatDateTime(detail.key.created_at) }}</span>
          <span>最近使用 {{ detail.key.last_used_at ? relativeTime(detail.key.last_used_at) : '未使用' }}</span>
        </div>
      </div>

      <div class="usage-toolbar">
        <BaseTabs :model-value="range" :tabs="rangeTabs" compact @update:model-value="setRange" />
        <span class="usage-toolbar__meta">{{ windowText }}<template v-if="loading"> · 更新中…</template></span>
      </div>

      <div class="usage-kpis">
        <div
          v-for="kpi in kpis"
          :key="kpi.label"
          class="usage-kpi panel"
          :class="`usage-kpi--${kpi.tone}`"
          :title="kpi.title || ''"
        >
          <span class="usage-kpi__label">{{ kpi.label }}</span>
          <strong class="usage-kpi__value">{{ kpi.value }}</strong>
          <span class="usage-kpi__hint">{{ kpi.hint }}</span>
        </div>
      </div>

      <div class="callout callout--info usage-cache-note">
        <Icon name="info" :size="14" />
        <span><strong>缓存命中率口径：</strong>{{ CACHE_HIT_RATE_HINT }}</span>
      </div>

      <div class="usage-chart-grid">
        <section class="panel usage-panel">
          <div class="panel-header">
            <span class="panel-title"><Icon name="bar-chart" :size="14" /> 调用次数趋势</span>
            <span class="dim">{{ bucketLabel }}</span>
          </div>
          <div class="panel-body usage-chart-body">
            <ApiKeyCallTrendChart :series="detail.series" :bucket="detail.range.bucket" />
          </div>
        </section>
        <section class="panel usage-panel">
          <div class="panel-header">
            <span class="panel-title"><Icon name="layers" :size="14" /> Token 用量趋势</span>
            <span class="dim">{{ bucketLabel }}</span>
          </div>
          <div class="panel-body usage-chart-body">
            <ApiKeyTokenTrendChart :series="detail.series" :bucket="detail.range.bucket" />
          </div>
        </section>
        <section class="panel usage-panel">
          <div class="panel-header">
            <span class="panel-title"><Icon name="braces" :size="14" /> 调用类型 Token 占比</span>
            <span class="dim">按总 Token</span>
          </div>
          <div class="panel-body usage-chart-body">
            <ApiKeyTypeShareChart :by-type="detail.by_type" />
          </div>
        </section>
      </div>

      <section class="panel usage-panel usage-section">
        <div class="panel-header">
          <span class="panel-title"><Icon name="list" :size="14" /> 调用类型明细</span>
          <span class="dim">{{ detail.by_type.length }} 种类型</span>
        </div>
        <div v-if="detail.by_type.length" class="usage-table-wrap">
          <table class="data-table usage-table">
            <thead>
              <tr>
                <th>调用类型</th>
                <th class="num">调用次数</th>
                <th class="num">成功</th>
                <th class="num">失败</th>
                <th class="num">处理中</th>
                <th class="num">输入</th>
                <th class="num">输出</th>
                <th class="num">推理</th>
                <th class="num">缓存</th>
                <th class="num">命中率</th>
                <th class="num">总 Token</th>
                <th class="num">平均耗时</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in detail.by_type" :key="row.call_type">
                <td>{{ usageCallTypeLabel(row.call_type) }}</td>
                <td class="num">{{ formatNumber(row.runs) }}</td>
                <td class="num">{{ formatNumber(row.completed) }}</td>
                <td class="num">{{ formatNumber(row.failed) }}</td>
                <td class="num">{{ formatNumber(row.pending) }}</td>
                <td class="num">{{ formatNumber(row.input_tokens) }}</td>
                <td class="num">{{ formatNumber(row.output_tokens) }}</td>
                <td class="num">{{ formatNumber(row.reasoning_tokens) }}</td>
                <td class="num">{{ formatNumber(row.cached_tokens) }}</td>
                <td class="num">{{ formatPercent(row.cache_hit_rate) }}</td>
                <td class="num">{{ formatNumber(row.total_tokens) }}</td>
                <td class="num">{{ formatDuration(row.avg_latency_ms) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else class="usage-empty">当前时间区间内没有调用类型数据。</div>
      </section>

      <section class="panel usage-panel usage-section">
        <div class="panel-header">
          <span class="panel-title"><Icon name="cpu" :size="14" /> 模型用量</span>
          <span class="dim">{{ detail.by_model.length }} 个模型</span>
        </div>
        <div v-if="detail.by_model.length" class="usage-table-wrap">
          <table class="data-table usage-table">
            <thead>
              <tr>
                <th>模型</th>
                <th>供应商</th>
                <th class="num">调用次数</th>
                <th class="num">输入</th>
                <th class="num">输出</th>
                <th class="num">推理</th>
                <th class="num">缓存</th>
                <th class="num">命中率</th>
                <th class="num">总 Token</th>
                <th class="num">平均耗时</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in detail.by_model" :key="`${row.provider_id}:${row.model_id}`">
                <td>
                  <div class="usage-cell-main">{{ row.model_name || row.model_id || '未知模型' }}</div>
                  <div v-if="row.model_id" class="usage-cell-sub mono">{{ row.model_id }}</div>
                </td>
                <td>
                  <div class="usage-cell-main">{{ row.provider_name || row.provider_id || '未知供应商' }}</div>
                  <div v-if="row.provider_id" class="usage-cell-sub mono">{{ row.provider_id }}</div>
                </td>
                <td class="num">{{ formatNumber(row.runs) }}</td>
                <td class="num">{{ formatNumber(row.input_tokens) }}</td>
                <td class="num">{{ formatNumber(row.output_tokens) }}</td>
                <td class="num">{{ formatNumber(row.reasoning_tokens) }}</td>
                <td class="num">{{ formatNumber(row.cached_tokens) }}</td>
                <td class="num">{{ formatPercent(row.cache_hit_rate) }}</td>
                <td class="num">{{ formatNumber(row.total_tokens) }}</td>
                <td class="num">{{ formatDuration(row.avg_latency_ms) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else class="usage-empty">当前时间区间内没有模型用量数据。</div>
      </section>

      <section class="panel usage-panel usage-section">
        <div class="panel-header">
          <span class="panel-title"><Icon name="clock" :size="14" /> 区间调用数量</span>
          <span class="dim">{{ bucketLabel }} · {{ detail.series.length }} 个区间</span>
        </div>
        <div v-if="detail.series.length" class="usage-table-wrap usage-table-wrap--scroll">
          <table class="data-table usage-table">
            <thead>
              <tr>
                <th>时间区间</th>
                <th class="num">调用次数</th>
                <th class="num">成功</th>
                <th class="num">失败</th>
                <th class="num">处理中</th>
                <th class="num">输入</th>
                <th class="num">缓存</th>
                <th class="num">命中率</th>
                <th class="num">输出</th>
                <th class="num">总 Token</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in detail.series" :key="row.bucket">
                <td class="mono">{{ pointLabel(row.bucket) }}</td>
                <td class="num">{{ formatNumber(row.runs) }}</td>
                <td class="num">{{ formatNumber(row.completed) }}</td>
                <td class="num">{{ formatNumber(row.failed) }}</td>
                <td class="num">{{ formatNumber(row.pending) }}</td>
                <td class="num">{{ formatNumber(row.input_tokens) }}</td>
                <td class="num">{{ formatNumber(row.cached_tokens) }}</td>
                <td class="num">{{ formatPercent(row.cache_hit_rate) }}</td>
                <td class="num">{{ formatNumber(row.output_tokens) }}</td>
                <td class="num">{{ formatNumber(row.total_tokens) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else class="usage-empty">当前时间区间内没有可统计的时间桶。</div>
      </section>

      <section class="panel usage-panel usage-section">
        <div class="panel-header">
          <span class="panel-title"><Icon name="play2" :size="14" /> 最近调用</span>
          <span class="dim">最近 {{ detail.recent_runs.length }} 条</span>
        </div>
        <div v-if="detail.recent_runs.length" class="usage-table-wrap usage-table-wrap--scroll">
          <table class="data-table usage-table">
            <thead>
              <tr>
                <th>调用时间</th>
                <th>调用类型</th>
                <th>模型</th>
                <th>供应商</th>
                <th>对话</th>
                <th class="num">Token</th>
                <th class="num">耗时</th>
                <th>状态</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="run in detail.recent_runs" :key="run.id">
                <td class="mono">{{ formatDateTime(run.created_at, { seconds: true }) }}</td>
                <td :title="run.protocol">{{ usageCallTypeLabel(run.call_type) }}</td>
                <td>{{ runModelName(run) }}</td>
                <td>{{ runProviderName(run) }}</td>
                <td class="usage-run-title" :title="run.conversation_title">{{ run.conversation_title || '—' }}</td>
                <td class="num">{{ formatNumber(run.total_tokens) }}</td>
                <td class="num">{{ formatDuration(run.latency_ms) }}</td>
                <td>
                  <BaseBadge :tone="runStatusTone(run.status)" :title="run.error || ''">{{ runStatusLabel(run.status) }}</BaseBadge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else class="usage-empty">当前时间区间内没有调用记录。</div>
      </section>

      <p class="usage-footnote">
        统计口径：模型代理调用与供应商返回的 usage；包含已删除对话的历史模型运行；时间桶按本机时区生成。
      </p>
    </template>
  </div>
</template>

<style scoped lang="scss">
.api-usage-page {
  padding-bottom: 32px;
}

.usage-key {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  margin-top: 12px;
  padding: 12px 14px;
}

.usage-key__icon {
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

.usage-key__name {
  color: var(--text-1);
  font-size: 14px;
  font-weight: 650;
}

.usage-key__sub {
  margin-top: 3px;
  color: var(--text-4);
  font-size: 10.5px;
}

.usage-key__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  margin-left: auto;
  color: var(--text-3);
  font-size: 10.5px;
}

.usage-toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  margin-top: 12px;
}

.usage-toolbar__meta {
  margin-left: auto;
  color: var(--text-4);
  font-size: 11px;
}

.usage-kpis {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
  gap: 10px;
  margin-top: 12px;
}

.usage-cache-note {
  margin-top: 12px;
  font-size: 10.5px;
  line-height: 1.6;
}

.usage-kpi {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  padding: 12px 14px;
}

.usage-kpi__label {
  color: var(--text-3);
  font-size: 11px;
}

.usage-kpi__value {
  color: var(--text-1);
  font-family: var(--font-mono);
  font-size: 20px;
  font-weight: 650;
  line-height: 1.2;
}

.usage-kpi__hint {
  overflow: hidden;
  color: var(--text-4);
  font-size: 10.5px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.usage-kpi--accent .usage-kpi__value {
  color: var(--accent-strong);
}

.usage-kpi--info .usage-kpi__value {
  color: var(--info);
}

.usage-kpi--purple .usage-kpi__value {
  color: var(--purple);
}

.usage-kpi--success .usage-kpi__value {
  color: var(--success);
}

.usage-kpi--warning .usage-kpi__value {
  color: var(--warning);
}

.usage-chart-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
  gap: 12px;
  margin-top: 12px;
}

.usage-chart-body {
  min-width: 0;
}

.usage-panel {
  min-width: 0;
}

.usage-section {
  margin-top: 12px;
}

.usage-table-wrap {
  max-height: 380px;
  overflow: auto;
}

.usage-table-wrap--scroll {
  max-height: 300px;
}

.usage-table {
  min-width: 760px;
}

.usage-cell-main {
  color: var(--text-1);
  font-size: 12px;
}

.usage-cell-sub {
  margin-top: 2px;
  color: var(--text-4);
  font-size: 10px;
}

.usage-run-title {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.usage-empty {
  padding: 18px 14px;
  color: var(--text-4);
  font-size: 12px;
}

.usage-footnote {
  margin: 14px 0 0;
  color: var(--text-4);
  font-size: 10.5px;
}
</style>
