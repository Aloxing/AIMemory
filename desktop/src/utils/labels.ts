import { t } from '@/i18n'
export const ROLE_LABELS: Record<string, string> = {
  system: t('System'),
  developer: t('Developer'),
  user: t('User'),
  assistant: t('Assistant'),
  tool: t('Tool'),
  function_legacy: t('Function (legacy)'),
  custom: t('Custom'),
}

export const CHANNEL_LABELS: Record<string, string> = {
  analysis: t('Analysis'),
  final: t('Final'),
  commentary: t('Commentary'),
  summary: t('Summary'),
  justify: t('Justify'),
  confidence: t('Confidence'),
  complete: t('Complete'),
  notification: t('Notification'),
  delegate_summary: t('Delegate Summary'),
  juicepred: t('Juice Prediction'),
  custom: t('Custom'),
}

export const RUN_STATUS_LABELS: Record<string, string> = {
  pending: t('待处理'),
  running: t('运行中'),
  completed: t('已完成'),
  failed: t('失败'),
  cancelled: t('已取消'),
}

export const TOOL_STATUS_LABELS: Record<string, string> = {
  pending: t('Pending'),
  validated: t('Validated'),
  awaiting_approval: t('Awaiting approval'),
  running: t('Running'),
  success: t('Success'),
  failed: t('Failed'),
  timeout: t('Timeout'),
  cancelled: t('Cancelled'),
}

export const PART_TYPE_LABELS: Record<string, string> = {
  text: t('文本'),
  image: t('图像'),
  audio: t('音频'),
  video: t('视频'),
  file: t('文件'),
  json: t('JSON'),
  reasoning: t('推理内容'),
  reasoning_summary: t('推理摘要'),
  refusal: t('拒绝'),
  tool_call: t('工具调用'),
  tool_result: t('工具结果'),
  citation: t('引用'),
  untrusted_text: t('不可信文本'),
  custom: t('自定义'),
}

export const PROJECT_STATUS_LABELS: Record<string, string> = {
  active: t('进行中'),
  paused: t('已暂停'),
  completed: t('已完成'),
  archived: t('已归档'),
}

export const PROJECT_STATUS_TONE: Record<string, string> = {
  active: 'success',
  paused: 'warning',
  completed: 'info',
  archived: 'muted',
}

export const TASK_STATUS_LABELS: Record<string, string> = {
  todo: t('待办'),
  in_progress: t('进行中'),
  blocked: t('阻塞'),
  done: t('已完成'),
  cancelled: t('已取消'),
}

export const TASK_STATUS_TONE: Record<string, string> = {
  todo: 'muted',
  in_progress: 'info',
  blocked: 'danger',
  done: 'success',
  cancelled: 'muted',
}

export const PRIORITY_LABELS: Record<string, string> = {
  low: t('低'),
  medium: t('中'),
  high: t('高'),
  urgent: t('紧急'),
}

export const PRIORITY_TONE: Record<string, string> = {
  low: 'muted',
  medium: 'info',
  high: 'warning',
  urgent: 'danger',
}

export const DECISION_STATUS_LABELS: Record<string, string> = {
  proposed: t('提议中'),
  accepted: t('已采纳'),
  rejected: t('已否决'),
  superseded: t('已被替代'),
}

export const DECISION_STATUS_TONE: Record<string, string> = {
  proposed: 'warning',
  accepted: 'success',
  rejected: 'danger',
  superseded: 'muted',
}

export const RUN_STATUS_TONE: Record<string, string> = {
  pending: 'muted',
  running: 'info',
  completed: 'success',
  failed: 'danger',
  cancelled: 'muted',
}

export const TOOL_STATUS_TONE: Record<string, string> = {
  pending: 'muted',
  validated: 'info',
  awaiting_approval: 'warning',
  running: 'info',
  success: 'success',
  failed: 'danger',
  timeout: 'danger',
  cancelled: 'muted',
}

export const CAPABILITY_STATUS_TONE: Record<string, string> = {
  supported: 'success',
  unsupported: 'danger',
  unknown: 'muted',
}

export const CAPABILITY_STATUS_LABELS: Record<string, string> = {
  supported: t('支持'),
  unsupported: t('不支持'),
  unknown: t('未知'),
}

export const KNOWLEDGE_STATUS_TONE: Record<string, string> = {
  active: 'success',
  pending: 'warning',
  deprecated: 'muted',
  conflict: 'danger',
  archived: 'muted',
}

export const PART_TONE: Record<string, string> = {
  reasoning: 'purple',
  reasoning_summary: 'purple',
  tool_call: 'amber',
  tool_result: 'info',
  image: 'success',
  citation: 'muted',
  refusal: 'danger',
}

export const VISIBILITY_LABELS: Record<string, string> = {
  normal: t('正常显示'),
  collapsed: t('折叠'),
  hidden: t('默认隐藏'),
}

export function channelLabel(channel: string): string {
  return CHANNEL_LABELS[channel] ?? channel
}

export function roleLabel(role: string): string {
  return ROLE_LABELS[role] ?? role
}
