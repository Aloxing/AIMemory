import { onBeforeUnmount, onMounted } from 'vue'
import { useAppStore } from '@/stores/app'
import { systemService } from '@/services/system.service'

const POLL_INTERVAL = 2000

/**
 * Keeps the desktop views in sync with Core's in-process data version.
 * The version is cheap to read and moves on any successful mutation or API
 * key use, so views only refetch when data has actually changed.
 */
export function useLiveDataSync() {
  const app = useAppStore()
  let timer: number | undefined
  let inFlight = false
  let stopped = false
  let lastVersion: number | null = null
  let connectedOnce = false

  async function poll() {
    if (stopped || inFlight || document.visibilityState === 'hidden') return
    inFlight = true
    try {
      const version = await systemService.dataVersion()
      const reconnected = connectedOnce && !app.liveConnected
      if (lastVersion === null) {
        lastVersion = version
      } else if (version !== lastVersion) {
        lastVersion = version
        app.notifyDataChanged()
      } else if (reconnected) {
        // We may have missed mutations while the version poller was offline.
        app.notifyDataChanged()
      }
      connectedOnce = true
      app.liveConnected = true
    } catch {
      app.liveConnected = false
    } finally {
      inFlight = false
    }
  }

  function onFocus() {
    void poll()
  }

  function onVisibilityChange() {
    if (document.visibilityState === 'visible') void poll()
  }

  onMounted(() => {
    void poll()
    timer = window.setInterval(() => void poll(), POLL_INTERVAL)
    window.addEventListener('focus', onFocus)
    document.addEventListener('visibilitychange', onVisibilityChange)
  })

  onBeforeUnmount(() => {
    stopped = true
    if (timer !== undefined) window.clearInterval(timer)
    window.removeEventListener('focus', onFocus)
    document.removeEventListener('visibilitychange', onVisibilityChange)
  })
}
