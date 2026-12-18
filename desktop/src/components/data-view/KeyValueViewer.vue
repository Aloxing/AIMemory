<script setup lang="ts">
export interface KeyValueItem {
  label: string
  value: unknown
  mono?: boolean
  tone?: string
  hidden?: boolean
}

defineProps<{ items: KeyValueItem[]; columns?: number }>()
</script>

<template>
  <div class="kv-grid" :style="columns ? { gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` } : undefined">
    <template v-for="(item, idx) in items" :key="`${item.label}-${idx}`">
      <div v-if="!item.hidden" class="kv">
        <span class="kv__label">{{ item.label }}</span>
        <span
          class="kv__value"
          :class="[{ mono: item.mono }, item.tone && item.tone !== 'default' ? `${item.tone}-text` : '']"
        >
          <slot :name="`value-${idx}`" :item="item">{{ item.value ?? '—' }}</slot>
        </span>
      </div>
    </template>
  </div>
</template>
