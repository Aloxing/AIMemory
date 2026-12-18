import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'

export function useWorkspace() {
  const app = useAppStore()
  const router = useRouter()

  function openTab(route: { path: string; fullPath: string; meta: Record<string, any> }) {
    app.openTab(route)
  }

  async function closeTab(key: string) {
    const next = app.closeTab(key)
    if (next) await router.push(next)
  }

  async function activateTab(key: string) {
    const tab = app.tabs.find((t) => t.key === key)
    if (tab) await router.push(tab.fullPath)
  }

  return { app, openTab, closeTab, activateTab }
}
