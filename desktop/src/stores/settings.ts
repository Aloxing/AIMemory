import { defineStore } from 'pinia'
import { systemService } from '@/services/system.service'
import type { SettingItem } from '@/types/api'

export type ThemeMode = 'dark' | 'light' | 'system'

const THEME_KEY = 'aimemory.theme.v2'

function initialTheme(): ThemeMode {
  const stored = localStorage.getItem(THEME_KEY)
  return stored === 'dark' || stored === 'light' || stored === 'system' ? stored : 'dark'
}

export const useSettingsStore = defineStore('settings', {
  state: () => ({
    theme: initialTheme() as ThemeMode,
    resolvedTheme: 'dark' as 'dark' | 'light',
    backendSettings: [] as SettingItem[],
    initialized: false,
    mediaQuery: null as MediaQueryList | null,
  }),
  actions: {
    initTheme() {
      if (this.initialized) return
      this.initialized = true
      const mq = window.matchMedia('(prefers-color-scheme: light)')
      this.mediaQuery = mq
      mq.addEventListener('change', () => {
        if (this.theme === 'system') this.applyTheme()
      })
      this.applyTheme()
    },
    applyTheme() {
      const dark = this.theme === 'dark' || (this.theme === 'system' && !window.matchMedia('(prefers-color-scheme: light)').matches)
      this.resolvedTheme = dark ? 'dark' : 'light'
      document.documentElement.dataset.theme = this.resolvedTheme
      document.documentElement.style.colorScheme = this.resolvedTheme
    },
    setTheme(theme: ThemeMode) {
      this.theme = theme
      localStorage.setItem(THEME_KEY, theme)
      this.applyTheme()
    },
    async loadBackendSettings() {
      try {
        this.backendSettings = await systemService.settings()
      } catch {
        this.backendSettings = []
      }
    },
  },
})
