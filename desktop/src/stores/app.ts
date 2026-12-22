import { t } from '@/i18n'
import { defineStore } from 'pinia'
import type { SystemStatus } from '@/types/api'
import { apiErrorMessage } from '@/services/http'
import { systemService } from '@/services/system.service'

export interface WorkspaceTab {
  key: string
  path: string
  fullPath: string
  title: string
  icon?: string
  closable: boolean
}

export interface InspectorProperty {
  label: string
  value: unknown
  mono?: boolean
  tone?: 'default' | 'muted' | 'success' | 'warning' | 'danger' | 'info' | 'purple'
}

export interface InspectorPayload {
  title: string
  kind: string
  subtitle?: string
  properties?: InspectorProperty[]
  raw?: unknown
  rawLabel?: string
}

interface LayoutState {
  sidebarCollapsed: boolean
  inspectorVisible: boolean
  sidebarWidth: number
  inspectorWidth: number
}

const LAYOUT_KEY = 'aimemory.layout.v3'
const MAX_WORKSPACE_TABS = 30

function readLayout(): LayoutState {
  const fallback: LayoutState = { sidebarCollapsed: false, inspectorVisible: false, sidebarWidth: 252, inspectorWidth: 330 }
  try {
    const raw = localStorage.getItem(LAYOUT_KEY)
    if (!raw) return fallback
    const parsed = JSON.parse(raw) as Partial<LayoutState>
    return {
      sidebarCollapsed: parsed.sidebarCollapsed === true,
      inspectorVisible: parsed.inspectorVisible === true,
      sidebarWidth: clamp(Number(parsed.sidebarWidth) || fallback.sidebarWidth, 184, 340),
      inspectorWidth: clamp(Number(parsed.inspectorWidth) || fallback.inspectorWidth, 260, 520),
    }
  } catch {
    return fallback
  }
}

function clamp(n: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, n))
}

export const useAppStore = defineStore('app', {
  state: () => ({
    bootError: '',
    booting: true,
    prewarming: false,
    prewarmLabel: '',
    layout: readLayout(),
    tabs: [
      { key: '/', path: '/', fullPath: '/', title: t('总览'), icon: 'dashboard', closable: false } as WorkspaceTab,
    ] as WorkspaceTab[],
    activeTabKey: '/',
    inspector: null as InspectorPayload | null,
    serviceStatus: null as SystemStatus | null,
    serviceError: '',
    globalSearchOpen: false,
    commandPaletteOpen: false,
    refreshingStatus: false,
    dataRevision: 0,
    liveConnected: false,
  }),
  getters: {
    sidebarWidth(state) {
      return state.layout.sidebarCollapsed ? 64 : state.layout.sidebarWidth
    },
    activeTab(state): WorkspaceTab | undefined {
      return state.tabs.find((t) => t.key === state.activeTabKey)
    },
  },
  actions: {
    persistLayout() {
      try {
        localStorage.setItem(LAYOUT_KEY, JSON.stringify(this.layout))
      } catch {
        /* storage can be unavailable in private contexts */
      }
    },
    toggleSidebar() {
      this.layout.sidebarCollapsed = !this.layout.sidebarCollapsed
      this.persistLayout()
    },
    toggleInspector() {
      this.layout.inspectorVisible = !this.layout.inspectorVisible
      this.persistLayout()
    },
    setSidebarWidth(width: number) {
      this.layout.sidebarWidth = clamp(Math.round(width), 184, 340)
      this.persistLayout()
    },
    setInspectorWidth(width: number) {
      this.layout.inspectorWidth = clamp(Math.round(width), 260, 520)
      this.persistLayout()
    },
    setInspector(payload: InspectorPayload | null) {
      this.inspector = payload
    },
    openTab(route: { path: string; fullPath: string; meta: Record<string, any> }) {
      const key = route.path
      const existing = this.tabs.find((t) => t.key === key)
      const title = String(route.meta?.title ?? existing?.title ?? t('未命名'))
      const icon = String(route.meta?.icon ?? existing?.icon ?? 'file')
      if (existing) {
        existing.fullPath = route.fullPath
        existing.title = route.meta?.untabbed ? existing.title : title
        existing.icon = icon
      } else {
        this.tabs.push({
          key,
          path: route.path,
          fullPath: route.fullPath,
          title,
          icon,
          closable: key !== '/',
        })
        if (this.tabs.length > MAX_WORKSPACE_TABS) {
          const idx = this.tabs.findIndex((t) => t.closable)
          if (idx >= 0) this.tabs.splice(idx, 1)
        }
      }
      this.activeTabKey = key
    },
    setTabTitle(key: string, title: string) {
      const tab = this.tabs.find((t) => t.key === key)
      if (tab) tab.title = title
    },
    closeTab(key: string): string | null {
      if (key === '/') return null
      const idx = this.tabs.findIndex((t) => t.key === key)
      if (idx < 0) return null
      this.tabs.splice(idx, 1)
      if (this.activeTabKey === key) {
        const next = this.tabs[Math.max(0, idx - 1)] ?? this.tabs[0]
        this.activeTabKey = next.key
        return next.fullPath
      }
      return null
    },
    closeAllTabs(): string | null {
      const kept = this.tabs.filter((t) => !t.closable)
      if (!kept.length) return null
      this.tabs = kept
      const next = kept[0]
      const changed = this.activeTabKey !== next.key
      this.activeTabKey = next.key
      return changed ? next.fullPath : null
    },
    closeOtherTabs(key: string): string | null {
      const anchor = this.tabs.find((t) => t.key === key)
      if (!anchor) return null
      this.tabs = this.tabs.filter((t) => !t.closable || t.key === key)
      if (this.activeTabKey === anchor.key) return null
      this.activeTabKey = anchor.key
      return anchor.fullPath
    },
    async refreshStatus() {
      if (this.refreshingStatus) return
      this.refreshingStatus = true
      try {
        this.serviceStatus = await systemService.status()
        this.serviceError = ''
      } catch (err) {
        this.serviceError = apiErrorMessage(err)
      } finally {
        this.refreshingStatus = false
      }
    },
    notifyDataChanged() {
      this.dataRevision += 1
    },
  },
})
