<script setup lang="ts">
import { t } from '@/i18n'

import { computed, ref } from 'vue'
import Icon from '@/components/base/Icon.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import CopyButton from '@/components/common/CopyButton.vue'
import JsonViewer from '@/components/data-view/JsonViewer.vue'
import type { MessagePart, ToolCall } from '@/types/canonical'
import { formatDateTime, prettyJson } from '@/utils/format'
import { TOOL_STATUS_LABELS, TOOL_STATUS_TONE } from '@/utils/labels'

const props = defineProps<{ part?: MessagePart | null; call?: ToolCall | null }>()
const open = ref(false)
const meta = computed<Record<string, any>>(() => props.part?.metadata || {})
const callId = computed(() => String(meta.value.call_id || props.call?.call_id || ''))
const toolName = computed(() => String(meta.value.tool_name || props.call?.tool_name || 'unknown_tool'))
const status = computed(() => props.call?.status || 'pending')
const args = computed(() => meta.value.arguments ?? props.call?.arguments ?? {})
const result = computed(() => props.call?.result ?? null)
const logs = computed(() => props.call?.logs ?? [])
const synthesized = computed(() => Boolean(meta.value.call_id_synthesized))
const invalidArgs = computed(() => meta.value.arguments_valid_json === false)
const duration = computed(() => {
  const s = props.call?.started_at
  const e = props.call?.completed_at
  if (!s || !e) return ''
  const ms = new Date(e).getTime() - new Date(s).getTime()
  return ms >= 0 ? `${ms} ms` : ''
})
</script>

<template>
  <div class="tool-call-block">
    <button type="button" class="tool-call-block__head" :aria-expanded="open" @click="open = !open">
      <span class="tool-call-block__icon"><Icon name="wrench" :size="14" /></span>
      <span class="tool-call-block__name mono">{{ toolName }}</span>
      <BaseBadge :tone="(TOOL_STATUS_TONE[status] as any) || 'muted'" dot>{{ TOOL_STATUS_LABELS[status] || status }}</BaseBadge>
      <span v-if="callId" class="tool-call-block__call-id mono">{{ t("call_id:") }} {{ callId }}</span>
      <BaseBadge v-if="synthesized" tone="warning">{{ t("ID 为适配器补全") }}</BaseBadge>
      <span v-if="duration" class="tool-call-block__duration">{{ duration }}</span>
      <Icon :name="open ? 'chevron-down' : 'chevron-right'" :size="13" class="tool-call-block__chevron" />
    </button>
    <div v-if="open" class="tool-call-block__body">
      <div class="tool-call-section">
        <div class="row-between">
          <span class="eyebrow">{{ t("Arguments") }}</span>
          <BaseBadge v-if="invalidArgs" tone="warning">{{ t("Provider 参数不是合法 JSON，已原样保留") }}</BaseBadge>
        </div>
        <JsonViewer :value="args" :default-depth="2" max-height="220px" class="mt-4" />
      </div>

      <div class="tool-call-section">
        <div class="row-between">
          <span class="eyebrow">{{ t("Lifecycle") }}</span>
          <span v-if="call?.started_at" class="dim" style="font-size: 10.5px">
            {{ formatDateTime(call.started_at, { seconds: true }) }} → {{ call?.completed_at ? formatDateTime(call.completed_at, { seconds: true }) : '—' }}
          </span>
        </div>
        <div v-if="logs.length" class="tool-log">
          <div v-for="log in logs" :key="log.id" class="tool-log__row">
            <span class="tool-log__dot" />
            <span class="mono chip chip--mono">{{ log.event }}</span>
            <span class="tool-log__time">{{ formatDateTime(log.created_at, { seconds: true }) }}</span>
            <span class="tool-log__detail">{{ typeof log.detail === 'string' ? log.detail : JSON.stringify(log.detail) }}</span>
          </div>
        </div>
        <div v-else class="field-hint mt-4">{{ t("尚未记录执行日志。") }}{{ !call ? t('该内容块没有关联到 tool_calls 记录。') : '' }}</div>
      </div>

      <div class="tool-call-section">
        <div class="row-between">
          <span class="eyebrow">{{ t("Result") }}</span>
          <BaseBadge v-if="result" :tone="result.status === 'success' ? 'success' : 'danger'">{{ result.status }}</BaseBadge>
        </div>
        <template v-if="result">
          <div v-if="result.error" class="callout callout--danger mt-4"><Icon name="alert" :size="13" /><span>{{ result.error }}</span></div>
          <JsonViewer :value="result.output" :default-depth="1" max-height="220px" class="mt-4" />
        </template>
        <div v-else class="field-hint mt-4">{{ t("尚未记录工具结果，状态为") }} {{ TOOL_STATUS_LABELS[status] || status }}{{ t("。") }}</div>
      </div>

      <div class="row-between tool-call-block__footer">
        <span class="dim">{{ t("调用关联的原始记录保存在 tool_calls / tool_results / tool_execution_logs 表中。") }}</span>
        <div class="row gap-4">
          <CopyButton v-if="callId" :text="callId" :label='t("复制 call_id")' :tooltip='t("复制 call_id")' />
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.tool-call-block {
  border: 1px solid var(--warning-border);
  border-radius: 7px;
  background: var(--warning-soft);
  overflow: hidden;
}

.tool-call-block__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
  width: 100%;
  min-height: 38px;
  padding: 8px 10px;
  text-align: left;
  color: var(--text-1);
}

.tool-call-block__head:hover {
  background: rgba(214, 163, 77, 0.07);
}

.tool-call-block__icon {
  width: 24px;
  height: 24px;
  border-radius: 5px;
  display: grid;
  place-items: center;
  background: var(--warning-soft);
  border: 1px solid var(--warning-border);
  color: var(--warning);
  flex-shrink: 0;
}

.tool-call-block__name {
  font-size: 12px;
  font-weight: 650;
  color: var(--text-1);
}

.tool-call-block__call-id {
  font-size: 10.5px;
  color: var(--text-3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 240px;
}

.tool-call-block__duration {
  color: var(--text-3);
  font-size: 10.5px;
}

.tool-call-block__chevron {
  margin-left: auto;
  color: var(--text-3);
  flex-shrink: 0;
}

.tool-call-block__body {
  padding: 0 11px 11px;
  border-top: 1px solid var(--warning-border);
}

.tool-call-section {
  margin-top: 11px;
}

.tool-call-section .eyebrow {
  color: var(--text-3);
}

.tool-log {
  margin-top: 6px;
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.tool-log__row {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
  font-size: 11px;
  color: var(--text-3);
}

.tool-log__dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--warning);
  flex-shrink: 0;
}

.tool-log__time {
  font-size: 10px;
  color: var(--text-4);
}

.tool-log__detail {
  flex: 1;
  min-width: 100px;
  font-family: var(--font-mono);
  font-size: 10px;
  color: var(--text-3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tool-call-block__footer {
  margin-top: 12px;
  padding-top: 9px;
  border-top: 1px dashed var(--warning-border);
  gap: 10px;
  flex-wrap: wrap;
}
</style>
