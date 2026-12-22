<script setup lang="ts">
import { t } from '@/i18n'

import { nextTick, onActivated, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'

const props = withDefaults(defineProps<{ option: any; height?: string; ariaLabel?: string }>(), {
  height: '240px',
  ariaLabel: t('数据图表'),
})

const el = ref<HTMLDivElement | null>(null)
let chart: echarts.ECharts | null = null
let ro: ResizeObserver | null = null

function render() {
  if (!el.value) return
  if (!chart) chart = echarts.init(el.value, undefined, { renderer: 'canvas' })
  chart.setOption(props.option, true)
}

onMounted(() => {
  render()
  if (el.value) {
    ro = new ResizeObserver(() => chart?.resize())
    ro.observe(el.value)
  }
})

onActivated(() => {
  void nextTick(() => chart?.resize())
})

watch(() => props.option, () => render(), { deep: true })

onBeforeUnmount(() => {
  ro?.disconnect()
  chart?.dispose()
  chart = null
})
</script>

<template>
  <div ref="el" class="base-chart" :style="{ height }" role="img" :aria-label="ariaLabel" />
</template>

<style scoped>
.base-chart {
  width: 100%;
  min-width: 0;
}
</style>
