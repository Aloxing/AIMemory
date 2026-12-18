import { computed } from 'vue'
import { useSettingsStore, type ThemeMode } from '@/stores/settings'

export function useTheme() {
  const store = useSettingsStore()
  const theme = computed(() => store.theme)
  const resolved = computed(() => store.resolvedTheme)
  function setTheme(mode: ThemeMode) {
    store.setTheme(mode)
  }
  function cycleTheme() {
    const order: ThemeMode[] = ['dark', 'light', 'system']
    const idx = order.indexOf(store.theme)
    store.setTheme(order[(idx + 1) % order.length])
  }
  return { theme, resolved, setTheme, cycleTheme }
}
