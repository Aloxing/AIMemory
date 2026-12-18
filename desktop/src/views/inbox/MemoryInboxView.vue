<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import BaseButton from '@/components/base/BaseButton.vue'
import Icon from '@/components/base/Icon.vue'
import MarkdownView from '@/components/common/MarkdownView.vue'
import TimeOrderToggle from '@/components/common/TimeOrderToggle.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import MemoryProvenancePanel from '@/components/inbox/MemoryProvenancePanel.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import { useTimeOrder, useTimeOrderPreference } from '@/composables/useTimeOrder'
import { projectService } from '@/services/project.service'
import { knowledgeService } from '@/services/knowledge.service'
import { conversationService } from '@/services/conversation.service'
import { apiErrorMessage } from '@/services/http'
import { useAppStore } from '@/stores/app'
import type { Project } from '@/types/project'
import type { KnowledgeNode } from '@/types/knowledge'
import { KNOWLEDGE_CATEGORIES, KNOWLEDGE_STATUSES } from '@/types/knowledge'
import type { Conversation, Message } from '@/types/canonical'
import type { MemoryInboxItem, MemoryKind } from '@/types/memory'
import { formatDateTime } from '@/utils/format'

type InboxFilter = MemoryKind | 'all'

const router = useRouter()
const app = useAppStore()

const LIMIT = 200
const loading = ref(false)
const loaded = ref(false)
const error = ref('')
const projects = ref<Project[]>([])
const knowledge = ref<KnowledgeNode[]>([])
const conversations = ref<Conversation[]>([])
const query = ref('')
const filter = ref<InboxFilter>('all')
const selectedKey = ref('')
const { timeOrder } = useTimeOrderPreference()

const conversationMessages = ref<Message[]>([])
const messagesLoading = ref(false)
const messagesError = ref('')
let messageRequest = 0

const projectMap = computed(() => new Map(projects.value.map((project) => [project.id, project])))
const sortedProjects = useTimeOrder(projects, (project) => project.updated_at)

const memoryItems = computed<MemoryInboxItem[]>(() => {
  const knowledgeItems = knowledge.value.map((node) => ({
    key: `knowledge:${node.id}`,
    kind: 'knowledge' as const,
    id: node.id,
    title: node.title,
    projectId: node.project_id,
    projectName: node.project_name || (node.project_id ? projectMap.value.get(node.project_id)?.name : '') || node.project_id || '未归属项目',
    updatedAt: node.updated_at,
    category: node.category,
    status: node.status,
    version: node.version,
    sourceConversationId: node.source_conversation_id,
    messageCount: null,
    sourceModel: null,
    sourceProtocol: null,
    actor: null,
    tags: node.tags || [],
    content: node.content || '',
    node,
  }))

  const conversationItems = conversations.value.map((conversation) => ({
    key: `conversation:${conversation.id}`,
    kind: 'conversation' as const,
    id: conversation.id,
    title: conversation.title,
    projectId: conversation.project_id,
    projectName: conversation.project_name || (conversation.project_id ? projectMap.value.get(conversation.project_id)?.name : '') || conversation.project_id || '未归属项目',
    updatedAt: conversation.updated_at,
    category: '',
    status: conversation.status || 'active',
    version: null,
    sourceConversationId: null,
    messageCount: conversation.message_count ?? null,
    sourceModel: conversation.source_model,
    sourceProtocol: conversation.source_protocol,
    actor: conversation.metadata?.actor || null,
    tags: conversation.tags || [],
    content: '',
    conversation,
  }))

  return [...knowledgeItems, ...conversationItems].sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt))
})
const orderedMemoryItems = useTimeOrder(memoryItems, (item) => item.updatedAt)

const counts = computed(() => ({
  all: memoryItems.value.length,
  knowledge: memoryItems.value.filter((item) => item.kind === 'knowledge').length,
  conversation: memoryItems.value.filter((item) => item.kind === 'conversation').length,
}))

const filteredItems = computed(() => {
  const needle = query.value.trim().toLowerCase()
  return orderedMemoryItems.value.filter((item) => {
    if (filter.value !== 'all' && item.kind !== filter.value) return false
    if (!needle) return true
    return [
      item.title,
      item.projectName,
      item.kind === 'knowledge' ? KNOWLEDGE_CATEGORIES[item.category] || item.category : '',
      item.tags.join(' '),
    ]
      .join(' ')
      .toLowerCase()
      .includes(needle)
  })
})

const selectedItem = computed(() => filteredItems.value.find((item) => item.key === selectedKey.value) || null)
const sourceConversationTitle = computed(() => {
  const id = selectedItem.value?.sourceConversationId
  if (!id) return null
  return conversations.value.find((conversation) => conversation.id === id)?.title || null
})

function categoryLabel(item: MemoryInboxItem): string {
  return item.kind === 'knowledge' ? KNOWLEDGE_CATEGORIES[item.category] || item.category : ''
}

function statusLabel(item: MemoryInboxItem): string {
  if (item.kind === 'knowledge') return KNOWLEDGE_STATUSES[item.status] || item.status
  return item.status === 'active' ? '活跃' : item.status === 'archived' ? '已归档' : item.status
}

function pickDefaultItem(items: MemoryInboxItem[]): MemoryInboxItem | null {
  return items.find((item) => item.kind === 'knowledge') || items[0] || null
}

async function load(showSpinner = true) {
  if (loading.value) return
  if (showSpinner) loading.value = true
  error.value = ''
  try {
    const [projectResult, knowledgeResult, conversationResult] = await Promise.all([
      projectService.list(),
      knowledgeService.list({ limit: LIMIT }),
      conversationService.list({ limit: LIMIT }),
    ])
    projects.value = projectResult.items
    knowledge.value = knowledgeResult.items
    conversations.value = conversationResult.items
    loaded.value = true
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
}

function selectItem(item: MemoryInboxItem) {
  selectedKey.value = item.key
}

function resetFilters() {
  query.value = ''
  filter.value = 'all'
}

function openProject(projectId: string | null) {
  if (projectId) void router.push(`/projects/${projectId}`)
}

function openDataOverview() {
  void router.push('/insights')
}

function go(path: string) {
  void router.push(path)
}

const conversationId = computed(() => (selectedItem.value?.kind === 'conversation' ? selectedItem.value.id : ''))

async function loadMessages(id: string) {
  conversationMessages.value = []
  messagesError.value = ''
  if (!id) {
    messagesLoading.value = false
    return
  }
  const request = ++messageRequest
  messagesLoading.value = true
  try {
    const result = await conversationService.messagesPage(id, 50, 0, 'asc')
    if (request !== messageRequest) return
    conversationMessages.value = result.items
  } catch (err) {
    if (request === messageRequest) messagesError.value = apiErrorMessage(err)
  } finally {
    if (request === messageRequest) messagesLoading.value = false
  }
}

function messageText(message: Message): string {
  const parts = message.content ?? []
  return parts
    .map((part) => (part.type === 'text' || part.text ? part.text : ''))
    .filter(Boolean)
    .join('\n')
    .trim()
}

const roleLabels: Record<string, string> = {
  system: '系统',
  developer: '开发者',
  user: '用户',
  assistant: '助手',
  tool: '工具',
  function_legacy: '函数',
  custom: '自定义',
}

const finalMessages = computed(() => {
  const withText = conversationMessages.value.filter((message) => messageText(message).trim().length > 0)
  const finals = withText.filter((message) => message.channel === 'final' || !message.channel)
  return finals.length ? finals : withText
})
const previewMessages = computed(() => finalMessages.value.slice(0, 4))
const previewFootNote = computed(() => {
  const total = selectedItem.value?.messageCount ?? finalMessages.value.length
  if (previewMessages.value.length < finalMessages.value.length) {
    return `仅显示开头 ${previewMessages.value.length} 条，共 ${total} 条消息`
  }
  return `共 ${total} 条消息`
})

watch(filteredItems, (items) => {
  if (items.some((item) => item.key === selectedKey.value)) return
  selectedKey.value = pickDefaultItem(items)?.key || ''
})

watch(
  [conversationId, () => app.dataRevision],
  ([id]) => {
    void loadMessages(id)
  },
  { immediate: true },
)

onMounted(() => {
  void load()
})

useLiveRefresh(() => load(false), { enabled: () => !loading.value })
</script>

<template>
  <div class="memory-inbox">
    <h1 class="visually-hidden">收件箱</h1>
    <div v-if="error" class="inbox-error">
      <ErrorBanner :message="error" @retry="load()" />
    </div>

    <div class="inbox-grid" :class="{ 'is-context-hidden': !app.layout.inspectorVisible }">
      <aside class="inbox-list" aria-label="项目与最近记忆">
        <div class="inbox-head">
          <div class="inbox-head__line">
            <span>{{ projects.length }} 个项目，{{ memoryItems.length }} 条记忆</span>
            <div class="inbox-head__actions">
              <TimeOrderToggle size="sm" />
              <button type="button" class="inbox-data-link" title="打开数据分析" @click="openDataOverview">
                <Icon name="dashboard" :size="12" />
                <span>分析</span>
              </button>
            </div>
          </div>

          <label class="inbox-search">
            <Icon name="search" :size="15" />
            <input
              v-model="query"
              type="search"
              placeholder="搜索标题、项目或分类"
              aria-label="搜索标题、项目或分类"
              autocomplete="off"
              spellcheck="false"
            />
            <button v-if="query" type="button" class="inbox-search__clear" aria-label="清除搜索" @click="query = ''">
              <Icon name="x" :size="12" />
            </button>
          </label>

          <div class="inbox-filters" role="group" aria-label="按类型筛选记忆">
            <button type="button" class="inbox-chip" :class="{ 'is-active': filter === 'all' }" :aria-pressed="filter === 'all'" @click="filter = 'all'">
              全部 <span>{{ counts.all }}</span>
            </button>
            <button type="button" class="inbox-chip" :class="{ 'is-active': filter === 'knowledge' }" :aria-pressed="filter === 'knowledge'" @click="filter = 'knowledge'">
              知识 <span>{{ counts.knowledge }}</span>
            </button>
            <button type="button" class="inbox-chip" :class="{ 'is-active': filter === 'conversation' }" :aria-pressed="filter === 'conversation'" @click="filter = 'conversation'">
              对话 <span>{{ counts.conversation }}</span>
            </button>
          </div>
        </div>

        <div class="inbox-scroll scroll-y">
          <div v-if="loading && !loaded" class="inbox-loading">
            <span class="spinner" />
            <span>正在读取本地记忆…</span>
          </div>

          <template v-else>
            <section class="inbox-projects" aria-labelledby="inbox-projects-title">
              <div class="inbox-sec-head">
                <h2 id="inbox-projects-title">{{ timeOrder === 'desc' ? '最近项目' : '项目（正序）' }}</h2>
                <span class="inbox-sec-count">{{ projects.length }} 个</span>
              </div>
              <div v-if="sortedProjects.length">
                <button
                  v-for="project in sortedProjects"
                  :key="project.id"
                  type="button"
                  class="project-row"
                  :title="project.description || project.name"
                  @click="openProject(project.id)"
                >
                  <span class="project-row__top">
                    <span class="project-row__name">{{ project.name }}</span>
                  </span>
                  <span class="project-desc">{{ project.description || '暂无描述' }}</span>
                  <span class="project-counts">
                    <span><b>{{ project.knowledge_count ?? 0 }}</b> 知识</span>
                    <span><b>{{ project.conversation_count ?? 0 }}</b> 对话</span>
                  </span>
                </button>
              </div>
              <p v-else class="inbox-sec-empty">还没有项目。</p>
            </section>

            <section aria-labelledby="inbox-memory-title">
              <div class="inbox-sec-head">
                <h2 id="inbox-memory-title">{{ timeOrder === 'desc' ? '最近记忆' : '记忆（正序）' }}</h2>
                <span class="inbox-sec-count">{{ filteredItems.length }} 条</span>
              </div>

              <template v-if="memoryItems.length">
                <div v-if="filteredItems.length" class="memory-list">
                  <button
                    v-for="item in filteredItems"
                    :key="item.key"
                    type="button"
                    class="memory-row"
                    :class="{ 'is-selected': selectedKey === item.key }"
                    :aria-current="selectedKey === item.key ? 'true' : undefined"
                    @click="selectItem(item)"
                  >
                    <span class="memory-kind" :class="{ 'is-conversation': item.kind === 'conversation' }">
                      <Icon :name="item.kind === 'knowledge' ? 'book' : 'message'" :size="15" />
                    </span>
                    <span class="memory-main">
                      <span class="memory-title">{{ item.title }}</span>
                      <span class="memory-meta">
                        <template v-if="item.kind === 'knowledge'">
                          <span>{{ categoryLabel(item) }}</span>
                          <span class="meta-sep" aria-hidden="true" />
                          <span>{{ formatDateTime(item.updatedAt) }}</span>
                        </template>
                        <template v-else>
                          <span>{{ item.messageCount ?? 0 }} 条消息</span>
                          <span class="meta-sep" aria-hidden="true" />
                          <span>{{ formatDateTime(item.updatedAt) }}</span>
                        </template>
                      </span>
                    </span>
                    <span class="memory-mark" aria-hidden="true" />
                  </button>
                </div>

                <EmptyState
                  v-else
                  icon="search"
                  title="没有匹配的记忆"
                  description="换一个关键词，或者回到全部记忆。"
                  compact
                >
                  <BaseButton size="sm" @click="resetFilters">清除筛选</BaseButton>
                </EmptyState>
              </template>

              <EmptyState
                v-else
                icon="book"
                title="还没有记忆"
                description="导入一段对话，或写回一条项目知识，这里会出现第一条可阅读的记忆。"
                compact
              >
                <BaseButton size="sm" icon="upload" @click="go('/conversations?import=1')">导入对话</BaseButton>
              </EmptyState>
            </section>
          </template>
        </div>
      </aside>

      <article class="inbox-reader" aria-label="记忆阅读">
        <div v-if="selectedItem" class="reader-inner">
          <div class="reader-tags">
            <span class="reader-tag" :class="selectedItem.kind === 'knowledge' ? 'reader-tag--kind' : 'reader-tag--conversation'">
              {{ selectedItem.kind === 'knowledge' ? '知识' : '对话' }}
            </span>
            <span v-if="selectedItem.kind === 'knowledge'" class="reader-tag reader-tag--category">
              {{ categoryLabel(selectedItem) }}
            </span>
            <span v-if="selectedItem.kind === 'knowledge'" class="reader-tag reader-tag--status">
              {{ statusLabel(selectedItem) }}
            </span>
            <span v-else-if="selectedItem.sourceProtocol" class="reader-tag reader-tag--category">
              {{ selectedItem.sourceProtocol }}
            </span>
          </div>

          <h2 class="reader-title">{{ selectedItem.title }}</h2>

          <div class="reader-meta">
            <button type="button" class="reader-project" :disabled="!selectedItem.projectId" @click="openProject(selectedItem.projectId)">
              {{ selectedItem.projectName }}
            </button>
            <span class="sep" aria-hidden="true" />
            <span v-if="selectedItem.kind === 'knowledge' && selectedItem.version !== null" class="reader-mono">v{{ selectedItem.version }}</span>
            <span v-if="selectedItem.kind === 'knowledge' && selectedItem.version !== null" class="sep" aria-hidden="true" />
            <span class="reader-mono">{{ formatDateTime(selectedItem.updatedAt) }}</span>
            <template v-if="selectedItem.kind === 'conversation'">
              <span class="sep" aria-hidden="true" />
              <span>{{ selectedItem.messageCount ?? 0 }} 条消息</span>
            </template>
          </div>

          <hr class="reader-rule" />

          <div v-if="selectedItem.kind === 'knowledge'" class="reader-content">
            <MarkdownView :source="selectedItem.content || ''" empty-text="这条知识还没有正文。" />
          </div>

          <div v-else class="reader-content">
            <div class="thread-head">
              <span>消息节选</span>
              <span>{{ previewMessages.length }} / {{ selectedItem.messageCount ?? 0 }}</span>
            </div>

            <div v-if="messagesLoading" class="loading-line">
              <span class="spinner" />
              <span>正在读取消息…</span>
            </div>
            <p v-else-if="messagesError" class="thread-error">{{ messagesError }}</p>
            <template v-else-if="conversationMessages.length">
              <div v-for="message in previewMessages" :key="message.id" class="thread-message">
                <span class="thread-role">{{ roleLabels[message.role] || message.role }}</span>
                <p class="thread-text">{{ messageText(message) }}</p>
              </div>
              <div class="thread-foot">
                <span>{{ previewFootNote }}</span>
                <BaseButton size="sm" icon="message" @click="router.push(`/conversations/${selectedItem.id}`)">打开完整对话</BaseButton>
              </div>
            </template>
            <EmptyState v-else icon="message" title="还没有消息" description="这段对话的正文尚未导入。" compact>
              <BaseButton size="sm" @click="router.push(`/conversations/${selectedItem.id}`)">打开完整对话</BaseButton>
            </EmptyState>
          </div>
        </div>

        <div v-else class="reader-empty">
          <div v-if="loading && !loaded" class="loading-line">
            <span class="spinner" />
            <span>正在读取本地记忆…</span>
          </div>
          <EmptyState
            v-else-if="!memoryItems.length"
            icon="inbox"
            title="从一条记忆开始"
            description="导入一段对话，或写回一条项目知识，项目记忆会从这里开始累积。"
          >
            <BaseButton icon="upload" variant="primary" @click="go('/conversations?import=1')">导入对话</BaseButton>
            <BaseButton icon="folder" @click="go('/projects?new=1')">新建项目</BaseButton>
          </EmptyState>
          <EmptyState
            v-else-if="!filteredItems.length"
            icon="search"
            title="没有可阅读的记忆"
            description="换一个关键词，或者回到全部记忆。"
          >
            <BaseButton size="sm" @click="resetFilters">清除筛选</BaseButton>
          </EmptyState>
          <EmptyState
            v-else
            icon="book"
            title="选择一条记忆"
            description="从左侧选择一条知识或对话，在这里阅读正文和出处。"
          />
        </div>
      </article>

      <MemoryProvenancePanel
        v-if="app.layout.inspectorVisible"
        class="inbox-context"
        :item="selectedItem"
        :source-conversation-title="sourceConversationTitle"
      />
    </div>
  </div>
</template>

<style scoped lang="scss">
.memory-inbox {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-width: 0;
  overflow: hidden;
  background: var(--bg-main);
}

.visually-hidden {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

.inbox-error {
  flex: none;
  padding: 12px 14px 0;
}

.inbox-grid {
  flex: 1;
  min-height: 0;
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(280px, 328px) minmax(0, 1fr) minmax(260px, 300px);
}

.inbox-grid.is-context-hidden {
  grid-template-columns: minmax(280px, 328px) minmax(0, 1fr);
}

.inbox-list {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background: var(--surface-2);
  border-right: 1px solid var(--border);
  overflow: hidden;
}

.inbox-head {
  flex: none;
  padding: 16px 14px 12px;
  border-bottom: 1px solid var(--border-subtle);
}

.inbox-head__line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  color: var(--text-3);
  font-size: 12px;
  line-height: 1.5;
}

.inbox-head__actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-shrink: 0;
}

.inbox-data-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--accent);
  font-size: 12px;
  font-weight: 550;
  white-space: nowrap;
}

.inbox-data-link:hover {
  color: var(--accent-strong);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.inbox-search {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  margin-top: 12px;
  padding: 0 9px 0 11px;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 9px;
  color: var(--text-3);
  transition: border-color 120ms ease, box-shadow 120ms ease;
}

.inbox-search:focus-within {
  border-color: var(--border-focus);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.inbox-search input {
  flex: 1;
  min-width: 0;
  height: 100%;
  border: none;
  outline: none;
  background: transparent;
  color: var(--text-1);
  font-size: 13.5px;
  line-height: 1.4;
}

.inbox-search input::placeholder {
  color: var(--text-4);
  opacity: 1;
}

.inbox-search input::-webkit-search-cancel-button {
  display: none;
}

.inbox-search__clear {
  width: 22px;
  height: 22px;
  display: grid;
  place-items: center;
  border-radius: 6px;
  color: var(--text-3);
  flex-shrink: 0;
}

.inbox-search__clear:hover {
  background: var(--surface-3);
  color: var(--text-1);
}

.inbox-filters {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 10px;
}

.inbox-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 11px;
  border: 1px solid transparent;
  border-radius: 8px;
  background: var(--surface-3);
  color: var(--text-2);
  font-size: 12.5px;
  font-weight: 550;
  line-height: 1;
  white-space: nowrap;
  transition: background 120ms ease, color 120ms ease, border-color 120ms ease;
}

.inbox-chip span {
  color: var(--text-3);
  font-size: 12px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.inbox-chip:hover {
  background: var(--surface-hover);
  color: var(--text-1);
}

.inbox-chip.is-active {
  background: var(--gold-soft);
  border-color: var(--gold-border);
  color: var(--gold-ink);
}

.inbox-chip.is-active span {
  color: var(--gold-ink);
  opacity: 0.75;
}

.inbox-scroll {
  flex: 1;
  min-height: 0;
  padding: 12px 12px 22px;
  overflow-y: auto;
}

.inbox-loading {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 18px 8px;
  color: var(--text-3);
  font-size: 13px;
}

.inbox-projects {
  margin-bottom: 18px;
}

.inbox-sec-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
  padding: 0 6px;
  margin-bottom: 3px;
}

.inbox-sec-head h2 {
  color: var(--text-3);
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.02em;
  line-height: 1.4;
}

.inbox-sec-count {
  color: var(--text-4);
  font-size: 12px;
  line-height: 1.4;
}

.inbox-sec-empty {
  padding: 10px 6px;
  color: var(--text-4);
  font-size: 12.5px;
}

.project-row {
  display: flex;
  flex-direction: column;
  gap: 3px;
  width: 100%;
  padding: 9px 6px;
  border-radius: 8px;
  text-align: left;
  transition: background 120ms ease;
}

.project-row + .project-row {
  border-top: 1px solid var(--border-subtle);
}

.project-row:hover {
  background: var(--surface-hover);
}

.project-row__top {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}

.project-row__name {
  min-width: 0;
  overflow: hidden;
  color: var(--text-1);
  font-family: var(--font-mono);
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1.45;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.project-desc {
  overflow: hidden;
  color: var(--text-3);
  font-size: 12.5px;
  line-height: 1.5;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.project-counts {
  display: flex;
  align-items: center;
  gap: 12px;
  color: var(--text-3);
  font-size: 12px;
}

.project-counts b {
  color: var(--text-2);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.memory-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  width: 100%;
  padding: 10px 10px 10px 8px;
  border: 1px solid transparent;
  border-radius: 10px;
  text-align: left;
  transition: background 120ms ease, border-color 120ms ease;
}

.memory-row:hover {
  background: var(--surface-hover);
}

.memory-row.is-selected {
  background: var(--gold-soft);
  border-color: var(--gold-border);
}

.memory-kind {
  flex: none;
  width: 26px;
  height: 26px;
  margin-top: 1px;
  display: grid;
  place-items: center;
  border-radius: 7px;
  background: var(--surface-3);
  color: var(--accent);
}

.memory-kind.is-conversation {
  background: var(--gold-soft);
  color: var(--gold-ink);
}

.memory-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.memory-title {
  display: -webkit-box;
  overflow: hidden;
  color: var(--text-1);
  font-size: 13.5px;
  font-weight: 500;
  line-height: 1.5;
  overflow-wrap: anywhere;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.memory-row.is-selected .memory-title {
  font-weight: 600;
}

.memory-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px 6px;
  color: var(--text-3);
  font-size: 12px;
  line-height: 1.4;
}

.meta-sep {
  width: 1px;
  height: 9px;
  background: var(--border-strong);
  flex: none;
}

.memory-mark {
  width: 7px;
  height: 7px;
  margin-top: 7px;
  border-radius: 50%;
  background: transparent;
  flex: none;
}

.memory-row.is-selected .memory-mark {
  background: var(--gold);
}

.inbox-reader {
  min-width: 0;
  min-height: 0;
  overflow-y: auto;
  background: var(--surface-1);
  scrollbar-gutter: stable;
}

.reader-inner {
  max-width: 880px;
  min-height: 100%;
  padding: 32px 40px 52px;
}

.reader-tags {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.reader-tag {
  display: inline-flex;
  align-items: center;
  height: 24px;
  padding: 0 9px;
  border-radius: 7px;
  font-size: 12px;
  font-weight: 600;
  line-height: 1;
  white-space: nowrap;
}

.reader-tag--kind {
  background: var(--accent-soft);
  color: var(--accent-strong);
}

.reader-tag--conversation {
  background: var(--gold-soft);
  color: var(--gold-ink);
}

.reader-tag--category {
  background: var(--surface-2);
  color: var(--text-2);
}

.reader-tag--status {
  background: var(--success-soft);
  color: var(--success);
}

.reader-title {
  margin-top: 16px;
  color: var(--text-1);
  font-family: var(--font-serif);
  font-size: clamp(26px, 2.3vw, 34px);
  font-weight: 600;
  letter-spacing: 0;
  line-height: 1.35;
  word-break: break-word;
}

.reader-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
  margin-top: 12px;
  color: var(--text-3);
  font-size: 13px;
  line-height: 1.6;
}

.reader-project {
  color: var(--text-2);
  font-size: 13px;
  font-weight: 550;
  line-height: 1.6;
  text-align: left;
}

.reader-project:hover:not(:disabled) {
  color: var(--accent);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.reader-project:disabled {
  cursor: default;
}

.reader-mono {
  font-family: var(--font-mono);
  font-size: 12.5px;
}

.reader-meta .sep {
  width: 1px;
  height: 11px;
  background: var(--border-strong);
  flex: none;
}

.reader-rule {
  height: 1px;
  margin: 22px 0;
  border: none;
  background: var(--border-subtle);
}

.reader-content :deep(.markdown-body) {
  color: var(--text-2);
  font-family: var(--font-serif);
  font-size: 16.5px;
  line-height: 1.88;
}

.reader-content :deep(.markdown-body p) {
  margin-bottom: 14px;
}

.reader-content :deep(.markdown-body h1) {
  margin: 6px 0 16px;
  font-family: var(--font-serif);
  font-size: 25px;
  line-height: 1.4;
}

.reader-content :deep(.markdown-body h2) {
  margin: 28px 0 10px;
  padding-bottom: 6px;
  font-family: var(--font-serif);
  font-size: 20px;
  line-height: 1.45;
}

.reader-content :deep(.markdown-body h3) {
  margin: 20px 0 7px;
  font-family: var(--font-serif);
  font-size: 17px;
  line-height: 1.5;
}

.reader-content :deep(.markdown-body ul),
.reader-content :deep(.markdown-body ol) {
  margin: 0 0 16px 22px;
}

.reader-content :deep(.markdown-body li) {
  margin: 5px 0;
}

.reader-content :deep(.markdown-body code) {
  font-family: var(--font-mono);
  font-size: 13px;
}

.reader-content :deep(.markdown-body pre) {
  padding: 14px 16px;
  border-radius: 10px;
  background: var(--surface-2);
}

.reader-content :deep(.markdown-body pre code) {
  font-size: 12.5px;
}

.reader-content :deep(.markdown-body blockquote) {
  padding: 10px 14px;
  border-left: 2px solid var(--accent-border);
  border-radius: 0 8px 8px 0;
  background: var(--accent-softer);
}

.thread-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 6px;
  color: var(--text-3);
  font-size: 12px;
}

.thread-message {
  display: grid;
  grid-template-columns: 64px minmax(0, 1fr);
  gap: 12px;
  padding: 14px 0;
  border-bottom: 1px dashed var(--border-subtle);
}

.thread-role {
  color: var(--text-3);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.75;
}

.thread-text {
  display: -webkit-box;
  overflow: hidden;
  margin: 0;
  color: var(--text-2);
  font-size: 14px;
  line-height: 1.75;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 5;
}

.thread-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 14px;
  color: var(--text-4);
  font-size: 12px;
}

.thread-error {
  color: var(--danger);
  font-size: 13px;
  line-height: 1.6;
}

.reader-empty {
  display: grid;
  place-items: center;
  min-height: 100%;
  padding: 32px;
}

.reader-empty .loading-line {
  padding: 0;
}

.inbox-context {
  min-width: 0;
  min-height: 0;
}

@media (max-width: 1320px) {
  .inbox-grid {
    grid-template-columns: minmax(260px, 300px) minmax(0, 1fr) minmax(240px, 276px);
  }

  .inbox-grid.is-context-hidden {
    grid-template-columns: minmax(260px, 300px) minmax(0, 1fr);
  }

  .reader-inner {
    padding: 28px 30px 46px;
  }
}

@media (max-width: 1120px) {
  .inbox-grid {
    grid-template-columns: 270px minmax(0, 1fr) 248px;
  }

  .inbox-grid.is-context-hidden {
    grid-template-columns: 270px minmax(0, 1fr);
  }

  .reader-inner {
    padding: 24px 24px 40px;
  }
}
</style>
