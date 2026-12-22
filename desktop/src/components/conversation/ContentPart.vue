<script setup lang="ts">
import { t } from '@/i18n'

import { computed, ref } from 'vue'
import Icon from '@/components/base/Icon.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import MarkdownView from '@/components/common/MarkdownView.vue'
import JsonViewer from '@/components/data-view/JsonViewer.vue'
import AttachmentPreview from './AttachmentPreview.vue'
import ReasoningBlock from './ReasoningBlock.vue'
import ToolCallBlock from './ToolCallBlock.vue'
import type { MessagePart, ToolCall } from '@/types/canonical'
import { PART_TYPE_LABELS } from '@/utils/labels'

const props = defineProps<{ part: MessagePart; call?: ToolCall | null }>()
const meta = computed<Record<string, any>>(() => props.part.metadata || {})
const raw = computed(() => props.part.raw_payload)
const openResult = ref(false)

const toolResultOutput = computed(() => {
  const result = props.call?.result
  return result?.output ?? meta.value.output ?? props.part.text
})
const toolResultError = computed(() => props.call?.result?.error || (meta.value.is_error ? props.part.text : ''))
const toolResultIsError = computed(() => Boolean(meta.value.is_error) || props.call?.result?.status === 'failed')
const toolResultPreview = computed(() => {
  if (toolResultError.value) return toolResultError.value
  const out = toolResultOutput.value
  const text = typeof out === 'string' ? out : JSON.stringify(out ?? '')
  return text.length > 180 ? `${text.slice(0, 180)}…` : text || t('（空结果）')
})

const attachmentId = computed(() => props.part.attachment_id || '')
const kindLabel = computed(() => PART_TYPE_LABELS[props.part.type] || props.part.type)

const mediaUrl = computed(() => {
  const url = meta.value.url || meta.value.source_url
  return typeof url === 'string' ? url : ''
})

function typeIcon(type: string): string {
  switch (type) {
    case 'image': return 'sparkles'
    case 'audio': return 'message'
    case 'video': return 'play2'
    case 'file': return 'file'
    case 'json': return 'braces'
    case 'citation': return 'link'
    case 'custom': return 'layers'
    default: return 'file'
  }
}

const citationUrl = computed(() => String(meta.value.url || ''))
</script>

<template>
  <div class="content-part" :class="`content-part--${part.type}`">
    <!-- Text-like -->
    <template v-if="['text', 'refusal', 'untrusted_text'].includes(part.type)">
      <div v-if="part.type === 'refusal'" class="part-banner part-banner--danger"><Icon name="alert" :size="13" /> {{ t("模型拒绝内容（Refusal）") }}</div>
      <div v-else-if="part.type === 'untrusted_text'" class="part-banner part-banner--warning"><Icon name="shield" :size="13" /> {{ t("不可信来源文本（Untrusted Text）") }}</div>
      <MarkdownView :source="part.text || ''" :empty-text="t('（空文本）')" />
    </template>

    <pre v-else-if="part.type === 'json'" class="code-block part-json">{{ part.text || '{}' }}</pre>

    <ReasoningBlock v-else-if="part.type === 'reasoning' || part.type === 'reasoning_summary'" :part="part" />

    <ToolCallBlock v-else-if="part.type === 'tool_call'" :part="part" :call="call" />

    <div v-else-if="part.type === 'tool_result'" class="tool-result-block" :class="{ 'is-error': toolResultIsError }">
      <button type="button" class="tool-result-block__head" :aria-expanded="openResult" @click="openResult = !openResult">
        <span class="tool-result-block__icon"><Icon name="terminal" :size="14" /></span>
        <span class="tool-result-block__title">{{ t("工具结果") }}</span>
        <BaseBadge :tone="toolResultIsError ? 'danger' : 'info'">
          {{ toolResultIsError ? t('错误') : (call?.result?.status || t('已返回')) }}
        </BaseBadge>
        <span v-if="meta.call_id" class="tool-result-block__call mono">{{ t("call_id:") }} {{ meta.call_id }}</span>
        <span v-if="!openResult" class="tool-result-block__preview">{{ toolResultPreview }}</span>
        <Icon :name="openResult ? 'chevron-down' : 'chevron-right'" :size="13" class="tool-result-block__chevron" />
      </button>
      <div v-if="openResult" class="tool-result-block__body">
        <div v-if="toolResultError" class="callout callout--danger mb-8"><Icon name="alert" :size="13" /><span>{{ toolResultError }}</span></div>
        <div class="field-hint mb-8">{{ t("输出由 Provider 返回，可能为字符串、JSON 对象或内容块数组；原始 payload 始终保留。") }}</div>
        <JsonViewer :value="toolResultOutput" :default-depth="1" max-height="260px" />
        <details class="mt-8">
          <summary class="details-summary">{{ t("查看该内容块的原始 payload") }}</summary>
          <JsonViewer :value="raw" :default-depth="1" max-height="200px" class="mt-4" />
        </details>
      </div>
    </div>

    <AttachmentPreview v-else-if="attachmentId && ['image', 'audio', 'video', 'file'].includes(part.type)" :attachment-id="attachmentId" :fallback-mime="part.mime_type || ''" />

    <div v-else-if="['image', 'audio', 'video', 'file'].includes(part.type)" class="part-media-missing">
      <div class="row gap-6">
        <span class="part-media-missing__icon"><Icon :name="typeIcon(part.type)" :size="15" /></span>
        <div>
          <div class="part-media-title">{{ kindLabel }}</div>
          <div class="field-hint">{{ meta.url || t('该内容块未写入附件文件，也没有可展示的 URL；原始引用保存在 raw_payload 中。') }}</div>
        </div>
      </div>
      <JsonViewer :value="raw" :default-depth="1" max-height="160px" class="mt-8" />
    </div>

    <div v-else-if="part.type === 'citation'" class="citation-part">
      <Icon name="link" :size="13" />
      <span>{{ meta.title || part.text || t('引用') }}</span>
      <a v-if="citationUrl" :href="citationUrl" target="_blank" rel="noopener noreferrer" class="citation-part__url">{{ citationUrl }}</a>
      <BaseBadge v-if="meta.annotation_type" tone="muted">{{ meta.annotation_type }}</BaseBadge>
    </div>

    <div v-else class="custom-part">
      <div class="row-between">
        <div class="row gap-6">
          <BaseBadge tone="muted">{{ part.provider_type || part.type }}</BaseBadge>
          <span class="field-hint">{{ part.text ? t('未知结构已保留原始 payload 与可读文本') : t('无法映射的结构化内容块，已完整保留') }}</span>
        </div>
        <span class="chip chip--muted">{{ kindLabel }}</span>
      </div>
      <div v-if="part.text" class="field-hint mt-8" style="white-space: pre-wrap">{{ part.text }}</div>
      <JsonViewer :value="raw" :default-depth="1" max-height="220px" class="mt-8" />
    </div>
  </div>
</template>

<style scoped lang="scss">
.content-part {
  min-width: 0;
}

.content-part + .content-part {
  margin-top: 9px;
}

.part-banner {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 11px;
  font-weight: 600;
  padding: 3px 7px;
  border-radius: 4px;
  margin-bottom: 6px;
}

.part-banner--danger { color: var(--danger); background: var(--danger-soft); border: 1px solid var(--danger-border); }
.part-banner--warning { color: var(--warning); background: var(--warning-soft); border: 1px solid var(--warning-border); }

.part-json {
  margin: 0;
  max-height: 420px;
}

.tool-result-block {
  border: 1px solid var(--info-border);
  border-radius: 7px;
  background: var(--info-soft);
  overflow: hidden;
}

.tool-result-block.is-error {
  border-color: var(--danger-border);
  background: var(--danger-soft);
}

.tool-result-block__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
  width: 100%;
  padding: 8px 10px;
  min-height: 38px;
  text-align: left;
  color: var(--text-1);
}

.tool-result-block__head:hover {
  background: rgba(98, 174, 217, 0.06);
}

.tool-result-block__icon {
  width: 24px;
  height: 24px;
  border-radius: 5px;
  display: grid;
  place-items: center;
  background: var(--info-soft);
  border: 1px solid var(--info-border);
  color: var(--info);
  flex-shrink: 0;
}

.tool-result-block.is-error .tool-result-block__icon {
  background: var(--danger-soft);
  border-color: var(--danger-border);
  color: var(--danger);
}

.tool-result-block__title {
  font-size: 12px;
  font-weight: 650;
}

.tool-result-block__call {
  font-size: 10.5px;
  color: var(--text-3);
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tool-result-block__preview {
  flex: 1;
  min-width: 0;
  color: var(--text-3);
  font-size: 11.5px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tool-result-block__chevron {
  margin-left: auto;
  color: var(--text-3);
  flex-shrink: 0;
}

.tool-result-block__body {
  padding: 0 11px 11px;
  border-top: 1px solid var(--border-subtle);
}

.tool-result-block__body > .json-viewer {
  margin-top: 4px;
}

.part-media-missing {
  padding: 10px;
  border: 1px dashed var(--border-strong);
  border-radius: 7px;
  background: var(--surface-inset);
}

.part-media-missing__icon {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  display: grid;
  place-items: center;
  background: var(--surface-2);
  border: 1px solid var(--border-subtle);
  color: var(--text-3);
  flex-shrink: 0;
}

.part-media-title {
  font-size: 12px;
  font-weight: 550;
  color: var(--text-1);
}

.citation-part {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
  padding: 6px 9px;
  border: 1px solid var(--border-subtle);
  border-radius: 5px;
  background: var(--surface-inset);
  color: var(--text-2);
  font-size: 11.5px;
}

.citation-part__url {
  color: var(--accent);
  font-family: var(--font-mono);
  font-size: 10.5px;
  overflow-wrap: anywhere;
}

.custom-part {
  padding: 9px;
  border: 1px dashed var(--border);
  border-radius: 7px;
  background: var(--surface-inset);
}

.details-summary {
  cursor: pointer;
  color: var(--text-3);
  font-size: 11px;
}
</style>
