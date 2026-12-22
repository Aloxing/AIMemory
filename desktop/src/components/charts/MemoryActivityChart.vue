<script setup lang="ts">
import { t } from '@/i18n'

import { computed } from 'vue'
import BaseChart from './BaseChart.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import { useChartTheme } from '@/composables/useChartTheme'

interface MemoryActivityPoint {
  date: string
  knowledge: number
  conversation: number
}

const props = defineProps<{ points: MemoryActivityPoint[]; days: number }>()
const { palette } = useChartTheme()

const hasData = computed(() => props.points.some((point) => point.knowledge > 0 || point.conversation > 0))

const option = computed(() => {
  const p = palette.value
  return {
    animationDuration: 420,
    grid: { left: 8, right: 14, top: 34, bottom: 6, containLabel: true },
    legend: {
      top: 0,
      right: 0,
      itemWidth: 10,
      itemHeight: 10,
      icon: 'roundRect',
      textStyle: { color: p.text3, fontSize: 11 },
      data: [t('新增知识'), t('新增对话')],
    },
    tooltip: {
      trigger: 'axis',
      backgroundColor: p.surface,
      borderColor: p.border,
      borderWidth: 1,
      textStyle: { color: p.text2, fontSize: 11.5 },
      extraCssText: 'border-radius:10px;box-shadow:0 16px 36px rgba(0,0,0,.45);',
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: props.points.map((point) => point.date),
      axisLine: { lineStyle: { color: p.border } },
      axisTick: { show: false },
      axisLabel: { color: p.text3, fontSize: 10.5, interval: props.points.length > 16 ? 2 : 1 },
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      splitLine: { lineStyle: { color: p.grid, type: 'dashed' } },
      axisLabel: { color: p.text3, fontSize: 10 },
    },
    series: [
      {
        name: t('新增知识'),
        type: 'line',
        smooth: 0.35,
        symbol: 'none',
        lineStyle: { width: 2, color: p.accent },
        itemStyle: { color: p.accent },
        areaStyle: {
          color: {
            type: 'linear',
            x: 0,
            y: 0,
            x2: 0,
            y2: 1,
            colorStops: [
              { offset: 0, color: 'rgba(0, 188, 125, 0.32)' },
              { offset: 1, color: 'rgba(0, 188, 125, 0.015)' },
            ],
          },
        },
        emphasis: { focus: 'series' },
        data: props.points.map((point) => point.knowledge),
      },
      {
        name: t('新增对话'),
        type: 'line',
        smooth: 0.35,
        symbol: 'none',
        lineStyle: { width: 1.8, color: p.info },
        itemStyle: { color: p.info },
        emphasis: { focus: 'series' },
        data: props.points.map((point) => point.conversation),
      },
    ],
  }
})
</script>

<template>
  <BaseChart
    v-if="hasData"
    :option="option"
    height="286px"
    :aria-label="t('近 {0} 天知识与对话新增趋势', days)"
  />
  <EmptyState
    v-else
    icon="bar-chart"
    :title='t("还没有新增记录")'
    :description='t("导入对话或新建知识后，这里会展示真实的新增趋势。")'
    compact
  />
</template>
