import { onBeforeUnmount, onMounted } from 'vue'
import { useAppStore } from '@/stores/app'

/**
 * Polls the Go Core Service status for the status bar. The interval is paused
 * while the document is hidden.
 */
export function useServiceStatus(intervalMs = 15000) {
  const app = useAppStore()
  let timer: number | undefined

  async function refresh() {
    if (document.visibilityState === 'visible') {
      await app.refreshStatus()
    }
  }

  function start() {
    stop()
    timer = window.setInterval(refresh, intervalMs)
  }

  function stop() {
    if (timer) window.clearInterval(timer)
    timer = undefined
  }

  function onVisibility() {
    if (document.visibilityState === 'visible') void refresh()
  }

  onMounted(() => {
    void refresh()
    start()
    document.addEventListener('visibilitychange', onVisibility)
  })

  onBeforeUnmount(() => {
    stop()
    document.removeEventListener('visibilitychange', onVisibility)
  })

  return { refresh, stop, start }
}
