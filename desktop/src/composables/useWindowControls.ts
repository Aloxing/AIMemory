import { onBeforeUnmount, onMounted, ref } from 'vue'
import { getCurrentWindow } from '@tauri-apps/api/window'
import { isTauriRuntime } from '@/services/http'

/**
 * Native window controls for the frameless Tauri window. In browser development
 * mode the custom buttons are hidden so there are no dead titlebar controls.
 */
export function useWindowControls() {
  const isDesktop = isTauriRuntime()
  const maximized = ref(false)
  let resizeListener: (() => void) | null = null

  async function refreshMaximized() {
    if (!isDesktop) return
    try {
      maximized.value = await getCurrentWindow().isMaximized()
    } catch {
      // Window state is best-effort; controls still work if the probe fails.
    }
  }

  function minimize() {
    if (isDesktop) void getCurrentWindow().minimize()
  }

  async function toggleMaximize() {
    if (!isDesktop) return
    try {
      await getCurrentWindow().toggleMaximize()
      await refreshMaximized()
    } catch {
      // Ignore: permission errors surface in QA, while the UI must not throw.
    }
  }

  function close() {
    if (isDesktop) void getCurrentWindow().close()
  }

  onMounted(() => {
    if (!isDesktop) return
    void refreshMaximized()
    resizeListener = () => void refreshMaximized()
    // Native maximize/minimize also changes the viewport dimensions. Refreshing
    // on resize keeps the max/restore glyph correct after double-clicking the
    // custom titlebar or using Windows keyboard shortcuts.
    window.addEventListener('resize', resizeListener)
  })

  onBeforeUnmount(() => {
    if (resizeListener) window.removeEventListener('resize', resizeListener)
  })

  return { isDesktop, maximized, minimize, toggleMaximize, close }
}
