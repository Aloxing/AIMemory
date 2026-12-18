import { onBeforeUnmount, onMounted } from 'vue'

export interface ShortcutOptions {
  ctrl?: boolean
  meta?: boolean
  shift?: boolean
  alt?: boolean
  allowInInput?: boolean
}

function isEditable(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  const tag = target.tagName
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable
}

/**
 * Bind a single keyboard shortcut for the lifetime of the component.
 * `key` matches event.key case-insensitively. Ctrl and Meta are treated as the
 * same modifier so the same binding works on Windows and macOS.
 */
export function useShortcut(key: string, handler: (event: KeyboardEvent) => void, options: ShortcutOptions = {}) {
  function onKeydown(event: KeyboardEvent) {
    if (!options.allowInInput && isEditable(event.target)) return
    const mod = event.ctrlKey || event.metaKey
    if (Boolean(options.ctrl || options.meta) !== mod) return
    if (event.shiftKey !== Boolean(options.shift)) return
    if (event.altKey !== Boolean(options.alt)) return
    if (event.key.toLowerCase() !== key.toLowerCase()) return
    handler(event)
  }
  onMounted(() => window.addEventListener('keydown', onKeydown))
  onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
}
