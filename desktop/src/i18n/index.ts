import { ref } from 'vue'
import enMessages from './messages.en.json'
import zhMessages from './messages.zh.json'
import { localizeChineseText } from './zhTerms'

export type AppLanguage = 'zh' | 'en'

export const LANGUAGE_STORAGE_KEY = 'aimemory.language.v1'

const CJK = /[\u3400-\u9fff\uf900-\ufaff]/

function readStoredLanguage(): AppLanguage {
  try {
    const stored = window.localStorage.getItem(LANGUAGE_STORAGE_KEY)
    if (stored === 'zh' || stored === 'en') return stored
  } catch {
    // localStorage is unavailable in some isolated environments.
  }
  return 'zh'
}

function applyDocumentLanguage(value: AppLanguage) {
  if (typeof document !== 'undefined') {
    document.documentElement.lang = value === 'zh' ? 'zh-CN' : 'en'
  }
}

export const language = ref<AppLanguage>(readStoredLanguage())
applyDocumentLanguage(language.value)

export function setLanguage(next: AppLanguage) {
  language.value = next
  applyDocumentLanguage(next)
  try {
    window.localStorage.setItem(LANGUAGE_STORAGE_KEY, next)
  } catch {
    // The in-memory selection still works if storage is unavailable.
  }
}

export function t(key: string, ...args: unknown[]): string {
  let text: string
  if (language.value === 'en') {
    text = (enMessages as Record<string, string>)[key] ?? key
  } else {
    text = (zhMessages as Record<string, string>)[key] ?? (CJK.test(key) ? localizeChineseText(key) : key)
  }
  if (!args.length) return text
  return text.replace(/\{(\d+)\}/g, (_match, index: string) => {
    const value = args[Number(index)]
    return value === null || value === undefined ? '' : String(value)
  })
}
