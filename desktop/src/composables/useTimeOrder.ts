import { computed, ref, type Ref } from 'vue'

export type TimeOrder = 'asc' | 'desc'

const STORAGE_KEY = 'aimemory.time-order.v1'

function readStoredOrder(): TimeOrder {
  if (typeof window === 'undefined') return 'desc'
  try {
    return window.localStorage.getItem(STORAGE_KEY) === 'asc' ? 'asc' : 'desc'
  } catch {
    return 'desc'
  }
}

const timeOrder = ref<TimeOrder>(readStoredOrder())

export function useTimeOrderPreference() {
  function toggleTimeOrder() {
    timeOrder.value = timeOrder.value === 'desc' ? 'asc' : 'desc'
    try {
      window.localStorage.setItem(STORAGE_KEY, timeOrder.value)
    } catch {
      // The preference still applies for this session if storage is unavailable.
    }
  }
  return { timeOrder, toggleTimeOrder }
}

export function useTimeOrder<T>(
  items: Ref<readonly T[]>,
  getTime: (item: T) => string | null | undefined,
) {
  return computed(() => {
    const sorted = [...items.value]
    sorted.sort((a, b) => {
      const cmp = (getTime(a) || '').localeCompare(getTime(b) || '')
      return timeOrder.value === 'asc' ? cmp : -cmp
    })
    return sorted
  })
}
