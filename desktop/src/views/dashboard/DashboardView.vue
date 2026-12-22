<script setup lang="ts">
import { t } from '@/i18n'

import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseCard from '@/components/base/BaseCard.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import TokenUsageChart from '@/components/charts/TokenUsageChart.vue'
import RequestTrendChart from '@/components/charts/RequestTrendChart.vue'
import ModelUsageChart from '@/components/charts/ModelUsageChart.vue'
import { systemService } from '@/services/system.service'
import { apiErrorMessage } from '@/services/http'
import type { DashboardStats } from '@/types/api'
import { useAppStore } from '@/stores/app'
import { formatBytes, formatDateTime, formatNumber, relativeTime } from '@/utils/format'
import {
  PROJECT_STATUS_LABELS,
  PROJECT_STATUS_TONE,
  RUN_STATUS_LABELS,
  RUN_STATUS_TONE,
} from '@/utils/labels'

const router = useRouter()
const app = useAppStore()
const stats = ref<DashboardStats | null>(null)
const loading = ref(false)
const error = ref('')
const loadedAt = ref<string>('')

const service = computed(() => stats.value?.service ?? app.serviceStatus)
const totalTokens = computed(() => stats.value?.total_tokens)
const successRate = computed(() => {
  if (stats.value?.success_rate === null || stats.value?.success_rate === undefined) return '—'
  return `${stats.value.success_rate.toFixed(1)}%`
})

const kpis = computed(() => {
  const s = stats.value
  if (!s) return []
  return [
    {
      label: t('项目总数'),
      value: formatNumber(s.project_count),
      hint: t('{0} 个对话关联', s.conversation_count),
      icon: 'folder',
      tone: 'accent',
      to: '/projects',
    },
    {
      label: t('对话总数'),
      value: formatNumber(s.conversation_count),
      hint: t('{0} 条 Canonical 消息', formatNumber(s.message_count)),
      icon: 'message',
      tone: 'info',
      to: '/conversations',
    },
    {
      label: t('知识节点'),
      value: formatNumber(s.knowledge_count),
      hint: t('来自项目沉淀与 AI 写回'),
      icon: 'book',
      tone: 'purple',
      to: '/knowledge',
    },
    {
      label: t('Model Runs'),
      value: formatNumber(s.run_count),
      hint: t('完成 {0} · 失败 {1}', s.completed_runs, s.failed_runs),
      icon: 'play2',
      tone: 'success',
      to: '/runs',
    },
    {
      label: t('Token 使用量'),
      value: totalTokens.value === null ? '—' : formatNumber(totalTokens.value),
      hint:
        totalTokens.value === null
          ? t('尚无供应商 usage 数据')
          : t('输入 {0} · 输出 {1} · 推理 {2}', formatNumber(s.input_tokens), formatNumber(s.output_tokens), formatNumber(s.reasoning_tokens)),
      icon: 'sparkles',
      tone: 'warning',
      to: '/runs',
    },
    {
      label: t('模型成功率'),
      value: successRate.value,
      hint: t('已登记模型 {0} · 供应商 {1}', s.model_count, s.provider_count),
      icon: 'shield',
      tone: 'success',
      to: '/models',
    },
    {
      label: t('工具调用'),
      value: formatNumber(s.tool_call_count),
      hint: t('保留 call_id 与完整生命周期'),
      icon: 'wrench',
      tone: 'accent',
      to: '/tools',
    },
    {
      label: t('本地存储'),
      value: formatBytes(service.value?.storage_bytes),
      hint: t('数据库 {0} · 附件 {1}', formatBytes(service.value?.database_size_bytes), service.value?.attachment_count ?? 0),
      icon: 'database',
      tone: 'muted',
      to: '/settings?section=database',
    },
  ]
})

async function load(silent = false) {
  if (loading.value) return
  loading.value = true
  if (!silent) error.value = ''
  try {
    stats.value = await systemService.dashboard()
    loadedAt.value = new Date().toISOString()
    app.serviceStatus = stats.value.service
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void load()
})

function goto(to: string) {
  void router.push(to)
}

useLiveRefresh(() => load(true), { enabled: () => !loading.value })
</script>

<template>
  <div class="page">
    <PageHeader
      :title='t("分析")'
      :subtitle='t("所有数字都从本地 SQLite 实时聚合。AIMemory 保存跨模型的完整交互结构，并把项目历史转成可追溯的上下文。")'
    >
      <template #actions>
        <BaseButton icon="refresh" :loading="loading" @click="load()">{{ t("刷新") }}</BaseButton>
        <BaseButton icon="folder" @click="goto('/projects?new=1')">{{ t("新建项目") }}</BaseButton>
        <BaseButton variant="primary" icon="upload" @click="goto('/conversations?import=1')">{{ t("导入对话") }}</BaseButton>
      </template>
    </PageHeader>

    <ErrorBanner v-if="error" :message="error" @retry="load()" />

    <div v-if="loading && !stats" class="panel" style="padding: 28px">
      <div class="loading-line"><span class="spinner" /> {{ t("正在读取数据库统计…") }}</div>
    </div>

    <template v-else-if="stats">
      <section class="kpi-grid">
        <button
          v-for="kpi in kpis"
          :key="kpi.label"
          type="button"
          class="stat-card kpi"
          :class="`kpi--${kpi.tone}`"
          @click="goto(kpi.to)"
        >
          <div class="kpi__top">
            <span class="stat-card__label">{{ kpi.label }}</span>
            <span class="kpi__icon"><Icon :name="kpi.icon" :size="15" /></span>
          </div>
          <div class="stat-card__value">{{ kpi.value }}</div>
          <div class="stat-card__hint">{{ kpi.hint }}</div>
        </button>
      </section>

      <section class="chart-grid">
        <BaseCard :title='t("Token 使用量")' :subtitle='t("近 14 天 · 按供应商返回字段统计")'>
          <TokenUsageChart :daily="stats.daily" />
        </BaseCard>
        <BaseCard :title='t("模型调用趋势")' :subtitle='t("近 14 天 · 运行状态")'>
          <RequestTrendChart :daily="stats.daily" />
        </BaseCard>
        <BaseCard :title='t("模型使用分布")' :subtitle='t("按 Model Run 次数聚合")'>
          <ModelUsageChart :usage="stats.model_usage" />
        </BaseCard>
      </section>

      <section class="recent-grid">
        <BaseCard :title='t("最近项目")' :subtitle='t("按更新时间排序")'>
          <template #actions>
            <BaseButton variant="ghost" size="sm" icon-right="arrow-right" @click="goto('/projects')">{{ t("全部") }}</BaseButton>
          </template>
          <div v-if="stats.recent_projects.length" class="recent-list">
            <button
              v-for="p in stats.recent_projects"
              :key="p.id"
              type="button"
              class="recent-row"
              @click="goto(`/projects/${p.id}`)"
            >
              <span class="recent-row__icon"><Icon name="folder" :size="14" /></span>
              <span class="recent-row__main">
                <span class="recent-row__title">{{ p.name }}</span>
                <span class="recent-row__sub">{{ p.description || t('暂无描述') }}</span>
              </span>
              <BaseBadge :tone="(PROJECT_STATUS_TONE[p.status] as any) || 'muted'">
                {{ PROJECT_STATUS_LABELS[p.status] || p.status }}
              </BaseBadge>
            </button>
          </div>
          <EmptyState v-else icon="folder" :title='t("还没有项目")' :description='t("创建第一个项目，用它关联对话、知识与上下文。")' compact>
            <BaseButton size="sm" variant="primary" icon="plus" @click="goto('/projects?new=1')">{{ t("新建项目") }}</BaseButton>
          </EmptyState>
        </BaseCard>

        <BaseCard :title='t("最近对话")' :subtitle='t("完整 Canonical 消息结构")'>
          <template #actions>
            <BaseButton variant="ghost" size="sm" icon-right="arrow-right" @click="goto('/conversations')">{{ t("全部") }}</BaseButton>
          </template>
          <div v-if="stats.recent_conversations.length" class="recent-list">
            <button
              v-for="c in stats.recent_conversations"
              :key="c.id"
              type="button"
              class="recent-row"
              @click="goto(`/conversations/${c.id}`)"
            >
              <span class="recent-row__icon"><Icon name="message" :size="14" /></span>
              <span class="recent-row__main">
                <span class="recent-row__title">{{ c.title }}</span>
                <span class="recent-row__sub">
                  {{ c.source_protocol || t('导入对话') }} · {{ c.message_count ?? 0 }} {{ t("条消息") }} </span>
              </span>
              <span class="recent-row__time">{{ relativeTime(c.updated_at) }}</span>
            </button>
          </div>
          <EmptyState v-else icon="message" :title='t("尚无对话")' :description='t("导入 OpenAI、Anthropic、DeepSeek 的原始请求/响应，系统会自动标准化。")' compact>
            <BaseButton size="sm" variant="primary" icon="upload" @click="goto('/conversations?import=1')">{{ t("导入对话") }}</BaseButton>
          </EmptyState>
        </BaseCard>

        <BaseCard :title='t("最近模型调用")' :subtitle='t("Model Run · 原始与标准化并存")'>
          <template #actions>
            <BaseButton variant="ghost" size="sm" icon-right="arrow-right" @click="goto('/runs')">{{ t("全部") }}</BaseButton>
          </template>
          <div v-if="stats.recent_runs.length" class="recent-list">
            <button
              v-for="r in stats.recent_runs"
              :key="r.id"
              type="button"
              class="recent-row"
              @click="goto(`/runs/${r.id}`)"
            >
              <span class="recent-row__icon recent-row__icon--run"><Icon name="play2" :size="14" /></span>
              <span class="recent-row__main">
                <span class="recent-row__title">
                  {{ r.model_name || t('未登记模型') }}
                  <span class="recent-row__provider">{{ r.provider_name || r.protocol || '—' }}</span>
                </span>
                <span class="recent-row__sub">
                  {{ r.protocol || '—' }} · {{ r.total_tokens !== null ? `${formatNumber(r.total_tokens)} tokens` : t('无 usage 数据') }}
                </span>
              </span>
              <BaseBadge :tone="(RUN_STATUS_TONE[r.status] as any) || 'muted'">{{ RUN_STATUS_LABELS[r.status] || r.status }}</BaseBadge>
            </button>
          </div>
          <EmptyState v-else icon="play" :title='t("尚无 Model Run")' :description='t("导入对话时会同时保存原始请求、响应及流式事件。")' compact />
        </BaseCard>
      </section>

      <section v-if="service" class="runtime panel">
        <div class="runtime__head">
          <div>
            <div class="eyebrow">{{ t("Runtime") }}</div>
            <h2>{{ t("本地运行环境") }}</h2>
          </div>
          <div class="row">
            <span class="status-dot"><span class="dot dot--success" /> {{ t("Core Service 运行中") }}</span>
            <span class="status-dot"><span class="dot" :class="service.bind_loopback_only ? 'dot--success' : 'dot--warning'" /> {{ service.bind_loopback_only ? t('仅本机监听') : t('监听 {0}', service.host) }}</span>
          </div>
        </div>
        <div class="runtime__grid">
          <div class="runtime__item">
            <span class="kv__label">{{ t("Version") }}</span>
            <span class="runtime__value">{{ t("AIMemory v") }}{{ service.version }}</span>
          </div>
          <div class="runtime__item">
            <span class="kv__label">{{ t("Database") }}</span>
            <span class="runtime__value">{{ t("SQLite · schema v") }}{{ service.schema_version }}</span>
          </div>
          <div class="runtime__item">
            <span class="kv__label">{{ t("API Endpoint") }}</span>
            <span class="runtime__value mono">{{ service.api_base_url || `:${service.port}` }}</span>
          </div>
          <div class="runtime__item">
            <span class="kv__label">{{ t("MCP Endpoint") }}</span>
            <span class="runtime__value mono">{{ service.mcp_url || '—' }}</span>
          </div>
          <div class="runtime__item">
            <span class="kv__label">{{ t("Uptime") }}</span>
            <span class="runtime__value">{{ formatDateTime(service.started_at, { seconds: true }) }}</span>
          </div>
          <div class="runtime__item">
            <span class="kv__label">{{ t("OpenAPI 3.1") }}</span>
            <span class="runtime__value">{{ service.openapi_available ? t('已提供 /openapi.json') : t('不可用') }}</span>
          </div>
        </div>
        <div class="runtime__path">
          <Icon name="database" :size="13" />
          <span class="mono truncate" :title="service.data_dir">{{ service.data_dir }}</span>
        </div>
      </section>

      <div class="loaded-note">{{ t("数据更新于") }} {{ formatDateTime(loadedAt) }} {{ t("· 点击右上角刷新可重新聚合") }}</div>
    </template>
  </div>
</template>

<style scoped lang="scss">
.kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 14px;
}

@media (max-width: 1180px) {
  .kpi-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

.kpi {
  display: flex;
  flex-direction: column;
  gap: 0;
  text-align: left;
  cursor: pointer;
  transition: border-color 120ms ease, background 120ms ease, transform 120ms ease;
}

.kpi:hover {
  border-color: var(--border-strong);
  background: var(--surface-2);
  transform: translateY(-1px);
}

.kpi__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.kpi__icon {
  width: 23px;
  height: 23px;
  border-radius: 5px;
  display: grid;
  place-items: center;
  border: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--text-3);
}

.kpi--accent .kpi__icon { color: var(--accent-strong); background: var(--accent-soft); border-color: var(--accent-border); }
.kpi--info .kpi__icon { color: var(--info); background: var(--info-soft); border-color: var(--info-border); }
.kpi--purple .kpi__icon { color: var(--purple); background: var(--purple-soft); border-color: var(--purple-border); }
.kpi--success .kpi__icon { color: var(--success); background: var(--success-soft); border-color: var(--success-border); }
.kpi--warning .kpi__icon { color: var(--warning); background: var(--warning-soft); border-color: var(--warning-border); }

.kpi .stat-card__hint {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: normal;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  min-height: 15px;
}

.chart-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
  gap: 12px;
  margin-bottom: 14px;
}

.recent-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(250px, 1fr));
  gap: 12px;
  margin-bottom: 14px;
}

.recent-list {
  margin: -6px -4px;
}

.recent-row {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 7px 6px;
  border-radius: 6px;
  text-align: left;
  color: var(--text-2);
  transition: background 110ms ease;
}

.recent-row:hover {
  background: var(--surface-2);
}

.recent-row__icon {
  width: 26px;
  height: 26px;
  border-radius: 5px;
  display: grid;
  place-items: center;
  background: var(--surface-2);
  border: 1px solid var(--border-subtle);
  color: var(--text-3);
  flex-shrink: 0;
}

.recent-row__icon--run {
  color: var(--accent-strong);
  background: var(--accent-soft);
  border-color: var(--accent-border);
}

.recent-row__main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.recent-row__title {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--text-1);
  font-size: 12.5px;
  font-weight: 550;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.recent-row__provider {
  color: var(--text-4);
  font-size: 10.5px;
  font-weight: 450;
}

.recent-row__sub {
  color: var(--text-3);
  font-size: 11px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.recent-row__time {
  color: var(--text-4);
  font-size: 10.5px;
  white-space: nowrap;
  flex-shrink: 0;
}

.runtime {
  padding: 14px 16px;
  margin-bottom: 12px;
}

.runtime__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.runtime__head h2 {
  font-size: 14px;
  font-weight: 650;
  margin-top: 3px;
}

.runtime__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
  gap: 2px 18px;
}

.runtime__item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 0;
  border-bottom: 1px dashed var(--border-subtle);
}

.runtime__value {
  color: var(--text-1);
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.runtime__path {
  display: flex;
  align-items: center;
  gap: 7px;
  color: var(--text-3);
  font-size: 11px;
  margin-top: 11px;
  padding: 7px 9px;
  border-radius: 5px;
  background: var(--surface-inset);
  border: 1px solid var(--border-subtle);
}

.loaded-note {
  color: var(--text-4);
  font-size: 10.5px;
  text-align: right;
  padding: 2px 2px 8px;
}
</style>
