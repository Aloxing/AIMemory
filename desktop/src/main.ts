import { t } from '@/i18n'
import { createApp, nextTick } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import { router, preloadRouteModules } from './router'
import { initRuntime, apiErrorMessage, waitForNetworkIdle } from './services/http'
import { useAppStore } from './stores/app'
import { useSettingsStore } from './stores/settings'

import '@fontsource-variable/inter'
import '@fontsource-variable/jetbrains-mono'
import './styles/theme.scss'
import './styles/reset.scss'
import './styles/animations.scss'
import './styles/global.scss'

const app = createApp(App)
const pinia = createPinia()
app.use(pinia)
app.use(router)

const settings = useSettingsStore(pinia)
settings.initTheme()
const appStore = useAppStore(pinia)

let warmupActive = false

router.afterEach((to) => {
  if (!warmupActive) appStore.openTab({ path: to.path, fullPath: to.fullPath, meta: to.meta as Record<string, any> })
  // Selection-specific Inspector data belongs to the previous page.
  appStore.setInspector(null)
})

// Mount the shell immediately so the splash screen is visible while the
// desktop process starts Core and the router resolves the first route.
app.mount('#app')
document.getElementById('initial-splash-style')?.remove()

function delay(ms: number) {
  return new Promise<void>((resolve) => window.setTimeout(resolve, ms))
}

async function warmupPages() {
  const current = router.currentRoute.value
  const originalFullPath = current.fullPath
  const originalPath = current.path
  const paths = Array.from(
    new Set(
      router
        .getRoutes()
        .filter((record) => !record.path.includes(':') && record.path !== originalPath)
        .map((record) => record.path),
    ),
  )

  warmupActive = true
  try {
    for (let index = 0; index < paths.length; index += 1) {
      const path = paths[index]
      const title = String(router.resolve(path).meta.title || path)
      appStore.prewarmLabel = t('正在缓存页面 {0}/{1} · {2}', index + 1, paths.length, title)
      try {
        await router.replace(path)
        await nextTick()
        // Let onMounted kick off the page's first requests before moving on.
        await delay(90)
      } catch {
        // Warm-up is best-effort; the normal page error UI still handles failures.
      }
    }
  } finally {
    warmupActive = false
    appStore.prewarmLabel = t('正在完成页面缓存…')
    if (router.currentRoute.value.fullPath !== originalFullPath) {
      await router.replace(originalFullPath).catch(() => {})
      await nextTick()
    }
    await waitForNetworkIdle()
  }
}

Promise.all([initRuntime(), router.isReady(), preloadRouteModules()])
  .then(async () => {
    appStore.booting = false
    appStore.prewarming = true
    appStore.prewarmLabel = t('正在准备页面缓存…')
    await nextTick()
    await delay(0)
    await warmupPages().catch(() => {})
    appStore.prewarming = false
    appStore.prewarmLabel = ''
    void appStore.refreshStatus()
  })
  .catch((err) => {
    appStore.booting = false
    appStore.bootError = apiErrorMessage(err)
  })
