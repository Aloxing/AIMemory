import { t } from '@/i18n'
export type { ReasoningConfig, ReasoningRecord } from './canonical'

export const REASONING_MODES = ['off', 'on', 'adaptive', 'provider_default'] as const
export const REASONING_EFFORTS = ['none', 'minimal', 'low', 'medium', 'high', 'xhigh', 'max', 'provider_default'] as const
export const REASONING_SUMMARIES = ['none', 'auto', 'detailed'] as const

export const REASONING_MODE_LABELS: Record<string, string> = {
  off: t('关闭 Off'),
  on: t('开启 On'),
  adaptive: t('自适应 Adaptive'),
  provider_default: t('供应商默认'),
}

export const REASONING_EFFORT_LABELS: Record<string, string> = {
  none: 'None',
  minimal: 'Minimal',
  low: 'Low',
  medium: 'Medium',
  high: 'High',
  xhigh: 'XHigh',
  max: 'Max',
  provider_default: t('供应商默认'),
}
