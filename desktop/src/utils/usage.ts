import { t } from '@/i18n'
export type UsageBucket = 'hour' | 'day'

export function usageBucketLabel(bucket: string, granularity: UsageBucket): string {
  if (granularity === 'hour') return bucket.slice(5).replace('T', ' ')
  return bucket.slice(5)
}

export function usageBucketLongLabel(bucket: string, granularity: UsageBucket): string {
  if (granularity === 'hour') return bucket.replace('T', ' ')
  return bucket
}

export function usageCallTypeLabel(callType: string): string {
  switch (callType) {
    case 'chat_completions':
      return 'Chat Completions'
    case 'responses':
      return 'Responses'
    case 'openai_compatible':
      return 'OpenAI Compatible'
    case 'other':
      return t('其他')
    default:
      return callType || t('未知')
  }
}
