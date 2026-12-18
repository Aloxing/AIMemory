<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'
import Icon from '@/components/base/Icon.vue'

interface NavItem {
  label: string
  path: string
  icon: string
  exact?: boolean
}

interface NavGroup {
  title: string
  items: NavItem[]
}

const groups: NavGroup[] = [
  {
    title: '工作区',
    items: [
      { label: '总览', path: '/', icon: 'dashboard', exact: true },
      { label: '分析', path: '/insights', icon: 'bar-chart' },
      { label: '项目', path: '/projects', icon: 'folder' },
      { label: '对话', path: '/conversations', icon: 'message' },
      { label: '知识', path: '/knowledge', icon: 'book' },
      { label: '上下文', path: '/context', icon: 'layers' },
    ],
  },
  {
    title: '模型与协议',
    items: [
      { label: '模型中心', path: '/models', icon: 'cpu' },
      { label: '协议浏览器', path: '/protocols', icon: 'braces' },
      { label: '模型运行', path: '/runs', icon: 'play2' },
      { label: '推理', path: '/reasoning', icon: 'brain' },
      { label: '工具调用', path: '/tools', icon: 'wrench' },
    ],
  },
  {
    title: '平台',
    items: [{ label: 'API 与 MCP', path: '/api', icon: 'key' }],
  },
]

const quickActions = [
  { label: '新建知识', path: '/knowledge?new=1', icon: 'book' },
  { label: '新建项目', path: '/projects?new=1', icon: 'folder' },
  { label: '导入对话', path: '/conversations?import=1', icon: 'upload' },
]

const app = useAppStore()
const route = useRoute()
const router = useRouter()

const collapsed = computed(() => app.layout.sidebarCollapsed)
const quickOpen = ref(false)
const quickRef = ref<HTMLElement | null>(null)

function isActive(item: NavItem): boolean {
  if (item.exact) return route.path === item.path
  return route.path === item.path || route.path.startsWith(`${item.path}/`)
}

function navigate(path: string) {
  quickOpen.value = false
  void router.push(path)
}

function toggleQuick() {
  quickOpen.value = !quickOpen.value
}

function onDocumentClick(event: MouseEvent) {
  if (!quickOpen.value) return
  const target = event.target as Node | null
  if (target && quickRef.value?.contains(target)) return
  quickOpen.value = false
}

onMounted(() => document.addEventListener('click', onDocumentClick))
onBeforeUnmount(() => document.removeEventListener('click', onDocumentClick))
</script>

<template>
  <aside class="sidebar" :class="{ 'sidebar--collapsed': collapsed }">
    <div class="brand" data-tauri-drag-region="deep">
      <div class="brand__mark">
        <img src="/favicon.png" alt="" aria-hidden="true" />
      </div>
      <span v-if="!collapsed" class="brand__name">AIMemory</span>
    </div>

    <div class="quick-row" ref="quickRef">
      <button
        type="button"
        class="quick-create"
        :title="collapsed ? '快速创建' : undefined"
        aria-label="快速创建"
        :aria-expanded="quickOpen"
        aria-haspopup="menu"
        @click.stop="toggleQuick"
      >
        <span class="quick-create__plus"><Icon name="plus" :size="14" /></span>
        <span v-if="!collapsed" class="quick-create__label">快速创建</span>
      </button>
      <button
        type="button"
        class="quick-inbox"
        title="收件箱"
        aria-label="收件箱"
        @click="navigate('/inbox')"
      >
        <Icon name="inbox" :size="16" />
      </button>

      <div v-if="quickOpen" class="quick-menu" role="menu" @click.stop>
        <button
          v-for="action in quickActions"
          :key="action.path"
          type="button"
          class="quick-menu__item"
          role="menuitem"
          @click="navigate(action.path)"
        >
          <Icon :name="action.icon" :size="15" />
          <span>{{ action.label }}</span>
        </button>
      </div>
    </div>

    <nav class="sidebar__nav scroll-y" aria-label="主导航">
      <section v-for="group in groups" :key="group.title" class="nav-group">
        <div v-if="!collapsed" class="nav-group__title">{{ group.title }}</div>
        <div v-else class="nav-group__rule" />
        <button
          v-for="item in group.items"
          :key="item.path"
          type="button"
          class="nav-item"
          :class="{ 'is-active': isActive(item) }"
          :title="collapsed ? item.label : undefined"
          :aria-label="item.label"
          :aria-current="isActive(item) ? 'page' : undefined"
          @click="navigate(item.path)"
        >
          <Icon :name="item.icon" :size="16" class="nav-item__icon" />
          <span v-if="!collapsed" class="nav-item__label">{{ item.label }}</span>
        </button>
      </section>
    </nav>

    <div class="sidebar__foot">
      <button
        type="button"
        class="sidebar-link"
        :class="{ 'is-active': route.path.startsWith('/settings') }"
        :title="collapsed ? '设置' : undefined"
        aria-label="设置"
        @click="navigate('/settings')"
      >
        <Icon name="settings" :size="16" />
        <span v-if="!collapsed">设置</span>
      </button>
      <button
        type="button"
        class="sidebar-link"
        :title="collapsed ? '帮助' : undefined"
        aria-label="帮助"
        @click="navigate('/settings?section=about')"
      >
        <Icon name="info" :size="16" />
        <span v-if="!collapsed">帮助</span>
      </button>
      <button
        type="button"
        class="sidebar-link"
        :title="collapsed ? '全局搜索 (Ctrl K)' : undefined"
        aria-label="全局搜索"
        @click="app.globalSearchOpen = true"
      >
        <Icon name="search" :size="16" />
        <span v-if="!collapsed">搜索</span>
      </button>

      <button
        type="button"
        class="profile"
        title="本机工作区设置"
        aria-label="本机工作区设置"
        @click="navigate('/settings')"
      >
        <span class="profile__avatar">
          <img src="/favicon.png" alt="" aria-hidden="true" />
        </span>
        <span v-if="!collapsed" class="profile__text">
          <span class="profile__name">本机工作区</span>
          <span class="profile__sub">Local-first memory</span>
        </span>
        <Icon v-if="!collapsed" name="chevrons-up-down" :size="13" class="profile__chevrons" />
      </button>
    </div>
  </aside>
</template>

<style scoped lang="scss">
.sidebar {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  height: 100%;
  background: var(--bg-sidebar);
  border-right: 1px solid var(--border-subtle);
  user-select: none;
}

.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 58px;
  padding: 0 18px;
  flex-shrink: 0;
  cursor: default;
}

.brand__mark {
  width: 28px;
  height: 28px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
}

.brand__mark img {
  width: 100%;
  height: 100%;
  display: block;
  object-fit: contain;
}

.brand__name {
  font-size: 15px;
  font-weight: 700;
  letter-spacing: -0.02em;
  color: var(--text-1);
}

.quick-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 14px 14px;
  flex-shrink: 0;
}

.quick-create {
  flex: 1;
  min-width: 0;
  height: 36px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 0 14px;
  border-radius: 9px;
  background: var(--accent);
  color: var(--accent-contrast);
  font-size: 13px;
  font-weight: 650;
  transition: background 120ms ease, filter 120ms ease;
}

.quick-create:hover {
  background: var(--accent-strong);
}

.quick-create__plus {
  width: 20px;
  height: 20px;
  display: grid;
  place-items: center;
  border-radius: 50%;
  background: rgba(0, 0, 0, 0.16);
  flex-shrink: 0;
}

.quick-create__label {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.quick-inbox {
  width: 36px;
  height: 36px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--surface-2);
  color: var(--text-2);
  transition: background 120ms ease, color 120ms ease, border-color 120ms ease;
}

.quick-inbox:hover {
  background: var(--surface-3);
  border-color: var(--border-strong);
  color: var(--text-1);
}

.quick-menu {
  position: absolute;
  top: 48px;
  left: 14px;
  z-index: 80;
  width: 204px;
  padding: 6px;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: var(--surface-2);
  box-shadow: var(--shadow-md);
}

.quick-menu__item {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  height: 34px;
  padding: 0 10px;
  border-radius: var(--radius-sm);
  color: var(--text-2);
  font-size: 12.5px;
  text-align: left;
}

.quick-menu__item:hover {
  background: var(--surface-3);
  color: var(--text-1);
}

.sidebar__nav {
  flex: 1;
  padding: 0 10px 10px;
  overflow-y: auto;
}

.nav-group {
  margin-bottom: 14px;
}

.nav-group__title {
  padding: 10px 10px 6px;
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.04em;
  color: var(--text-4);
}

.nav-group__rule {
  height: 1px;
  margin: 10px 8px;
  background: var(--border-subtle);
}

.nav-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 34px;
  padding: 0 10px;
  margin: 2px 0;
  border-radius: 8px;
  color: var(--text-2);
  font-size: 13px;
  font-weight: 500;
  transition: background 130ms ease, color 130ms ease;
  text-align: left;
}

.nav-item:hover {
  background: var(--surface-hover);
  color: var(--text-1);
}

.nav-item.is-active {
  background: var(--accent-soft);
  color: var(--accent-strong);
  font-weight: 600;
}

.nav-item__icon {
  flex-shrink: 0;
  opacity: 0.9;
}

.nav-item__label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sidebar--collapsed .nav-item {
  justify-content: center;
  padding: 0;
  width: 40px;
  height: 40px;
  margin: 2px auto;
  border-radius: 10px;
}

.sidebar--collapsed .sidebar__nav {
  padding: 2px 0 8px;
}

.sidebar--collapsed .nav-group {
  margin-bottom: 10px;
}

.sidebar--collapsed .nav-item.is-active::before {
  content: '';
  position: absolute;
  left: -12px;
  top: 11px;
  width: 2px;
  height: 18px;
  border-radius: 0 2px 2px 0;
  background: var(--accent);
}

.sidebar--collapsed .nav-item__icon {
  width: 18px;
  height: 18px;
}

.sidebar--collapsed .brand {
  justify-content: center;
  padding: 0;
}

.sidebar--collapsed .quick-row {
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 2px 0 10px;
}

.sidebar--collapsed .quick-create,
.sidebar--collapsed .quick-inbox {
  width: 38px;
  height: 38px;
  flex: 0 0 auto;
  padding: 0;
}

.sidebar--collapsed .quick-menu {
  left: 58px;
}

.sidebar__foot {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 12px 10px 14px;
  border-top: 1px solid var(--border-subtle);
  flex-shrink: 0;
}

.sidebar-link {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 32px;
  padding: 0 10px;
  border-radius: 8px;
  color: var(--text-3);
  font-size: 12.5px;
  text-align: left;
  transition: background 120ms ease, color 120ms ease;
}

.sidebar-link:hover,
.sidebar-link.is-active {
  background: var(--surface-hover);
  color: var(--text-1);
}

.profile {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  margin-top: 8px;
  padding: 10px 10px 2px 6px;
  border-top: 1px solid var(--border-subtle);
  border-radius: 0;
  text-align: left;
}

.profile:hover .profile__name {
  color: var(--text-1);
}

.profile__avatar {
  width: 28px;
  height: 28px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--surface-3);
  overflow: hidden;
}

.profile__avatar img {
  width: 22px;
  height: 22px;
  object-fit: contain;
}

.profile__text {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
  gap: 1px;
}

.profile__name {
  color: var(--text-2);
  font-size: 12.5px;
  font-weight: 600;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.profile__sub {
  color: var(--text-4);
  font-size: 10.5px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.profile__chevrons {
  color: var(--text-4);
  flex-shrink: 0;
}

.sidebar--collapsed .sidebar__foot {
  align-items: center;
  padding: 10px 0 12px;
}

.sidebar--collapsed .sidebar-link {
  justify-content: center;
  width: 40px;
  height: 40px;
  padding: 0;
}

.sidebar--collapsed .profile {
  justify-content: center;
  width: 40px;
  margin-top: 6px;
  padding: 8px 0 0;
  border-top: 1px solid var(--border-subtle);
}

.sidebar--collapsed .profile__avatar {
  width: 26px;
  height: 26px;
}
</style>
