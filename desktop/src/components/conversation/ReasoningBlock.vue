<script setup lang="ts">
import { t } from '@/i18n'

import { computed, ref } from 'vue'
import Icon from '@/components/base/Icon.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import MarkdownView from '@/components/common/MarkdownView.vue'
import JsonViewer from '@/components/data-view/JsonViewer.vue'
import type { MessagePart } from '@/types/canonical'

const props = defineProps<{ part: MessagePart }>()
const open = ref(false)

const meta = computed<Record<string, any>>(() => props.part.metadata || {})
const kind = computed(() => String(meta.value.reasoning_kind || ''))
const isOpaque = computed(() => kind.value === 'opaque' || Boolean(meta.value.opaque))
const isSummary = computed(() => kind.value === 'summary' || props.part.type === 'reasoning_summary')

const title = computed(() => {
  if (isOpaque.value) return t('不透明推理状态')
  if (isSummary.value) return t('推理摘要')
  return t('推理内容')
})
const source = computed(() => (props.part.provider_type === 'reasoning_summary' ? t('Provider 返回') : t('Provider 返回')))
const preview = computed(() => {
  if (isOpaque.value) {
    return meta.value.opaque_data ? t('已保留不透明状态（加密内容未在对话区展开）') : t('Provider 未返回可直接阅读的推理内容')
  }
  const text = props.part.text || ''
  return text.length > 110 ? `${text.slice(0, 110)}…` : text || t('（空）')
})
const hasSignature = computed(() => Boolean(meta.value.signature))
</script>

<template>
  <div class="reasoning-block">
    <button type="button" class="reasoning-block__head" :aria-expanded="open" @click="open = !open">
      <span class="reasoning-block__icon"><Icon name="brain" :size="14" /></span>
      <span class="reasoning-block__title">{{ title }}</span>
      <BaseBadge tone="purple">{{ source }}</BaseBadge>
      <BaseBadge v-if="isSummary" tone="warning">{{ t("仅摘要，非完整推理过程") }}</BaseBadge>
      <BaseBadge v-if="isOpaque" tone="muted">{{ t("Opaque State") }}</BaseBadge>
      <span v-if="!open" class="reasoning-block__preview">{{ preview }}</span>
      <Icon :name="open ? 'chevron-down' : 'chevron-right'" :size="13" class="reasoning-block__chevron" />
    </button>
    <div v-if="open" class="reasoning-block__body">
      <div v-if="isOpaque" class="reasoning-block__opaque">
        <Icon name="shield" :size="14" />
        <span>{{ t("该块只包含供应商的不透明推理状态") }}{{ hasSignature ? t('，并带有签名') : '' }}{{ t("。AIMemory 按原样保留，不生成任何可读的“推理过程”。") }}</span>
      </div>
      <template v-else>
        <div class="reasoning-block__notice">
          <Icon name="info" :size="12" />
          <span>{{ isSummary ? t('这是供应商返回的摘要，不能等同于完整推理内容。') : t('这是供应商实际返回的推理内容，AIMemory 未补写或改写。') }}</span>
        </div>
        <MarkdownView :source="part.text || ''" :empty-text="t('（Provider 未返回文本）')" />
      </template>
      <details class="reasoning-raw">
        <summary>{{ t("查看原始 payload") }}</summary>
        <JsonViewer :value="part.raw_payload" :default-depth="1" max-height="240px" />
      </details>
    </div>
  </div>
</template>

<style scoped lang="scss">
.reasoning-block {
  border: 1px solid var(--purple-border);
  border-radius: 7px;
  background: var(--purple-soft);
  overflow: hidden;
}

.reasoning-block__head {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 100%;
  padding: 8px 10px;
  text-align: left;
  color: var(--text-1);
  min-height: 38px;
}

.reasoning-block__head:hover {
  background: rgba(163, 145, 242, 0.08);
}

.reasoning-block__icon {
  width: 24px;
  height: 24px;
  border-radius: 5px;
  display: grid;
  place-items: center;
  background: var(--purple-soft);
  border: 1px solid var(--purple-border);
  color: var(--purple);
  flex-shrink: 0;
}

.reasoning-block__title {
  font-size: 12px;
  font-weight: 650;
  white-space: nowrap;
}

.reasoning-block__preview {
  flex: 1;
  min-width: 0;
  color: var(--text-3);
  font-size: 11.5px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.reasoning-block__chevron {
  margin-left: auto;
  width: 24px;
  color: var(--text-3);
  flex-shrink: 0;
}

.reasoning-block__body {
  padding: 0 11px 11px;
  border-top: 1px solid var(--purple-border);
}

.reasoning-block__body .markdown-body {
  margin-top: 9px;
  color: var(--text-2);
}

.reasoning-block__notice {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin-top: 9px;
  color: var(--purple);
  font-size: 11px;
  line-height: 1.5;
}

.reasoning-block__opaque {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  margin-top: 10px;
  padding: 9px;
  border: 1px dashed var(--purple-border);
  border-radius: 5px;
  color: var(--text-2);
  font-size: 11.5px;
  line-height: 1.55;
}

.reasoning-block__opaque svg {
  color: var(--purple);
  flex-shrink: 0;
  margin-top: 2px;
}

.reasoning-raw {
  margin-top: 11px;
}

.reasoning-raw summary {
  cursor: pointer;
  color: var(--text-3);
  font-size: 11px;
  margin-bottom: 6px;
}
</style>
