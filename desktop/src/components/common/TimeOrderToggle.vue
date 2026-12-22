<script setup lang="ts">
import { t } from '@/i18n'

import { computed } from 'vue'
import BaseButton from '@/components/base/BaseButton.vue'
import { useTimeOrderPreference } from '@/composables/useTimeOrder'

withDefaults(defineProps<{ size?: 'sm' | 'md' }>(), { size: 'md' })

const { timeOrder, toggleTimeOrder } = useTimeOrderPreference()
const label = computed(() => (timeOrder.value === 'desc' ? t('时间倒序') : t('时间正序')))
const hint = computed(() => (timeOrder.value === 'desc'
  ? t('当前按时间倒序（最新在前），点击切换为时间正序')
  : t('当前按时间正序（最早在前），点击切换为时间倒序')))
</script>

<template>
  <BaseButton
    :size="size"
    :icon="timeOrder === 'desc' ? 'chevron-down' : 'chevron-up'"
    :title="hint"
    :aria-pressed="timeOrder === 'asc'"
    @click="toggleTimeOrder"
  >
    {{ label }}
  </BaseButton>
</template>
