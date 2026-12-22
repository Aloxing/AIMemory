<script setup lang="ts">
import { computed } from 'vue'
import { t } from '@/i18n'
import { useAppStore } from '@/stores/app'
import InspectorPanel from './InspectorPanel.vue'

const app = useAppStore()
const inspector = computed(() => app.inspector)
</script>

<template>
  <aside class="inspector">
    <InspectorPanel
      :inspector="inspector"
      :close-title="t('隐藏数据详情 (Ctrl J)')"
      @close="app.toggleInspector()"
    />
  </aside>
</template>

<style scoped lang="scss">
.inspector {
  grid-area: inspector;
  display: flex;
  flex-direction: column;
  min-width: 0;
  height: 100%;
  background: var(--bg-sidebar);
  border-left: 1px solid var(--border);
  overflow: hidden;
}
</style>
