<script setup lang="ts">
import { t } from '@/i18n'

import { computed, nextTick, onActivated, onDeactivated, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import TimeOrderToggle from '@/components/common/TimeOrderToggle.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import { useTimeOrder, useTimeOrderPreference } from '@/composables/useTimeOrder'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseInput from '@/components/base/BaseInput.vue'
import BaseTextarea from '@/components/base/BaseTextarea.vue'
import BaseSelect from '@/components/base/BaseSelect.vue'
import BaseCheckbox from '@/components/base/BaseCheckbox.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseTabs from '@/components/base/BaseTabs.vue'
import BaseDialog from '@/components/base/BaseDialog.vue'
import BasePagination from '@/components/base/BasePagination.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import MessageTimeline from '@/components/conversation/MessageTimeline.vue'
import { conversationService } from '@/services/conversation.service'
import { runService } from '@/services/run.service'
import { projectService } from '@/services/project.service'
import { toolService } from '@/services/tool.service'
import { apiErrorMessage } from '@/services/http'
import InspectorPanel from '@/components/layout/InspectorPanel.vue'
import { useAppStore, type InspectorPayload } from '@/stores/app'
import { useToastStore } from '@/stores/toast'
import type { Conversation, Message, ModelRun, ToolCall } from '@/types/canonical'
import type { Project } from '@/types/project'
import { formatDateTime, formatNumber, relativeTime, truncate } from '@/utils/format'
import { CHANNEL_LABELS, RUN_STATUS_LABELS, RUN_STATUS_TONE, channelLabel, roleLabel } from '@/utils/labels'

const route = useRoute()
const router = useRouter()
const app = useAppStore()
const toast = useToastStore()

const componentRouteName = route.name
const isConversationRoute = computed(() => route.name === componentRouteName && (componentRouteName === 'conversations' || componentRouteName === 'conversation-detail'))
const routeConversationId = computed(() => (componentRouteName === 'conversation-detail' && route.name === componentRouteName && route.params.id ? String(route.params.id) : ''))
const modalConversationId = ref('')
const selectedId = computed(() => {
  if (!isConversationRoute.value) return ''
  return componentRouteName === 'conversation-detail' ? routeConversationId.value : modalConversationId.value
})
const projects = ref<Project[]>([])
const conversations = ref<Conversation[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = 32
const listLoading = ref(false)
const listError = ref('')
const projectFilter = ref('')
const searchQuery = ref('')
let searchTimer: number | undefined
const { timeOrder } = useTimeOrderPreference()
const orderedConversations = useTimeOrder(conversations, (conversation) => conversation.updated_at)

const conversationViewTabs = [
  { key: 'project', label: t('项目对话') },
  { key: 'proxy', label: t('模型代理') },
]
const conversationView = computed(() => (isConversationRoute.value && route.query.view === 'proxy' ? 'proxy' : 'project'))
const isProxyView = computed(() => conversationView.value === 'proxy')
const pageSubtitle = computed(() => (isProxyView.value
  ? t('查看模型代理 API 自动记录的调用对话；与项目对话分开显示。')
  : t('查看项目关联与导入的普通对话；模型代理调用已独立到「模型代理」分类。')))
const searchPlaceholder = computed(() => (isProxyView.value ? t('搜索模型代理对话标题与消息…') : t('搜索对话标题与消息…')))
const listEmptyTitle = computed(() => {
  if (searchQuery.value || projectFilter.value) return t('没有匹配的对话')
  return isProxyView.value ? t('还没有模型代理对话') : t('还没有对话')
})
const listEmptyDescription = computed(() => {
  if (searchQuery.value || projectFilter.value) return t('调整搜索词或项目筛选。')
  return isProxyView.value ? t('通过 /v1/chat/completions 或 /v1/responses 调用后会自动记录在这里。') : t('导入原始模型响应，或新建一条空白对话。')
})
const emptyDetailTitle = computed(() => (isProxyView.value ? t('模型代理调用会自动记录在这里') : t('选择一个对话查看完整消息结构')))
const emptyDetailDescription = computed(() => (isProxyView.value
  ? t('外部 AI 通过 /v1 调用模型后，每次调用会生成一条对话与模型运行；项目对话请切换到「项目对话」。')
  : t('左侧列表保留每个对话进入时的消息、运行和工具调用。导入原始 Provider 数据后，AIMemory 会将其转换为统一数据模型，但绝不覆盖原始请求与响应。')))

const projectOptions = computed(() => [
  { value: '', label: t('全部项目') },
  ...projects.value.map((p) => ({ value: p.id, label: p.name })),
])
const importProjectOptions = computed(() => [
  { value: '', label: t('不关联项目') },
  ...projects.value.map((p) => ({ value: p.id, label: p.name })),
])
const createProjectOptions = computed(() => [
  { value: '', label: t('不关联项目（稍后可移动）') },
  ...projects.value.map((p) => ({ value: p.id, label: p.name })),
])

const currentConversation = ref<Conversation | null>(null)
const messages = ref<Message[]>([])
const messagesTotal = ref(0)
const messagesLoadingOlder = ref(false)
const messagesPageSize = 32
const timelineKey = ref(0)
const runs = ref<ModelRun[]>([])
const toolCalls = ref<ToolCall[]>([])
const detailLoading = ref(false)
const detailError = ref('')
const selectedMessage = ref<Message | null>(null)
const modalInspector = ref<InspectorPayload | null>(null)
const modalInspectorOpen = ref(false)
const targetMessageId = ref('')
const includeReasoningExport = ref(false)
const exporting = ref(false)
const timelineRef = ref<any>(null)

const projectNameById = computed(() => new Map(projects.value.map((p) => [p.id, p.name])))
const callMap = computed<Record<string, ToolCall>>(() => {
  const map: Record<string, ToolCall> = {}
  for (const call of toolCalls.value) {
    if (call.call_id) map[call.call_id] = call
  }
  return map
})
const canDeleteMessages = computed(() => Boolean(currentConversation.value?.project_id))
const hasOlderMessages = computed(() => messages.value.length < messagesTotal.value)

onMounted(async () => {
  if (typeof route.query.project_id === 'string') projectFilter.value = route.query.project_id
  await Promise.all([loadProjects(), loadConversations()])
  if (selectedId.value) await loadDetail(selectedId.value)
  if (route.query.import === '1') {
    const pid = typeof route.query.project_id === 'string' ? route.query.project_id : ''
    openImport(pid)
    const query = { ...route.query }
    delete query.import
    delete query.project_id
    void router.replace({ path: route.path, query })
  }
})

watch(
  () => route.query.message,
  async (val) => {
    if (!isConversationRoute.value) return
    const id = typeof val === 'string' ? val : ''
    if (id && messages.value.length) {
      targetMessageId.value = id
      await nextTick()
      timelineRef.value?.scrollToMessage?.(id)
    } else if (!id && !inConversationQuery.value) {
      targetMessageId.value = ''
    }
  },
)

watch(
  () => route.query.view,
  () => {
    if (!isConversationRoute.value) return
    page.value = 1
    if (!selectedId.value) void loadConversations()
  },
)

onDeactivated(() => {
  modalConversationId.value = ''
  selectedMessage.value = null
  messageDeleteTarget.value = null
  modalInspector.value = null
  modalInspectorOpen.value = false
})

watch(timeOrder, () => {
  page.value = 1
  void loadConversations()
})

async function loadProjects() {
  try {
    projects.value = (await projectService.list()).items
  } catch {
    projects.value = []
  }
}

async function loadConversations() {
  listLoading.value = true
  listError.value = ''
  try {
    const res = await conversationService.list({
      project_id: projectFilter.value || undefined,
      origin: isProxyView.value ? 'model_proxy' : 'standard',
      q: searchQuery.value.trim() || undefined,
      limit: pageSize,
      offset: (page.value - 1) * pageSize,
      order: timeOrder.value,
    })
    conversations.value = res.items
    total.value = res.total ?? res.items.length
    if (!res.items.length && page.value > 1 && total.value > 0) {
      page.value = Math.max(1, Math.ceil(total.value / pageSize))
      return loadConversations()
    }
  } catch (err) {
    listError.value = apiErrorMessage(err)
  } finally {
    listLoading.value = false
  }
}

function onSearchInput() {
  if (searchTimer) window.clearTimeout(searchTimer)
  page.value = 1
  searchTimer = window.setTimeout(() => void loadConversations(), 260)
}

function setProjectFilter(value: string) {
  projectFilter.value = value
  page.value = 1
  void loadConversations()
}

function changePage(next: number) {
  page.value = next
  void loadConversations()
}

function switchConversationView(value: string) {
  const next = value === 'proxy' ? 'proxy' : 'project'
  if (next === conversationView.value) return
  projectFilter.value = ''
  searchQuery.value = ''
  page.value = 1
  void router.push({ path: '/conversations', query: next === 'proxy' ? { view: 'proxy' } : {} })
}

function conversationListLocation() {
  return isProxyView.value
    ? { path: '/conversations', query: { view: 'proxy' } }
    : { path: '/conversations' }
}

function goToList() {
  void router.push(conversationListLocation())
}

function openConversationModal(id: string) {
  modalConversationId.value = id
  selectedMessage.value = null
  modalInspector.value = null
  modalInspectorOpen.value = false
  messageDeleteTarget.value = null
  inConversationQuery.value = ''
  targetMessageId.value = ''
  void loadDetail(id)
}

function closeConversationModal() {
  const routeDriven = Boolean(routeConversationId.value)
  modalConversationId.value = ''
  selectedMessage.value = null
  modalInspector.value = null
  modalInspectorOpen.value = false
  messageDeleteTarget.value = null
  inConversationQuery.value = ''
  targetMessageId.value = ''
  if (routeDriven) {
    goToList()
    return
  }
  currentConversation.value = null
  messages.value = []
  messagesTotal.value = 0
  runs.value = []
  toolCalls.value = []
  detailError.value = ''
  if (route.path === '/conversations') app.setTabTitle(route.path, t('对话'))
}

function isProxyConversation(conv: Conversation | null) {
  return conv?.metadata?.origin === 'model_proxy'
}

function proxyApiKeyLabel(conv: Conversation | null) {
  if (!conv) return ''
  const kind = conv.metadata?.api_key_kind
  const name = typeof conv.metadata?.api_key_name === 'string' ? conv.metadata.api_key_name.trim() : ''
  if (kind === 'service' || name === 'local-service') return t('本地服务令牌')
  return name || t('未记录 API Key')
}

function proxyApiKeyTitle(conv: Conversation | null) {
  const id = conv?.metadata?.api_key_id
  return t('调用方 API Key：{0}{1}', proxyApiKeyLabel(conv), id ? `（${id}）` : '')
}

function syncConversationView(conv: Conversation | null) {
  if (!conv || route.query.view || conv.metadata?.origin !== 'model_proxy') return
  void router.replace({ path: route.path, query: { ...route.query, view: 'proxy' } }).then(() => {
    void loadConversations()
  })
}

onActivated(() => {
  syncConversationView(currentConversation.value)
})

async function loadDetail(id: string) {
  detailLoading.value = true
  detailError.value = ''
  detailError.value = ''
  try {
    const conv = await conversationService.get(id)
    currentConversation.value = conv
    syncConversationView(conv)
    const [msgs, runRes, calls] = await Promise.all([
      conversationService.messagesPage(id, messagesPageSize, 0, 'desc'),
      runService.list({ conversation_id: id, limit: 100 }),
      toolService.calls({ conversation_id: id }),
    ])
    messages.value = msgs.items.slice().reverse()
    messagesTotal.value = msgs.total ?? msgs.items.length
    runs.value = runRes.items
    toolCalls.value = calls
    selectedMessage.value = null
    if (typeof route.query.message === 'string' && route.query.message) {
      targetMessageId.value = route.query.message
    } else {
      targetMessageId.value = ''
    }
    app.setTabTitle(route.path, t('对话 · {0}', conv.title))
    setConversationInspector(conv)
    timelineKey.value += 1
    if (targetMessageId.value && !messages.value.some((message) => message.id === targetMessageId.value)) {
      if (messages.value.length < messagesTotal.value) {
        const all = await conversationService.messages(id)
        messages.value = all
        messagesTotal.value = all.length
        timelineKey.value += 1
      }
    }
    await nextTick()
    if (targetMessageId.value) {
      timelineRef.value?.scrollToMessage?.(targetMessageId.value)
    } else if (messages.value.length) {
      timelineRef.value?.scrollToBottom?.()
    }
  } catch (err) {
    detailError.value = apiErrorMessage(err)
    currentConversation.value = null
    messages.value = []
    messagesTotal.value = 0
    runs.value = []
    toolCalls.value = []
  } finally {
    detailLoading.value = false
  }
}

async function loadOlderMessages() {
  const conv = currentConversation.value
  if (!conv || messagesLoadingOlder.value || messages.value.length >= messagesTotal.value) return
  messagesLoadingOlder.value = true
  try {
    const res = await conversationService.messagesPage(conv.id, messagesPageSize, messages.value.length, 'desc')
    messages.value = [...res.items.slice().reverse(), ...messages.value]
    messagesTotal.value = res.total ?? messagesTotal.value
    timelineKey.value += 1
  } catch (err) {
    toast.error(t('加载更早消息失败'), apiErrorMessage(err))
  } finally {
    messagesLoadingOlder.value = false
  }
}

function setConversationInspector(conv: Conversation) {
  modalInspector.value = {
    kind: 'Conversation',
    title: conv.title,
    subtitle: t('{0} · {1}', conv.source_model || '未记录模型', conv.source_protocol || '—'),
    properties: [
      { label: t('ID'), value: conv.id, mono: true },
      { label: t('Project'), value: conv.project_name || projectNameById.value.get(conv.project_id || '') || t('未关联') },
      { label: t('Messages'), value: conv.message_count ?? messages.value.length },
      { label: t('Runs'), value: conv.run_count ?? runs.value.length },
      { label: t('Status'), value: conv.status === 'active' ? t('活跃') : t('已归档'), tone: conv.status === 'active' ? 'success' : 'muted' },
      { label: t('Created'), value: formatDateTime(conv.created_at) },
      { label: t('Updated'), value: formatDateTime(conv.updated_at) },
    ],
    raw: conv,
    rawLabel: t('Conversation JSON'),
  }
  modalInspectorOpen.value = true
}

function toggleConversationInspector() {
  const conv = currentConversation.value
  if (!conv) return
  if (modalInspectorOpen.value && modalInspector.value?.kind === 'Conversation') {
    modalInspectorOpen.value = false
    return
  }
  setConversationInspector(conv)
}

function inspectMessage(msg: Message) {
  selectedMessage.value = msg
  const reasoningParts = (msg.content || []).filter((p) => p.type === 'reasoning' || p.type === 'reasoning_summary').length
  const preview = (msg.content || []).find((p) => p.type === 'text')?.text || ''
  modalInspector.value = {
    kind: 'Message',
    title: t('{0} / {1} · #{2}', roleLabel(msg.role), channelLabel(msg.channel), msg.sequence),
    subtitle: truncate(preview || t('（无文本内容）'), 120),
    properties: [
      { label: t('ID'), value: msg.id, mono: true },
      { label: t('Role'), value: roleLabel(msg.role) },
      { label: t('Channel'), value: channelLabel(msg.channel) },
      { label: t('Sequence'), value: msg.sequence },
      { label: t('Run'), value: msg.run_id || '—', mono: true },
      { label: t('Phase'), value: t(String(msg.metadata?.phase || '—')) },
      { label: t('Reasoning parts'), value: reasoningParts, tone: reasoningParts ? 'purple' : 'muted' },
      { label: t('Content parts'), value: (msg.content || []).length },
      { label: t('Tool call IDs'), value: msg.tool_call_ids?.join(', ') || '—', mono: true },
      { label: t('Provider'), value: msg.source?.protocol || '—' },
      { label: t('Created'), value: formatDateTime(msg.created_at, { seconds: true }) },
    ],
    raw: msg,
    rawLabel: t('Canonical Message JSON'),
  }
  modalInspectorOpen.value = true
}

function selectConversation(id: string) {
  if (id === selectedId.value) return
  openConversationModal(id)
}

// ---------------------------------------------------------------------------
// In-conversation search
// ---------------------------------------------------------------------------
const inConversationQuery = ref('')
const inConversationIndex = ref(-1)

function visibleMessageText(msg: Message): string {
  const chunks: string[] = []
  for (const part of msg.content || []) {
    if (part.type === 'reasoning' || part.type === 'reasoning_summary') continue
    if (part.text) chunks.push(part.text)
    if (part.type === 'tool_call') chunks.push(String(part.metadata?.tool_name || ''), JSON.stringify(part.metadata?.arguments || ''))
    if (part.type === 'tool_result') chunks.push(part.text)
  }
  return chunks.join(' ')
}

const inConversationMatches = computed(() => {
  const q = inConversationQuery.value.trim().toLowerCase()
  if (!q) return []
  return messages.value.filter((m) => visibleMessageText(m).toLowerCase().includes(q)).map((m) => m.id)
})

function jumpToMatch(direction: number) {
  const matches = inConversationMatches.value
  if (!matches.length) {
    targetMessageId.value = ''
    return
  }
  let next = inConversationIndex.value + direction
  if (next < 0) next = matches.length - 1
  if (next >= matches.length) next = 0
  inConversationIndex.value = next
  targetMessageId.value = matches[next]
  timelineRef.value?.scrollToMessage?.(matches[next])
}

function clearMessageSearch() {
  inConversationQuery.value = ''
  inConversationIndex.value = -1
  targetMessageId.value = ''
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------
async function exportConversation(format: 'json' | 'markdown') {
  const conv = currentConversation.value
  if (!conv) return
  exporting.value = true
  try {
    const name = await conversationService.exportFile(conv.id, format, includeReasoningExport.value)
    if (name) toast.success(t('对话已导出'), name)
  } catch (err) {
    toast.error(t('导出对话失败'), apiErrorMessage(err))
  } finally {
    exporting.value = false
  }
}

const deleteOpen = ref(false)
const deleting = ref(false)

async function confirmDelete() {
  const conv = currentConversation.value
  if (!conv) return
  deleting.value = true
  try {
    await conversationService.remove(conv.id)
    deleteOpen.value = false
    toast.success(t('对话已删除'), conv.title)
    const routeDriven = Boolean(routeConversationId.value)
    closeConversationModal()
    if (!routeDriven) await loadConversations()
  } catch (err) {
    toast.error(t('删除对话失败'), apiErrorMessage(err))
  } finally {
    deleting.value = false
  }
}

// Single-message deletion. Provider-imported messages (run_id set) are
// protected by the Core API; only AI/manual messages can be removed.
const messageDeleteTarget = ref<Message | null>(null)
const deletingMessage = ref(false)
const messageDeleteLabel = computed(() => {
  const msg = messageDeleteTarget.value
  if (!msg) return ''
  const preview = truncate(visibleMessageText(msg) || t('（无文本内容）'), 80)
  return `#${msg.sequence} ${roleLabel(msg.role)} / ${channelLabel(msg.channel)}：${preview}`
})

function requestDeleteMessage(msg: Message) {
  const conv = currentConversation.value
  if (!conv?.project_id) {
    toast.error(t('无法删除消息'), t('单条消息删除只支持已关联项目的对话'))
    return
  }
  if (msg.run_id) {
    toast.error(t('Provider 导入消息受保护'), t('只能删除 AI 或手动追加的消息'))
    return
  }
  messageDeleteTarget.value = msg
}

async function confirmDeleteMessage() {
  const conv = currentConversation.value
  const msg = messageDeleteTarget.value
  if (!conv?.project_id || !msg) return
  deletingMessage.value = true
  try {
    await conversationService.removeMessage(conv.id, msg.id, conv.project_id)
    const count = Math.max(0, (conv.message_count ?? messagesTotal.value) - 1)
    messages.value = messages.value.filter((m) => m.id !== msg.id)
    messagesTotal.value = Math.max(0, messagesTotal.value - 1)
    currentConversation.value = { ...conv, message_count: count }
    if (selectedMessage.value?.id === msg.id) {
      selectedMessage.value = null
      if (currentConversation.value) setConversationInspector(currentConversation.value)
    }
    if (targetMessageId.value === msg.id) targetMessageId.value = ''
    messageDeleteTarget.value = null
    toast.success(t('消息已删除'), `#${msg.sequence}`)
    await loadConversations()
  } catch (err) {
    toast.error(t('删除消息失败'), apiErrorMessage(err))
  } finally {
    deletingMessage.value = false
  }
}

watch(selectedId, () => {
  messageDeleteTarget.value = null
})

// Create dialog
const createOpen = ref(false)
const creating = ref(false)
const createForm = reactive({ title: '', project_id: '' })

function openCreate() {
  createForm.title = ''
  createForm.project_id = projectFilter.value || projects.value[0]?.id || ''
  createOpen.value = true
}

async function createConversation() {
  if (!createForm.title.trim()) {
    toast.error(t('请填写对话标题'))
    return
  }
  creating.value = true
  try {
    const conv = await conversationService.create({
      title: createForm.title.trim(), project_id: createForm.project_id || '', status: 'active', tags: [],
    })
    createOpen.value = false
    toast.success(t('对话已创建'), conv.title)
    page.value = 1
    void loadConversations()
    openConversationModal(conv.id)
  } catch (err) {
    toast.error(t('创建对话失败'), apiErrorMessage(err))
  } finally {
    creating.value = false
  }
}

// Import dialog
const importOpen = ref(false)
const importing = ref(false)
const importError = ref('')
const importFile = ref<File | null>(null)
const importFileName = ref('')
const importInput = ref<HTMLInputElement | null>(null)
const importForm = reactive({ title: '', project_id: '', format: 'auto', data: '' })

const importFormats = [
  { value: 'auto', label: t('自动检测（推荐）') },
  { value: 'openai_chat_completions', label: t('OpenAI Chat Completions') },
  { value: 'openai_responses', label: t('OpenAI Responses') },
  { value: 'anthropic_messages', label: t('Anthropic Messages') },
  { value: 'deepseek_chat_completions', label: t('DeepSeek Chat Completions') },
  { value: 'deepseek_responses', label: t('DeepSeek Responses') },
  { value: 'openai_compatible', label: t('OpenAI Compatible') },
  { value: 'custom', label: t('Custom Protocol（仅保留原始数据）') },
]

function openImport(projectId = '') {
  importForm.title = ''
  importForm.project_id = projectId || projectFilter.value || ''
  importForm.format = 'auto'
  importForm.data = ''
  importError.value = ''
  importFile.value = null
  importFileName.value = ''
  importOpen.value = true
}

function triggerImportFile() {
  importInput.value?.click()
}

async function onImportFileSelected(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  if (file.size > 48 * 1024 * 1024) {
    importError.value = t('导入文件超过 48MB 限制。请在导入前裁剪原始 payload。')
    return
  }
  try {
    const text = await file.text()
    importForm.data = text
    importFileName.value = file.name
    importFile.value = file
    if (!importForm.title) importForm.title = file.name.replace(/\.[^.]+$/, '').slice(0, 80)
    importError.value = ''
  } catch (err) {
    importError.value = t('读取文件失败：{0}', (err as Error).message)
  }
}

async function submitImport() {
  if (!importForm.data.trim()) {
    importError.value = t('请粘贴原始 JSON，或选择一个 JSON 文件。')
    return
  }
  let data: unknown
  try {
    data = JSON.parse(importForm.data)
  } catch (err) {
    importError.value = t('输入不是合法 JSON：{0}', (err as Error).message)
    return
  }
  importing.value = true
  importError.value = ''
  try {
    const res = await conversationService.import({
      project_id: importForm.project_id, title: importForm.title.trim(), format: importForm.format, data,
    })
    importOpen.value = false
    const warnings = res.warnings || []
    if (warnings.length) {
      toast.info(t('导入完成，存在规范化提示'), warnings.join('；'))
    } else {
      toast.success(t('导入完成'), res.conversation.title)
    }
    page.value = 1
    void loadConversations()
    openConversationModal(res.conversation.id)
  } catch (err) {
    importError.value = apiErrorMessage(err)
  } finally {
    importing.value = false
  }
}

function openCurrentRun(run: ModelRun) {
  void router.push(`/runs/${run.id}`)
}

async function refreshLive() {
  await Promise.all([loadProjects(), loadConversations()])
  // Preserve local transcript state while the user is reading a specific
  // message or searching; new conversations still appear in the list.
  if (selectedId.value && !selectedMessage.value && !inConversationQuery.value.trim() && !importOpen.value) {
    await loadDetail(selectedId.value)
  }
}

useLiveRefresh(refreshLive, { enabled: () => !listLoading.value && !detailLoading.value })
</script>

<template>
  <div class="page conv-page">
    <PageHeader
      :title='t("对话")'
      :subtitle="pageSubtitle"
    >
      <template #actions>
        <BaseButton icon="refresh" :loading="listLoading" @click="loadConversations">{{ t("刷新") }}</BaseButton>
        <TimeOrderToggle />
        <template v-if="!isProxyView">
          <BaseButton icon="upload" @click="openImport(typeof route.query.project_id === 'string' ? route.query.project_id : '')">{{ t("导入对话") }}</BaseButton>
          <BaseButton variant="primary" icon="plus" @click="openCreate">{{ t("新建对话") }}</BaseButton>
        </template>
        <BaseButton v-else variant="primary" icon="key" @click="router.push('/api?tab=proxy')">{{ t("模型代理设置") }}</BaseButton>
      </template>
    </PageHeader>

    <div class="conv-view-tabs">
      <BaseTabs
        :model-value="conversationView"
        :tabs="conversationViewTabs"
        @update:model-value="switchConversationView"
      />
    </div>

    <div class="conv-shell panel">
      <!-- Left list -->
      <aside class="conv-side">
        <div class="conv-side__head">
          <div class="row-between">
            <div class="row gap-8">
              <Icon name="message" :size="15" class="muted" />
              <strong>{{ isProxyView ? t('模型代理对话') : t('项目对话') }}</strong>
              <span class="count">{{ total }}</span>
            </div>
            <span class="dim" style="font-size: 10.5px">{{ t("按更新时间") }}{{ timeOrder === 'desc' ? t('倒序') : t('正序') }}</span>
          </div>
          <div class="conv-side__filters">
            <div class="conv-side__search">
              <BaseInput v-model="searchQuery" icon="search" :placeholder="searchPlaceholder" @update:model-value="onSearchInput" />
            </div>
            <BaseSelect
              :model-value="projectFilter"
              :options="projectOptions"
              style="width: 220px"
              @update:model-value="setProjectFilter"
            />
          </div>
        </div>
        <div class="conv-side__list scroll-y">
          <div v-if="listError" class="side-error"><ErrorBanner :message="listError" @retry="loadConversations" inline /></div>
          <div v-else-if="listLoading && !conversations.length" class="loading-line"><span class="spinner" /> {{ t("正在加载对话…") }}</div>
          <EmptyState
            v-else-if="!conversations.length"
            :icon="isProxyView ? 'cpu' : 'message'"
            :title="listEmptyTitle"
            :description="listEmptyDescription"
            compact
          />
          <template v-else>
            <button
              v-for="c in orderedConversations"
              :key="c.id"
              type="button"
              class="conv-item"
              :class="{ 'is-active': c.id === selectedId }"
              @click="selectConversation(c.id)"
            >
              <div class="conv-item__top">
                <span class="conv-item__title">{{ c.title }}</span>
                <span class="conv-item__time">{{ relativeTime(c.updated_at) }}</span>
              </div>
              <div class="conv-item__meta">
                <span class="chip chip--mono" :title="c.source_protocol || ''">{{ c.source_model || c.source_protocol || t('空白对话') }}</span>
                <span
                  v-if="isProxyConversation(c)"
                  class="chip conv-item__key"
                  :title="proxyApiKeyTitle(c)"
                >
                  <Icon name="key" :size="10" /> {{ proxyApiKeyLabel(c) }}
                </span>
                <span v-if="!isProxyConversation(c) || c.project_name" class="conv-item__project">
                  <Icon name="folder" :size="11" /> {{ c.project_name || t('未关联项目') }}
                </span>
              </div>
              <div class="conv-item__foot">
                <span>{{ c.message_count ?? 0 }} {{ t("条消息") }}</span>
                <span>·</span>
                <span>{{ c.run_count ?? 0 }} {{ t("次运行") }}</span>
                <span v-if="c.status === 'archived'" class="chip chip--muted">{{ t("已归档") }}</span>
              </div>
            </button>
          </template>
        </div>
        <BasePagination :page="page" :total="total" :page-size="pageSize" @update:page="changePage" />
      </aside>

      <!-- Right detail -->
      <BaseDialog
        :model-value="!!selectedId"
        :title='t("对话详情")'
        :subtitle='t("完整消息时间线、工具调用与运行记录")'
        width="min(1240px, calc(100vw - 48px))"
        @update:model-value="!$event && closeConversationModal()"
      >
      <div class="conversation-modal">
      <section class="conv-main">
        <div v-if="!selectedId" class="conv-empty">
          <div class="conv-empty__art">
            <Icon :name="isProxyView ? 'cpu' : 'message'" :size="28" />
          </div>
          <h2>{{ emptyDetailTitle }}</h2>
          <p>{{ emptyDetailDescription }}</p>
          <div v-if="!isProxyView" class="row gap-8">
            <BaseButton variant="primary" icon="upload" @click="openImport()">{{ t("导入对话") }}</BaseButton>
            <BaseButton icon="plus" @click="openCreate">{{ t("新建空白对话") }}</BaseButton>
          </div>
          <div v-else class="row gap-8">
            <BaseButton variant="primary" icon="key" @click="router.push('/api?tab=proxy')">{{ t("打开模型代理设置") }}</BaseButton>
          </div>
          <div class="conv-empty__hints">
            <template v-if="isProxyView">
              <span class="chip">{{ t("Chat Completions") }}</span>
              <span class="chip">{{ t("Responses") }}</span>
              <span class="chip">{{ t("SSE 流式") }}</span>
              <span class="chip">{{ t("usage / 推理记录") }}</span>
            </template>
            <template v-else>
              <span class="chip">{{ t("FTS5 全文检索") }}</span>
              <span class="chip">{{ t("reasoning 默认折叠") }}</span>
              <span class="chip">{{ t("Tool Call 生命周期") }}</span>
              <span class="chip">{{ t("Raw payload 保留") }}</span>
            </template>
          </div>
        </div>

        <div v-else-if="detailLoading && !currentConversation" class="conv-center-loader">
          <div class="loading-line"><span class="spinner" /> {{ t("正在加载对话…") }}</div>
        </div>

        <div v-else-if="detailError" class="conv-center-loader">
          <ErrorBanner :message="detailError" @retry="loadDetail(selectedId)" />
          <BaseButton icon="arrow-left" @click="closeConversationModal">{{ t("返回对话列表") }}</BaseButton>
        </div>

        <template v-else-if="currentConversation">
          <header class="detail-head">
            <div class="detail-head__main">
              <div class="row wrap gap-8">
                <h2>{{ currentConversation.title }}</h2>
                <BaseBadge :tone="currentConversation.status === 'active' ? 'success' : 'muted'" dot>{{ currentConversation.status === 'active' ? t('活跃') : t('已归档') }}</BaseBadge>
                <button
                  v-if="currentConversation.project_id"
                  type="button"
                  class="project-link"
                  @click="router.push(`/projects/${currentConversation.project_id}`)"
                >
                  <Icon name="folder" :size="12" /> {{ currentConversation.project_name || projectNameById.get(currentConversation.project_id) || currentConversation.project_id }}
                </button>
              </div>
              <div class="detail-head__meta">
                <span class="mono">{{ currentConversation.source_provider || '—' }}</span>
                <span class="dim">/</span>
                <span class="mono">{{ currentConversation.source_protocol || '—' }}</span>
                <span v-if="currentConversation.source_model" class="chip chip--mono">{{ currentConversation.source_model }}</span>
                <span
                  v-if="isProxyConversation(currentConversation)"
                  class="chip"
                  :title="proxyApiKeyTitle(currentConversation)"
                >
                  <Icon name="key" :size="11" /> {{ t("API Key：") }}{{ proxyApiKeyLabel(currentConversation) }}
                </span>
                <span class="dim">·</span>
                <span>{{ messagesTotal }} {{ t("条消息") }}{{ messagesTotal > messages.length ? t('（已加载 {0}）', messages.length) : '' }}</span>
                <span class="dim">·</span>
                <span>{{ runs.length }} {{ t("次运行") }}</span>
                <span class="dim">·</span>
                <span :title="formatDateTime(currentConversation.created_at, { seconds: true })">{{ t("创建于") }} {{ formatDateTime(currentConversation.created_at) }}</span>
              </div>
              <div v-if="runs.length" class="run-strip">
                <button
                  v-for="run in runs.slice(0, 4)"
                  :key="run.id"
                  type="button"
                  class="run-chip"
                  :title="t('打开 Model Run {0}', run.id)"
                  @click="openCurrentRun(run)"
                >
                  <span class="dot" :class="`dot--${RUN_STATUS_TONE[run.status] === 'success' ? 'success' : RUN_STATUS_TONE[run.status] === 'danger' ? 'danger' : RUN_STATUS_TONE[run.status] === 'info' ? 'accent' : 'warning'}`" />
                  <span>{{ run.model_name || run.provider_name || run.protocol || run.id.slice(0, 12) }}</span>
                  <span class="run-chip__status">{{ RUN_STATUS_LABELS[run.status] || run.status }}</span>
                </button>
                <span v-if="runs.length > 4" class="dim" style="font-size: 10.5px">+{{ runs.length - 4 }}</span>
              </div>
            </div>
            <div class="detail-head__actions">
              <BaseButton
                size="sm"
                icon="panel-right"
                :active="modalInspectorOpen"
                @click="toggleConversationInspector"
              > {{ t("数据详情") }} </BaseButton>
              <label class="check-row" :title='t("导出时是否包含推理内容")'>
                <BaseCheckbox v-model="includeReasoningExport" :label='t("含推理")' />
              </label>
              <BaseButton size="sm" icon="download" :loading="exporting" @click="exportConversation('json')">{{ t("JSON") }}</BaseButton>
              <BaseButton size="sm" icon="download" :loading="exporting" @click="exportConversation('markdown')">{{ t("Markdown") }}</BaseButton>
              <BaseButton size="sm" variant="danger" icon="trash" @click="deleteOpen = true">{{ t("删除") }}</BaseButton>
            </div>
          </header>

          <div class="message-tool">
            <div class="message-tool__left">
              <Icon name="list" :size="14" />
              <span class="section-title">{{ t("消息时间线") }}</span>
              <span class="dim">{{ t("· 点击消息右上角的面板图标在右侧查看规范化数据") }}</span>
              <span v-if="canDeleteMessages" class="dim">{{ t("· 消息右上角的删除图标仅对 AI/手动追加消息可用") }}</span>
              <span v-else class="dim">{{ t("· 关联项目后可删除单条消息") }}</span>
            </div>
            <div class="message-search">
              <BaseInput
                v-model="inConversationQuery"
                icon="search"
                size="sm"
                :placeholder='t("在已加载消息中查找…")'
                @enter="jumpToMatch(1)"
                @update:model-value="inConversationIndex = -1"
              />
              <template v-if="inConversationQuery.trim()">
                <span class="message-search__count">
                  {{ inConversationMatches.length ? `${Math.max(inConversationIndex, 0) + 1}/${inConversationMatches.length}` : '0/0' }}
                </span>
                <button type="button" class="mini-btn" :title='t("上一处")' :disabled="!inConversationMatches.length" @click="jumpToMatch(-1)"><Icon name="chevron-up" :size="13" /></button>
                <button type="button" class="mini-btn" :title='t("下一处")' :disabled="!inConversationMatches.length" @click="jumpToMatch(1)"><Icon name="chevron-down" :size="13" /></button>
                <button type="button" class="mini-btn" :title='t("清除查找")' @click="clearMessageSearch"><Icon name="x" :size="13" /></button>
              </template>
            </div>
          </div>

          <div class="timeline-wrap">
            <MessageTimeline
              :key="timelineKey"
              ref="timelineRef"
              :messages="messages"
              :calls="callMap"
              :selected-id="selectedMessage?.id || ''"
              :target-id="targetMessageId"
              :can-delete-messages="canDeleteMessages"
              :has-older="hasOlderMessages"
              :loading-older="messagesLoadingOlder"
              @select="inspectMessage"
              @delete="requestDeleteMessage"
              @load-older="loadOlderMessages"
            />
          </div>
        </template>
      </section>
      <aside v-if="modalInspectorOpen && modalInspector" class="conv-inspector">
        <InspectorPanel
          :inspector="modalInspector"
          :title='t("数据详情")'
          :close-title='t("关闭数据详情")'
          @close="modalInspectorOpen = false"
        />
      </aside>
      </div>
      </BaseDialog>
    </div>

    <!-- Create conversation -->
    <BaseDialog v-model="createOpen" :title='t("新建对话")' :subtitle='t("创建空白逻辑对话，用于手动添加消息或后续导入")' size="sm">
      <div class="col" style="gap: 12px">
        <div class="field">
          <label class="field-label">{{ t("标题") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="createForm.title" :placeholder='t("对话标题")' data-autofocus />
        </div>
        <div class="field">
          <label class="field-label">{{ t("关联项目") }}</label>
          <BaseSelect v-model="createForm.project_id" :options="createProjectOptions" />
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="creating" @click="createOpen = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="creating" icon="plus" @click="createConversation">{{ t("创建对话") }}</BaseButton>
      </template>
    </BaseDialog>

    <!-- Import dialog -->
    <BaseDialog
      v-model="importOpen"
      :title='t("导入模型交互数据")'
      :subtitle='t("原始 API 数据 → Raw Parser → Protocol Adapter → Canonical Schema → Storage")'
      size="xl"
    >
      <div class="import-grid">
        <div class="import-form">
          <div class="form-grid">
            <div class="field">
              <label class="field-label">{{ t("导入格式") }}</label>
              <BaseSelect v-model="importForm.format" :options="importFormats" />
            </div>
            <div class="field">
              <label class="field-label">{{ t("关联项目") }}</label>
              <BaseSelect v-model="importForm.project_id" :options="importProjectOptions" />
            </div>
            <div class="field span-2">
              <label class="field-label">{{ t("标题（可选，留空自动生成）") }}</label>
              <BaseInput v-model="importForm.title" :placeholder='t("例如：用户分片方案讨论")' />
            </div>
            <div class="field span-2">
              <div class="row-between">
                <label class="field-label">{{ t("原始请求 / 响应 JSON") }} <span class="danger-text">*</span></label>
                <div class="row gap-6">
                  <span v-if="importFileName" class="dim" style="font-size: 10.5px">{{ importFileName }}</span>
                  <BaseButton size="sm" icon="upload" @click="triggerImportFile">{{ t("选择文件") }}</BaseButton>
                  <input ref="importInput" type="file" accept=".json,application/json,text/plain" class="file-input" @change="onImportFileSelected" />
                </div>
              </div>
              <BaseTextarea v-model="importForm.data" mono :rows="13" :placeholder='t("粘贴 {\"request\": {...}, \"response\": {...}}，或直接粘贴一个请求 / 响应 JSON。")' />
            </div>
          </div>
          <div v-if="importError" class="callout callout--danger mt-12">
            <Icon name="alert" :size="14" />
            <span>{{ importError }}</span>
          </div>
        </div>
        <aside class="import-help">
          <div class="eyebrow">{{ t("怎么组织数据？") }}</div>
          <ul class="import-help__list">
            <li><strong>{{ t("完整调用") }}</strong><span>{{ t("推荐使用信封：") }}<code>{ "request": {…}, "response": {…} }</code>{{ t("，同时保留请求与响应。") }}</span></li>
            <li><strong>{{ t("单个请求或响应") }}</strong><span>{{ t("只有请求时，缺少响应的运行会记为 pending；只有响应时也能被解析。") }}</span></li>
            <li><strong>{{ t("自动识别") }}</strong><span>{{ t("根据") }} <code>messages</code> / <code>input</code> / <code>output</code> / <code>content</code>{{ t("、model 名与显式 format 判断协议。") }}</span></li>
            <li><strong>{{ t("不会丢失") }}</strong><span>{{ t("未知字段、未知内容块和原始 payload 都会保存为 raw_payload 与 raw 文件。") }}</span></li>
          </ul>
          <div class="callout callout--info mt-12">
            <Icon name="shield" :size="13" />
            <span>{{ t("导入的") }} <code>reasoning_content</code> {{ t("/ thinking / reasoning summary 会分开保存并默认折叠，不会被当作最终回答。没有返回的推理内容不会由 AIMemory 补写。") }}</span>
          </div>
          <div class="callout mt-8">
            <Icon name="info" :size="13" />
            <span>{{ t("单文件上限约 48MB。当前版本不解析原始 SSE 文本流；如信封中提供") }} <code>stream_events</code> {{ t("数组，会一并保存。") }}</span>
          </div>
        </aside>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="importing" @click="importOpen = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="importing" icon="upload" @click="submitImport">{{ t("导入并标准化") }}</BaseButton>
      </template>
    </BaseDialog>

    <ConfirmDialog
      :model-value="deleteOpen"
      :title='t("删除对话")'
      :message="t('确定删除对话「{0}」吗？', currentConversation?.title || '')"
      :detail='t("对话与消息将被软删除，FTS 索引同步移除；原始 runs、工具调用等记录仍保留在数据库中。")'
      :confirm-label='t("删除对话")'
      danger
      :loading="deleting"
      @update:model-value="!$event && (deleteOpen = false)"
      @confirm="confirmDelete"
    />

    <ConfirmDialog
      :model-value="!!messageDeleteTarget"
      :title='t("删除消息")'
      :message="t('确定删除消息「{0}」吗？', messageDeleteLabel)"
      :detail='t("消息将从对话中软删除并从全文检索移除；底层 run、工具调用与原始记录仍保留。Provider 导入消息不受此操作影响。")'
      :confirm-label='t("删除消息")'
      danger
      :loading="deletingMessage"
      @update:model-value="!$event && (messageDeleteTarget = null)"
      @confirm="confirmDeleteMessage"
    />
  </div>
</template>

<style scoped lang="scss">
.conv-page {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
  padding-bottom: 18px;
}

.conv-view-tabs {
  flex-shrink: 0;
  margin-bottom: 12px;
}

.conv-shell {
  flex: 1;
  min-height: 0;
  display: flex;
  overflow: hidden;
  border-radius: 9px;
}

.conv-side {
  width: 100%;
  flex: 1;
  display: flex;
  flex-direction: column;
  background: var(--surface-inset);
  min-height: 0;
}

.conv-side__head {
  padding: 12px 14px 10px;
  border-bottom: 1px solid var(--border-subtle);
  flex-shrink: 0;
}

.conv-side__head strong {
  font-size: 12.5px;
  font-weight: 650;
}

.conv-side__filters {
  display: flex;
  flex-direction: row;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 9px;
}

.conv-side__search {
  flex: 1 1 280px;
  max-width: 460px;
  min-width: 200px;
}

.conv-side__search > * {
  width: 100%;
}

.conv-side__list {
  flex: 1;
  min-height: 0;
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  overflow-y: auto;
}

.side-error {
  padding: 6px;
}

.conv-item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  grid-template-areas:
    "top top"
    "meta foot";
  align-items: center;
  column-gap: 14px;
  row-gap: 6px;
  width: 100%;
  padding: 10px 12px;
  border-radius: 8px;
  text-align: left;
  color: var(--text-2);
  border: 1px solid var(--border-subtle);
  background: var(--surface-1);
  transition: background 110ms ease, border-color 110ms ease;
}

.conv-item + .conv-item {
  margin-top: 0;
}

.conv-item:hover {
  background: var(--surface-hover);
  border-color: var(--border);
}

.conv-item.is-active {
  background: var(--accent-soft);
  border-color: var(--accent-border);
}

.conv-item__top {
  display: flex;
  align-items: baseline;
  gap: 8px;
  grid-area: top;
  min-width: 0;
}

.conv-item__title {
  flex: 1;
  min-width: 0;
  color: var(--text-1);
  font-size: 12.5px;
  font-weight: 550;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.conv-item.is-active .conv-item__title {
  color: var(--accent-strong);
}

.conv-item__time {
  color: var(--text-4);
  font-size: 10px;
  white-space: nowrap;
  flex-shrink: 0;
}

.conv-item__meta {
  display: flex;
  align-items: center;
  gap: 6px;
  grid-area: meta;
  margin-top: 0;
  min-width: 0;
}

.conv-item__meta .chip {
  max-width: 140px;
  overflow: hidden;
  text-overflow: ellipsis;
  background: var(--surface-2);
}

.conv-item__project {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--text-3);
  font-size: 10.5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.conv-item__key {
  flex-shrink: 0;
  color: var(--text-2);
}

.conv-item__key svg {
  color: var(--accent);
}

.conv-item__foot {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 5px;
  grid-area: foot;
  color: var(--text-4);
  font-size: 10px;
  margin-top: 0;
  white-space: nowrap;
}

.conv-main {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  background: var(--surface-1);
}

.conversation-modal {
  height: min(74vh, 720px);
  min-height: 0;
  display: flex;
}

.conversation-modal .conv-main {
  height: 100%;
}

.conv-inspector {
  width: 320px;
  flex-shrink: 0;
  min-width: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--bg-sidebar);
  border-left: 1px solid var(--border);
  overflow: hidden;
}

@media (max-width: 1200px) {
  .conv-inspector {
    width: 280px;
  }
}

.conv-empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 32px;
  text-align: center;
}

.conv-empty__art {
  width: 62px;
  height: 62px;
  border-radius: 16px;
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  color: var(--accent-strong);
  margin-bottom: 4px;
}

.conv-empty h2 {
  font-size: 16px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.conv-empty p {
  max-width: 54ch;
  color: var(--text-3);
  font-size: 12px;
  line-height: 1.7;
}

.conv-empty__hints {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 6px;
  margin-top: 6px;
}

.conv-center-loader {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 30px;
}

.conv-center-loader .error-banner {
  width: min(560px, 100%);
}

.detail-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  padding: 12px 14px 10px;
  border-bottom: 1px solid var(--border-subtle);
  flex-shrink: 0;
}

.detail-head__main {
  min-width: 0;
}

.detail-head h2 {
  font-size: 15px;
  font-weight: 650;
  letter-spacing: -0.01em;
  line-height: 1.35;
  overflow-wrap: anywhere;
}

.project-link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11px;
  color: var(--text-2);
  background: var(--surface-2);
  border: 1px solid var(--border-subtle);
  border-radius: 4px;
  padding: 2px 6px;
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.project-link:hover {
  color: var(--text-1);
  border-color: var(--border-strong);
}

.detail-head__meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  color: var(--text-3);
  font-size: 11px;
  margin-top: 6px;
}

.detail-head__meta .mono {
  font-size: 10.5px;
}

.run-strip {
  display: flex;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
  margin-top: 8px;
}

.run-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 22px;
  padding: 0 7px;
  border: 1px solid var(--border-subtle);
  border-radius: 4px;
  background: var(--surface-2);
  color: var(--text-3);
  font-size: 10.5px;
  max-width: 230px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.run-chip:hover {
  border-color: var(--border-strong);
  color: var(--text-1);
}

.run-chip__status {
  color: var(--text-4);
  font-size: 9.5px;
}

.detail-head__actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  flex-wrap: wrap;
  flex-shrink: 0;
}

.message-tool {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 38px;
  padding: 5px 12px;
  border-bottom: 1px solid var(--border-subtle);
  background: var(--surface-inset);
  flex-shrink: 0;
  flex-wrap: wrap;
}

.message-tool__left {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--text-3);
  font-size: 11px;
  min-width: 0;
}

.message-tool__left .section-title {
  white-space: nowrap;
}

.message-tool__left .dim {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.message-search {
  display: flex;
  align-items: center;
  gap: 5px;
  width: min(300px, 100%);
}

.message-search__count {
  font-family: var(--font-mono);
  font-size: 10.5px;
  color: var(--text-3);
  white-space: nowrap;
  min-width: 30px;
  text-align: right;
}

.timeline-wrap {
  flex: 1;
  min-height: 0;
  position: relative;
  background: var(--bg-main);
}

.mini-btn {
  width: 25px;
  height: 25px;
  display: grid;
  place-items: center;
  border-radius: 4px;
  color: var(--text-3);
  border: 1px solid transparent;
  transition: background 110ms ease, color 110ms ease, border-color 110ms ease;
}

.mini-btn:hover:not(:disabled) {
  background: var(--surface-2);
  border-color: var(--border);
  color: var(--text-1);
}

.mini-btn:disabled {
  opacity: 0.35;
}

.count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 22px;
  height: 19px;
  padding: 0 6px;
  border-radius: 5px;
  background: var(--surface-2);
  border: 1px solid var(--border);
  color: var(--text-3);
  font-size: 11px;
  font-weight: 550;
}

.file-input {
  display: none;
}

.import-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.7fr) minmax(230px, 0.9fr);
  gap: 16px;
}

.import-help {
  border-left: 1px solid var(--border-subtle);
  padding-left: 16px;
  min-width: 0;
}

.import-help__list {
  margin-top: 9px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.import-help__list li {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.import-help__list strong {
  font-size: 11.5px;
  color: var(--text-1);
}

.import-help__list span {
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.55;
}

.import-help code {
  font-family: var(--font-mono);
  font-size: 10.5px;
  background: var(--surface-3);
  border-radius: 3px;
  padding: 1px 4px;
  color: var(--text-2);
}

@media (max-width: 1250px) {
  .conv-side { width: 250px; }
  .detail-head { flex-direction: column; }
  .detail-head__actions { justify-content: flex-start; }
  .import-grid { grid-template-columns: 1fr; }
  .import-help { border-left: none; padding-left: 0; border-top: 1px solid var(--border-subtle); padding-top: 12px; }
}
</style>
