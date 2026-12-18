<script setup lang="ts">
export interface TabItem {
  key: string
  label: string
  count?: number
  icon?: string
  disabled?: boolean
}

withDefaults(defineProps<{ modelValue: string; tabs: TabItem[]; compact?: boolean; stretch?: boolean }>(), {
  compact: false,
  stretch: false,
})
const emit = defineEmits<{ (e: 'update:modelValue', value: string): void }>()
</script>

<template>
  <div class="tabs" :class="{ 'tabs--compact': compact, 'tabs--stretch': stretch }" role="tablist">
    <button
      v-for="tab in tabs"
      :key="tab.key"
      type="button"
      class="tabs__item"
      :class="{ 'is-active': tab.key === modelValue }"
      role="tab"
      :aria-selected="tab.key === modelValue"
      :disabled="tab.disabled"
      @click="emit('update:modelValue', tab.key)"
    >
      <slot name="icon" :tab="tab">
        <span v-if="tab.icon" class="tabs__icon">{{ tab.icon }}</span>
      </slot>
      <span>{{ tab.label }}</span>
      <span v-if="tab.count !== undefined" class="tabs__count">{{ tab.count }}</span>
    </button>
  </div>
</template>

<style scoped lang="scss">
.tabs {
  display: flex;
  align-items: stretch;
  gap: 2px;
  border-bottom: 1px solid var(--border);
  min-height: 34px;
  overflow-x: auto;
  scrollbar-width: none;
}

.tabs::-webkit-scrollbar {
  display: none;
}

.tabs__item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 0 11px;
  height: 34px;
  color: var(--text-3);
  font-size: 12.5px;
  font-weight: 550;
  white-space: nowrap;
  border-bottom: 2px solid transparent;
  margin-bottom: -1px;
  transition: color 110ms ease, border-color 110ms ease, background 110ms ease;
}

.tabs__item:hover:not(:disabled) {
  color: var(--text-1);
  background: var(--surface-hover);
}

.tabs__item.is-active {
  color: var(--accent-strong);
  border-bottom-color: var(--accent);
}

.tabs--compact .tabs__item {
  height: 30px;
  font-size: 12px;
  padding: 0 9px;
}

.tabs--stretch .tabs__item {
  flex: 1;
  justify-content: center;
}

.tabs__count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 17px;
  height: 17px;
  padding: 0 4px;
  border-radius: 4px;
  background: var(--surface-3);
  color: var(--text-3);
  font-size: 10.5px;
  font-variant-numeric: tabular-nums;
}

.tabs__icon {
  font-size: 12px;
}

.tabs__item:disabled {
  opacity: 0.45;
}
</style>
