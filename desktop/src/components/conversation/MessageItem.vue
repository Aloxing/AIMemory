<script setup lang="ts">
import { t } from '@/i18n'

import { computed, ref, watch } from 'vue'
import Icon from '@/components/base/Icon.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import CopyButton from '@/components/common/CopyButton.vue'
import ContentPart from './ContentPart.vue'
import type { Message, MessagePart, ToolCall } from '@/types/canonical'
import { channelLabel, roleLabel } from '@/utils/labels'
import { formatDateTime } from '@/utils/format'

const props = withDefaults(
  defineProps<{ message: Message; calls?: Record<string, ToolCall>; selected?: boolean; highlight?: boolean; canDelete?: boolean }>(),
  { calls: () => ({}), selected: false, highlight: false, canDelete: false },
)
const emit = defineEmits<{ (e: 'select', message: Message): void; (e: 'delete', message: Message): void }>()

const parts = computed<MessagePart[]>(() => props.message.content || [])
const reasoningOnly = computed(
  () => props.message.channel === 'analysis' && parts.value.length > 0 && parts.value.every((p) => p.type === 'reasoning' || p.type === 'reasoning_summary'),
)
const collapsed = ref(reasoningOnly.value)

watch(
  () => props.message.id,
  () => {
    collapsed.value = reasoningOnly.value
  },
)

const roleTone = computed(() => {
  switch (props.message.role) {
    case 'user': return 'accent'
    case 'assistant': return props.message.channel === 'analysis' ? 'purple' : 'purple'
    case 'tool': return 'info'
    case 'developer': return 'info'
    case 'system': return 'muted'
    case 'function_legacy': return 'warning'
    default: return 'warning'
  }
})

const channelTone = computed(() => {
  switch (props.message.channel) {
    case 'analysis': return 'purple'
    case 'final': return 'success'
    case 'commentary': return 'info'
    case 'summary': return 'warning'
    case 'justify': return 'info'
    case 'notification': return 'warning'
    case 'custom': return 'warning'
    default: return 'muted'
  }
})

const channelClass = computed(() => {
  if (props.message.role === 'tool') return 'msg--tool'
  if (props.message.role === 'user') return 'msg--user'
  if (props.message.channel === 'analysis') return 'msg--analysis'
  if (props.message.role === 'system' || props.message.role === 'developer') return 'msg--system'
  return 'msg--assistant'
})

const phase = computed(() => String(props.message.metadata?.phase || ''))
const providerProtocol = computed(() => String(props.message.source?.protocol || ''))
const providerModel = computed(() => String(props.message.source?.model || ''))
const messageDate = computed(() => formatDateTime(props.message.created_at, { seconds: true }))
const contentPartCount = computed(() => parts.value.length)

const reasoningHiddenCount = computed(
  () => parts.value.filter((p) => p.type === 'reasoning' || p.type === 'reasoning_summary').length,
)

function callFor(part: MessagePart): ToolCall | null {
  if (part.type !== 'tool_call' && part.type !== 'tool_result') return null
  const callId = part.metadata?.call_id
  return callId ? props.calls[String(callId)] || null : null
}

const copyText = computed(() => {
  const lines: string[] = []
  for (const part of parts.value) {
    if (part.type === 'reasoning' || part.type === 'reasoning_summary') continue
    if (part.type === 'tool_call') {
      const md = part.metadata || {}
      lines.push(`[tool_call ${md.tool_name || ''} ${md.call_id || ''}] ${JSON.stringify(md.arguments ?? {})}`)
    } else if (part.type === 'tool_result') {
      const call = callFor(part)
      const md = part.metadata || {}
      lines.push(`[tool_result ${md.call_id || ''}] ${JSON.stringify(call?.result?.output ?? md.output ?? part.text)}`)
    } else if (part.type === 'image' || part.type === 'audio' || part.type === 'video' || part.type === 'file') {
      lines.push(`[${part.type} attachment=${part.attachment_id || 'none'}]`)
    } else if (part.type === 'citation') {
      lines.push(`[citation] ${part.metadata?.url || part.text || ''}`)
    } else if (part.text) {
      lines.push(part.text)
    }
  }
  return lines.join('\n\n')
})

function inspect() {
  emit('select', props.message)
}
</script>

<template>
  <article
    :id="`message-${message.id}`"
    class="msg"
    :class="[channelClass, { 'is-selected': selected, 'is-highlight': highlight }]"
    :data-message-id="message.id"
  >
    <header class="msg__head">
      <button
        v-if="reasoningOnly"
        type="button"
        class="msg__collapse"
        :aria-expanded="!collapsed"
        :title="collapsed ? t('展开推理消息') : t('折叠推理消息')"
        @click="collapsed = !collapsed"
      >
        <Icon :name="collapsed ? 'chevron-right' : 'chevron-down'" :size="13" />
      </button>
      <span class="msg__seq mono">#{{ message.sequence }}</span>
      <BaseBadge :tone="roleTone as any">{{ roleLabel(message.role) }}</BaseBadge>
      <BaseBadge :tone="channelTone as any">{{ channelLabel(message.channel) }}</BaseBadge>
      <BaseBadge v-if="phase" tone="muted" mono>{{ phase === 'request' ? t('request 上下文') : phase === 'response' ? t('response 输出') : phase }}</BaseBadge>
      <span v-if="reasoningHiddenCount && collapsed" class="msg__collapsed-hint">
        <Icon name="brain" :size="12" /> {{ reasoningHiddenCount }} {{ t("个推理相关块 · 默认折叠") }} </span>
      <span class="msg__spacer" />
      <span v-if="message.parent_message_id" class="msg__branch" :title="t('分支自 {0}', message.parent_message_id)">
        <Icon name="branch" :size="12" /> {{ t("branch") }} </span>
      <span class="msg__time" :title="messageDate">{{ messageDate }}</span>
      <button type="button" class="msg__icon-btn" :title='t("在数据详情面板中查看消息")' :aria-label='t("在数据详情面板中查看消息")' @click="inspect">
        <Icon name="panel-right" :size="14" />
      </button>
      <button
        v-if="canDelete"
        type="button"
        class="msg__icon-btn msg__icon-btn--danger"
        :title='t("删除消息")'
        :aria-label='t("删除消息")'
        @click="emit('delete', message)"
      >
        <Icon name="trash" :size="14" />
      </button>
      <CopyButton :text="copyText" :tooltip='t("复制消息可见内容（不包含推理）")' />
    </header>

    <div class="msg__meta-line" :title="`${providerProtocol}${providerModel ? ' / ' + providerModel : ''}`">
      <span v-if="message.parent_message_id" class="msg__parent mono">{{ t("parent:") }} {{ message.parent_message_id.slice(0, 14) }}…</span>
      <span v-if="message.tool_call_ids?.length" class="msg__call-ids">{{ t("tool calls:") }} {{ message.tool_call_ids.join(', ') }}</span>
      <span v-if="providerModel" class="dim">{{ providerModel }}</span>
      <span class="dim">{{ contentPartCount }} {{ t("parts") }}</span>
    </div>

    <div v-if="collapsed" class="msg__collapsed-body">
      <Icon name="brain" :size="14" />
      <span>{{ t("推理消息已折叠。展开后仍会保留“Provider 返回”标记，摘要与完整内容不会混淆。") }}</span>
    </div>
    <div v-else class="msg__body">
      <template v-if="parts.length">
        <ContentPart v-for="part in parts" :key="part.id" :part="part" :call="callFor(part)" />
      </template>
      <div v-else class="msg__empty">{{ t("（该消息没有 Content Parts）") }}</div>
    </div>
  </article>
</template>

<style scoped lang="scss">
.msg {
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface-1);
  overflow: hidden;
  transition: border-color 120ms ease, box-shadow 120ms ease;
  min-width: 0;
}

.msg:hover {
  border-color: var(--border-strong);
}

.msg.is-selected {
  border-color: var(--accent-border);
  box-shadow: 0 0 0 1px var(--accent-border);
}

.msg.is-highlight {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px var(--accent-soft);
}

.msg__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  padding: 8px 10px 5px;
  min-height: 36px;
}

.msg__seq {
  color: var(--text-4);
  font-size: 10px;
  margin-right: 2px;
}

.msg__collapse {
  width: 22px;
  height: 22px;
  display: grid;
  place-items: center;
  border-radius: 4px;
  color: var(--text-3);
}

.msg__collapse:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.msg__collapsed-hint {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--purple);
  font-size: 11px;
}

.msg__spacer {
  flex: 1;
  min-width: 8px;
}

.msg__branch {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--warning);
  font-size: 10.5px;
  font-family: var(--font-mono);
}

.msg__time {
  color: var(--text-4);
  font-size: 10px;
  white-space: nowrap;
}

.msg__icon-btn {
  width: 24px;
  height: 24px;
  display: grid;
  place-items: center;
  border-radius: 4px;
  color: var(--text-3);
}

.msg__icon-btn:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.msg__icon-btn--danger:hover {
  background: var(--danger-soft);
  color: var(--danger);
}

.msg__meta-line {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  padding: 0 12px 7px;
  color: var(--text-4);
  font-size: 10px;
  border-bottom: 1px solid var(--border-subtle);
}

.msg__parent,
.msg__call-ids {
  font-family: var(--font-mono);
  font-size: 9.5px;
  color: var(--warning);
}

.msg__body {
  padding: 11px 12px 12px;
}

.msg__collapsed-body {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 11px 12px 12px;
  color: var(--purple);
  font-size: 11.5px;
  line-height: 1.55;
}

.msg__collapsed-body svg {
  flex-shrink: 0;
  margin-top: 2px;
}

.msg__empty {
  color: var(--text-3);
  font-size: 12px;
  padding: 4px 0;
}

.msg--analysis {
  background: var(--purple-soft);
  border-color: var(--purple-border);
}

.msg--analysis .msg__body {
  background: transparent;
}

.msg--tool {
  border-left: 2px solid var(--info-border);
}

.msg--user {
  border-left: 2px solid var(--accent-border);
}

.msg--system {
  background: var(--surface-inset);
}

.msg--assistant {
  border-left: 2px solid var(--purple-border);
}
</style>
