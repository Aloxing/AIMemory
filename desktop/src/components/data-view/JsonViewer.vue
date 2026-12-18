<script setup lang="ts">
import JsonNode from './JsonNode.vue'

withDefaults(defineProps<{ value: any; name?: string; defaultDepth?: number; maxHeight?: string }>(), {
  defaultDepth: 1,
})
</script>

<template>
  <div class="json-viewer scroll-y" :style="{ maxHeight: maxHeight || '460px' }">
    <JsonNode :name="name" :value="value" :default-depth="defaultDepth" root />
  </div>
</template>

<style scoped lang="scss">
.json-viewer {
  background: var(--code-bg);
  border: 1px solid var(--code-border);
  border-radius: 6px;
  padding: 8px 9px;
  min-width: 0;
  overflow: auto;
}
</style>
