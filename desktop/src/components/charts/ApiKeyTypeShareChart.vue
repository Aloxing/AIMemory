<script setup lang="ts">
import { t } from '@/i18n'

import { computed } from 'vue'
import BaseChart from './BaseChart.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import { useChartTheme } from '@/composables/useChartTheme'
import type { APIKeyUsageType } from '@/types/api'
import { formatNumber } from '@/utils/format'
import { usageCallTypeLabel } from '@/utils/usage'

const props = defineProps<{ byType: APIKeyUsageType[] }>()
const { palette } = useChartTheme()
const data = computed(() => props.byType
  .filter((item) => item.total_tokens > 0)
  .map((item) => ({ name: usageCallTypeLabel(item.call_type), value: item.total_tokens })))
const hasData = computed(() => data.value.length > 0)

const option = computed(() => {
  const p = palette.value
  const colors = [p.accent, p.success, p.purple, p.warning, p.info, p.danger]
  return {
    animationDuration: 380,
    tooltip: {
      trigger: 'item',
      backgroundColor: p.surface,
      borderColor: p.border,
      borderWidth: 1,
      textStyle: { color: p.text2, fontSize: 11.5 },
      extraCssText: 'border-radius:7px;box-shadow:0 12px 32px rgba(0,0,0,.35);',
      formatter: (params: any) => `${params.marker}${params.name}<br/>${formatNumber(params.value)} tokens · ${params.percent}%`,
    },
    legend: {
      bottom: 0,
      left: 'center',
      icon: 'circle',
      itemWidth: 8,
      itemHeight: 8,
      textStyle: { color: p.text3, fontSize: 11 },
    },
    series: [
      {
        type: 'pie',
        radius: ['48%', '70%'],
        center: ['50%', '44%'],
        avoidLabelOverlap: true,
        itemStyle: { borderColor: p.surface, borderWidth: 2, borderRadius: 4 },
        label: { color: p.text2, fontSize: 10.5, formatter: '{d}%' },
        labelLine: { lineStyle: { color: p.border } },
        emphasis: { scale: 1.03 },
        data: data.value.map((item, index) => ({
          ...item,
          itemStyle: { color: colors[index % colors.length] },
        })),
      },
    ],
  }
})
</script>

<template>
  <BaseChart v-if="hasData" :option="option" height="230px" :aria-label='t("API Key 调用类型 Token 占比")' />
  <EmptyState v-else icon="bar-chart" :title='t("暂无 Token 占比")' :description='t("当前时间区间内没有可按类型汇总的 Token 数据。")' compact />
</template>
