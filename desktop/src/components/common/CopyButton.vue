<script setup lang="ts">
import { t } from '@/i18n'

import { ref } from 'vue'
import Icon from '@/components/base/Icon.vue'
import { copyText } from '@/services/http'
import { useToastStore } from '@/stores/toast'

const props = withDefaults(defineProps<{ text: string; label?: string; tooltip?: string; size?: 'sm' | 'md' }>(), {
  label: '',
  tooltip: t('复制'),
  size: 'sm',
})
const toast = useToastStore()
const copied = ref(false)

async function copy() {
  const ok = await copyText(props.text)
  if (ok) {
    copied.value = true
    toast.success(props.label ? t('{0} 已复制', props.label) : t('已复制到剪贴板'))
    window.setTimeout(() => (copied.value = false), 1400)
  } else {
    toast.error(t('复制失败，请手动选择文本复制'))
  }
}
</script>

<template>
  <button
    type="button"
    class="copy-btn"
    :class="[`copy-btn--${size}`, { 'is-copied': copied }]"
    :title="tooltip"
    @click.stop="copy"
  >
    <Icon :name="copied ? 'check' : 'copy'" :size="size === 'sm' ? 13 : 14" />
    <span v-if="label">{{ copied ? t('已复制') : label }}</span>
  </button>
</template>

<style scoped>
.copy-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding: 0 7px;
  border-radius: 4px;
  border: 1px solid transparent;
  color: var(--text-3);
  font-size: 11.5px;
  transition: background 110ms ease, color 110ms ease, border-color 110ms ease;
}

.copy-btn:hover {
  background: var(--surface-2);
  border-color: var(--border);
  color: var(--text-1);
}

.copy-btn.is-copied {
  color: var(--success);
}

.copy-btn--md {
  height: 30px;
  font-size: 12.5px;
  padding: 0 9px;
}
</style>
