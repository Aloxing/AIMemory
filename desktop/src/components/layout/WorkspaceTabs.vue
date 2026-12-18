<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Icon from '@/components/base/Icon.vue'
import { useWorkspace } from '@/composables/useWorkspace'

const { app, closeTab, activateTab } = useWorkspace()
const scroller = ref<HTMLDivElement | null>(null)
const canScrollLeft = ref(false)
const canScrollRight = ref(false)
let resizeObserver: ResizeObserver | null = null

function onMiddleClick(key: string, event: MouseEvent) {
  if (event.button === 1) {
    event.preventDefault()
    void closeTab(key)
  }
}

function updateScrollState() {
  const el = scroller.value
  if (!el) return
  const maxScroll = el.scrollWidth - el.clientWidth
  canScrollLeft.value = el.scrollLeft > 1
  canScrollRight.value = maxScroll > 1 && el.scrollLeft < maxScroll - 1
}

function scrollActiveIntoView(behavior: ScrollBehavior = 'smooth') {
  const el = scroller.value
  if (!el) return
  const active = el.querySelector<HTMLElement>('.wtab.is-active')
  if (!active) return
  const activeRect = active.getBoundingClientRect()
  const viewportRect = el.getBoundingClientRect()
  if (activeRect.left < viewportRect.left) {
    el.scrollTo({ left: Math.max(0, el.scrollLeft - (viewportRect.left - activeRect.left) - 8), behavior })
  } else if (activeRect.right > viewportRect.right) {
    el.scrollTo({ left: el.scrollLeft + (activeRect.right - viewportRect.right) + 8, behavior })
  }
}

function scrollTabs(direction: -1 | 1) {
  const el = scroller.value
  if (!el) return
  el.scrollBy({ left: direction * Math.max(220, Math.round(el.clientWidth * 0.75)), behavior: 'smooth' })
}

function scheduleScrollState() {
  void nextTick(() => {
    updateScrollState()
    // Let the tab DOM and reactive arrow state settle before aligning the
    // active tab.
    void nextTick(() => {
      scrollActiveIntoView()
      updateScrollState()
    })
  })
}

function onWindowResize() {
  updateScrollState()
  scrollActiveIntoView('auto')
}

watch(
  () => `${app.activeTabKey}\u0000${app.tabs.map((tab) => `${tab.key}:${tab.title}`).join('\u0000')}`,
  scheduleScrollState,
)

onMounted(() => {
  void nextTick(() => {
    updateScrollState()
    scrollActiveIntoView('auto')
    updateScrollState()
  })
  resizeObserver = new ResizeObserver(updateScrollState)
  if (scroller.value) resizeObserver.observe(scroller.value)
  window.addEventListener('resize', onWindowResize)
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
  window.removeEventListener('resize', onWindowResize)
})
</script>

<template>
  <div class="workspace-tabs">
    <button
      type="button"
      class="workspace-tabs__nav"
      :class="{ 'is-hidden': !canScrollLeft }"
      :disabled="!canScrollLeft"
      :aria-hidden="!canScrollLeft"
      title="向左滚动标签"
      aria-label="向左滚动标签"
      @click="scrollTabs(-1)"
    >
      <Icon name="chevron-left" :size="13" />
    </button>
    <div
      ref="scroller"
      class="workspace-tabs__scroll"
      role="tablist"
      aria-label="工作区标签"
      @scroll="updateScrollState"
    >
      <button
        v-for="tab in app.tabs"
        :key="tab.key"
        type="button"
        class="wtab"
        :class="{ 'is-active': tab.key === app.activeTabKey }"
        role="tab"
        :aria-selected="tab.key === app.activeTabKey"
        :title="tab.title"
        @click="activateTab(tab.key)"
        @mouseup="onMiddleClick(tab.key, $event)"
      >
        <Icon :name="tab.icon || 'file'" :size="13" class="wtab__icon" />
        <span class="wtab__title">{{ tab.title }}</span>
        <span
          v-if="tab.closable"
          class="wtab__close"
          role="button"
          aria-label="关闭标签"
          @click.stop="closeTab(tab.key)"
        >
          <Icon name="x" :size="11" />
        </span>
      </button>
    </div>
    <button
      type="button"
      class="workspace-tabs__nav"
      :class="{ 'is-hidden': !canScrollRight }"
      :disabled="!canScrollRight"
      :aria-hidden="!canScrollRight"
      title="向右滚动标签"
      aria-label="向右滚动标签"
      @click="scrollTabs(1)"
    >
      <Icon name="chevron-right" :size="13" />
    </button>
    <div class="workspace-tabs__hint">
      <span>{{ app.tabs.length }} 个标签</span>
    </div>
  </div>
</template>

<style scoped lang="scss">
.workspace-tabs {
  display: flex;
  align-items: flex-end;
  gap: 4px;
  height: 34px;
  padding: 0 10px;
  background: var(--bg-tabs);
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
  min-width: 0;
}

.workspace-tabs__scroll {
  display: flex;
  align-items: flex-end;
  gap: 1px;
  flex: 1;
  min-width: 0;
  height: 100%;
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
}

.workspace-tabs__scroll::-webkit-scrollbar {
  display: none;
}

.workspace-tabs__nav {
  width: 22px;
  height: 26px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  margin-bottom: 3px;
  border-radius: var(--radius-sm);
  color: var(--text-3);
}

.workspace-tabs__nav:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.workspace-tabs__nav.is-hidden {
  visibility: hidden;
  pointer-events: none;
}

.wtab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 8px 0 10px;
  border-radius: 5px 5px 0 0;
  color: var(--text-3);
  font-size: 12px;
  max-width: 190px;
  position: relative;
  flex-shrink: 0;
  transition: color 110ms ease, background 110ms ease;
}

.wtab:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.wtab.is-active {
  background: var(--bg-main);
  color: var(--text-1);
  border: 1px solid var(--border);
  border-bottom-color: var(--bg-main);
  height: 32px;
  margin-bottom: -1px;
  font-weight: 600;
}

.wtab.is-active::before {
  content: '';
  position: absolute;
  left: 9px;
  right: 9px;
  top: 0;
  height: 2px;
  border-radius: 0 0 2px 2px;
  background: var(--accent);
}

.wtab__icon {
  opacity: 0.8;
  flex-shrink: 0;
}

.wtab__title {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.wtab__close {
  width: 17px;
  height: 17px;
  display: grid;
  place-items: center;
  border-radius: 3px;
  color: var(--text-4);
  margin-left: 1px;
  flex-shrink: 0;
}

.wtab__close:hover {
  background: var(--surface-3);
  color: var(--text-1);
}

.workspace-tabs__hint {
  font-size: 10.5px;
  color: var(--text-4);
  padding-bottom: 7px;
  white-space: nowrap;
  flex-shrink: 0;
  padding-left: 4px;
}
</style>
