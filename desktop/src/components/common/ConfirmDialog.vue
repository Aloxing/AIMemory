<script setup lang="ts">
import { t } from '@/i18n'

import BaseDialog from '@/components/base/BaseDialog.vue'
import BaseButton from '@/components/base/BaseButton.vue'

withDefaults(
  defineProps<{
    modelValue: boolean
    title: string
    message: string
    detail?: string
    confirmLabel?: string
    cancelLabel?: string
    danger?: boolean
    loading?: boolean
  }>(),
  { confirmLabel: t('确认'), cancelLabel: t('取消'), danger: false, loading: false },
)
const emit = defineEmits<{ (e: 'update:modelValue', value: boolean): void; (e: 'confirm'): void }>()
</script>

<template>
  <BaseDialog :model-value="modelValue" :title="title" size="sm" @update:model-value="emit('update:modelValue', $event)">
    <div class="confirm">
      <p>{{ message }}</p>
      <p v-if="detail" class="confirm__detail">{{ detail }}</p>
    </div>
    <template #footer>
      <BaseButton variant="ghost" :disabled="loading" @click="emit('update:modelValue', false)">{{ cancelLabel }}</BaseButton>
      <BaseButton :variant="danger ? 'danger' : 'primary'" :loading="loading" @click="emit('confirm')">{{ confirmLabel }}</BaseButton>
    </template>
  </BaseDialog>
</template>

<style scoped>
.confirm p {
  color: var(--text-2);
  line-height: 1.65;
}

.confirm__detail {
  margin-top: 8px;
  font-size: 12px;
  color: var(--text-3);
}
</style>
