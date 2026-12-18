import { defineStore } from 'pinia'

export type ToastKind = 'success' | 'error' | 'info' | 'warning'

export interface ToastItem {
  id: number
  kind: ToastKind
  message: string
  detail?: string
}

let seq = 0

export const useToastStore = defineStore('toast', {
  state: () => ({ items: [] as ToastItem[] }),
  actions: {
    push(kind: ToastKind, message: string, detail?: string) {
      const id = ++seq
      this.items.push({ id, kind, message, detail })
      window.setTimeout(() => this.dismiss(id), kind === 'error' ? 6500 : 3800)
    },
    success(message: string, detail?: string) {
      this.push('success', message, detail)
    },
    error(message: string, detail?: string) {
      this.push('error', message, detail)
    },
    info(message: string, detail?: string) {
      this.push('info', message, detail)
    },
    warning(message: string, detail?: string) {
      this.push('warning', message, detail)
    },
    dismiss(id: number) {
      this.items = this.items.filter((t) => t.id !== id)
    },
  },
})
