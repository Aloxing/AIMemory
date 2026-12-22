<script setup lang="ts">
import { t } from '@/i18n'

import { computed } from 'vue'
import BaseChart from './BaseChart.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import { useChartTheme } from '@/composables/useChartTheme'
import type { DailyStat } from '@/types/api'

const props = defineProps<{ daily: DailyStat[] }>()
const { palette } = useChartTheme()

const hasData = computed(() => props.daily.some((d) => d.has_token_data || d.total_tokens > 0))
const labels = computed(() => props.daily.map((d) => d.date.slice(5)))

const option = computed(() => {
  const p = palette.value
  const tooltip = {
    trigger: 'axis',
    axisPointer: { type: 'shadow', shadowStyle: { color: p.accentSoft } },
    backgroundColor: p.surface,
    borderColor: p.border,
    borderWidth: 1,
    textStyle: { color: p.text2, fontSize: 11.5 },
    extraCssText: 'border-radius:7px;box-shadow:0 12px 32px rgba(0,0,0,.35);',
  }
  return {
    animationDuration: 380,
    grid: { left: 8, right: 10, top: 30, bottom: 4, containLabel: true },
    legend: {
      top: 0,
      right: 0,
      itemWidth: 8,
      itemHeight: 8,
      icon: 'roundRect',
      textStyle: { color: p.text3, fontSize: 11 },
      data: [t('输入'), t('输出'), t('推理'), t('缓存命中')],
    },
    tooltip,
    xAxis: {
      type: 'category',
      data: labels.value,
      axisLine: { lineStyle: { color: p.border } },
      axisTick: { show: false },
      axisLabel: { color: p.text3, fontSize: 10.5, interval: 1 },
    },
    yAxis: {
      type: 'value',
      splitLine: { lineStyle: { color: p.grid, type: 'dashed' } },
      axisLabel: { color: p.text3, fontSize: 10, formatter: (v: number) => (v >= 1000 ? `${v / 1000}k` : String(v)) },
    },
    series: [
      {
        name: t('输入'),
        type: 'bar',
        barMaxWidth: 9,
        itemStyle: { color: p.accent, borderRadius: [2, 2, 0, 0] },
        data: props.daily.map((d) => d.input_tokens),
      },
      {
        name: t('输出'),
        type: 'bar',
        barMaxWidth: 9,
        itemStyle: { color: p.success, borderRadius: [2, 2, 0, 0] },
        data: props.daily.map((d) => d.output_tokens),
      },
      {
        name: t('推理'),
        type: 'bar',
        barMaxWidth: 9,
        itemStyle: { color: p.purple, borderRadius: [2, 2, 0, 0] },
        data: props.daily.map((d) => d.reasoning_tokens),
      },
      {
        name: t('缓存命中'),
        type: 'bar',
        barMaxWidth: 9,
        itemStyle: { color: p.warning, borderRadius: [2, 2, 0, 0], opacity: 0.85 },
        data: props.daily.map((d) => d.cached_tokens),
      },
    ],
  }
})
</script>

<template>
  <div v-if="hasData" class="chart-shell">
    <BaseChart :option="option" height="236px" :aria-label='t("Token 使用量按天统计")' />
    <div class="chart-note">{{ t("口径来自供应商返回字段；不同协议的 input/output/reasoning 定义可能不同，图表不做加总推断。") }}</div>
  </div>
  <EmptyState v-else icon="dashboard" :title='t("暂无 Token 数据")' :description='t("导入包含 usage 的 Provider 响应后，这里会展示真实的 Token 统计。")' compact />
</template>

<style scoped>
.chart-shell {
  min-width: 0;
}

.chart-note {
  margin-top: 3px;
  color: var(--text-4);
  font-size: 10.5px;
  line-height: 1.5;
}
</style>
