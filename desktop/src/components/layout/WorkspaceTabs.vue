<script setup lang="ts">
import { t } from '@/i18n'

import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Icon from '@/components/base/Icon.vue'
import { useWorkspace } from '@/composables/useWorkspace'
import { useShortcut } from '@/composables/useShortcut'
import type { WorkspaceTab } from '@/stores/app'

const { app, closeTab, activateTab, closeAllTabs, closeOtherTabs } = useWorkspace()
const route = useRoute()
const router = useRouter()
const scroller = ref<HTMLDivElement | null>(null)
const canScrollLeft = ref(false)
const canScrollRight = ref(false)
const canGoBack = ref(false)
const tabMenu = ref({ open: false, x: 0, y: 0, tabKey: '' })
const menuRef = ref<HTMLDivElement | null>(null)
const canCloseAll = computed(() => app.tabs.some((tab) => tab.closable))
const canCloseOthers = computed(() => app.tabs.some((tab) => tab.closable && tab.key !== tabMenu.value.tabKey))
let resizeObserver: ResizeObserver | null = null

function updateHistoryAvailability() {
  const state = window.history.state as { back?: unknown } | null
  canGoBack.value = Boolean(state && typeof state.back === 'string' && state.back.length > 0)
}

function goBack() {
  if (!canGoBack.value) return
  router.back()
}

function closeTabMenu() {
  if (!tabMenu.value.open) return
  tabMenu.value = { ...tabMenu.value, open: false }
}

function openTabMenu(tab: WorkspaceTab, event: MouseEvent) {
  event.preventDefault()
  event.stopPropagation()
  tabMenu.value = { open: true, x: event.clientX, y: event.clientY, tabKey: tab.key }
  void nextTick(() => {
    const menu = menuRef.value
    if (!menu) return
    const rect = menu.getBoundingClientRect()
    tabMenu.value = {
      ...tabMenu.value,
      x: Math.max(8, Math.min(event.clientX, window.innerWidth - rect.width - 8)),
      y: Math.max(8, Math.min(event.clientY, window.innerHeight - rect.height - 8)),
    }
  })
}

async function closeAllFromMenu() {
  if (!canCloseAll.value) return
  closeTabMenu()
  await closeAllTabs()
}

async function closeOthersFromMenu() {
  const key = tabMenu.value.tabKey
  if (!key || !canCloseOthers.value) return
  closeTabMenu()
  await closeOtherTabs(key)
}

function onDocumentPointerDown(event: PointerEvent) {
  if (!tabMenu.value.open) return
  const target = event.target
  if (target instanceof Node && menuRef.value?.contains(target)) return
  closeTabMenu()
}

function onDocumentKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') closeTabMenu()
}

useShortcut(
  'arrowleft',
  (event) => {
    if (!canGoBack.value) return
    event.preventDefault()
    router.back()
  },
  { alt: true },
)

function onMiddleClick(key: string, event: MouseEvent) {
  if (event.button === 1) {
    event.preventDefault()
    void closeTab(key)
  }
}

function updateScrollState() {
  if (tabMenu.value.open) closeTabMenu()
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
  closeTabMenu()
  updateScrollState()
  scrollActiveIntoView('auto')
}

watch(
  () => `${app.activeTabKey}\u0000${app.tabs.map((tab) => `${tab.key}:${tab.title}`).join('\u0000')}`,
  scheduleScrollState,
)

watch(
  () => route.fullPath,
  () => {
    closeTabMenu()
    void nextTick(updateHistoryAvailability)
  },
  { flush: 'post' },
)

onMounted(() => {
  void nextTick(() => {
    updateHistoryAvailability()
    updateScrollState()
    scrollActiveIntoView('auto')
    updateScrollState()
  })
  resizeObserver = new ResizeObserver(updateScrollState)
  if (scroller.value) resizeObserver.observe(scroller.value)
  window.addEventListener('resize', onWindowResize)
  document.addEventListener('pointerdown', onDocumentPointerDown)
  document.addEventListener('keydown', onDocumentKeydown)
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
  window.removeEventListener('resize', onWindowResize)
  document.removeEventListener('pointerdown', onDocumentPointerDown)
  document.removeEventListener('keydown', onDocumentKeydown)
})
</script>

<template>
  <div class="workspace-tabs">
    <button
      type="button"
      class="workspace-tabs__back"
      :disabled="!canGoBack"
      :title="canGoBack ? t('返回上一页 (Alt+←)') : t('没有可返回的页面')"
      :aria-label='t("返回上一页")'
      @click="goBack"
    >
      <Icon name="arrow-left" :size="15" />
    </button>
    <span class="workspace-tabs__divider" aria-hidden="true" />
    <div class="workspace-tabs__strip">
      <button
        type="button"
        class="workspace-tabs__nav"
        :class="{ 'is-hidden': !canScrollLeft }"
        :disabled="!canScrollLeft"
        :aria-hidden="!canScrollLeft"
        :title='t("向左滚动标签")'
        :aria-label='t("向左滚动标签")'
        @click="scrollTabs(-1)"
      >
        <Icon name="chevron-left" :size="13" />
      </button>
      <div
        ref="scroller"
        class="workspace-tabs__scroll"
        role="tablist"
        :aria-label='t("工作区标签")'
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
          @contextmenu.prevent.stop="openTabMenu(tab, $event)"
        >
          <Icon :name="tab.icon || 'file'" :size="13" class="wtab__icon" />
          <span class="wtab__title">{{ tab.title }}</span>
          <span
            v-if="tab.closable"
            class="wtab__close"
            role="button"
            :aria-label='t("关闭标签")'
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
        :title='t("向右滚动标签")'
        :aria-label='t("向右滚动标签")'
        @click="scrollTabs(1)"
      >
        <Icon name="chevron-right" :size="13" />
      </button>
    </div>
    <span class="workspace-tabs__count">{{ app.tabs.length }} {{ t("个标签") }}</span>
    <Teleport to="body">
      <div
        v-if="tabMenu.open"
        ref="menuRef"
        class="tab-context-menu"
        role="menu"
        :aria-label='t("标签操作")'
        :style="{ left: `${tabMenu.x}px`, top: `${tabMenu.y}px` }"
        @contextmenu.prevent
        @pointerdown.stop
      >
        <button
          type="button"
          class="tab-context-menu__item"
          role="menuitem"
          :disabled="!canCloseAll"
          @click="closeAllFromMenu"
        >
          <Icon name="trash" :size="14" />
          <span>{{ t("清空所有标签") }}</span>
        </button>
        <button
          type="button"
          class="tab-context-menu__item"
          role="menuitem"
          :disabled="!canCloseOthers"
          @click="closeOthersFromMenu"
        >
          <Icon name="x" :size="14" />
          <span>{{ t("关闭其它标签") }}</span>
        </button>
      </div>
    </Teleport>
  </div>
</template>

<style scoped lang="scss">
.workspace-tabs {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 40px;
  padding: 0 10px;
  background: var(--bg-tabs);
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
  min-width: 0;
  user-select: none;
}

.workspace-tabs__back {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  flex-shrink: 0;
  border: 1px solid transparent;
  border-radius: 7px;
  color: var(--text-2);
  background: transparent;
  transition: background 110ms ease, border-color 110ms ease, color 110ms ease;
}

.workspace-tabs__back:hover:not(:disabled) {
  background: var(--surface-2);
  border-color: var(--border-subtle);
  color: var(--text-1);
}

.workspace-tabs__back:disabled {
  opacity: 0.32;
  cursor: default;
}

.workspace-tabs__divider {
  width: 1px;
  height: 18px;
  flex-shrink: 0;
  background: var(--border);
}

.workspace-tabs__strip {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: 1;
  min-width: 0;
  height: 100%;
}

.workspace-tabs__scroll {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: 1;
  min-width: 0;
  height: 100%;
  padding: 0 2px;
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
  border-radius: 6px;
  color: var(--text-4);
  transition: background 110ms ease, color 110ms ease, opacity 110ms ease;
}

.workspace-tabs__nav:hover:not(:disabled) {
  background: var(--surface-2);
  color: var(--text-1);
}

.workspace-tabs__nav.is-hidden {
  opacity: 0;
  visibility: hidden;
  pointer-events: none;
}

.wtab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  max-width: 200px;
  padding: 0 7px 0 10px;
  border: 1px solid transparent;
  border-radius: 8px;
  color: var(--text-3);
  font-size: 12px;
  position: relative;
  flex-shrink: 0;
  transition: color 110ms ease, background 110ms ease, border-color 110ms ease, box-shadow 110ms ease;
}

.wtab:hover {
  background: var(--surface-2);
  color: var(--text-2);
}

.wtab.is-active {
  background: var(--surface-1);
  border-color: var(--border-strong);
  color: var(--text-1);
  font-weight: 600;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.16);
}

.wtab.is-active::before {
  content: '';
  position: absolute;
  left: 9px;
  right: 9px;
  bottom: 0;
  height: 2px;
  border-radius: 2px;
  background: var(--accent);
  opacity: 0.88;
}

.wtab__icon {
  opacity: 0.8;
  flex-shrink: 0;
  transition: color 110ms ease, opacity 110ms ease;
}

.wtab.is-active .wtab__icon {
  opacity: 1;
  color: var(--accent-strong);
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
  transition: background 110ms ease, color 110ms ease;
}

.wtab__close:hover {
  background: var(--surface-3);
  color: var(--text-1);
}

.workspace-tabs__count {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 8px;
  flex-shrink: 0;
  border: 1px solid var(--border-subtle);
  border-radius: 999px;
  background: var(--surface-2);
  color: var(--text-4);
  font-size: 10.5px;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.tab-context-menu {
  position: fixed;
  z-index: 2000;
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 176px;
  padding: 5px;
  border: 1px solid var(--border-strong);
  border-radius: 9px;
  background: var(--surface-1);
  box-shadow: var(--shadow-md);
  user-select: none;
}

.tab-context-menu__item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  height: 30px;
  padding: 0 9px;
  border-radius: 6px;
  color: var(--text-2);
  font-size: 12px;
  text-align: left;
  transition: background 100ms ease, color 100ms ease;
}

.tab-context-menu__item:hover:not(:disabled) {
  background: var(--surface-2);
  color: var(--text-1);
}

.tab-context-menu__item:disabled {
  opacity: 0.35;
  cursor: default;
}

.workspace-tabs__back:focus-visible,
.workspace-tabs__nav:focus-visible,
.wtab:focus-visible {
  outline: 2px solid var(--border-focus);
  outline-offset: 1px;
}
</style>
