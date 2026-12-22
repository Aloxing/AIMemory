<script setup lang="ts">
import { t } from '@/i18n'

import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import TimeOrderToggle from '@/components/common/TimeOrderToggle.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import { useTimeOrder, useTimeOrderPreference } from '@/composables/useTimeOrder'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseInput from '@/components/base/BaseInput.vue'
import BaseSelect from '@/components/base/BaseSelect.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BasePagination from '@/components/base/BasePagination.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import { runService } from '@/services/run.service'
import { projectService } from '@/services/project.service'
import { apiErrorMessage } from '@/services/http'
import type { ModelRun } from '@/types/canonical'
import type { Project } from '@/types/project'
import { formatDateTime, formatDuration, formatNumber } from '@/utils/format'
import { REASONING_EFFORT_LABELS, REASONING_MODE_LABELS } from '@/types/reasoning'
import { RUN_STATUS_LABELS, RUN_STATUS_TONE } from '@/utils/labels'

const router = useRouter()
const runs = ref<ModelRun[]>([])
const total = ref(0)
const projects = ref<Project[]>([])
const loading = ref(false)
const error = ref('')
const statusFilter = ref('')
const projectFilter = ref('')
const search = ref('')
const page = ref(1)
const pageSize = 32
let searchTimer: number | undefined
const { timeOrder } = useTimeOrderPreference()

const statusOptions = [
  { value: '', label: t('全部状态') },
  ...Object.entries(RUN_STATUS_LABELS).map(([value, label]) => ({ value, label })),
]
const projectOptions = computed(() => [{ value: '', label: t('全部项目') }, ...projects.value.map((p) => ({ value: p.id, label: p.name }))])

const orderedRuns = useTimeOrder(runs, (run) => run.created_at)

const summary = computed(() => {
  const list = orderedRuns.value
  return {
    completed: list.filter((r) => r.status === 'completed').length,
    failed: list.filter((r) => r.status === 'failed').length,
    tokens: list.reduce((sum, r) => sum + (r.total_tokens ?? 0), 0),
    pending: list.filter((r) => r.status === 'pending' || r.status === 'running').length,
  }
})

async function load(showSpinner = true) {
  if (showSpinner) loading.value = true
  error.value = ''
  try {
    const [res, projectRes] = await Promise.all([
      runService.list({
        status: statusFilter.value || undefined,
        project_id: projectFilter.value || undefined,
        q: search.value.trim() || undefined,
        limit: pageSize,
        offset: (page.value - 1) * pageSize,
        order: timeOrder.value,
      }),
      projectService.list(),
    ])
    runs.value = res.items
    total.value = res.total ?? res.items.length
    projects.value = projectRes.items
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
}

onMounted(() => load())

watch([statusFilter, projectFilter], () => {
  page.value = 1
  void load()
})
watch(search, () => {
  if (searchTimer) window.clearTimeout(searchTimer)
  page.value = 1
  searchTimer = window.setTimeout(() => void load(), 260)
})
watch(timeOrder, () => {
  page.value = 1
  void load()
})

function changePage(next: number) {
  page.value = next
  void load()
}

function openRun(run: ModelRun) {
  void router.push(`/runs/${run.id}`)
}

const protocolLabels: Record<string, string> = {
  openai_chat_completions: 'OpenAI Chat',
  openai_responses: 'OpenAI Responses',
  openai_compatible: 'OpenAI Compatible',
  deepseek_chat_completions: 'DeepSeek Chat',
  deepseek_responses: 'DeepSeek Responses',
  anthropic_messages: 'Anthropic Messages',
}

function protocolLabel(protocol: string | null): string {
  return protocol ? protocolLabels[protocol] || protocol : '—'
}

function reasoningLabel(run: ModelRun): string {
  const cfg = run.reasoning_configuration
  if (!cfg || !cfg.configured) return t('未显式配置')
  return `${REASONING_MODE_LABELS[cfg.mode] || cfg.mode || '—'} · ${REASONING_EFFORT_LABELS[cfg.effort] || cfg.effort || '—'}`
}

function refresh() {
  void load()
}

useLiveRefresh(
  async () => {
    const currentPage = page.value
    await load(false)
    const pageCount = Math.max(1, Math.ceil(total.value / pageSize))
    if (currentPage > pageCount) {
      page.value = pageCount
      await load(false)
    }
  },
  { enabled: () => !loading.value },
)
</script>

<template>
  <div class="page page--fit">
    <PageHeader
      :title='t("模型运行")'
      :subtitle='t("Conversation 与 Model Run 分离。每次模型调用都保存原始请求、原始响应、标准化结果、流式事件、Token Usage、推理配置与工具调用。")'
    >
      <template #actions>
        <BaseButton icon="refresh" :loading="loading" @click="refresh">{{ t("刷新") }}</BaseButton>
        <TimeOrderToggle />
        <BaseButton icon="upload" @click="router.push({ path: '/conversations', query: { import: '1' } })">{{ t("导入运行记录") }}</BaseButton>
      </template>
    </PageHeader>

    <div class="run-summary">
      <div class="summary-cell">
        <span class="summary-cell__value">{{ total }}</span>
        <span class="summary-cell__label">{{ t("数据库中的运行总数") }}</span>
      </div>
      <div class="summary-cell">
        <span class="summary-cell__value success-text">{{ summary.completed }}</span>
        <span class="summary-cell__label">{{ t("当前页 · 完成") }}</span>
      </div>
      <div class="summary-cell">
        <span class="summary-cell__value danger-text">{{ summary.failed }}</span>
        <span class="summary-cell__label">{{ t("当前页 · 失败") }}</span>
      </div>
      <div class="summary-cell">
        <span class="summary-cell__value">{{ summary.pending }}</span>
        <span class="summary-cell__label">{{ t("当前页 · 待处理/运行中") }}</span>
      </div>
      <div class="summary-cell">
        <span class="summary-cell__value">{{ formatNumber(summary.tokens) }}</span>
        <span class="summary-cell__label">{{ t("当前页 token 合计（有返回的）") }}</span>
      </div>
    </div>

    <ErrorBanner v-if="error" :message="error" @retry="load()" />

    <div class="filter-bar">
      <div style="width: min(280px, 100%)">
        <BaseInput v-model="search" icon="search" :placeholder='t("搜索运行、模型、协议或完成原因…")' />
      </div>
      <BaseSelect v-model="statusFilter" :options="statusOptions" style="width: 150px" />
      <BaseSelect v-model="projectFilter" :options="projectOptions" style="width: 190px" />
      <div class="grow" />
    </div>

    <div v-if="loading && !runs.length" class="panel" style="padding: 26px">
      <div class="loading-line"><span class="spinner" /> {{ t("正在加载运行记录…") }}</div>
    </div>

    <EmptyState
      v-else-if="!runs.length && !search && !statusFilter && !projectFilter"
      icon="play2"
      :title='t("尚无 Model Run 记录")'
      :description='t("导入 Provider 请求/响应并保存时，会生成一次 Model Run，保存原始与标准化 payload、usage、推理配置等。")'
    >
      <BaseButton variant="primary" icon="upload" @click="router.push({ path: '/conversations', query: { import: '1' } })">{{ t("导入第一条记录") }}</BaseButton>
    </EmptyState>

    <EmptyState v-else-if="!runs.length" icon="search" :title='t("没有匹配的运行记录")' :description='t("调整搜索或筛选条件。")'>
      <BaseButton icon="x" @click="search = ''; statusFilter = ''; projectFilter = ''">{{ t("清除筛选") }}</BaseButton>
    </EmptyState>

    <template v-else>
      <div class="fit-region">
        <div class="fit-list panel runs-list">
          <div class="fit-list__body">
            <table class="data-table">
              <thead>
                <tr>
                  <th>{{ t("状态") }}</th>
                  <th>{{ t("模型 / 供应商") }}</th>
                  <th>{{ t("协议") }}</th>
                  <th>{{ t("思考模式") }}</th>
                  <th class="num">{{ t("Tokens") }}</th>
                  <th class="num">{{ t("耗时") }}</th>
                  <th>{{ t("完成原因") }}</th>
                  <th>{{ t("对话") }}</th>
                  <th>{{ t("时间") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="run in orderedRuns" :key="run.id" class="run-row" @click="openRun(run)">
                  <td>
                    <BaseBadge :tone="(RUN_STATUS_TONE[run.status] as any) || 'muted'" dot>{{ RUN_STATUS_LABELS[run.status] || run.status }}</BaseBadge>
                  </td>
                  <td>
                    <div class="run-model">
                      <span class="run-model__icon"><Icon name="cpu" :size="13" /></span>
                      <div class="min0">
                        <div class="run-model__name">{{ run.model_name || t('未登记模型') }}</div>
                        <div class="run-model__sub">{{ run.provider_name || run.provider_id || '—' }} · {{ run.id.slice(0, 16) }}…</div>
                      </div>
                    </div>
                  </td>
                  <td><span class="chip chip--mono" :title="run.protocol || ''">{{ protocolLabel(run.protocol) }}</span></td>
                  <td>
                    <span class="reasoning-mini" :class="{ 'is-unconfigured': !run.reasoning_configuration?.configured }">
                      {{ reasoningLabel(run) }}
                    </span>
                  </td>
                  <td class="num mono">{{ run.total_tokens === null ? '—' : formatNumber(run.total_tokens) }}</td>
                  <td class="num mono">{{ formatDuration(run.latency_ms) }}</td>
                  <td>{{ run.finish_reason || '—' }}</td>
                  <td>
                    <span class="conv-link">{{ run.conversation_title || '—' }}</span>
                  </td>
                  <td class="time-cell">{{ formatDateTime(run.created_at) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <BasePagination :page="page" :total="total" :page-size="pageSize" @update:page="changePage" />
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped lang="scss">
.run-summary {
  display: flex;
  gap: 0;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: var(--surface-1);
  overflow-x: auto;
  margin-bottom: 14px;
}

.summary-cell {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 11px 16px;
  border-right: 1px solid var(--border-subtle);
  min-width: 140px;
  flex: 1;
}

.summary-cell:last-child {
  border-right: none;
}

.summary-cell__value {
  font-size: 18px;
  font-weight: 650;
  letter-spacing: -0.02em;
  font-variant-numeric: tabular-nums;
}

.summary-cell__label {
  color: var(--text-3);
  font-size: 10.5px;
  white-space: nowrap;
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.runs-list .data-table {
  display: flex;
  flex-direction: column;
  min-width: 1040px;
}

.runs-list .data-table thead,
.runs-list .data-table tbody {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.runs-list .data-table thead {
  flex: 0 0 auto;
}

.runs-list .data-table tbody {
  flex: 1 1 auto;
  min-height: 0;
}

.runs-list .data-table thead tr,
.runs-list .data-table tbody tr {
  display: grid;
  grid-template-columns: 84px minmax(140px, 1.6fr) 118px 128px 72px 64px 88px minmax(0, 1fr) 124px;
  align-items: center;
}

.runs-list .data-table thead tr {
  min-height: 34px;
}

.runs-list .data-table tbody tr {
  flex: 1 1 0;
  min-height: 40px;
  max-height: 48px;
}

.runs-list .data-table th,
.runs-list .data-table td {
  display: flex;
  align-items: center;
  min-width: 0;
  overflow: hidden;
}

.runs-list .data-table th {
  position: static;
  padding: 7px 8px;
}

.runs-list .data-table td {
  padding: 4px 8px;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.runs-list .data-table td > * {
  min-width: 0;
}

.runs-list .data-table .num {
  justify-content: flex-end;
}

.runs-list .run-model {
  width: 100%;
}

.runs-list .reasoning-mini {
  max-width: 100%;
}

.runs-list .conv-link {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
}

.run-row {
  cursor: pointer;
}

.run-model {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.run-model__icon {
  width: 26px;
  height: 26px;
  border-radius: 6px;
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  color: var(--accent-strong);
  flex-shrink: 0;
}

.run-model__name {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text-1);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.run-model__sub {
  color: var(--text-4);
  font-size: 10px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  margin-top: 1px;
}

.reasoning-mini {
  display: inline-flex;
  max-width: 200px;
  height: 21px;
  align-items: center;
  padding: 0 7px;
  border-radius: 4px;
  background: var(--purple-soft);
  border: 1px solid var(--purple-border);
  color: var(--purple);
  font-size: 10.5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.reasoning-mini.is-unconfigured {
  background: transparent;
  border-color: var(--border);
  color: var(--text-3);
}

.conv-link {
  display: block;
  max-width: 190px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-2);
}

.time-cell {
  white-space: nowrap;
  color: var(--text-3);
  font-size: 11px;
}

.min0 {
  min-width: 0;
}
</style>
