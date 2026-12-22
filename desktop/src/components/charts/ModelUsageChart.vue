<script setup lang="ts">
import { t } from '@/i18n'

import { computed } from 'vue'
import BaseChart from './BaseChart.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import { useChartTheme } from '@/composables/useChartTheme'
import type { ModelUsageItem } from '@/types/api'

const props = defineProps<{ usage: ModelUsageItem[] }>()
const { palette } = useChartTheme()
const items = computed(() => props.usage.slice(0, 8))

const option = computed(() => {
  const p = palette.value
  const names = items.value.map((u) => u.model_name || u.model_id || t('未登记模型'))
  return {
    animationDuration: 380,
    grid: { left: 8, right: 28, top: 8, bottom: 4, containLabel: true },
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
      type: 'value',
      minInterval: 1,
      splitLine: { lineStyle: { color: p.grid, type: 'dashed' } },
      axisLabel: { color: p.text3, fontSize: 10 },
    },
    yAxis: {
      type: 'category',
      inverse: true,
      data: names,
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: p.text2, fontSize: 11, width: 120, overflow: 'truncate' },
    },
    series: [
      {
        type: 'bar',
        barMaxWidth: 12,
        data: items.value.map((u) => u.runs),
        itemStyle: { color: p.accent, borderRadius: [0, 3, 3, 0] },
        label: { show: true, position: 'right', color: p.text3, fontSize: 10.5 },
      },
    ],
  }
})
</script>

<template>
  <BaseChart v-if="items.length" :option="option" height="236px" :aria-label='t("模型调用次数使用分布")' />
  <EmptyState v-else icon="cpu" :title='t("暂无模型使用数据")' :description='t("每次 Model Run 都有独立记录；导入运行后这里按模型聚合。")' compact />
</template>
