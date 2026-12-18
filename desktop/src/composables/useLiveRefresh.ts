import { onActivated, onBeforeUnmount, onDeactivated, onMounted, watch } from 'vue'
import { useAppStore } from '@/stores/app'

interface LiveRefreshOptions {
  enabled?: () => boolean
  delay?: number
}

/**
 * Refetch a view's own data when Core reports a change. Only an actual data
 * revision marks the view dirty; transient loading flags or dialog state
 * changes must never schedule another refresh by themselves. That keeps a
 * loader which toggles `loading` from endlessly re-triggering itself.
 */
export function useLiveRefresh(loader: () => unknown, options: LiveRefreshOptions = {}) {
  const app = useAppStore()
  let timer: number | undefined
  let running = false
  let dirty = false
  let stopped = false
  let active = true

  function canRefresh() {
    if (!active) return false
    if (document.visibilityState === 'hidden') return false
    return options.enabled ? options.enabled() : true
  }

  function schedule() {
    if (stopped || timer !== undefined || running || !dirty || !canRefresh()) return
    timer = window.setTimeout(() => {
      timer = undefined
      void run()
    }, options.delay ?? 300)
  }

  async function run() {
    if (stopped || !dirty || running || !canRefresh()) return
    running = true
    dirty = false
    try {
      await loader()
    } catch {
      // Each view's loader already displays its own error state.
    } finally {
      running = false
      // A revision may have arrived while the loader was in flight.
      if (dirty) schedule()
    }
  }

  function markDirty() {
    dirty = true
    schedule()
  }

  watch(() => app.dataRevision, markDirty)

  // The revision can arrive while an editor/dialog is open. Retry once the
  // view becomes eligible again; while nothing is dirty this does nothing, so
  // loading-state changes caused by the loader itself cannot form a loop.
  watch(
    () => (options.enabled ? options.enabled() : true),
    (enabled) => {
      if (enabled && dirty) schedule()
    },
  )

  // Cached route views stay mounted while hidden by <KeepAlive>. They must
  // not refetch in the background, but a revision received while away should
  // run once the view becomes active again.
  onActivated(() => {
    active = true
    if (dirty) schedule()
  })
  onDeactivated(() => {
    active = false
  })

  function onVisibilityChange() {
    if (document.visibilityState === 'visible' && dirty) schedule()
  }

  onMounted(() => document.addEventListener('visibilitychange', onVisibilityChange))

  onBeforeUnmount(() => {
    stopped = true
    if (timer !== undefined) window.clearTimeout(timer)
    document.removeEventListener('visibilitychange', onVisibilityChange)
  })
}
