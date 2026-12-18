<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseSelect from '@/components/base/BaseSelect.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import Icon from '@/components/base/Icon.vue'
import MemoryActivityChart from '@/components/charts/MemoryActivityChart.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import { systemService } from '@/services/system.service'
import { projectService } from '@/services/project.service'
import { knowledgeService } from '@/services/knowledge.service'
import { conversationService } from '@/services/conversation.service'
import { apiErrorMessage } from '@/services/http'
import type { DashboardStats } from '@/types/api'
import type { Project } from '@/types/project'
import type { KnowledgeNode } from '@/types/knowledge'
import { KNOWLEDGE_CATEGORIES, KNOWLEDGE_STATUSES } from '@/types/knowledge'
import type { Conversation } from '@/types/canonical'
import type { MemoryInboxItem, MemoryKind } from '@/types/memory'
import { formatDateTime } from '@/utils/format'

type TableFilter = MemoryKind | 'all'
type ChipTone = 'positive' | 'neutral'

interface KpiCard {
  key: string
  label: string
  value: string
  hint: string
  hintTone: 'positive' | 'muted'
  chip: string
  chipIcon: string
  chipTone: ChipTone
  to: string
}

const LIMIT = 200
const router = useRouter()

const loading = ref(false)
const error = ref('')
const stats = ref<DashboardStats | null>(null)
const projects = ref<Project[]>([])
const knowledge = ref<KnowledgeNode[]>([])
const conversations = ref<Conversation[]>([])
const range = ref('14')
const tableFilter = ref<TableFilter>('all')

const rangeOptions = [
  { value: '7', label: '近 7 天' },
  { value: '14', label: '近 14 天' },
  { value: '30', label: '近 30 天' },
]

const projectMap = computed(() => new Map(projects.value.map((project) => [project.id, project])))

const memoryItems = computed<MemoryInboxItem[]>(() => {
  const knowledgeItems = knowledge.value.map((node) => ({
    key: `knowledge:${node.id}`,
    kind: 'knowledge' as const,
    id: node.id,
    title: node.title,
    projectId: node.project_id,
    projectName: node.project_name || (node.project_id ? projectMap.value.get(node.project_id)?.name : '') || node.project_id || '未归属项目',
    updatedAt: node.updated_at,
    category: node.category,
    status: node.status,
    version: node.version,
    sourceConversationId: node.source_conversation_id,
    messageCount: null,
    sourceModel: null,
    sourceProtocol: null,
    actor: null,
    tags: node.tags || [],
    content: node.content || '',
    node,
  }))

  const conversationItems = conversations.value.map((conversation) => ({
    key: `conversation:${conversation.id}`,
    kind: 'conversation' as const,
    id: conversation.id,
    title: conversation.title,
    projectId: conversation.project_id,
    projectName: conversation.project_name || (conversation.project_id ? projectMap.value.get(conversation.project_id)?.name : '') || conversation.project_id || '未归属项目',
    updatedAt: conversation.updated_at,
    category: '',
    status: conversation.status || 'active',
    version: null,
    sourceConversationId: null,
    messageCount: conversation.message_count ?? null,
    sourceModel: conversation.source_model,
    sourceProtocol: conversation.source_protocol,
    actor: conversation.metadata?.actor || null,
    tags: conversation.tags || [],
    content: '',
    conversation,
  }))

  return [...knowledgeItems, ...conversationItems].sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt))
})

const counts = computed(() => ({
  all: memoryItems.value.length,
  knowledge: memoryItems.value.filter((item) => item.kind === 'knowledge').length,
  conversation: memoryItems.value.filter((item) => item.kind === 'conversation').length,
}))

const tableItems = computed(() => {
  const list = tableFilter.value === 'all' ? memoryItems.value : memoryItems.value.filter((item) => item.kind === tableFilter.value)
  return list.slice(0, 8)
})

const activeProjectCount = computed(() => projects.value.filter((project) => project.status === 'active').length)

function createdWithinDays(value: string, days: number): boolean {
  const time = Date.parse(value)
  if (Number.isNaN(time)) return false
  return time >= Date.now() - days * 24 * 60 * 60 * 1000
}

const weeklyKnowledge = computed(() => knowledge.value.filter((node) => createdWithinDays(node.created_at, 7)).length)
const weeklyConversations = computed(() => conversations.value.filter((conversation) => createdWithinDays(conversation.created_at, 7)).length)

function formatCount(value: number): string {
  return value.toLocaleString('zh-CN')
}

const kpiCards = computed<KpiCard[]>(() => {
  const s = stats.value
  if (!s) return []
  const successRate = s.success_rate
  const runHint = s.run_count === 0
    ? '尚未记录模型运行'
    : `${formatCount(s.completed_runs)} 完成 · ${formatCount(s.failed_runs)} 失败`
  const runChip = s.run_count === 0
    ? '—'
    : successRate !== null && successRate !== undefined
      ? `${Math.round(successRate)}%`
      : formatCount(s.run_count)

  return [
    {
      key: 'projects',
      label: '项目',
      value: formatCount(s.project_count),
      hint: `${formatCount(activeProjectCount.value)} 个进行中`,
      hintTone: activeProjectCount.value > 0 ? 'positive' : 'muted',
      chip: '本机',
      chipIcon: 'shield',
      chipTone: 'neutral',
      to: '/projects',
    },
    {
      key: 'knowledge',
      label: '知识',
      value: formatCount(s.knowledge_count),
      hint: `近 7 天新增 ${formatCount(weeklyKnowledge.value)} 条`,
      hintTone: weeklyKnowledge.value > 0 ? 'positive' : 'muted',
      chip: `+${formatCount(weeklyKnowledge.value)}`,
      chipIcon: weeklyKnowledge.value > 0 ? 'trend-up' : 'minus',
      chipTone: weeklyKnowledge.value > 0 ? 'positive' : 'neutral',
      to: '/knowledge',
    },
    {
      key: 'conversations',
      label: '对话',
      value: formatCount(s.conversation_count),
      hint: `${formatCount(s.message_count)} 条消息`,
      hintTone: weeklyConversations.value > 0 ? 'positive' : 'muted',
      chip: `+${formatCount(weeklyConversations.value)}`,
      chipIcon: weeklyConversations.value > 0 ? 'trend-up' : 'minus',
      chipTone: weeklyConversations.value > 0 ? 'positive' : 'neutral',
      to: '/conversations',
    },
    {
      key: 'runs',
      label: '模型运行',
      value: formatCount(s.run_count),
      hint: runHint,
      hintTone: s.run_count > 0 && (successRate ?? 0) >= 0.8 ? 'positive' : 'muted',
      chip: runChip,
      chipIcon: s.run_count > 0 ? 'play2' : 'minus',
      chipTone: s.run_count > 0 && (successRate ?? 0) >= 0.8 ? 'positive' : 'neutral',
      to: '/runs',
    },
  ]
})

const chartDays = computed(() => Number(range.value) || 14)
const rangeLabel = computed(() => rangeOptions.find((option) => option.value === range.value)?.label || '近 14 天')

function dateKey(date: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

const chartPoints = computed(() => {
  const today = new Date()
  today.setHours(0, 0, 0, 0)
  const points = new Map<string, { date: string; knowledge: number; conversation: number }>()
  const ordered: { date: string; knowledge: number; conversation: number; key: string }[] = []
  for (let i = chartDays.value - 1; i >= 0; i -= 1) {
    const day = new Date(today)
    day.setDate(today.getDate() - i)
    const key = dateKey(day)
    const point = {
      key,
      date: `${String(day.getMonth() + 1).padStart(2, '0')}-${String(day.getDate()).padStart(2, '0')}`,
      knowledge: 0,
      conversation: 0,
    }
    points.set(key, point)
    ordered.push(point)
  }
  for (const node of knowledge.value) {
    const createdAt = new Date(node.created_at)
    if (Number.isNaN(createdAt.getTime())) continue
    const point = points.get(dateKey(createdAt))
    if (point) point.knowledge += 1
  }
  for (const conversation of conversations.value) {
    const createdAt = new Date(conversation.created_at)
    if (Number.isNaN(createdAt.getTime())) continue
    const point = points.get(dateKey(createdAt))
    if (point) point.conversation += 1
  }
  return ordered
})

function kindLabel(item: MemoryInboxItem): string {
  return item.kind === 'knowledge'
    ? `知识 · ${KNOWLEDGE_CATEGORIES[item.category] || item.category || '未分类'}`
    : '对话'
}

function statusLabel(item: MemoryInboxItem): string {
  if (item.kind === 'knowledge') return KNOWLEDGE_STATUSES[item.status] || item.status
  return item.status === 'active' ? '活跃' : item.status === 'archived' ? '已归档' : item.status
}

function statusTone(item: MemoryInboxItem): 'positive' | 'warning' | 'muted' {
  if (item.kind === 'knowledge') {
    if (item.status === 'active') return 'positive'
    if (item.status === 'pending' || item.status === 'conflict') return 'warning'
    return 'muted'
  }
  return item.status === 'active' ? 'positive' : 'muted'
}

function openMemory(item: MemoryInboxItem) {
  if (item.kind === 'knowledge') {
    void router.push({ path: '/knowledge', query: { open: item.id } })
  } else {
    void router.push(`/conversations/${item.id}`)
  }
}

function go(path: string) {
  void router.push(path)
}

async function load(showSpinner = true) {
  if (loading.value) return
  if (showSpinner) loading.value = true
  error.value = ''
  try {
    const [dashboard, projectResult, knowledgeResult, conversationResult] = await Promise.all([
      systemService.dashboard(),
      projectService.list(),
      knowledgeService.list({ limit: LIMIT }),
      conversationService.list({ limit: LIMIT }),
    ])
    stats.value = dashboard
    projects.value = projectResult.items
    knowledge.value = knowledgeResult.items
    conversations.value = conversationResult.items
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void load()
})

useLiveRefresh(() => load(true), { enabled: () => !loading.value })
</script>

<template>
  <div class="page overview-page">
    <PageHeader title="总览" subtitle="本机项目、知识与对话的实时状态。">
      <template #actions>
        <BaseButton icon="inbox" @click="go('/inbox')">打开收件箱</BaseButton>
        <BaseButton icon="refresh" :loading="loading" @click="load()">刷新</BaseButton>
      </template>
    </PageHeader>

    <ErrorBanner v-if="error" :message="error" @retry="load()" />

    <div v-if="loading && !stats" class="overview-loading">
      <span class="spinner" />
      <span>正在读取本机记忆…</span>
    </div>

    <template v-else-if="stats">
      <div class="overview-kpis">
        <router-link v-for="card in kpiCards" :key="card.key" :to="card.to" class="kpi-card">
          <div class="kpi-card__top">
            <span class="kpi-card__label">{{ card.label }}</span>
            <span class="kpi-chip" :class="`kpi-chip--${card.chipTone}`">
              <Icon :name="card.chipIcon" :size="11" />
              {{ card.chip }}
            </span>
          </div>
          <div class="kpi-card__value">{{ card.value }}</div>
          <div class="kpi-card__hint" :class="`kpi-card__hint--${card.hintTone}`">
            <span>{{ card.hint }}</span>
            <Icon name="arrow-right" :size="13" class="kpi-card__arrow" />
          </div>
        </router-link>
      </div>

      <section class="panel overview-chart">
        <header class="overview-card-head">
          <div>
            <h2>记忆增长</h2>
            <p>{{ rangeLabel }}新增的知识与对话</p>
          </div>
          <div class="overview-range">
            <BaseSelect
              v-model="range"
              :options="rangeOptions"
              size="sm"
              aria-label="选择统计时间范围"
            />
          </div>
        </header>
        <MemoryActivityChart :points="chartPoints" :days="chartDays" />
      </section>

      <section class="panel overview-table">
        <header class="overview-card-head overview-table__head">
          <div>
            <h2>最近记忆</h2>
            <p>项目知识与对话按更新时间排列，共 {{ counts.all }} 条。</p>
          </div>
          <div class="overview-table__tools">
            <div class="overview-tabs" role="tablist" aria-label="按类型筛选最近记忆">
              <button
                type="button"
                class="overview-tab"
                :class="{ 'is-active': tableFilter === 'all' }"
                role="tab"
                :aria-selected="tableFilter === 'all'"
                @click="tableFilter = 'all'"
              >
                全部 <span>{{ counts.all }}</span>
              </button>
              <button
                type="button"
                class="overview-tab"
                :class="{ 'is-active': tableFilter === 'knowledge' }"
                role="tab"
                :aria-selected="tableFilter === 'knowledge'"
                @click="tableFilter = 'knowledge'"
              >
                知识 <span>{{ counts.knowledge }}</span>
              </button>
              <button
                type="button"
                class="overview-tab"
                :class="{ 'is-active': tableFilter === 'conversation' }"
                role="tab"
                :aria-selected="tableFilter === 'conversation'"
                @click="tableFilter = 'conversation'"
              >
                对话 <span>{{ counts.conversation }}</span>
              </button>
            </div>
            <button type="button" class="overview-inbox-link" @click="go('/inbox')">
              在收件箱中查看
              <Icon name="arrow-right" :size="13" />
            </button>
          </div>
        </header>

        <div v-if="tableItems.length" class="overview-table__scroll">
          <table class="memory-table">
            <thead>
              <tr>
                <th class="memory-table__title-col">记忆</th>
                <th>类型</th>
                <th>项目</th>
                <th>状态</th>
                <th>更新时间</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in tableItems" :key="item.key">
                <td class="memory-table__title-col">
                  <button type="button" class="memory-title" @click="openMemory(item)">
                    <span class="memory-title__icon">
                      <Icon :name="item.kind === 'knowledge' ? 'book' : 'message'" :size="14" />
                    </span>
                    <span class="memory-title__text">{{ item.title }}</span>
                  </button>
                </td>
                <td>
                  <span class="kind-pill">
                    <span class="kind-pill__dot" />
                    {{ kindLabel(item) }}
                  </span>
                </td>
                <td class="memory-project">{{ item.projectName }}</td>
                <td>
                  <span class="status-pill" :class="`status-pill--${statusTone(item)}`">
                    <span class="status-pill__dot" />
                    {{ statusLabel(item) }}
                  </span>
                </td>
                <td class="memory-date">{{ formatDateTime(item.updatedAt) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else class="overview-table__empty">
          <Icon name="inbox" :size="20" />
          <span>当前筛选下还没有记忆。</span>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped lang="scss">
.overview-page {
  padding-bottom: 28px;
}

.overview-loading {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  min-height: 320px;
  color: var(--text-3);
  font-size: 12.5px;
}

.overview-kpis {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 16px;
}

.kpi-card {
  display: flex;
  flex-direction: column;
  min-height: 142px;
  padding: 15px 17px 14px;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: var(--surface-1);
  color: var(--text-1);
  text-decoration: none;
  transition: background 130ms ease, border-color 130ms ease;
}

.kpi-card:hover {
  border-color: var(--border-strong);
  background: var(--surface-2);
}

.kpi-card__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.kpi-card__label {
  color: var(--text-3);
  font-size: 12.5px;
  font-weight: 550;
}

.kpi-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 22px;
  padding: 0 7px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--surface-2);
  color: var(--text-3);
  font-size: 10.5px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.kpi-chip--positive {
  border-color: var(--accent-border);
  background: var(--accent-soft);
  color: var(--accent-strong);
}

.kpi-card__value {
  margin: 15px 0 8px;
  color: var(--text-1);
  font-size: 31px;
  font-weight: 650;
  letter-spacing: -0.035em;
  line-height: 1.08;
  font-variant-numeric: tabular-nums;
}

.kpi-card__hint {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: auto;
  color: var(--text-3);
  font-size: 12px;
  line-height: 1.4;
}

.kpi-card__hint--positive {
  color: var(--accent-strong);
}

.kpi-card__arrow {
  flex-shrink: 0;
  color: var(--text-4);
}

.kpi-card__hint--positive .kpi-card__arrow {
  color: inherit;
}

.overview-chart {
  margin-bottom: 16px;
  padding: 17px 20px 14px;
}

.overview-range {
  width: 132px;
  flex: 0 0 auto;
}

.overview-card-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 8px;
}

.overview-card-head h2 {
  margin: 0;
  color: var(--text-1);
  font-size: 15px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.overview-card-head p {
  margin: 4px 0 0;
  color: var(--text-3);
  font-size: 12px;
  line-height: 1.45;
}

.overview-table {
  overflow: hidden;
}

.overview-table__head {
  align-items: center;
  padding: 17px 20px 14px;
  margin-bottom: 0;
}

.overview-table__tools {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 10px;
}

.overview-tabs {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 3px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--surface-inset);
}

.overview-tab {
  height: 27px;
  padding: 0 10px;
  border-radius: 6px;
  color: var(--text-3);
  font-size: 11.5px;
  white-space: nowrap;
  transition: background 110ms ease, color 110ms ease;
}

.overview-tab span {
  margin-left: 3px;
  color: var(--text-4);
  font-variant-numeric: tabular-nums;
}

.overview-tab:hover {
  color: var(--text-1);
}

.overview-tab.is-active {
  background: var(--surface-3);
  color: var(--text-1);
  font-weight: 600;
}

.overview-tab.is-active span {
  color: var(--accent-strong);
}

.overview-inbox-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 30px;
  padding: 0 4px;
  color: var(--accent-strong);
  font-size: 11.5px;
  white-space: nowrap;
}

.overview-inbox-link:hover {
  color: var(--text-1);
}

.overview-table__scroll {
  overflow-x: auto;
}

.memory-table {
  width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
  font-size: 12px;
}

.memory-table th {
  padding: 9px 20px;
  border-top: 1px solid var(--border-subtle);
  border-bottom: 1px solid var(--border);
  color: var(--text-4);
  font-size: 10.5px;
  font-weight: 550;
  letter-spacing: 0.02em;
  text-align: left;
  white-space: nowrap;
}

.memory-table th:nth-child(2) {
  width: 15%;
}

.memory-table th:nth-child(3) {
  width: 20%;
}

.memory-table th:nth-child(4) {
  width: 12%;
}

.memory-table th:nth-child(5) {
  width: 14%;
}

.memory-table td {
  padding: 10px 20px;
  border-bottom: 1px solid var(--border-subtle);
  color: var(--text-2);
  vertical-align: middle;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.memory-table tbody tr:last-child td {
  border-bottom: 0;
}

.memory-table tbody tr:hover {
  background: var(--surface-hover);
}

.memory-table__title-col {
  width: 39%;
}

.memory-title {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  min-width: 0;
  padding: 0;
  color: var(--text-1);
  font-size: 12px;
  font-weight: 550;
  text-align: left;
}

.memory-title:hover .memory-title__text {
  color: var(--accent-strong);
}

.memory-title__icon {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  flex-shrink: 0;
  border-radius: 7px;
  background: var(--surface-2);
  color: var(--text-3);
}

.memory-title__text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: color 110ms ease;
}

.kind-pill,
.status-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  height: 22px;
  padding: 0 8px;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--surface-2);
  color: var(--text-3);
  font-size: 10.5px;
  white-space: nowrap;
}

.kind-pill__dot,
.status-pill__dot {
  width: 5px;
  height: 5px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--text-4);
}

.kind-pill__dot {
  background: var(--accent);
}

.status-pill--positive {
  border-color: var(--accent-border);
  background: var(--accent-soft);
  color: var(--accent-strong);
}

.status-pill--positive .status-pill__dot {
  background: var(--accent);
}

.status-pill--warning {
  border-color: var(--warning-border);
  background: var(--warning-soft);
  color: var(--warning);
}

.status-pill--warning .status-pill__dot {
  background: var(--warning);
}

.status-pill--muted {
  color: var(--text-3);
}

.memory-project,
.memory-date {
  color: var(--text-3);
  font-size: 11.5px;
}

.memory-date {
  font-variant-numeric: tabular-nums;
}

.overview-table__empty {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 34px 20px 38px;
  border-top: 1px solid var(--border-subtle);
  color: var(--text-3);
  font-size: 12px;
}

@media (max-width: 1240px) {
  .overview-kpis {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .overview-table__head {
    align-items: flex-start;
    flex-direction: column;
  }

  .overview-table__tools {
    justify-content: flex-start;
  }
}

@media (max-width: 900px) {
  .memory-table th:nth-child(2),
  .memory-table td:nth-child(2),
  .memory-table th:nth-child(3),
  .memory-table td:nth-child(3) {
    display: none;
  }

  .memory-table__title-col {
    width: auto;
  }

  .memory-table th:nth-child(4) {
    width: 18%;
  }
}
</style>
