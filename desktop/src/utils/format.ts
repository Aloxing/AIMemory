import { language, t } from '@/i18n'
export function estimateTokens(text: string): number {
  if (!text) return 0
  let cjk = 0
  let other = 0
  for (const ch of text) {
    if (ch.codePointAt(0)! > 0x7f) cjk++
    else other++
  }
  return cjk + Math.ceil(other / 4)
}

export function formatBytes(bytes: number | null | undefined): string {
  if (bytes === null || bytes === undefined) return '—'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`
  return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`
}

export function formatNumber(n: number | null | undefined): string {
  if (n === null || n === undefined) return '—'
  return new Intl.NumberFormat(language.value === 'zh' ? 'zh-CN' : 'en-US').format(n)
}

export function formatPercent(value: number | null | undefined, digits = 1): string {
  if (value === null || value === undefined || !Number.isFinite(value)) return '—'
  return `${value.toFixed(digits)}%`
}

export function formatDateTime(value: string | null | undefined, options?: { seconds?: boolean }): string {
  if (!value) return '—'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  const pad = (n: number) => String(n).padStart(2, '0')
  const base = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
  return options?.seconds ? `${base}:${pad(d.getSeconds())}` : base
}

export function formatTime(value: string | null | undefined): string {
  if (!value) return '—'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

export function relativeTime(value: string | null | undefined): string {
  if (!value) return '—'
  const d = new Date(value).getTime()
  if (Number.isNaN(d)) return value
  const diff = Date.now() - d
  const abs = Math.abs(diff)
  if (abs < 60_000) return t('刚刚')
  if (abs < 3_600_000) return t('{0} 分钟{1}', Math.floor(abs / 60_000), diff >= 0 ? t('前') : t('后'))
  if (abs < 86_400_000) return t('{0} 小时{1}', Math.floor(abs / 3_600_000), diff >= 0 ? t('前') : t('后'))
  if (abs < 30 * 86_400_000) return t('{0} 天{1}', Math.floor(abs / 86_400_000), diff >= 0 ? t('前') : t('后'))
  return formatDateTime(value)
}

export function formatDuration(ms: number | null | undefined): string {
  if (ms === null || ms === undefined) return '—'
  if (ms < 1000) return `${ms} ms`
  return `${(ms / 1000).toFixed(2)} s`
}

export function truncate(text: string, max = 120): string {
  if (!text) return ''
  const chars = Array.from(text)
  return chars.length > max ? `${chars.slice(0, max).join('')}…` : text
}

export function prettyJson(value: unknown): string {
  if (value === undefined) return 'undefined'
  try {
    return JSON.stringify(value, null, 2)
  } catch {
    return String(value)
  }
}

export function compactJson(value: unknown): string {
  try {
    return JSON.stringify(value)
  } catch {
    return String(value)
  }
}

export function parseListInput(text: string): string[] {
  return text
    .split(/[,，\n]/)
    .map((s) => s.trim())
    .filter(Boolean)
}

export function parseJsonInput(text: string, fieldName = 'JSON'): unknown {
  if (!text.trim()) return {}
  try {
    return JSON.parse(text)
  } catch (err) {
    throw new Error(t('{0} 不是合法 JSON：{1}', fieldName, (err as Error).message))
  }
}

export function extensionForMime(mime: string): string {
  const map: Record<string, string> = {
    'image/png': 'png',
    'image/jpeg': 'jpg',
    'image/gif': 'gif',
    'image/webp': 'webp',
    'audio/mpeg': 'mp3',
    'audio/wav': 'wav',
    'video/mp4': 'mp4',
    'application/pdf': 'pdf',
    'text/plain': 'txt',
    'text/markdown': 'md',
    'application/json': 'json',
  }
  return map[mime] ?? 'bin'
}
