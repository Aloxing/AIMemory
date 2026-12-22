<script setup lang="ts">
import { t } from '@/i18n'

import { computed } from 'vue'
import BaseChart from './BaseChart.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import { useChartTheme } from '@/composables/useChartTheme'
import type { APIKeyUsagePoint } from '@/types/api'
import { usageBucketLabel, type UsageBucket } from '@/utils/usage'

const props = defineProps<{ series: APIKeyUsagePoint[]; bucket: UsageBucket }>()
const { palette } = useChartTheme()
const hasData = computed(() => props.series.some((point) => point.total_tokens > 0 ||
  point.input_tokens > 0 || point.output_tokens > 0 || point.reasoning_tokens > 0 || point.cached_tokens > 0))
const labels = computed(() => props.series.map((point) => usageBucketLabel(point.bucket, props.bucket)))

const option = computed(() => {
  const p = palette.value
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
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: p.accentSoft } },
      backgroundColor: p.surface,
      borderColor: p.border,
      borderWidth: 1,
      textStyle: { color: p.text2, fontSize: 11.5 },
      extraCssText: 'border-radius:7px;box-shadow:0 12px 32px rgba(0,0,0,.35);',
    },
    xAxis: {
      type: 'category',
      data: labels.value,
      axisLine: { lineStyle: { color: p.border } },
      axisTick: { show: false },
      axisLabel: { color: p.text3, fontSize: 10.5, hideOverlap: true },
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
        barMaxWidth: 6,
        itemStyle: { color: p.accent, borderRadius: [2, 2, 0, 0] },
        data: props.series.map((point) => point.input_tokens),
      },
      {
        name: t('输出'),
        type: 'bar',
        barMaxWidth: 6,
        itemStyle: { color: p.success, borderRadius: [2, 2, 0, 0] },
        data: props.series.map((point) => point.output_tokens),
      },
      {
        name: t('推理'),
        type: 'bar',
        barMaxWidth: 6,
        itemStyle: { color: p.purple, borderRadius: [2, 2, 0, 0] },
        data: props.series.map((point) => point.reasoning_tokens),
      },
      {
        name: t('缓存命中'),
        type: 'bar',
        barMaxWidth: 6,
        itemStyle: { color: p.warning, borderRadius: [2, 2, 0, 0], opacity: 0.85 },
        data: props.series.map((point) => point.cached_tokens),
      },
    ],
  }
})
</script>

<template>
  <div v-if="hasData" class="chart-shell">
    <BaseChart :option="option" height="230px" :aria-label='t("API Key Token 用量趋势")' />
    <div class="chart-note">{{ t("口径来自供应商返回字段；不同协议的 input/output/reasoning 定义可能不同。") }}</div>
  </div>
  <EmptyState v-else icon="dashboard" :title='t("暂无 Token 数据")' :description='t("当前时间区间内没有可用的 Token 用量。")' compact />
</template>

<style scoped>
.chart-shell {
  min-width: 0;
}

.chart-note {
  margin-top: 3px;
  color: var(--text-4);
  font-size: 10.5px;
}
</style>
