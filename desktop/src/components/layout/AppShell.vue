<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { useShortcut } from '@/composables/useShortcut'
import { useLiveDataSync } from '@/composables/useLiveDataSync'
import Topbar from './Topbar.vue'
import Sidebar from './Sidebar.vue'
import WorkspaceTabs from './WorkspaceTabs.vue'
import Inspector from './Inspector.vue'
import Statusbar from './Statusbar.vue'
import GlobalSearchDialog from '@/components/common/GlobalSearchDialog.vue'

const app = useAppStore()
const route = useRoute()
const dragging = ref<'sidebar' | 'inspector' | null>(null)

const isInbox = computed(() => route.name === 'inbox')
const showInspector = computed(() => !isInbox.value && app.layout.inspectorVisible)

const gridStyle = computed(() => {
  const sidebar = `${app.sidebarWidth}px`
  if (showInspector.value) {
    return {
      gridTemplateColumns: `${sidebar} minmax(0, 1fr) ${app.layout.inspectorWidth}px`,
      gridTemplateAreas: '"sidebar topbar topbar" "sidebar main inspector" "status status status"',
    }
  }
  return {
    gridTemplateColumns: `${sidebar} minmax(0, 1fr)`,
    gridTemplateAreas: '"sidebar topbar" "sidebar main" "status status"',
  }
})

function startResize(side: 'sidebar' | 'inspector', event: PointerEvent) {
  event.preventDefault()
  dragging.value = side
  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none'
  window.addEventListener('pointermove', onPointerMove)
  window.addEventListener('pointerup', stopResize, { once: true })
}

function onPointerMove(event: PointerEvent) {
  if (dragging.value === 'sidebar') {
    app.setSidebarWidth(event.clientX)
  } else if (dragging.value === 'inspector') {
    app.setInspectorWidth(window.innerWidth - event.clientX)
  }
}

function stopResize() {
  dragging.value = null
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
  window.removeEventListener('pointermove', onPointerMove)
}

onBeforeUnmount(stopResize)

useLiveDataSync()

useShortcut('k', (event) => {
  event.preventDefault()
  app.globalSearchOpen = true
}, { ctrl: true, allowInInput: true })

useShortcut('b', (event) => {
  event.preventDefault()
  app.toggleSidebar()
}, { ctrl: true })

useShortcut('j', (event) => {
  event.preventDefault()
  app.toggleInspector()
}, { ctrl: true })
</script>

<template>
  <div class="app-shell" :class="{ 'is-dragging': dragging }" :style="gridStyle">
    <Topbar />
    <div class="sidebar-wrap">
      <Sidebar />
      <div
        v-if="!app.layout.sidebarCollapsed"
        class="resizer resizer--sidebar"
        title="拖动调整侧栏宽度"
        @pointerdown="startResize('sidebar', $event)"
      />
    </div>
    <main class="workspace">
      <WorkspaceTabs v-if="app.tabs.length > 1" />
      <div class="workspace__view">
        <router-view v-slot="{ Component }">
          <keep-alive :max="30">
            <component :is="Component" :key="$route.path" />
          </keep-alive>
        </router-view>
      </div>
    </main>
    <div v-if="showInspector" class="inspector-wrap">
      <div class="resizer resizer--inspector" title="拖动调整 Inspector 宽度" @pointerdown="startResize('inspector', $event)" />
      <Inspector />
    </div>
    <Statusbar />
    <GlobalSearchDialog v-model="app.globalSearchOpen" />
    <div v-if="dragging" class="drag-shield" />
  </div>
</template>

<style scoped lang="scss">
.app-shell {
  display: grid;
  grid-template-rows: 48px minmax(0, 1fr) 28px;
  height: 100vh;
  width: 100vw;
  overflow: hidden;
  background: var(--bg-app);
}

.sidebar-wrap,
.inspector-wrap {
  position: relative;
  min-width: 0;
  min-height: 0;
  height: 100%;
  overflow: hidden;
}

.sidebar-wrap {
  grid-area: sidebar;
}

.inspector-wrap {
  grid-area: inspector;
}

.workspace {
  grid-area: main;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: var(--bg-main);
}

.workspace__view {
  flex: 1;
  min-height: 0;
  min-width: 0;
  overflow: hidden;
  position: relative;
}

.resizer {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 6px;
  z-index: 15;
  cursor: col-resize;
  touch-action: none;
}

.resizer::after {
  content: '';
  position: absolute;
  top: 0;
  bottom: 0;
  width: 1px;
  background: transparent;
  transition: background 120ms ease;
}

.resizer:hover::after {
  background: var(--accent-border);
}

.resizer--sidebar {
  right: -2px;
}

.resizer--sidebar::after {
  right: 2px;
}

.resizer--inspector {
  left: -3px;
}

.resizer--inspector::after {
  left: 2px;
}

.is-dragging {
  cursor: col-resize;
}

.drag-shield {
  position: fixed;
  inset: 0;
  z-index: 999;
  cursor: col-resize;
}
</style>
