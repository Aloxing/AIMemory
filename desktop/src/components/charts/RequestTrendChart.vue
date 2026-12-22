<script setup lang="ts">
import { t } from '@/i18n'

import { computed } from 'vue'
import BaseChart from './BaseChart.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import { useChartTheme } from '@/composables/useChartTheme'
import type { DailyStat } from '@/types/api'

const props = defineProps<{ daily: DailyStat[] }>()
const { palette } = useChartTheme()
const hasData = computed(() => props.daily.some((d) => d.runs > 0))

const option = computed(() => {
  const p = palette.value
  return {
    animationDuration: 380,
    grid: { left: 8, right: 10, top: 30, bottom: 4, containLabel: true },
    legend: {
      top: 0,
      right: 0,
      itemWidth: 14,
      itemHeight: 2,
      icon: 'rect',
      textStyle: { color: p.text3, fontSize: 11 },
      data: [t('调用'), t('完成'), t('失败')],
    },
    tooltip: {
      trigger: 'axis',
      backgroundColor: p.surface,
      borderColor: p.border,
      borderWidth: 1,
      textStyle: { color: p.text2, fontSize: 11.5 },
      extraCssText: 'border-radius:7px;box-shadow:0 12px 32px rgba(0,0,0,.35);',
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: props.daily.map((d) => d.date.slice(5)),
      axisLine: { lineStyle: { color: p.border } },
      axisTick: { show: false },
      axisLabel: { color: p.text3, fontSize: 10.5, interval: 1 },
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      splitLine: { lineStyle: { color: p.grid, type: 'dashed' } },
      axisLabel: { color: p.text3, fontSize: 10 },
    },
    series: [
      {
        name: t('调用'),
        type: 'line',
        smooth: 0.3,
        symbol: 'circle',
        symbolSize: 4,
        lineStyle: { width: 1.6, color: p.accent },
        itemStyle: { color: p.accent },
        areaStyle: { color: p.accentSoft },
        data: props.daily.map((d) => d.runs),
      },
      {
        name: t('完成'),
        type: 'line',
        smooth: 0.3,
        symbol: 'none',
        lineStyle: { width: 1.4, color: p.success },
        itemStyle: { color: p.success },
        data: props.daily.map((d) => d.completed),
      },
      {
        name: t('失败'),
        type: 'line',
        smooth: 0.3,
        symbol: 'none',
        lineStyle: { width: 1.4, color: p.danger },
        itemStyle: { color: p.danger },
        data: props.daily.map((d) => d.failed),
      },
    ],
  }
})
</script>

<template>
  <BaseChart v-if="hasData" :option="option" height="236px" :aria-label='t("近 14 天模型调用趋势")' />
  <EmptyState v-else icon="play" :title='t("暂无调用记录")' :description='t("导入 Provider 运行记录后，这里会展示真实调用趋势与成功/失败数量。")' compact />
</template>
