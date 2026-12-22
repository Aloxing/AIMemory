<script setup lang="ts">
import { t } from '@/i18n'

import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseInput from '@/components/base/BaseInput.vue'
import BaseSelect from '@/components/base/BaseSelect.vue'
import BaseTextarea from '@/components/base/BaseTextarea.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseTabs from '@/components/base/BaseTabs.vue'
import BaseDialog from '@/components/base/BaseDialog.vue'
import BaseCheckbox from '@/components/base/BaseCheckbox.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import CopyButton from '@/components/common/CopyButton.vue'
import { useProjectStore } from '@/stores/projects'
import { useToastStore } from '@/stores/toast'
import { useAppStore } from '@/stores/app'
import { projectService } from '@/services/project.service'
import { knowledgeService } from '@/services/knowledge.service'
import { contextService } from '@/services/context.service'
import { apiErrorMessage } from '@/services/http'
import type { Conversation } from '@/types/canonical'
import type { Project, ProjectDecision, ProjectDocument, ProjectTask } from '@/types/project'
import type { KnowledgeNode } from '@/types/knowledge'
import type { ContextSnapshot } from '@/types/context'
import { formatDateTime, formatNumber, parseListInput, relativeTime, truncate } from '@/utils/format'
import { KNOWLEDGE_CATEGORIES, KNOWLEDGE_STATUSES } from '@/types/knowledge'
import {
  DECISION_STATUS_LABELS,
  DECISION_STATUS_TONE,
  KNOWLEDGE_STATUS_TONE,
  PRIORITY_LABELS,
  PRIORITY_TONE,
  PROJECT_STATUS_LABELS,
  PROJECT_STATUS_TONE,
  TASK_STATUS_LABELS,
  TASK_STATUS_TONE,
} from '@/utils/labels'

const route = useRoute()
const router = useRouter()
const store = useProjectStore()
const toast = useToastStore()
const app = useAppStore()

const allowedTabs = ['overview', 'conversations', 'knowledge', 'documents', 'decisions', 'tasks', 'context', 'settings']

const loading = ref(true)
const error = ref('')
const project = ref<Project | null>(null)
const conversations = ref<Conversation[]>([])
const knowledge = ref<KnowledgeNode[]>([])
const documents = ref<ProjectDocument[]>([])
const decisions = ref<ProjectDecision[]>([])
const tasks = ref<ProjectTask[]>([])
const snapshots = ref<ContextSnapshot[]>([])
const includeReasoningExport = ref(false)
const exporting = ref(false)

const activeTab = computed({
  get: () => {
    const tab = String(route.query.tab || 'overview')
    return allowedTabs.includes(tab) ? tab : 'overview'
  },
  set: (value: string) => {
    void router.replace({ query: { ...route.query, tab: value } })
  },
})

const tabs = computed(() => [
  { key: 'overview', label: t('概览') },
  { key: 'conversations', label: t('对话'), count: conversations.value.length },
  { key: 'knowledge', label: t('知识'), count: knowledge.value.length },
  { key: 'documents', label: t('文档'), count: documents.value.length },
  { key: 'decisions', label: t('决策'), count: decisions.value.length },
  { key: 'tasks', label: t('任务'), count: tasks.value.filter((t) => t.status !== 'done' && t.status !== 'cancelled').length },
  { key: 'context', label: t('上下文'), count: snapshots.value.length },
  { key: 'settings', label: t('设置') },
])

const openTasks = computed(() => tasks.value.filter((t) => t.status === 'in_progress' || t.status === 'blocked' || t.status === 'todo'))
const acceptedDecisions = computed(() => decisions.value.filter((d) => d.status === 'accepted'))

const statusOptions = [
  { value: 'active', label: t('进行中') },
  { value: 'paused', label: t('已暂停') },
  { value: 'completed', label: t('已完成') },
  { value: 'archived', label: t('已归档') },
]
const decisionStatusOptions = Object.entries(DECISION_STATUS_LABELS).map(([value, label]) => ({ value, label }))
const taskStatusOptions = Object.entries(TASK_STATUS_LABELS).map(([value, label]) => ({ value, label }))
const priorityOptions = Object.entries(PRIORITY_LABELS).map(([value, label]) => ({ value, label }))
const knowledgeCategoryOptions = Object.entries(KNOWLEDGE_CATEGORIES).map(([value, label]) => ({ value, label }))
const knowledgeStatusOptions = Object.entries(KNOWLEDGE_STATUSES).map(([value, label]) => ({ value, label }))

const taskColumns = computed(() =>
  (['todo', 'in_progress', 'blocked', 'done', 'cancelled'] as const).map((status) => ({
    status,
    label: TASK_STATUS_LABELS[status],
    items: tasks.value.filter((t) => t.status === status),
  })),
)

async function loadAll(showSpinner = true) {
  if (showSpinner) loading.value = true
  error.value = ''
  try {
    const p = await projectService.get(String(route.params.id))
    project.value = p
    const [c, k, d, dec, taskList, s] = await Promise.all([
      projectService.conversations(p.id),
      knowledgeService.list({ project_id: p.id, limit: 200 }),
      projectService.documents(p.id),
      projectService.decisions(p.id),
      projectService.tasks(p.id),
      contextService.snapshots(p.id),
    ])
    conversations.value = c
    knowledge.value = k.items
    documents.value = d
    decisions.value = dec
    tasks.value = taskList
    snapshots.value = s
    app.setTabTitle(route.path, t('项目 · {0}', p.name))
    setProjectInspector()
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
}

function setProjectInspector() {
  const p = project.value
  if (!p) return
  app.setInspector({
    kind: 'Project',
    title: p.name,
    subtitle: p.description || t('暂无描述'),
    properties: [
      { label: t('ID'), value: p.id, mono: true },
      { label: t('Status'), value: PROJECT_STATUS_LABELS[p.status] || p.status, tone: 'success' },
      { label: t('Conversations'), value: p.conversation_count ?? conversations.value.length },
      { label: t('Knowledge'), value: p.knowledge_count ?? knowledge.value.length },
      { label: t('Tech stack'), value: (p.tech_stack || []).join(', ') || '—' },
      { label: t('Updated'), value: formatDateTime(p.updated_at) },
    ],
    raw: p,
    rawLabel: t('Project JSON'),
  })
}

onMounted(() => {
  void loadAll()
})

watch(
  () => route.query.tab,
  () => {
    if (project.value) setProjectInspector()
  },
)

// ---------------------------------------------------------------------------
// Project settings
// ---------------------------------------------------------------------------
const settingsForm = reactive({ name: '', description: '', status: 'active', tech_stack: '', tags: '' })
const savingSettings = ref(false)

watch(
  project,
  (p) => {
    if (!p) return
    settingsForm.name = p.name
    settingsForm.description = p.description
    settingsForm.status = p.status
    settingsForm.tech_stack = (p.tech_stack || []).join(', ')
    settingsForm.tags = (p.tags || []).join(', ')
  },
  { immediate: true },
)

const settingsDirty = computed(() => {
  const p = project.value
  if (!p) return false
  return (
    settingsForm.name !== p.name ||
    settingsForm.description !== p.description ||
    settingsForm.status !== p.status ||
    settingsForm.tech_stack !== (p.tech_stack || []).join(', ') ||
    settingsForm.tags !== (p.tags || []).join(', ')
  )
})

async function saveSettings() {
  if (!project.value) return
  if (!settingsForm.name.trim()) {
    toast.error(t('项目名称不能为空'))
    return
  }
  savingSettings.value = true
  try {
    const updated = await projectService.update(project.value.id, {
      name: settingsForm.name.trim(),
      description: settingsForm.description,
      status: settingsForm.status,
      tech_stack: parseListInput(settingsForm.tech_stack),
      tags: parseListInput(settingsForm.tags),
    })
    project.value = updated
    store.upsert(updated)
    app.setTabTitle(route.path, t('项目 · {0}', updated.name))
    setProjectInspector()
    toast.success(t('项目设置已保存'))
  } catch (err) {
    toast.error(t('保存项目失败'), apiErrorMessage(err))
  } finally {
    savingSettings.value = false
  }
}

async function exportProject() {
  if (!project.value) return
  exporting.value = true
  try {
    const name = await projectService.exportProject(project.value.id, includeReasoningExport.value)
    if (name) toast.success(t('项目已导出'), name)
  } catch (err) {
    toast.error(t('导出项目失败'), apiErrorMessage(err))
  } finally {
    exporting.value = false
  }
}

// ---------------------------------------------------------------------------
// Documents
// ---------------------------------------------------------------------------
const docDialog = ref(false)
const editingDoc = ref<ProjectDocument | null>(null)
const docForm = reactive({ title: '', content: '', mime_type: 'text/markdown', source_url: '' })
const savingDoc = ref(false)

function openDoc(doc?: ProjectDocument) {
  editingDoc.value = doc ?? null
  docForm.title = doc?.title ?? ''
  docForm.content = doc?.content ?? ''
  docForm.mime_type = doc?.mime_type ?? 'text/markdown'
  docForm.source_url = doc?.source_url ?? ''
  docDialog.value = true
}

async function saveDoc() {
  if (!project.value) return
  if (!docForm.title.trim()) {
    toast.error(t('文档标题不能为空'))
    return
  }
  savingDoc.value = true
  try {
    if (editingDoc.value) {
      await projectService.updateDocument(editingDoc.value.id, {
        title: docForm.title.trim(), content: docForm.content, mime_type: docForm.mime_type, source_url: docForm.source_url,
      })
      toast.success(t('文档已更新'))
    } else {
      await projectService.createDocument(project.value.id, {
        title: docForm.title.trim(), content: docForm.content, mime_type: docForm.mime_type, source_url: docForm.source_url,
      })
      toast.success(t('文档已创建'))
    }
    docDialog.value = false
    documents.value = await projectService.documents(project.value.id)
  } catch (err) {
    toast.error(t('保存文档失败'), apiErrorMessage(err))
  } finally {
    savingDoc.value = false
  }
}

// ---------------------------------------------------------------------------
// Decisions
// ---------------------------------------------------------------------------
const decisionDialog = ref(false)
const editingDecision = ref<ProjectDecision | null>(null)
const decisionForm = reactive({ title: '', content: '', status: 'accepted' })
const savingDecision = ref(false)

function openDecision(dec?: ProjectDecision) {
  editingDecision.value = dec ?? null
  decisionForm.title = dec?.title ?? ''
  decisionForm.content = dec?.content ?? ''
  decisionForm.status = dec?.status ?? 'accepted'
  decisionDialog.value = true
}

async function saveDecision() {
  if (!project.value) return
  if (!decisionForm.title.trim()) {
    toast.error(t('决策标题不能为空'))
    return
  }
  savingDecision.value = true
  try {
    if (editingDecision.value) {
      await projectService.updateDecision(editingDecision.value.id, { ...decisionForm })
      toast.success(t('决策已更新'))
    } else {
      await projectService.createDecision(project.value.id, { ...decisionForm })
      toast.success(t('决策已创建'))
    }
    decisionDialog.value = false
    decisions.value = await projectService.decisions(project.value.id)
  } catch (err) {
    toast.error(t('保存决策失败'), apiErrorMessage(err))
  } finally {
    savingDecision.value = false
  }
}

// ---------------------------------------------------------------------------
// Tasks
// ---------------------------------------------------------------------------
const taskDialog = ref(false)
const editingTask = ref<ProjectTask | null>(null)
const taskForm = reactive({ title: '', description: '', status: 'todo', priority: 'medium' })
const savingTask = ref(false)

function openTask(task?: ProjectTask, initialStatus = 'todo') {
  editingTask.value = task ?? null
  taskForm.title = task?.title ?? ''
  taskForm.description = task?.description ?? ''
  taskForm.status = task?.status ?? initialStatus
  taskForm.priority = task?.priority ?? 'medium'
  taskDialog.value = true
}

async function saveTask() {
  if (!project.value) return
  if (!taskForm.title.trim()) {
    toast.error(t('任务标题不能为空'))
    return
  }
  savingTask.value = true
  try {
    if (editingTask.value) {
      await projectService.updateTask(editingTask.value.id, { ...taskForm, title: taskForm.title.trim() })
      toast.success(t('任务已更新'))
    } else {
      await projectService.createTask(project.value.id, { ...taskForm, title: taskForm.title.trim() })
      toast.success(t('任务已创建'))
    }
    taskDialog.value = false
    tasks.value = await projectService.tasks(project.value.id)
  } catch (err) {
    toast.error(t('保存任务失败'), apiErrorMessage(err))
  } finally {
    savingTask.value = false
  }
}

async function moveTask(task: ProjectTask, status: string) {
  try {
    const updated = await projectService.updateTask(task.id, { status })
    const idx = tasks.value.findIndex((t) => t.id === task.id)
    if (idx >= 0) tasks.value[idx] = updated
  } catch (err) {
    toast.error(t('更新任务状态失败'), apiErrorMessage(err))
  }
}

// ---------------------------------------------------------------------------
// Knowledge
// ---------------------------------------------------------------------------
const knowledgeDialog = ref(false)
const editingKnowledge = ref<KnowledgeNode | null>(null)
const knowledgeForm = reactive({
  title: '', content: '', category: 'fact', status: 'active', confidence: '', tags: '',
})
const savingKnowledge = ref(false)

function openKnowledge(node?: KnowledgeNode) {
  editingKnowledge.value = node ?? null
  knowledgeForm.title = node?.title ?? ''
  knowledgeForm.content = node?.content ?? ''
  knowledgeForm.category = node?.category ?? 'fact'
  knowledgeForm.status = node?.status ?? 'active'
  knowledgeForm.confidence = node?.confidence === null || node?.confidence === undefined ? '' : String(node.confidence)
  knowledgeForm.tags = (node?.tags || []).join(', ')
  knowledgeDialog.value = true
}

async function saveKnowledge() {
  if (!project.value) return
  if (!knowledgeForm.title.trim() || !knowledgeForm.content.trim()) {
    toast.error(t('知识标题与内容不能为空'))
    return
  }
  let confidence: number | null = null
  if (knowledgeForm.confidence !== '') {
    const n = Number(knowledgeForm.confidence)
    if (Number.isNaN(n) || n < 0 || n > 1) {
      toast.error(t('置信度应为 0 到 1 之间的数字'))
      return
    }
    confidence = n
  }
  savingKnowledge.value = true
  try {
    const payload = {
      project_id: project.value.id,
      title: knowledgeForm.title.trim(),
      content: knowledgeForm.content,
      category: knowledgeForm.category,
      status: knowledgeForm.status,
      confidence,
      tags: parseListInput(knowledgeForm.tags),
    }
    if (editingKnowledge.value) {
      await knowledgeService.update(editingKnowledge.value.id, payload)
      toast.success(t('知识已更新'))
    } else {
      await knowledgeService.create(payload)
      toast.success(t('知识已写入'))
    }
    knowledgeDialog.value = false
    knowledge.value = (await knowledgeService.list({ project_id: project.value.id, limit: 200 })).items
  } catch (err) {
    toast.error(t('保存知识失败'), apiErrorMessage(err))
  } finally {
    savingKnowledge.value = false
  }
}

// ---------------------------------------------------------------------------
// Delete / snapshots
// ---------------------------------------------------------------------------
interface DeleteRequest {
  kind: 'document' | 'decision' | 'task' | 'knowledge' | 'project'
  id: string
  label: string
}

const deleteRequest = ref<DeleteRequest | null>(null)
const deleting = ref(false)

async function confirmDelete() {
  if (!deleteRequest.value || !project.value) return
  deleting.value = true
  const req = deleteRequest.value
  try {
    if (req.kind === 'document') {
      await projectService.removeDocument(req.id)
      documents.value = await projectService.documents(project.value.id)
    } else if (req.kind === 'decision') {
      await projectService.removeDecision(req.id)
      decisions.value = await projectService.decisions(project.value.id)
    } else if (req.kind === 'task') {
      await projectService.removeTask(req.id)
      tasks.value = await projectService.tasks(project.value.id)
    } else if (req.kind === 'knowledge') {
      await knowledgeService.remove(req.id)
      knowledge.value = (await knowledgeService.list({ project_id: project.value.id, limit: 200 })).items
    } else if (req.kind === 'project') {
      await projectService.remove(req.id)
      await store.reload()
      deleteRequest.value = null
      toast.success(t('项目已删除'), project.value.name)
      await router.push('/projects')
      return
    }
    deleteRequest.value = null
    toast.success(t('已删除'), req.label)
  } catch (err) {
    toast.error(t('删除失败'), apiErrorMessage(err))
  } finally {
    deleting.value = false
  }
}

function goContext(snapshotId?: string) {
  if (!project.value) return
  const query: Record<string, string> = { project_id: project.value.id }
  if (snapshotId) query.snapshot = snapshotId
  void router.push({ path: '/context', query })
}

async function exportSnapshot(snapshot: ContextSnapshot) {
  try {
    const name = await contextService.exportSnapshot(snapshot.id)
    if (name) toast.success(t('上下文快照已导出'), name)
  } catch (err) {
    toast.error(t('导出快照失败'), apiErrorMessage(err))
  }
}

async function removeSnapshot(snapshot: ContextSnapshot) {
  if (!project.value) return
  try {
    await contextService.removeSnapshot(snapshot.id)
    snapshots.value = await contextService.snapshots(project.value.id)
    toast.success(t('快照已删除'), snapshot.title)
  } catch (err) {
    toast.error(t('删除快照失败'), apiErrorMessage(err))
  }
}

function openConversation(c: Conversation) {
  void router.push(`/conversations/${c.id}`)
}

function importConversation() {
  if (!project.value) return
  void router.push({ path: '/conversations', query: { import: '1', project_id: project.value.id } })
}

useLiveRefresh(() => loadAll(false), {
  enabled: () => activeTab.value !== 'settings' || !settingsDirty.value,
})
</script>

<template>
  <div class="page">
    <div v-if="loading && !project" class="panel" style="padding: 28px">
      <div class="loading-line"><span class="spinner" /> {{ t("正在打开项目…") }}</div>
    </div>

    <template v-else>
      <button type="button" class="back-link" @click="router.push('/projects')">
        <Icon name="arrow-left" :size="13" /> {{ t("项目列表") }} </button>

      <PageHeader
        v-if="project"
        :title="project.name"
        :subtitle="project.description || t('暂无项目描述。可在 Settings 中补充项目背景与目标。')"
      >
        <template #actions>
          <BaseButton icon="refresh" :loading="loading" @click="loadAll(false)">{{ t("刷新") }}</BaseButton>
          <BaseButton icon="layers" @click="goContext()">{{ t("打开上下文") }}</BaseButton>
        </template>
      </PageHeader>

      <ErrorBanner v-if="error" :message="error" @retry="loadAll()" :action-label="t('重试')" />

      <template v-if="project">
        <div class="project-meta">
          <BaseBadge :tone="(PROJECT_STATUS_TONE[project.status] as any) || 'muted'" dot>
            {{ PROJECT_STATUS_LABELS[project.status] || project.status }}
          </BaseBadge>
          <div class="project-meta__stack">
            <span v-for="tech in project.tech_stack || []" :key="tech" class="chip chip--mono">{{ tech }}</span>
          </div>
          <div class="grow" />
          <span class="muted" style="font-size: 11.5px">{{ t("更新于") }} {{ formatDateTime(project.updated_at) }}</span>
        </div>

        <div class="project-tabs">
          <BaseTabs v-model="activeTab" :tabs="tabs" />
        </div>

        <!-- Overview -->
        <div v-if="activeTab === 'overview'" class="tab-body">
          <div class="overview-stats">
            <button type="button" class="mini-stat panel" @click="activeTab = 'conversations'">
              <span class="mini-stat__value">{{ conversations.length }}</span>
              <span class="mini-stat__label">{{ t("对话") }}</span>
            </button>
            <button type="button" class="mini-stat panel" @click="activeTab = 'knowledge'">
              <span class="mini-stat__value">{{ knowledge.length }}</span>
              <span class="mini-stat__label">{{ t("知识节点") }}</span>
            </button>
            <button type="button" class="mini-stat panel" @click="activeTab = 'decisions'">
              <span class="mini-stat__value">{{ acceptedDecisions.length }}</span>
              <span class="mini-stat__label">{{ t("已采纳决策") }}</span>
            </button>
            <button type="button" class="mini-stat panel" @click="activeTab = 'tasks'">
              <span class="mini-stat__value">{{ openTasks.length }}</span>
              <span class="mini-stat__label">{{ t("未完成任务") }}</span>
            </button>
            <button type="button" class="mini-stat panel" @click="activeTab = 'context'">
              <span class="mini-stat__value">{{ snapshots.length }}</span>
              <span class="mini-stat__label">{{ t("上下文快照") }}</span>
            </button>
          </div>

          <div class="overview-grid">
            <section class="panel overview-block">
              <div class="panel-header">
                <span class="panel-title"><Icon name="folder" :size="14" /> {{ t("项目简介") }}</span>
              </div>
              <div class="panel-body">
                <p class="overview-desc">{{ project.description || t('暂无描述。在 Settings 中补充项目目标、范围内的业务与技术背景。') }}</p>
                <div v-if="(project.tags || []).length" class="row wrap gap-4 mt-12">
                  <span v-for="tag in project.tags" :key="tag" class="chip">#{{ tag }}</span>
                </div>
                <div class="project-id-line mt-16">
                  <span class="muted">{{ t("project_id") }}</span>
                  <code class="code-inline">{{ project.id }}</code>
                  <CopyButton :text="project.id" :tooltip='t("复制 project_id")' />
                </div>
              </div>
            </section>

            <section class="panel overview-block">
              <div class="panel-header">
                <span class="panel-title"><Icon name="shield" :size="14" /> {{ t("当前进行中的任务") }}</span>
                <BaseButton variant="ghost" size="sm" @click="activeTab = 'tasks'">{{ t("全部任务") }}</BaseButton>
              </div>
              <div class="panel-body">
                <div v-if="openTasks.length" class="compact-list">
                  <div v-for="task in openTasks.slice(0, 5)" :key="task.id" class="compact-row">
                    <span class="dot" :class="`dot--${TASK_STATUS_TONE[task.status] === 'info' ? 'accent' : TASK_STATUS_TONE[task.status] === 'danger' ? 'danger' : 'warning'}`" />
                    <span class="grow truncate">{{ task.title }}</span>
                    <BaseBadge :tone="(TASK_STATUS_TONE[task.status] as any) || 'muted'">{{ TASK_STATUS_LABELS[task.status] || task.status }}</BaseBadge>
                  </div>
                </div>
                <EmptyState v-else icon="check" :title='t("没有待处理任务")' :description='t("把下一步跟进事项记录为任务，让后续 AI 能看到项目进度。")' compact>
                  <BaseButton size="sm" icon="plus" @click="openTask()">{{ t("新建任务") }}</BaseButton>
                </EmptyState>
              </div>
            </section>

            <section class="panel overview-block">
              <div class="panel-header">
                <span class="panel-title"><Icon name="book" :size="14" /> {{ t("最近沉淀的知识") }}</span>
                <BaseButton variant="ghost" size="sm" @click="activeTab = 'knowledge'">{{ t("全部知识") }}</BaseButton>
              </div>
              <div class="panel-body">
                <div v-if="knowledge.length" class="compact-list">
                  <div v-for="node in knowledge.slice(0, 4)" :key="node.id" class="compact-row compact-row--top">
                    <span class="dot dot--purple" style="margin-top: 5px" />
                    <div class="grow">
                      <div class="compact-row__title">{{ node.title }}</div>
                      <div class="compact-row__sub">{{ KNOWLEDGE_CATEGORIES[node.category] || node.category }} {{ t("· v") }}{{ node.version }} · {{ relativeTime(node.updated_at) }}</div>
                    </div>
                    <BaseBadge :tone="(KNOWLEDGE_STATUS_TONE[node.status] as any) || 'muted'">{{ KNOWLEDGE_STATUSES[node.status] || node.status }}</BaseBadge>
                  </div>
                </div>
                <EmptyState v-else icon="book" :title='t("还没有知识节点")' :description='t("从对话中提取技术决策、架构与数据库知识，或手动创建。")' compact>
                  <BaseButton size="sm" icon="plus" @click="openKnowledge()">{{ t("新建知识") }}</BaseButton>
                </EmptyState>
              </div>
            </section>

            <section class="panel overview-block">
              <div class="panel-header">
                <span class="panel-title"><Icon name="message" :size="14" /> {{ t("最近对话") }}</span>
                <BaseButton variant="ghost" size="sm" @click="activeTab = 'conversations'">{{ t("全部对话") }}</BaseButton>
              </div>
              <div class="panel-body">
                <div v-if="conversations.length" class="compact-list">
                  <button v-for="c in conversations.slice(0, 5)" :key="c.id" type="button" class="compact-row compact-row--click" @click="openConversation(c)">
                    <span class="recent-icon"><Icon name="message" :size="13" /></span>
                    <div class="grow">
                      <div class="compact-row__title">{{ c.title }}</div>
                      <div class="compact-row__sub">{{ c.source_protocol || '—' }} · {{ c.message_count ?? 0 }} {{ t("条消息") }}</div>
                    </div>
                    <span class="muted" style="font-size: 10.5px">{{ relativeTime(c.updated_at) }}</span>
                  </button>
                </div>
                <EmptyState v-else icon="message" :title='t("尚无对话")' :description='t("将模型对话导入项目，历史请求与响应会在这里沉淀。")' compact>
                  <BaseButton size="sm" variant="primary" icon="upload" @click="importConversation">{{ t("导入对话") }}</BaseButton>
                </EmptyState>
              </div>
            </section>
          </div>
        </div>

        <!-- Conversations -->
        <div v-else-if="activeTab === 'conversations'" class="tab-body">
          <div class="tab-toolbar">
            <div>
              <div class="eyebrow">{{ t("Project History") }}</div>
              <h2 class="tab-title">{{ t("项目对话") }} <span class="count">{{ conversations.length }}</span></h2>
            </div>
            <div class="row">
              <BaseButton icon="refresh" size="sm" @click="projectService.conversations(project.id).then((c) => (conversations = c))">{{ t("刷新") }}</BaseButton>
              <BaseButton variant="primary" icon="upload" size="sm" @click="importConversation">{{ t("导入对话到项目") }}</BaseButton>
            </div>
          </div>
          <div v-if="conversations.length" class="list-panel panel">
            <button v-for="c in conversations" :key="c.id" type="button" class="entity-row" @click="openConversation(c)">
              <span class="entity-row__icon"><Icon name="message" :size="15" /></span>
              <div class="grow min0">
                <div class="entity-row__title">{{ c.title }}</div>
                <div class="entity-row__sub">
                  {{ c.source_provider || '—' }} · {{ c.source_protocol || '—' }} · {{ c.message_count ?? 0 }} {{ t("条消息 ·") }} {{ c.run_count ?? 0 }} {{ t("个运行") }} </div>
              </div>
              <BaseBadge tone="muted">{{ c.status === 'archived' ? t('已归档') : t('活跃') }}</BaseBadge>
              <span class="entity-row__time">{{ relativeTime(c.updated_at) }}</span>
              <Icon name="chevron-right" :size="13" class="dim" />
            </button>
          </div>
          <EmptyState v-else icon="message" :title='t("这个项目还没有对话")' :description='t("导入 OpenAI、Anthropic 或 DeepSeek 的原始请求/响应，系统会自动拆出消息、推理、工具调用与 Canonical Items。")'>
            <BaseButton variant="primary" icon="upload" @click="importConversation">{{ t("导入对话") }}</BaseButton>
          </EmptyState>
        </div>

        <!-- Knowledge -->
        <div v-else-if="activeTab === 'knowledge'" class="tab-body">
          <div class="tab-toolbar">
            <div>
              <div class="eyebrow">{{ t("Knowledge") }}</div>
              <h2 class="tab-title">{{ t("项目知识") }} <span class="count">{{ knowledge.length }}</span></h2>
            </div>
            <BaseButton variant="primary" icon="plus" size="sm" @click="openKnowledge()">{{ t("新建知识") }}</BaseButton>
          </div>
          <div v-if="knowledge.length" class="knowledge-grid">
            <article v-for="node in knowledge" :key="node.id" class="knowledge-card panel">
              <div class="row-between">
                <div class="row gap-6 wrap">
                  <BaseBadge tone="purple">{{ KNOWLEDGE_CATEGORIES[node.category] || node.category }}</BaseBadge>
                  <BaseBadge :tone="(KNOWLEDGE_STATUS_TONE[node.status] as any) || 'muted'">{{ KNOWLEDGE_STATUSES[node.status] || node.status }}</BaseBadge>
                  <span class="chip chip--muted">{{ t("v") }}{{ node.version }}</span>
                </div>
                <div class="row gap-4">
                  <button type="button" class="mini-btn" :title='t("编辑")' @click="openKnowledge(node)"><Icon name="edit" :size="14" /></button>
                  <button type="button" class="mini-btn mini-btn--danger" :title='t("删除")' @click="deleteRequest = { kind: 'knowledge', id: node.id, label: node.title }"><Icon name="trash" :size="14" /></button>
                </div>
              </div>
              <h3 class="knowledge-card__title">{{ node.title }}</h3>
              <p class="knowledge-card__content">{{ truncate(node.content, 220) }}</p>
              <div class="knowledge-card__foot">
                <span>{{ t("更新于") }} {{ relativeTime(node.updated_at) }}</span>
                <span v-if="(node.tags || []).length" class="dim">· {{ (node.tags || []).join(' / ') }}</span>
              </div>
            </article>
          </div>
          <EmptyState v-else icon="book" :title='t("还没有沉淀知识")' :description='t("把项目目标、架构、数据库设计、已解决问题和 API 约定写下来，Context Builder 才能为后续 AI 组装清晰上下文。")'>
            <BaseButton variant="primary" icon="plus" @click="openKnowledge()">{{ t("创建第一条知识") }}</BaseButton>
          </EmptyState>
        </div>

        <!-- Documents -->
        <div v-else-if="activeTab === 'documents'" class="tab-body">
          <div class="tab-toolbar">
            <div>
              <div class="eyebrow">{{ t("Documents") }}</div>
              <h2 class="tab-title">{{ t("项目文档") }} <span class="count">{{ documents.length }}</span></h2>
            </div>
            <BaseButton variant="primary" icon="plus" size="sm" @click="openDoc()">{{ t("新建文档") }}</BaseButton>
          </div>
          <div v-if="documents.length" class="doc-grid">
            <article v-for="doc in documents" :key="doc.id" class="doc-card panel">
              <div class="row-between">
                <div class="row gap-6">
                  <span class="doc-card__icon"><Icon name="file" :size="15" /></span>
                  <span class="chip chip--mono">{{ doc.mime_type }}</span>
                </div>
                <div class="row gap-4">
                  <button type="button" class="mini-btn" :title='t("编辑")' @click="openDoc(doc)"><Icon name="edit" :size="14" /></button>
                  <button type="button" class="mini-btn mini-btn--danger" :title='t("删除")' @click="deleteRequest = { kind: 'document', id: doc.id, label: doc.title }"><Icon name="trash" :size="14" /></button>
                </div>
              </div>
              <h3 class="doc-card__title">{{ doc.title }}</h3>
              <p class="doc-card__content">{{ truncate(doc.content || t('（空文档）'), 280) }}</p>
              <div class="doc-card__foot">
                <span>{{ t("更新于") }} {{ relativeTime(doc.updated_at) }}</span>
                <span v-if="doc.source_url" class="dim">{{ t("· 有来源链接") }}</span>
              </div>
            </article>
          </div>
          <EmptyState v-else icon="file" :title='t("还没有项目文档")' :description='t("文档适合放长篇幅材料，例如接口说明、设计稿、外部资料摘要。Context Workbench 可以把文档一起组装进上下文。")'>
            <BaseButton variant="primary" icon="plus" @click="openDoc()">{{ t("新建文档") }}</BaseButton>
          </EmptyState>
        </div>

        <!-- Decisions -->
        <div v-else-if="activeTab === 'decisions'" class="tab-body">
          <div class="tab-toolbar">
            <div>
              <div class="eyebrow">{{ t("Decision Log") }}</div>
              <h2 class="tab-title">{{ t("技术决策") }} <span class="count">{{ decisions.length }}</span></h2>
            </div>
            <BaseButton variant="primary" icon="plus" size="sm" @click="openDecision()">{{ t("记录决策") }}</BaseButton>
          </div>
          <div class="callout callout--info mb-12">
            <Icon name="info" :size="14" />
            <span>{{ t("Context Builder 只引用状态为") }} <strong>{{ t("已采纳（accepted）") }}</strong> {{ t("的决策。被否决或已被替代的方案不会作为当前有效方案提供。") }}</span>
          </div>
          <div v-if="decisions.length" class="list-panel panel">
            <div v-for="dec in decisions" :key="dec.id" class="decision-row">
              <div class="decision-row__head">
                <div class="row gap-6 wrap">
                  <BaseBadge :tone="(DECISION_STATUS_TONE[dec.status] as any) || 'muted'" dot>{{ DECISION_STATUS_LABELS[dec.status] || dec.status }}</BaseBadge>
                  <h3>{{ dec.title }}</h3>
                </div>
                <div class="row gap-4">
                  <button type="button" class="mini-btn" :title='t("编辑")' @click="openDecision(dec)"><Icon name="edit" :size="14" /></button>
                  <button type="button" class="mini-btn mini-btn--danger" :title='t("删除")' @click="deleteRequest = { kind: 'decision', id: dec.id, label: dec.title }"><Icon name="trash" :size="14" /></button>
                </div>
              </div>
              <p class="decision-row__content">{{ dec.content || t('暂无内容') }}</p>
              <div class="decision-row__foot">{{ t("记录于") }} {{ formatDateTime(dec.created_at) }} {{ t("· 更新于") }} {{ relativeTime(dec.updated_at) }}</div>
            </div>
          </div>
          <EmptyState v-else icon="shield" :title='t("还没有决策记录")' :description='t("记录已采纳与已否决的设计选择，防止后续 AI 把历史方案当成当前方案。")'>
            <BaseButton variant="primary" icon="plus" @click="openDecision()">{{ t("记录第一条决策") }}</BaseButton>
          </EmptyState>
        </div>

        <!-- Tasks -->
        <div v-else-if="activeTab === 'tasks'" class="tab-body">
          <div class="tab-toolbar">
            <div>
              <div class="eyebrow">{{ t("Tasks & Progress") }}</div>
              <h2 class="tab-title">{{ t("任务看板") }} <span class="count">{{ tasks.length }}</span></h2>
            </div>
            <BaseButton variant="primary" icon="plus" size="sm" @click="openTask()">{{ t("新建任务") }}</BaseButton>
          </div>
          <div class="kanban scroll-x">
            <section v-for="col in taskColumns" :key="col.status" class="kanban-col">
              <header class="kanban-col__head">
                <span class="row"><span class="dot" :class="`dot--${TASK_STATUS_TONE[col.status] === 'info' ? 'accent' : TASK_STATUS_TONE[col.status] === 'success' ? 'success' : TASK_STATUS_TONE[col.status] === 'danger' ? 'danger' : 'warning'}`" />{{ col.label }}</span>
                <span class="dim">{{ col.items.length }}</span>
              </header>
              <div class="kanban-col__body">
                <article v-for="task in col.items" :key="task.id" class="task-card panel">
                  <div class="row-between">
                    <BaseBadge :tone="(PRIORITY_TONE[task.priority] as any) || 'muted'">{{ PRIORITY_LABELS[task.priority] || task.priority }}</BaseBadge>
                    <div class="row gap-2">
                      <button type="button" class="mini-btn" :title='t("编辑任务")' @click="openTask(task)"><Icon name="edit" :size="13" /></button>
                      <button type="button" class="mini-btn mini-btn--danger" :title='t("删除任务")' @click="deleteRequest = { kind: 'task', id: task.id, label: task.title }"><Icon name="trash" :size="13" /></button>
                    </div>
                  </div>
                  <h3 class="task-card__title">{{ task.title }}</h3>
                  <p v-if="task.description" class="task-card__desc">{{ task.description }}</p>
                  <div class="task-card__foot">
                    <BaseSelect
                      :model-value="task.status"
                      :options="taskStatusOptions"
                      size="sm"
                      @update:model-value="moveTask(task, $event)"
                    />
                  </div>
                </article>
                <button type="button" class="kanban-add" @click="openTask(undefined, col.status)">
                  <Icon name="plus" :size="13" /> {{ t("添加") }} </button>
              </div>
            </section>
          </div>
        </div>

        <!-- Context -->
        <div v-else-if="activeTab === 'context'" class="tab-body">
          <div class="tab-toolbar">
            <div>
              <div class="eyebrow">{{ t("Context Snapshots") }}</div>
              <h2 class="tab-title">{{ t("上下文快照") }} <span class="count">{{ snapshots.length }}</span></h2>
            </div>
            <BaseButton variant="primary" icon="layers" size="sm" @click="goContext()">{{ t("打开 Context Workbench") }}</BaseButton>
          </div>
          <div v-if="snapshots.length" class="list-panel panel">
            <div v-for="snap in snapshots" :key="snap.id" class="snapshot-row">
              <div class="grow min0">
                <div class="row gap-8">
                  <h3 class="entity-row__title">{{ snap.title }}</h3>
                  <span class="chip chip--muted">{{ t("v") }}{{ snap.version }}</span>
                </div>
                <div class="entity-row__sub"> {{ t("任务：") }}{{ snap.task || '—' }} {{ t("· 约") }} {{ formatNumber(snap.token_estimate) }} {{ t("tokens / 预算") }} {{ formatNumber(snap.max_tokens) }} · {{ (snap.sources || []).length }} {{ t("个来源") }} </div>
                <div class="entity-row__sub">{{ t("更新于") }} {{ formatDateTime(snap.updated_at) }}</div>
              </div>
              <div class="row gap-4">
                <BaseButton size="sm" icon="layers" @click="goContext(snap.id)">{{ t("打开") }}</BaseButton>
                <button type="button" class="mini-btn" :title='t("导出 Markdown")' @click="exportSnapshot(snap)"><Icon name="download" :size="14" /></button>
                <button type="button" class="mini-btn mini-btn--danger" :title='t("删除快照")' @click="removeSnapshot(snap)"><Icon name="trash" :size="14" /></button>
              </div>
            </div>
          </div>
          <EmptyState v-else icon="layers" :title='t("还没有上下文快照")' :description='t("Context Workbench 会按任务关键词聚合项目概览、架构、数据库、决策、相关知识与历史对话，并保留来源。生成后可以保存为版本化快照。")'>
            <BaseButton variant="primary" icon="layers" @click="goContext()">{{ t("生成第一份上下文") }}</BaseButton>
          </EmptyState>
        </div>

        <!-- Settings -->
        <div v-else-if="activeTab === 'settings'" class="tab-body settings-tab">
          <div class="settings-layout">
          <section class="panel settings-panel">
            <div class="panel-header">
              <span class="panel-title"><Icon name="edit" :size="14" /> {{ t("项目设置") }}</span>
            </div>
            <div class="panel-body">
              <div class="form-grid">
                <div class="field">
                  <label class="field-label">{{ t("项目名称") }}</label>
                  <BaseInput v-model="settingsForm.name" />
                </div>
                <div class="field">
                  <label class="field-label">{{ t("状态") }}</label>
                  <BaseSelect v-model="settingsForm.status" :options="statusOptions" />
                </div>
                <div class="field span-2">
                  <label class="field-label">{{ t("描述") }}</label>
                  <BaseTextarea v-model="settingsForm.description" :rows="3" />
                </div>
                <div class="field">
                  <label class="field-label">{{ t("技术栈") }}</label>
                  <BaseInput v-model="settingsForm.tech_stack" :placeholder='t("逗号分隔")' />
                </div>
                <div class="field">
                  <label class="field-label">{{ t("标签") }}</label>
                  <BaseInput v-model="settingsForm.tags" :placeholder='t("逗号分隔")' />
                </div>
              </div>
              <div class="form-actions">
                <BaseButton variant="primary" icon="save" :loading="savingSettings" @click="saveSettings">{{ t("保存项目设置") }}</BaseButton>
              </div>
            </div>
          </section>

          <div class="settings-side">
          <section class="panel settings-panel">
            <div class="panel-header">
              <span class="panel-title"><Icon name="download" :size="14" /> {{ t("导出") }}</span>
            </div>
            <div class="panel-body">
              <div class="row-between wrap">
                <div>
                  <div style="font-weight: 550">{{ t("导出完整项目 JSON") }}</div>
                  <div class="field-hint">{{ t("包含项目、文档、决策、任务、知识、上下文快照、对话、运行记录、Canonical Items、工具调用与原始 payload。") }}</div>
                </div>
                <label class="check-row">
                  <BaseCheckbox v-model="includeReasoningExport" :label='t("包含推理记录（需要 reasoning:read 权限）")' />
                </label>
              </div>
              <div class="mt-12">
                <BaseButton icon="download" :loading="exporting" @click="exportProject">{{ t("导出项目 JSON") }}</BaseButton>
              </div>
            </div>
          </section>

          <section class="panel settings-panel danger-zone">
            <div class="panel-header">
              <span class="panel-title"><Icon name="alert" :size="14" class="danger-text" /> {{ t("危险操作") }}</span>
            </div>
            <div class="panel-body">
              <div class="row-between wrap">
                <div>
                  <div style="font-weight: 550">{{ t("删除项目") }}</div>
                  <div class="field-hint">{{ t("软删除项目以及关联对话、知识、文档、任务、决策、快照与运行记录。已导出的数据和备份不受影响。") }}</div>
                </div>
                <BaseButton variant="danger" icon="trash" @click="deleteRequest = { kind: 'project', id: project.id, label: project.name }">{{ t("删除项目") }}</BaseButton>
              </div>
            </div>
          </section>
          </div>
          </div>
        </div>
      </template>
    </template>

    <!-- Document dialog -->
    <BaseDialog v-model="docDialog" :title="editingDoc ? t('编辑文档') : t('新建文档')" :subtitle='t("项目文档会作为 Level 1/2 上下文的可选来源")' size="lg">
      <div class="form-grid">
        <div class="field">
          <label class="field-label">{{ t("标题") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="docForm.title" :placeholder='t("文档标题")' data-autofocus />
        </div>
        <div class="field">
          <label class="field-label">{{ t("MIME 类型") }}</label>
          <BaseInput v-model="docForm.mime_type" :placeholder='t("text/markdown")' mono />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("来源 URL（可选）") }}</label>
          <BaseInput v-model="docForm.source_url" :placeholder='t("https://…")' />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("内容") }}</label>
          <BaseTextarea v-model="docForm.content" :rows="10" mono />
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="savingDoc" @click="docDialog = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="savingDoc" icon="save" @click="saveDoc">{{ t("保存文档") }}</BaseButton>
      </template>
    </BaseDialog>

    <!-- Decision dialog -->
    <BaseDialog v-model="decisionDialog" :title="editingDecision ? t('编辑技术决策') : t('记录技术决策')" :subtitle='t("只有 accepted 决策会进入 AI 上下文")' size="md">
      <div class="col" style="gap: 12px">
        <div class="field">
          <label class="field-label">{{ t("决策标题") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="decisionForm.title" :placeholder='t("例如：用户数据分片方案")' data-autofocus />
        </div>
        <div class="field">
          <label class="field-label">{{ t("状态") }}</label>
          <BaseSelect v-model="decisionForm.status" :options="decisionStatusOptions" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("决策内容") }}</label>
          <BaseTextarea v-model="decisionForm.content" :rows="5" :placeholder='t("背景、备选方案、最终选择及理由…")' />
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="savingDecision" @click="decisionDialog = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="savingDecision" icon="save" @click="saveDecision">{{ t("保存决策") }}</BaseButton>
      </template>
    </BaseDialog>

    <!-- Task dialog -->
    <BaseDialog v-model="taskDialog" :title="editingTask ? t('编辑任务') : t('新建任务')" size="md">
      <div class="col" style="gap: 12px">
        <div class="field">
          <label class="field-label">{{ t("任务标题") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="taskForm.title" :placeholder='t("下一步要做什么？")' data-autofocus />
        </div>
        <div class="form-grid">
          <div class="field">
            <label class="field-label">{{ t("状态") }}</label>
            <BaseSelect v-model="taskForm.status" :options="taskStatusOptions" />
          </div>
          <div class="field">
            <label class="field-label">{{ t("优先级") }}</label>
            <BaseSelect v-model="taskForm.priority" :options="priorityOptions" />
          </div>
          <div class="field span-2">
            <label class="field-label">{{ t("描述") }}</label>
            <BaseTextarea v-model="taskForm.description" :rows="3" :placeholder='t("任务上下文、验收条件…")' />
          </div>
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="savingTask" @click="taskDialog = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="savingTask" icon="save" @click="saveTask">{{ t("保存任务") }}</BaseButton>
      </template>
    </BaseDialog>

    <!-- Knowledge dialog -->
    <BaseDialog v-model="knowledgeDialog" :title="editingKnowledge ? t('编辑知识') : t('新建知识节点')" :subtitle='t("保存后会生成新版本并保留历史快照")' size="lg">
      <div class="form-grid">
        <div class="field span-2">
          <label class="field-label">{{ t("标题") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="knowledgeForm.title" :placeholder='t("简洁、可检索的标题")' data-autofocus />
        </div>
        <div class="field">
          <label class="field-label">{{ t("知识分类") }}</label>
          <BaseSelect v-model="knowledgeForm.category" :options="knowledgeCategoryOptions" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("状态") }}</label>
          <BaseSelect v-model="knowledgeForm.status" :options="knowledgeStatusOptions" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("置信度（0–1，可选）") }}</label>
          <BaseInput v-model="knowledgeForm.confidence" type="number" min="0" max="1" step="0.05" :placeholder='t("例如 0.9")' />
        </div>
        <div class="field">
          <label class="field-label">{{ t("标签") }}</label>
          <BaseInput v-model="knowledgeForm.tags" :placeholder='t("逗号分隔")' />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("内容") }} <span class="danger-text">*</span></label>
          <BaseTextarea v-model="knowledgeForm.content" :rows="10" :placeholder='t("事实、约束、结论、代码或决策说明…")' />
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="savingKnowledge" @click="knowledgeDialog = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="savingKnowledge" icon="save" @click="saveKnowledge">{{ t("保存知识") }}</BaseButton>
      </template>
    </BaseDialog>

    <ConfirmDialog
      :model-value="!!deleteRequest"
      :title='t("确认删除")'
      :message="t('确定删除「{0}」吗？', deleteRequest?.label || '')"
      :detail="deleteRequest?.kind === 'project' ? t('将同时软删除项目及其对话、知识、文档、决策、任务、快照与运行记录。') : t('删除采用软删除，数据库仍保留底层记录。')"
      :confirm-label='t("删除")'
      danger
      :loading="deleting"
      @update:model-value="!$event && (deleteRequest = null)"
      @confirm="confirmDelete"
    />
  </div>
</template>

<style scoped lang="scss">
.back-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--text-3);
  font-size: 11.5px;
  margin-bottom: 12px;
  padding: 3px 4px;
  border-radius: 4px;
}

.back-link:hover {
  color: var(--text-1);
  background: var(--surface-2);
}

.project-meta {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin-bottom: 14px;
}

.project-meta__stack {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.project-tabs {
  margin-bottom: 14px;
}

.tab-body {
  min-height: 260px;
  padding-bottom: 12px;
}

.tab-toolbar {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 12px;
  flex-wrap: wrap;
}

.tab-title {
  font-size: 15px;
  font-weight: 650;
  margin-top: 3px;
  display: flex;
  align-items: center;
  gap: 8px;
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

.overview-stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
  gap: 9px;
  margin-bottom: 13px;
}

.mini-stat {
  padding: 11px 13px;
  text-align: left;
  display: flex;
  flex-direction: column;
  gap: 2px;
  cursor: pointer;
  transition: border-color 110ms ease, background 110ms ease;
}

.mini-stat:hover {
  border-color: var(--border-strong);
  background: var(--surface-2);
}

.mini-stat__value {
  font-size: 21px;
  font-weight: 650;
  letter-spacing: -0.025em;
  font-variant-numeric: tabular-nums;
}

.mini-stat__label {
  font-size: 11.5px;
  color: var(--text-3);
}

.overview-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(310px, 1fr));
  gap: 12px;
}

.overview-block {
  min-width: 0;
}

.overview-desc {
  color: var(--text-2);
  line-height: 1.7;
  white-space: pre-wrap;
}

.project-id-line {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11.5px;
  flex-wrap: wrap;
}

.compact-list {
  margin: -4px 0;
}

.compact-row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 35px;
  padding: 6px 2px;
  border-bottom: 1px dashed var(--border-subtle);
  text-align: left;
  color: var(--text-2);
  font-size: 12px;
}

.compact-row:last-child {
  border-bottom: none;
}

.compact-row--click:hover {
  background: var(--surface-hover);
  border-radius: 4px;
}

.compact-row__title {
  color: var(--text-1);
  font-size: 12px;
  font-weight: 550;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.compact-row__sub {
  color: var(--text-3);
  font-size: 10.5px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.recent-icon {
  width: 24px;
  height: 24px;
  border-radius: 5px;
  display: grid;
  place-items: center;
  background: var(--surface-2);
  border: 1px solid var(--border-subtle);
  color: var(--text-3);
  flex-shrink: 0;
}

.list-panel {
  overflow: hidden;
}

.entity-row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 11px 14px;
  text-align: left;
  border-bottom: 1px solid var(--border-subtle);
  transition: background 110ms ease;
  min-width: 0;
}

.entity-row:last-child {
  border-bottom: none;
}

.entity-row:hover {
  background: var(--surface-hover);
}

.entity-row__icon {
  width: 30px;
  height: 30px;
  border-radius: 6px;
  display: grid;
  place-items: center;
  background: var(--surface-2);
  border: 1px solid var(--border-subtle);
  color: var(--text-3);
  flex-shrink: 0;
}

.entity-row__title {
  color: var(--text-1);
  font-size: 12.5px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.entity-row__sub {
  color: var(--text-3);
  font-size: 11px;
  margin-top: 2px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.entity-row__time {
  color: var(--text-4);
  font-size: 10.5px;
  white-space: nowrap;
  flex-shrink: 0;
}

.knowledge-grid,
.doc-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  gap: 12px;
}

.knowledge-card,
.doc-card {
  padding: 13px;
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.knowledge-card__title,
.doc-card__title {
  font-size: 13.5px;
  font-weight: 650;
  line-height: 1.45;
  margin-top: 10px;
  color: var(--text-1);
}

.knowledge-card__content,
.doc-card__content {
  color: var(--text-2);
  font-size: 12px;
  line-height: 1.65;
  margin-top: 6px;
  flex: 1;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.knowledge-card__foot,
.doc-card__foot {
  display: flex;
  gap: 5px;
  align-items: center;
  flex-wrap: wrap;
  color: var(--text-4);
  font-size: 10.5px;
  margin-top: 12px;
  padding-top: 9px;
  border-top: 1px solid var(--border-subtle);
}

.doc-card__icon {
  width: 25px;
  height: 25px;
  border-radius: 5px;
  display: grid;
  place-items: center;
  background: var(--surface-2);
  border: 1px solid var(--border-subtle);
  color: var(--text-3);
}

.decision-row {
  padding: 12px 14px;
  border-bottom: 1px solid var(--border-subtle);
}

.decision-row:last-child {
  border-bottom: none;
}

.decision-row__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.decision-row__head h3 {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-1);
}

.decision-row__content {
  margin-top: 6px;
  color: var(--text-2);
  font-size: 12px;
  line-height: 1.65;
  white-space: pre-wrap;
}

.decision-row__foot {
  margin-top: 8px;
  color: var(--text-4);
  font-size: 10.5px;
}

.kanban {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: minmax(216px, 1fr);
  gap: 10px;
  align-items: start;
  padding-bottom: 6px;
}

.kanban-col {
  background: var(--surface-2);
  border: 1px solid var(--border-subtle);
  border-radius: 8px;
  min-width: 0;
}

.kanban-col__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 10px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--text-2);
  border-bottom: 1px solid var(--border-subtle);
}

.kanban-col__body {
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 80px;
}

.task-card {
  padding: 10px;
  border-radius: 6px;
  min-width: 0;
}

.task-card__title {
  font-size: 12.5px;
  font-weight: 600;
  line-height: 1.45;
  margin-top: 8px;
  color: var(--text-1);
}

.task-card__desc {
  margin-top: 4px;
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.55;
  white-space: pre-wrap;
}

.task-card__foot {
  margin-top: 9px;
}

.kanban-add {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: 28px;
  border: 1px dashed var(--border-strong);
  border-radius: 5px;
  color: var(--text-3);
  font-size: 11.5px;
}

.kanban-add:hover {
  color: var(--text-1);
  background: var(--surface-hover);
  border-color: var(--accent-border);
}

.snapshot-row {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 12px 14px;
  border-bottom: 1px solid var(--border-subtle);
}

.snapshot-row:last-child {
  border-bottom: none;
}

.settings-tab {
  max-width: none;
  container-type: inline-size;
}

.settings-layout {
  display: grid;
  grid-template-columns: minmax(0, 1.55fr) minmax(320px, 0.85fr);
  gap: 13px;
  align-items: start;
}

.settings-side {
  display: flex;
  flex-direction: column;
  gap: 13px;
  min-width: 0;
}

@container (max-width: 880px) {
  .settings-layout {
    grid-template-columns: minmax(0, 1fr);
  }
}

.danger-zone {
  border-color: var(--danger-border);
}

.mini-btn {
  width: 25px;
  height: 25px;
  display: grid;
  place-items: center;
  border-radius: 4px;
  color: var(--text-3);
  transition: background 110ms ease, color 110ms ease;
}

.mini-btn:hover {
  background: var(--surface-3);
  color: var(--text-1);
}

.mini-btn--danger:hover {
  background: var(--danger-soft);
  color: var(--danger);
}

.min0 {
  min-width: 0;
}

.gap-2 {
  gap: 2px;
}
</style>
