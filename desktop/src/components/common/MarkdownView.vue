<script setup lang="ts">
import { t } from '@/i18n'

import { computed } from 'vue'
import { renderMarkdown } from '@/utils/markdown'

const props = withDefaults(defineProps<{ source: string; emptyText?: string }>(), { emptyText: t('（空）') })
const html = computed(() => renderMarkdown(props.source))
</script>

<template>
  <div v-if="source.trim()" class="markdown-body" v-html="html" />
  <div v-else class="muted" style="font-size: 12px">{{ emptyText }}</div>
</template>
