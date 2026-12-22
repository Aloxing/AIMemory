<script setup lang="ts">
import { t } from '@/i18n'

import BaseButton from '@/components/base/BaseButton.vue'
import Icon from '@/components/base/Icon.vue'

withDefaults(defineProps<{ message: string; actionLabel?: string; inline?: boolean }>(), {
  actionLabel: t('重试'),
  inline: false,
})
defineEmits<{ (e: 'retry'): void }>()
</script>

<template>
  <div class="error-banner" :class="{ 'error-banner--inline': inline }" role="alert">
    <div class="row grow">
      <Icon name="alert" :size="15" class="danger-text" />
      <span>{{ message }}</span>
    </div>
    <BaseButton v-if="$attrs.onRetry || actionLabel" size="sm" variant="subtle" icon="refresh" @click="$emit('retry')">
      {{ actionLabel }}
    </BaseButton>
  </div>
</template>

<style scoped>
.error-banner--inline {
  align-items: flex-start;
}
</style>
