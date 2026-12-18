export const ROLE_LABELS: Record<string, string> = {
  system: 'System',
  developer: 'Developer',
  user: 'User',
  assistant: 'Assistant',
  tool: 'Tool',
  function_legacy: 'Function (legacy)',
  custom: 'Custom',
}

export const CHANNEL_LABELS: Record<string, string> = {
  analysis: 'Analysis',
  final: 'Final',
  commentary: 'Commentary',
  summary: 'Summary',
  justify: 'Justify',
  confidence: 'Confidence',
  complete: 'Complete',
  notification: 'Notification',
  delegate_summary: 'Delegate Summary',
  juicepred: 'Juice Prediction',
  custom: 'Custom',
}

export const RUN_STATUS_LABELS: Record<string, string> = {
  pending: '待处理',
  running: '运行中',
  completed: '已完成',
  failed: '失败',
  cancelled: '已取消',
}

export const TOOL_STATUS_LABELS: Record<string, string> = {
  pending: 'Pending',
  validated: 'Validated',
  awaiting_approval: 'Awaiting approval',
  running: 'Running',
  success: 'Success',
  failed: 'Failed',
  timeout: 'Timeout',
  cancelled: 'Cancelled',
}

export const PART_TYPE_LABELS: Record<string, string> = {
  text: '文本',
  image: '图像',
  audio: '音频',
  video: '视频',
  file: '文件',
  json: 'JSON',
  reasoning: '推理内容',
  reasoning_summary: '推理摘要',
  refusal: '拒绝',
  tool_call: '工具调用',
  tool_result: '工具结果',
  citation: '引用',
  untrusted_text: '不可信文本',
  custom: '自定义',
}

export const PROJECT_STATUS_LABELS: Record<string, string> = {
  active: '进行中',
  paused: '已暂停',
  completed: '已完成',
  archived: '已归档',
}

export const PROJECT_STATUS_TONE: Record<string, string> = {
  active: 'success',
  paused: 'warning',
  completed: 'info',
  archived: 'muted',
}

export const TASK_STATUS_LABELS: Record<string, string> = {
  todo: '待办',
  in_progress: '进行中',
  blocked: '阻塞',
  done: '已完成',
  cancelled: '已取消',
}

export const TASK_STATUS_TONE: Record<string, string> = {
  todo: 'muted',
  in_progress: 'info',
  blocked: 'danger',
  done: 'success',
  cancelled: 'muted',
}

export const PRIORITY_LABELS: Record<string, string> = {
  low: '低',
  medium: '中',
  high: '高',
  urgent: '紧急',
}

export const PRIORITY_TONE: Record<string, string> = {
  low: 'muted',
  medium: 'info',
  high: 'warning',
  urgent: 'danger',
}

export const DECISION_STATUS_LABELS: Record<string, string> = {
  proposed: '提议中',
  accepted: '已采纳',
  rejected: '已否决',
  superseded: '已被替代',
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
  supported: '支持',
  unsupported: '不支持',
  unknown: '未知',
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
  normal: '正常显示',
  collapsed: '折叠',
  hidden: '默认隐藏',
}

export function channelLabel(channel: string): string {
  return CHANNEL_LABELS[channel] ?? channel
}

export function roleLabel(role: string): string {
  return ROLE_LABELS[role] ?? role
}
