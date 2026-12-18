<script setup lang="ts">
import Icon from '@/components/base/Icon.vue'

withDefaults(defineProps<{ icon?: string; title: string; description?: string; compact?: boolean }>(), {
  icon: 'info',
  compact: false,
})
</script>

<template>
  <div class="empty-state" :class="{ 'empty-state--compact': compact }">
    <div class="empty-state__icon"><Icon :name="icon" :size="compact ? 18 : 20" /></div>
    <div class="empty-state__title">{{ title }}</div>
    <p v-if="description" class="empty-state__desc">{{ description }}</p>
    <div v-if="$slots.default" class="empty-state__actions"><slot /></div>
  </div>
</template>

<style scoped>
.empty-state__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 6px;
}

.empty-state--compact {
  padding: 22px 14px;
}
</style>
