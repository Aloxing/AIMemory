<script setup lang="ts">
import { t } from '@/i18n'

import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import MessageItem from './MessageItem.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import BaseButton from '@/components/base/BaseButton.vue'
import type { Message, ToolCall } from '@/types/canonical'

const props = withDefaults(
  defineProps<{
    messages: Message[]
    calls?: Record<string, ToolCall>
    selectedId?: string
    targetId?: string
    emptyTitle?: string
    emptyDescription?: string
    canDeleteMessages?: boolean
    hasOlder?: boolean
    loadingOlder?: boolean
  }>(),
  { calls: () => ({}), selectedId: '', targetId: '', emptyTitle: t('暂无消息'), emptyDescription: t('导入 Provider 的原始请求/响应后，Canonical 消息会显示在这里。'), canDeleteMessages: false, hasOlder: false, loadingOlder: false },
)
const emit = defineEmits<{ (e: 'select', message: Message): void; (e: 'delete', message: Message): void; (e: 'load-older'): void }>()

const VIRTUAL_THRESHOLD = 100
const ESTIMATED_HEIGHT = 170
const OVERSCAN = 4

const containerRef = ref<HTMLElement | null>(null)
const virtual = computed(() => props.messages.length > VIRTUAL_THRESHOLD)
const heights = reactive<number[]>([])
const scrollTop = ref(0)
const viewportHeight = ref(600)
const rowEls = new Map<number, HTMLElement>()
let rowObserver: ResizeObserver | null = null
let containerObserver: ResizeObserver | null = null
let rafPending = false

function resetHeights() {
  heights.splice(0, heights.length, ...props.messages.map(() => ESTIMATED_HEIGHT))
}

resetHeights()

const offsets = computed(() => {
  const out: number[] = [0]
  for (let i = 0; i < props.messages.length; i++) {
    out.push(out[i] + (heights[i] ?? ESTIMATED_HEIGHT))
  }
  return out
})

const totalHeight = computed(() => offsets.value[props.messages.length] ?? 0)

function lowerBound(prefix: number[], value: number): number {
  let lo = 0
  let hi = prefix.length - 1
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if (prefix[mid] < value) lo = mid + 1
    else hi = mid
  }
  return lo
}

const visibleIndices = computed<number[]>(() => {
  if (!virtual.value) return props.messages.map((_, i) => i)
  const total = props.messages.length
  const start = Math.max(0, lowerBound(offsets.value, scrollTop.value) - OVERSCAN)
  const end = Math.min(total - 1, lowerBound(offsets.value, scrollTop.value + viewportHeight.value) + OVERSCAN)
  const out: number[] = []
  for (let i = start; i <= end; i++) out.push(i)
  return out
})

function onScroll() {
  if (!virtual.value) return
  if (rafPending) return
  rafPending = true
  requestAnimationFrame(() => {
    rafPending = false
    scrollTop.value = containerRef.value?.scrollTop ?? 0
  })
}

function setRowRef(index: number, el: any) {
  if (!virtual.value) return
  const prev = rowEls.get(index)
  if (prev && prev !== el) rowObserver?.unobserve(prev)
  if (el instanceof HTMLElement) {
    rowEls.set(index, el)
    rowObserver?.observe(el)
  } else {
    rowEls.delete(index)
  }
}

function measureAllVisible() {
  for (const [index, el] of rowEls.entries()) {
    const h = el.getBoundingClientRect().height
    if (h > 0 && Math.abs(h - (heights[index] ?? 0)) > 0.5) heights[index] = h
  }
}

onMounted(() => {
  if (containerRef.value) {
    viewportHeight.value = containerRef.value.clientHeight || 600
    containerObserver = new ResizeObserver(() => {
      viewportHeight.value = containerRef.value?.clientHeight || 600
    })
    containerObserver.observe(containerRef.value)
  }
  if (typeof ResizeObserver !== 'undefined') {
    rowObserver = new ResizeObserver((entries) => {
      for (const entry of entries) {
        const el = entry.target as HTMLElement
        const index = Number(el.dataset.virtualIndex)
        if (!Number.isFinite(index)) continue
        const h = el.getBoundingClientRect().height
        if (h > 0 && Math.abs(h - (heights[index] ?? 0)) > 0.5) heights[index] = h
      }
    })
    nextTick(measureAllVisible)
  }
  if (props.targetId) void scrollToMessage(props.targetId)
})

onBeforeUnmount(() => {
  rowObserver?.disconnect()
  containerObserver?.disconnect()
  rowEls.clear()
})

watch(
  () => props.messages.length,
  (n) => {
    if (heights.length > n) heights.splice(n)
    else for (let i = heights.length; i < n; i++) heights.push(ESTIMATED_HEIGHT)
    if (!virtual.value) return
    if (heights.length === 0) resetHeights()
    nextTick(measureAllVisible)
  },
)

watch(virtual, (isVirtual) => {
  if (isVirtual) {
    resetHeights()
    rowEls.clear()
    nextTick(() => {
      measureAllVisible()
      if (props.targetId) void scrollToMessage(props.targetId)
    })
  } else {
    rowEls.clear()
  }
})

watch(
  () => props.targetId,
  async (id) => {
    if (!id) return
    await nextTick()
    await scrollToMessage(id)
  },
)

async function scrollToMessage(id: string): Promise<void> {
  if (!id) return
  const index = props.messages.findIndex((m) => m.id === id)
  if (index < 0) return
  const container = containerRef.value
  if (!container) return
  if (!virtual.value) {
    const el = document.getElementById(`message-${id}`)
    el?.scrollIntoView({ block: 'center', behavior: 'smooth' })
    return
  }
  const top = Math.max(0, (offsets.value[index] ?? 0) - 80)
  container.scrollTop = top
  scrollTop.value = top
  await nextTick()
  const el = document.getElementById(`message-${id}`)
  if (el) {
    el.scrollIntoView({ block: 'center' })
  }
  // heights may still be settling; one more pass after layout/measurement
  await nextTick()
  const again = document.getElementById(`message-${id}`)
  again?.scrollIntoView({ block: 'center' })
}

async function scrollToBottom(): Promise<void> {
  const container = containerRef.value
  if (!container) return
  await nextTick()
  container.scrollTop = container.scrollHeight
  scrollTop.value = container.scrollTop
  await nextTick()
  container.scrollTop = container.scrollHeight
  scrollTop.value = container.scrollTop
}

defineExpose({ scrollToMessage, scrollToBottom })

function onSelect(message: Message) {
  emit('select', message)
}

function canDeleteMessage(message: Message) {
  return props.canDeleteMessages && !message.run_id
}

function onDelete(message: Message) {
  emit('delete', message)
}
</script>

<template>
  <div ref="containerRef" class="timeline scroll-y" @scroll.passive="onScroll">
    <div v-if="hasOlder" class="timeline__older">
      <BaseButton size="sm" icon="chevron-up" :loading="loadingOlder" @click="emit('load-older')">{{ t("加载更早消息") }}</BaseButton>
    </div>
    <template v-if="messages.length">
      <div v-if="virtual" class="timeline__virtual" :style="{ height: `${totalHeight}px` }">
        <div
          v-for="index in visibleIndices"
          :key="messages[index].id"
          class="timeline__row timeline__row--absolute"
          :style="{ transform: `translateY(${offsets[index]}px)` }"
          :data-virtual-index="index"
          :ref="(el) => setRowRef(index, el)"
        >
          <MessageItem
            :message="messages[index]"
            :calls="calls"
            :selected="selectedId === messages[index].id"
            :highlight="targetId === messages[index].id"
            :can-delete="canDeleteMessage(messages[index])"
            @select="onSelect"
            @delete="onDelete"
          />
        </div>
      </div>
      <template v-else>
        <div v-for="message in messages" :key="message.id" class="timeline__row">
          <MessageItem
            :message="message"
            :calls="calls"
            :selected="selectedId === message.id"
            :highlight="targetId === message.id"
            :can-delete="canDeleteMessage(message)"
            @select="onSelect"
            @delete="onDelete"
          />
        </div>
      </template>
    </template>
    <EmptyState v-else icon="message" :title="emptyTitle" :description="emptyDescription" />
  </div>
</template>

<style scoped lang="scss">
.timeline {
  height: 100%;
  min-height: 0;
  padding: 12px 14px 20px;
  position: relative;
  overflow-y: auto;
  overflow-x: hidden;
}

.timeline__virtual {
  position: relative;
  width: 100%;
}

.timeline__row {
  min-width: 0;
}

.timeline__older {
  display: flex;
  justify-content: center;
  padding-bottom: 10px;
}

.timeline__row:not(.timeline__row--absolute) {
  padding-bottom: 9px;
}

.timeline__row--absolute {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  padding-bottom: 9px;
  will-change: transform;
}
</style>
