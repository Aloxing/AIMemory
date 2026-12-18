import { computed } from 'vue'
import { useSettingsStore } from '@/stores/settings'

export function useChartTheme() {
  const settings = useSettingsStore()
  const palette = computed(() => {
    // Reading computed CSS variables after the resolved theme changes keeps
    // ECharts options in sync with the custom Vue design system.
    void settings.resolvedTheme
    const css = getComputedStyle(document.documentElement)
    const get = (name: string, fallback: string) => css.getPropertyValue(name).trim() || fallback
    return {
      text1: get('--text-1', '#fafafa'),
      text2: get('--text-2', '#d4d4d8'),
      text3: get('--text-3', '#a1a1aa'),
      muted: get('--text-4', '#71717a'),
      border: get('--border', '#27272a'),
      grid: get('--border-subtle', '#1c1c20'),
      accent: get('--chart-1', '#60a5fa'),
      accentSoft: get('--chart-1-soft', 'rgba(96,165,250,.14)'),
      success: get('--chart-2', '#34d399'),
      warning: get('--chart-3', '#fbbf24'),
      danger: get('--chart-5', '#f87171'),
      purple: get('--chart-4', '#a78bfa'),
      info: get('--chart-6', '#38bdf8'),
      surface: get('--surface-1', '#101013'),
      surface2: get('--surface-2', '#18181b'),
      tooltipBg: get('--surface-1', '#101013'),
    }
  })
  return { palette, settings }
}
