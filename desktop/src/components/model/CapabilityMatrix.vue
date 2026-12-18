<script setup lang="ts">
import { computed } from 'vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import Icon from '@/components/base/Icon.vue'
import { CAPABILITY_KEYS, CAPABILITY_LABELS } from '@/types/model'
import { CAPABILITY_STATUS_LABELS, CAPABILITY_STATUS_TONE } from '@/utils/labels'

const props = withDefaults(defineProps<{ capabilities: Record<string, string>; keys?: readonly string[] }>(), {
  keys: undefined,
})

const icons: Record<string, string> = {
  reasoning: 'brain',
  reasoning_effort: 'sparkles',
  tool_calling: 'wrench',
  parallel_tool_calls: 'layers',
  vision: 'sparkles',
  audio_input: 'message',
  audio_output: 'message',
  video_input: 'play2',
  streaming: 'terminal',
  structured_output: 'braces',
}

const items = computed(() => (props.keys ?? CAPABILITY_KEYS).map((key) => ({
  key,
  label: CAPABILITY_LABELS[key] || key,
  status: props.capabilities?.[key] || 'unknown',
  icon: icons[key] || 'cpu',
})))
</script>

<template>
  <div class="cap-matrix">
    <div v-for="item in items" :key="item.key" class="cap-item">
      <span class="cap-item__icon"><Icon :name="item.icon" :size="14" /></span>
      <div class="cap-item__main">
        <span class="cap-item__label">{{ item.label }}</span>
        <span class="cap-item__key mono">{{ item.key }}</span>
      </div>
      <BaseBadge :tone="(CAPABILITY_STATUS_TONE[item.status] as any) || 'muted'">
        {{ CAPABILITY_STATUS_LABELS[item.status] || item.status }}
      </BaseBadge>
    </div>
  </div>
</template>

<style scoped lang="scss">
.cap-matrix {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
  gap: 6px;
}

.cap-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 9px;
  border: 1px solid var(--border-subtle);
  border-radius: 6px;
  background: var(--surface-inset);
  min-width: 0;
}

.cap-item__icon {
  width: 25px;
  height: 25px;
  border-radius: 5px;
  display: grid;
  place-items: center;
  background: var(--surface-2);
  color: var(--text-3);
  flex-shrink: 0;
}

.cap-item__main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.cap-item__label {
  font-size: 12px;
  font-weight: 550;
  color: var(--text-1);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.cap-item__key {
  font-size: 9.5px;
  color: var(--text-4);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
