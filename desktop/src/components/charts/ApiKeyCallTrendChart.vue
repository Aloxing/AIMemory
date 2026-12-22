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
const hasData = computed(() => props.series.some((point) => point.runs > 0))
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
      data: [t('完成'), t('失败'), t('处理中')],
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
      minInterval: 1,
      splitLine: { lineStyle: { color: p.grid, type: 'dashed' } },
      axisLabel: { color: p.text3, fontSize: 10 },
    },
    series: [
      {
        name: t('完成'),
        type: 'bar',
        stack: 'calls',
        barMaxWidth: 22,
        itemStyle: { color: p.success },
        data: props.series.map((point) => point.completed),
      },
      {
        name: t('失败'),
        type: 'bar',
        stack: 'calls',
        barMaxWidth: 22,
        itemStyle: { color: p.danger },
        data: props.series.map((point) => point.failed),
      },
      {
        name: t('处理中'),
        type: 'bar',
        stack: 'calls',
        barMaxWidth: 22,
        itemStyle: { color: p.warning },
        data: props.series.map((point) => point.pending),
      },
    ],
  }
})
</script>

<template>
  <BaseChart v-if="hasData" :option="option" height="230px" :aria-label='t("API Key 调用次数趋势")' />
  <EmptyState v-else icon="bar-chart" :title='t("暂无调用记录")' :description='t("当前时间区间内没有模型调用。")' compact />
</template>
