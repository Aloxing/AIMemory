<script setup lang="ts">
import { t } from '@/i18n'

import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import TimeOrderToggle from '@/components/common/TimeOrderToggle.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import { useTimeOrder } from '@/composables/useTimeOrder'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseInput from '@/components/base/BaseInput.vue'
import BaseTextarea from '@/components/base/BaseTextarea.vue'
import BaseSelect from '@/components/base/BaseSelect.vue'
import BaseCheckbox from '@/components/base/BaseCheckbox.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseDialog from '@/components/base/BaseDialog.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import MarkdownView from '@/components/common/MarkdownView.vue'
import DiffViewer from '@/components/data-view/DiffViewer.vue'
import { contextService } from '@/services/context.service'
import { projectService } from '@/services/project.service'
import { apiErrorMessage, saveBlobFile } from '@/services/http'
import { useToastStore } from '@/stores/toast'
import type { ContextResult, ContextSnapshot, ContextSource, SnapshotInput } from '@/types/context'
import { CONTEXT_SECTIONS, DEFAULT_INCLUDE, SECTION_LABELS } from '@/types/context'
import type { Project } from '@/types/project'
import { estimateTokens, formatDateTime, formatNumber, relativeTime } from '@/utils/format'

const route = useRoute()
const router = useRouter()
const toast = useToastStore()

interface PreviewState {
  project_id: string
  task: string
  include: string[]
  exclude: string[]
  max_tokens: number
  token_estimate: number
  context: Record<string, string>
  sources: ContextSource[]
  content_markdown: string
  warnings: string[]
  snapshot: { id: string; title: string; version: number } | null
}

const projects = ref<Project[]>([])
const projectsLoading = ref(true)
const projectsError = ref('')
const projectId = ref('')
const snapshots = ref<ContextSnapshot[]>([])
const orderedSnapshots = useTimeOrder(snapshots, (snapshot) => snapshot.updated_at)
const snapshotsError = ref('')
const snapshotsLoading = ref(false)
const preview = ref<PreviewState | null>(null)
const loadedSnapshot = ref<ContextSnapshot | null>(null)
const previewDirty = ref(false)
const previewError = ref('')
const generating = ref(false)
const saving = ref(false)
const deleting = ref(false)
const manualEditing = ref(false)
const editBuffer = ref('')
const viewMode = ref<'sections' | 'markdown' | 'sources'>('sections')
const task = ref('')
const includes = ref<string[]>([...DEFAULT_INCLUDE])
const maxTokensText = ref('12000')
const snapshotTitle = ref('')
const compareOpen = ref(false)
const compareTargetId = ref('')
const compareSnapshot = ref<ContextSnapshot | null>(null)
const compareTargetLoading = ref(false)
const deleteTarget = ref<ContextSnapshot | null>(null)

const projectOptions = computed(() => projects.value.map((p) => ({ value: p.id, label: p.name })))
const currentProject = computed(() => projects.value.find((p) => p.id === projectId.value) || null)

const canGenerate = computed(() => Boolean(projectId.value) && !generating.value)
const canSave = computed(() => Boolean(preview.value) && !saving.value && !generating.value)
const isOverBudget = computed(() => Boolean(preview.value && preview.value.token_estimate > preview.value.max_tokens))

const includeCount = computed(() => includes.value.length)
const sourceCounts = computed(() => {
  const list = preview.value?.sources || []
  return {
    knowledge: list.filter((s) => s.type === 'knowledge').length,
    conversations: list.filter((s) => s.type === 'conversation').length,
    total: list.length,
  }
})

const sectionEntries = computed(() => Object.entries(preview.value?.context || {}))

const compareTarget = computed(() => compareSnapshot.value)
const compareOptions = computed(() => snapshots.value.map((s) => ({
  value: s.id, label: t('{0} · v{1} · {2}', s.title, s.version, relativeTime(s.updated_at)),
})))

async function loadProjects() {
  projectsLoading.value = true
  projectsError.value = ''
  try {
    projects.value = (await projectService.list()).items
  } catch (err) {
    projectsError.value = apiErrorMessage(err)
  } finally {
    projectsLoading.value = false
  }
}

async function loadSnapshots() {
  if (!projectId.value) {
    snapshots.value = []
    return
  }
  snapshotsLoading.value = true
  snapshotsError.value = ''
  try {
    snapshots.value = await contextService.snapshots(projectId.value)
  } catch (err) {
    snapshotsError.value = apiErrorMessage(err)
  } finally {
    snapshotsLoading.value = false
  }
}

onMounted(async () => {
  await loadProjects()
  if (!projects.value.length) return
  const queryProject = typeof route.query.project_id === 'string' ? route.query.project_id : ''
  const initial = projects.value.some((p) => p.id === queryProject) ? queryProject : projects.value[0].id
  projectId.value = initial
  await loadSnapshots()
  const querySnapshot = typeof route.query.snapshot === 'string' ? route.query.snapshot : ''
  if (querySnapshot) {
    try {
      const snap = await contextService.getSnapshot(querySnapshot)
      if (snap.project_id !== projectId.value) {
        projectId.value = snap.project_id
        await loadSnapshots()
      }
      applySnapshot(snap)
    } catch (err) {
      toast.error(t('无法打开指定快照'), apiErrorMessage(err))
    }
  }
})

async function onProjectChange(value: string) {
  projectId.value = value
  loadedSnapshot.value = null
  preview.value = null
  previewDirty.value = false
  previewError.value = ''
  manualEditing.value = false
  snapshotTitle.value = ''
  await loadSnapshots()
}

function toggleInclude(key: string) {
  includes.value = includes.value.includes(key) ? includes.value.filter((k) => k !== key) : [...includes.value, key]
}

function setBudget(value: number) {
  maxTokensText.value = String(value)
}

function normalizeBudget(): number | null {
  const n = Number(maxTokensText.value)
  if (!Number.isFinite(n)) return null
  const rounded = Math.round(n)
  if (rounded < 256 || rounded > 200000) return null
  return rounded
}

function buildPreview(result: ContextResult): PreviewState {
  return {
    project_id: result.project_id,
    task: result.task,
    include: [...result.include],
    exclude: [...result.exclude],
    max_tokens: result.max_tokens,
    token_estimate: result.token_estimate,
    context: result.context || {},
    sources: result.sources || [],
    content_markdown: result.markdown || '',
    warnings: result.warnings || [],
    snapshot: null,
  }
}

async function generate() {
  if (!projectId.value) {
    toast.error(t('请选择项目'))
    return
  }
  const budget = normalizeBudget()
  if (budget === null) {
    toast.error(t('Token 预算应在 256 到 200000 之间'))
    return
  }
  if (!includes.value.length) {
    toast.error(t('至少选择一个 Context Section'))
    return
  }
  generating.value = true
  previewError.value = ''
  try {
    const result = await contextService.assemble({
      project_id: projectId.value,
      task: task.value.trim(),
      include: includes.value,
      exclude: ['restricted_reasoning'],
      max_tokens: budget,
    })
    preview.value = buildPreview(result)
    loadedSnapshot.value = null
    previewDirty.value = true
    manualEditing.value = false
    viewMode.value = 'sections'
    snapshotTitle.value = ''
    if (result.warnings?.length) {
      toast.info(t('上下文已生成，包含提示'), result.warnings.join('；'))
    }
  } catch (err) {
    previewError.value = apiErrorMessage(err)
  } finally {
    generating.value = false
  }
}

function applySnapshot(snap: ContextSnapshot) {
  projectId.value = snap.project_id
  task.value = snap.task
  includes.value = [...(snap.include || [])]
  maxTokensText.value = String(snap.max_tokens || 12000)
  snapshotTitle.value = snap.title
  preview.value = {
    project_id: snap.project_id,
    task: snap.task,
    include: [...(snap.include || [])],
    exclude: [...(snap.exclude || [])],
    max_tokens: snap.max_tokens,
    token_estimate: snap.token_estimate,
    context: snap.context || {},
    sources: snap.sources || [],
    content_markdown: snap.content_markdown || '',
    warnings: [],
    snapshot: { id: snap.id, title: snap.title, version: snap.version },
  }
  loadedSnapshot.value = snap
  previewDirty.value = false
  previewError.value = ''
  manualEditing.value = false
  viewMode.value = Object.keys(snap.context || {}).length ? 'sections' : 'markdown'
}

async function openSnapshot(snap: ContextSnapshot) {
  try {
    const full = await contextService.getSnapshot(snap.id)
    applySnapshot(full)
  } catch (err) {
    toast.error(t('加载上下文快照失败'), apiErrorMessage(err))
  }
}

function startEdit() {
  if (!preview.value) return
  editBuffer.value = preview.value.content_markdown
  manualEditing.value = true
  viewMode.value = 'markdown'
}

function cancelEdit() {
  manualEditing.value = false
}

function applyEdit() {
  if (!preview.value) return
  const content = editBuffer.value
  preview.value = {
    ...preview.value,
    content_markdown: content,
    context: { manual_edit: content },
    token_estimate: estimateTokens(content),
  }
  previewDirty.value = true
  manualEditing.value = false
  viewMode.value = 'sections'
}

async function saveSnapshot(asNew = false) {
  const p = preview.value
  if (!p) return
  saving.value = true
  try {
    const title = snapshotTitle.value.trim()
    if (loadedSnapshot.value && !asNew) {
      const updated = await contextService.updateSnapshot(loadedSnapshot.value.id, {
        title: title || undefined, content_markdown: p.content_markdown, context: p.context,
      })
      loadedSnapshot.value = updated
      preview.value = {
        ...p,
        token_estimate: updated.token_estimate,
        content_markdown: updated.content_markdown,
        context: updated.context || {},
        snapshot: { id: updated.id, title: updated.title, version: updated.version },
      }
      snapshotTitle.value = updated.title
      previewDirty.value = false
      toast.success(t('上下文快照已更新'), `v${updated.version}`)
    } else {
      const payload: SnapshotInput = {
        project_id: p.project_id,
        title: title || undefined,
        task: p.task,
        include: p.include,
        exclude: p.exclude,
        max_tokens: p.max_tokens,
        content_markdown: p.content_markdown,
        context: p.context,
        sources: p.sources,
        token_estimate: p.token_estimate,
      }
      const saved = await contextService.saveSnapshot(payload)
      loadedSnapshot.value = saved
      preview.value = {
        ...p,
        token_estimate: saved.token_estimate,
        content_markdown: saved.content_markdown,
        context: saved.context || {},
        snapshot: { id: saved.id, title: saved.title, version: saved.version },
      }
      snapshotTitle.value = saved.title
      previewDirty.value = false
      toast.success(t('上下文快照已保存'), saved.title)
    }
    await loadSnapshots()
  } catch (err) {
    toast.error(t('保存上下文快照失败'), apiErrorMessage(err))
  } finally {
    saving.value = false
  }
}

async function removeSnapshot() {
  if (!deleteTarget.value) return
  deleting.value = true
  const target = deleteTarget.value
  try {
    await contextService.removeSnapshot(target.id)
    if (loadedSnapshot.value?.id === target.id) {
      loadedSnapshot.value = null
      preview.value = null
      previewDirty.value = false
      snapshotTitle.value = ''
    }
    deleteTarget.value = null
    toast.success(t('快照已删除'), target.title)
    await loadSnapshots()
  } catch (err) {
    toast.error(t('删除快照失败'), apiErrorMessage(err))
  } finally {
    deleting.value = false
  }
}

async function exportSnapshot(snap: ContextSnapshot) {
  try {
    const name = await contextService.exportSnapshot(snap.id)
    if (name) toast.success(t('快照已导出'), name)
  } catch (err) {
    toast.error(t('导出失败'), apiErrorMessage(err))
  }
}

async function exportPreview() {
  const p = preview.value
  if (!p) return
  if (p.snapshot?.id) {
    try {
      const name = await contextService.exportSnapshot(p.snapshot.id)
      if (name) toast.success(t('上下文快照已导出'), name)
      return
    } catch (err) {
      toast.error(t('导出快照失败'), apiErrorMessage(err))
      return
    }
  }
  const rawName = snapshotTitle.value.trim() || 'aimemory-context'
  const safeName = rawName.replace(/[\\/:*?"<>|]+/g, '-').slice(0, 80) || 'aimemory-context'
  const blob = new Blob([p.content_markdown], { type: 'text/markdown;charset=utf-8' })
  const name = await saveBlobFile(blob, `${safeName}.md`)
  if (name) toast.success(t('Markdown 已保存'), name)
}

function openCompare() {
  if (!preview.value) {
    toast.error(t('请先生成或载入上下文'))
    return
  }
  if (!snapshots.value.length) {
    toast.error(t('项目中还没有已保存的快照'))
    return
  }
  compareTargetId.value = snapshots.value.find((s) => s.id !== loadedSnapshot.value?.id)?.id || snapshots.value[0].id
  compareOpen.value = true
}

watch([compareOpen, compareTargetId], async ([open, id]) => {
  if (!open || !id) {
    compareSnapshot.value = null
    return
  }
  compareTargetLoading.value = true
  try {
    compareSnapshot.value = await contextService.getSnapshot(String(id))
  } catch (err) {
    compareSnapshot.value = null
    toast.error(t('加载对比快照失败'), apiErrorMessage(err))
  } finally {
    compareTargetLoading.value = false
  }
})

function openSource(source: ContextSource) {
  if (source.type === 'knowledge' && source.id) {
    void router.push({ path: '/knowledge', query: { open: source.id } })
  } else if (source.type === 'conversation' && (source.conversation_id || source.id)) {
    void router.push(`/conversations/${source.conversation_id || source.id}`)
  } else if (source.type === 'project' && source.id) {
    void router.push(`/projects/${source.id}`)
  } else if (source.type === 'decision' && projectId.value) {
    void router.push({ path: `/projects/${projectId.value}`, query: { tab: 'decisions' } })
  } else if (source.type === 'task' && projectId.value) {
    void router.push({ path: `/projects/${projectId.value}`, query: { tab: 'tasks' } })
  } else if (source.type === 'document' && projectId.value) {
    void router.push({ path: `/projects/${projectId.value}`, query: { tab: 'documents' } })
  }
}

function sourceTypeLabel(type: string): string {
  const map: Record<string, string> = {
    project: t('项目'), knowledge: t('知识'), conversation: t('历史对话'), decision: t('技术决策'), task: t('任务'), document: t('文档'),
  }
  return map[type] || type
}

function sourceTypeIcon(type: string): string {
  const map: Record<string, string> = {
    project: 'folder', knowledge: 'book', conversation: 'message', decision: 'shield', task: 'check', document: 'file',
  }
  return map[type] || 'link'
}

function sectionLabel(key: string): string {
  return SECTION_LABELS[key] || (key === 'manual_edit' ? t('手动编辑内容') : key)
}

function goNewProject() {
  void router.push({ path: '/projects', query: { new: '1' } })
}

useLiveRefresh(() => Promise.all([loadProjects(), loadSnapshots()]), {
  enabled: () => !generating.value && !saving.value && !deleting.value && !manualEditing.value && !previewDirty.value,
})
</script>

<template>
  <div class="page context-page">
    <PageHeader
      :title='t("上下文工作台")'
      :subtitle='t("按任务关键词组装项目概览、架构、数据库、决策、相关知识与历史对话。所有内容都带有来源，推理内容与归档/弃用知识默认排除，Token 预算可控制。")'
    >
      <template #actions>
        <BaseButton v-if="projectId" icon="folder" @click="router.push(`/projects/${projectId}?tab=context`)">{{ t("项目上下文") }}</BaseButton>
        <BaseButton icon="refresh" :loading="snapshotsLoading" @click="loadSnapshots">{{ t("刷新快照") }}</BaseButton>
        <TimeOrderToggle />
      </template>
    </PageHeader>

    <ErrorBanner v-if="projectsError" :message="projectsError" @retry="loadProjects" />

    <div v-if="projectsLoading" class="panel" style="padding: 28px">
      <div class="loading-line"><span class="spinner" /> {{ t("正在加载项目…") }}</div>
    </div>

    <EmptyState
      v-else-if="!projects.length"
      icon="layers"
      :title='t("先创建一个项目")'
      :description='t("Context Builder 以项目为边界聚合知识、决策与对话。创建项目并导入对话或写入知识后，再回来生成上下文。")'
    >
      <BaseButton variant="primary" icon="plus" @click="goNewProject">{{ t("新建项目") }}</BaseButton>
    </EmptyState>

    <div v-else class="context-layout">
      <!-- Left controls -->
      <aside class="controls-panel panel scroll-y">
        <section class="control-section">
          <div class="control-label"><span>{{ t("项目选择") }}</span><span class="required">*</span></div>
          <BaseSelect :model-value="projectId" :options="projectOptions" @update:model-value="onProjectChange" />
          <div v-if="currentProject" class="project-line">
            <span class="dot dot--success" />
            <span class="truncate">{{ currentProject.name }}</span>
            <span class="dim">· {{ currentProject.tech_stack?.slice(0, 3).join(', ') || t('未填技术栈') }}</span>
          </div>
        </section>

        <section class="control-section">
          <div class="control-label">{{ t("任务描述") }} <span class="dim">{{ t("（用于关键词检索相关知识与对话）") }}</span></div>
          <BaseTextarea v-model="task" :rows="3" :placeholder='t("例如：优化用户数据分片方案，评估迁移成本")' />
        </section>

        <section class="control-section">
          <div class="row-between">
            <span class="control-label">{{ t("Include Sections") }}</span>
            <span class="dim" style="font-size: 10.5px">{{ t("已选") }} {{ includeCount }} {{ t("项") }}</span>
          </div>
          <div class="include-list">
            <BaseCheckbox
              v-for="section in CONTEXT_SECTIONS"
              :key="section.key"
              :model-value="includes.includes(section.key)"
              :label="section.label"
              @update:model-value="toggleInclude(section.key)"
            />
          </div>
          <div class="exclude-row">
            <BaseCheckbox :model-value="true" disabled :label='t("restricted_reasoning")' />
            <span class="dim">{{ t("始终排除 · 推理内容不会进入上下文") }}</span>
          </div>
          <div class="field-hint mt-8">{{ t("未勾选的 section 不会出现在上下文中。已归档/已弃用的知识不会被 Context Builder 引用。") }}</div>
        </section>

        <section class="control-section">
          <div class="row-between">
            <span class="control-label">{{ t("Token 预算") }}</span>
            <span class="dim" style="font-size: 10.5px">{{ t("本地估算") }}</span>
          </div>
          <div class="budget-row">
            <BaseInput v-model="maxTokensText" type="number" min="256" max="200000" step="500" />
            <div class="budget-presets">
              <button v-for="n in [4000, 8000, 12000, 24000]" :key="n" type="button" class="budget-chip" :class="{ 'is-active': maxTokensText === String(n) }" @click="setBudget(n)">{{ n / 1000 }}{{ t("k") }}</button>
            </div>
          </div>
          <div class="field-hint">{{ t("Token 估算不是供应商 tokenizer 结果。超预算的内容会被截断并标记。") }}</div>
        </section>

        <section class="control-section">
          <BaseButton variant="primary" icon="sparkles" :loading="generating" :disabled="!canGenerate" style="width: 100%" @click="generate">
            {{ generating ? t('正在组装上下文…') : t('生成上下文') }}
          </BaseButton>
          <div v-if="previewError" class="callout callout--danger mt-8"><Icon name="alert" :size="13" /><span>{{ previewError }}</span></div>
        </section>

        <section class="control-section">
          <div class="control-label">{{ t("Snapshot") }}</div>
          <BaseInput v-model="snapshotTitle" :placeholder='t("快照标题（留空自动生成）")' />
          <div class="snapshot-actions">
            <BaseButton
              v-if="loadedSnapshot"
              variant="primary"
              icon="save"
              :loading="saving"
              :disabled="!canSave"
              @click="saveSnapshot(false)"
            >{{ t("更新当前快照") }}</BaseButton>
            <BaseButton
              :variant="loadedSnapshot ? 'default' : 'primary'"
              icon="save"
              :loading="saving"
              :disabled="!canSave"
              @click="saveSnapshot(true)"
            >{{ t("另存为新快照") }}</BaseButton>
          </div>
          <div v-if="loadedSnapshot" class="field-hint mt-8">{{ t("当前编辑基于快照 v") }}{{ loadedSnapshot.version }}{{ t("（") }}{{ loadedSnapshot.title }}{{ t("）。更新会生成 v") }}{{ loadedSnapshot.version + 1 }}{{ t("。") }}</div>
          <div v-else class="field-hint mt-8">{{ t("保存后会记录 include/exclude、Token 预算、分节上下文、Markdown 与完整来源。") }}</div>
        </section>

        <section class="control-section snapshots-section">
          <div class="row-between">
            <span class="control-label">{{ t("已保存快照") }}</span>
            <span class="dim" style="font-size: 10.5px">{{ snapshots.length }} {{ t("个") }}</span>
          </div>
          <ErrorBanner v-if="snapshotsError" :message="snapshotsError" @retry="loadSnapshots" inline />
          <div v-if="snapshotsLoading && !snapshots.length" class="loading-line"><span class="spinner" /> {{ t("加载快照…") }}</div>
          <EmptyState v-else-if="!snapshots.length" icon="layers" :title='t("还没有快照")' :description='t("生成上下文并保存后，可以在这里按版本载入与对比。")' compact />
          <div v-else class="snapshot-list">
            <div
              v-for="snap in orderedSnapshots"
              :key="snap.id"
              class="snapshot-item"
              :class="{ 'is-active': loadedSnapshot?.id === snap.id }"
            >
              <button type="button" class="snapshot-item__main" @click="openSnapshot(snap)">
                <span class="snapshot-item__title">{{ snap.title }}</span>
                <span class="snapshot-item__meta">{{ t("v") }}{{ snap.version }} · {{ formatNumber(snap.token_estimate) }} {{ t("tokens ·") }} {{ (snap.sources || []).length }} {{ t("来源") }}</span>
                <span class="snapshot-item__meta">{{ relativeTime(snap.updated_at) }} · {{ snap.task || t('无任务描述') }}</span>
              </button>
              <div class="row gap-2">
                <button type="button" class="mini-btn" :title='t("导出 Markdown")' @click="exportSnapshot(snap)"><Icon name="download" :size="13" /></button>
                <button type="button" class="mini-btn mini-btn--danger" :title='t("删除快照")' @click="deleteTarget = snap"><Icon name="trash" :size="13" /></button>
              </div>
            </div>
          </div>
        </section>
      </aside>

      <!-- Right preview -->
      <section class="preview-panel panel">
        <div v-if="generating && !preview" class="preview-empty">
          <div class="loading-line"><span class="spinner" /> {{ t("正在检索知识、决策与历史对话…") }}</div>
        </div>
        <div v-else-if="!preview" class="preview-empty">
          <EmptyState
            icon="layers"
            :title='t("生成项目上下文")'
            :description='t("在左侧选择项目、填写当前任务并调整 Token 预算，然后点击“生成上下文”。AIMemory 会在本地 SQLite 中检索项目资料，返回带来源的上下文预览。")'
          >
            <div class="preview-empty__chips">
              <span class="chip">{{ t("真实数据库内容") }}</span>
              <span class="chip">{{ t("来源可追溯") }}</span>
              <span class="chip">{{ t("推理默认排除") }}</span>
              <span class="chip">{{ t("可保存快照") }}</span>
            </div>
          </EmptyState>
        </div>
        <template v-else>
          <header class="preview-head">
            <div class="preview-head__title">
              <div class="eyebrow">{{ t("Context Preview ·") }} {{ preview.project_id }}</div>
              <h2>{{ preview.snapshot?.title || t('未保存的上下文预览') }}</h2>
              <div class="preview-head__meta">
                <span v-if="preview.snapshot" class="chip chip--accent">{{ t("v") }}{{ preview.snapshot.version }} {{ t("已保存") }}</span>
                <BaseBadge v-else-if="previewDirty" tone="warning" dot>{{ t("未保存") }}</BaseBadge>
                <span class="chip">{{ t("约") }} {{ formatNumber(preview.token_estimate) }} {{ t("tokens / 预算") }} {{ formatNumber(preview.max_tokens) }}</span>
                <span class="chip chip--purple">{{ t("知识") }} {{ sourceCounts.knowledge }}</span>
                <span class="chip chip--info">{{ t("对话") }} {{ sourceCounts.conversations }}</span>
                <span class="chip">{{ t("来源") }} {{ sourceCounts.total }}</span>
              </div>
              <div class="preview-head__task">{{ t("任务：") }}{{ preview.task || t('未填写（仅基于项目结构）') }}</div>
            </div>
            <div class="preview-head__actions">
              <BaseButton v-if="!manualEditing" size="sm" icon="edit" :disabled="generating" @click="startEdit">{{ t("手动调整") }}</BaseButton>
              <template v-else>
                <BaseButton size="sm" variant="ghost" @click="cancelEdit">{{ t("取消编辑") }}</BaseButton>
                <BaseButton size="sm" variant="primary" icon="check" @click="applyEdit">{{ t("应用修改") }}</BaseButton>
              </template>
              <BaseButton size="sm" icon="branch" :disabled="!snapshots.length" @click="openCompare">{{ t("版本对比") }}</BaseButton>
              <BaseButton size="sm" icon="download" @click="exportPreview">{{ t("导出 Markdown") }}</BaseButton>
            </div>
          </header>

          <div v-if="preview.warnings?.length" class="preview-warnings">
            <div v-for="w in preview.warnings" :key="w" class="callout callout--warning"><Icon name="alert" :size="13" /><span>{{ w }}</span></div>
          </div>
          <div v-if="isOverBudget" class="preview-warnings">
            <div class="callout callout--warning"><Icon name="alert" :size="13" /><span>{{ t("当前内容约") }} {{ formatNumber(preview.token_estimate) }} {{ t("tokens，超过预算") }} {{ formatNumber(preview.max_tokens) }}{{ t("。请在重新生成时提高预算，或编辑内容删减。") }}</span></div>
          </div>

          <div v-if="!manualEditing" class="preview-toolbar">
            <div class="segmented">
              <button type="button" :class="{ active: viewMode === 'sections' }" @click="viewMode = 'sections'">{{ t("分区预览") }}</button>
              <button type="button" :class="{ active: viewMode === 'markdown' }" @click="viewMode = 'markdown'">{{ t("完整 Markdown") }}</button>
              <button type="button" :class="{ active: viewMode === 'sources' }" @click="viewMode = 'sources'">{{ t("来源 (") }}{{ preview.sources.length }})</button>
            </div>
            <div class="row gap-6">
              <BaseBadge v-if="previewDirty" tone="warning">{{ t("有未保存更改") }}</BaseBadge>
              <BaseBadge v-else-if="loadedSnapshot" tone="success">{{ t("与快照同步") }}</BaseBadge>
              <span class="dim" style="font-size: 10.5px">{{ t("Token 估算为本机启发式") }}</span>
            </div>
          </div>

          <div class="preview-body scroll-y">
            <template v-if="manualEditing">
              <div class="callout callout--info mb-12">
                <Icon name="info" :size="14" />
                <span>{{ t("手动编辑会产生一个完整 Markdown 内容。分区视图将被替换为单一“手动编辑内容”分区，原始 sources 仍保留，需点击“应用修改”后再保存。") }}</span>
              </div>
              <BaseTextarea v-model="editBuffer" :rows="24" mono />
              <div class="row gap-8 mt-12">
                <BaseButton variant="primary" icon="check" @click="applyEdit">{{ t("应用修改") }}</BaseButton>
                <BaseButton variant="ghost" @click="cancelEdit">{{ t("放弃修改") }}</BaseButton>
              </div>
            </template>

            <template v-else-if="viewMode === 'sections'">
              <div v-if="!sectionEntries.length" class="panel"><EmptyState icon="layers" :title='t("上下文中没有可展示的分区")' :description='t("可能所选 include 均无可用数据。请调整 include 或补充项目知识、文档与决策。")' compact /></div>
              <article v-for="[key, content] in sectionEntries" :key="key" class="section-card">
                <header class="section-card__head">
                  <span class="section-card__mark" />
                  <h3>{{ sectionLabel(key) }}</h3>
                  <span class="dim">{{ formatNumber(estimateTokens(content)) }} {{ t("tokens") }}</span>
                </header>
                <MarkdownView :source="content" :empty-text="t('（空）')" />
              </article>
            </template>

            <template v-else-if="viewMode === 'markdown'">
              <div class="markdown-paper">
                <MarkdownView :source="preview.content_markdown" />
              </div>
            </template>

            <template v-else>
              <div v-if="!preview.sources.length" class="panel"><EmptyState icon="link" :title='t("没有来源记录")' :description='t("这次上下文中没有引用具体的知识、对话、决策、任务或文档。")' compact /></div>
              <div v-else class="source-list">
                <button
                  v-for="(source, idx) in preview.sources"
                  :key="`${source.type}-${source.id || source.conversation_id}-${idx}`"
                  type="button"
                  class="source-card"
                  @click="openSource(source)"
                >
                  <span class="source-card__icon"><Icon :name="sourceTypeIcon(source.type)" :size="14" /></span>
                  <div class="grow min0">
                    <div class="source-card__title">{{ source.title || source.id || source.conversation_id || t('未命名来源') }}</div>
                    <div class="source-card__meta">
                      <span class="chip chip--mono">{{ sourceTypeLabel(source.type) }}</span>
                      <span v-if="source.category" class="chip">{{ source.category }}</span>
                      <span v-if="source.status" class="chip">{{ source.status }}</span>
                      <span v-if="source.id" class="dim mono">{{ source.id }}</span>
                    </div>
                    <div v-if="(source.message_ids || []).length" class="source-card__ids mono">{{ t("messages:") }} {{ (source.message_ids || []).join(', ') }}</div>
                  </div>
                  <Icon name="chevron-right" :size="13" class="dim" />
                </button>
              </div>
              <div class="callout callout--info mt-12">
                <Icon name="info" :size="14" />
                <span>{{ t("来源保留到知识节点、决策、任务、文档以及历史消息 ID，便于其他 AI 或开发者回溯。点击知识/对话来源可直接打开对应记录。") }}</span>
              </div>
            </template>
          </div>
        </template>
      </section>
    </div>

    <!-- Compare snapshots -->
    <BaseDialog v-model="compareOpen" :title='t("上下文版本对比")' :subtitle='t("将当前预览内容与项目中已保存的快照对比")' size="xl">
      <div v-if="preview" class="compare-form">
        <div class="field">
          <label class="field-label">{{ t("对比基准") }}</label>
          <div class="compare-current">{{ t("当前预览 ·") }} {{ preview.snapshot ? t('快照 v{0}', preview.snapshot.version) : t('未保存') }} {{ t("· 约") }} {{ formatNumber(preview.token_estimate) }} {{ t("tokens") }}</div>
        </div>
        <div class="field">
          <label class="field-label">{{ t("选择已保存快照") }}</label>
          <BaseSelect v-model="compareTargetId" :options="compareOptions" :placeholder='t("选择快照")' />
        </div>
      </div>
      <div class="diff-wrap mt-12">
        <div v-if="compareTargetLoading" class="loading-line"><span class="spinner" /> {{ t("正在按需加载对比快照…") }}</div>
        <DiffViewer
          v-else-if="compareTarget && preview"
          :left="compareTarget.content_markdown"
          :right="preview.content_markdown"
          :left-label="`${compareTarget.title} · v${compareTarget.version}`"
          :right-label="t('当前预览')"
          :as-json="false"
          :max-lines="2000"
        />
        <EmptyState v-else icon="branch" :title='t("选择一个快照进行对比")' compact />
      </div>
      <template #footer>
        <BaseButton @click="compareOpen = false">{{ t("关闭") }}</BaseButton>
      </template>
    </BaseDialog>

    <ConfirmDialog
      :model-value="!!deleteTarget"
      :title='t("删除上下文快照")'
      :message="t('确定删除快照「{0}」吗？', deleteTarget?.title || '')"
      :detail='t("删除采用软删除，已导出的 Markdown 与数据库历史备份不受影响。")'
      :confirm-label='t("删除快照")'
      danger
      :loading="deleting"
      @update:model-value="!$event && (deleteTarget = null)"
      @confirm="removeSnapshot"
    />
  </div>
</template>

<style scoped lang="scss">
.context-page {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
  padding-bottom: 18px;
}

.context-layout {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 316px minmax(0, 1fr);
  gap: 12px;
}

.controls-panel {
  min-height: 0;
  overflow-y: auto;
  padding: 0;
}

.control-section {
  padding: 13px 14px;
  border-bottom: 1px solid var(--border-subtle);
}

.control-section:last-child {
  border-bottom: none;
}

.control-label {
  font-size: 11.5px;
  font-weight: 650;
  color: var(--text-2);
  letter-spacing: 0.02em;
  margin-bottom: 7px;
  display: block;
}

.required {
  color: var(--danger);
  margin-left: 2px;
}

.project-line {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--text-3);
  font-size: 11px;
  margin-top: 7px;
  min-width: 0;
}

.include-list {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 7px 10px;
  padding: 9px 10px;
  border: 1px solid var(--border-subtle);
  border-radius: 6px;
  background: var(--surface-inset);
}

.exclude-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 9px;
  font-size: 10.5px;
}

.budget-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.budget-row > :first-child {
  width: 100px;
  flex-shrink: 0;
}

.budget-presets {
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
}

.budget-chip {
  height: 26px;
  padding: 0 8px;
  border: 1px solid var(--border);
  border-radius: 4px;
  background: var(--surface-2);
  color: var(--text-3);
  font-size: 10.5px;
  font-family: var(--font-mono);
}

.budget-chip:hover {
  color: var(--text-1);
  border-color: var(--border-strong);
}

.budget-chip.is-active {
  background: var(--accent-soft);
  border-color: var(--accent-border);
  color: var(--accent-strong);
}

.snapshot-actions {
  display: flex;
  gap: 7px;
  flex-wrap: wrap;
  margin-top: 8px;
}

.snapshot-actions .btn {
  flex: 1;
  min-width: 120px;
}

.snapshots-section {
  min-height: 100px;
}

.snapshot-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.snapshot-item {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  padding: 6px 4px 6px 8px;
  border: 1px solid transparent;
  border-radius: 6px;
}

.snapshot-item:hover {
  background: var(--surface-2);
}

.snapshot-item.is-active {
  background: var(--accent-soft);
  border-color: var(--accent-border);
}

.snapshot-item__main {
  flex: 1;
  min-width: 0;
  text-align: left;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.snapshot-item__title {
  color: var(--text-1);
  font-size: 12px;
  font-weight: 550;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.snapshot-item.is-active .snapshot-item__title {
  color: var(--accent-strong);
}

.snapshot-item__meta {
  color: var(--text-3);
  font-size: 10px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.preview-panel {
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.preview-empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  min-height: 0;
  padding: 24px;
}

.preview-empty .loading-line {
  justify-content: center;
}

.preview-empty__chips {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 6px;
  margin-top: 8px;
}

.preview-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  flex-wrap: wrap;
  padding: 13px 15px 11px;
  border-bottom: 1px solid var(--border-subtle);
  flex-shrink: 0;
}

.preview-head__title {
  min-width: 0;
  flex: 1 1 330px;
}

.preview-head__title .eyebrow {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.preview-head h2 {
  font-size: 16px;
  font-weight: 650;
  letter-spacing: -0.01em;
  line-height: 1.35;
  margin-top: 3px;
  overflow-wrap: anywhere;
}

.preview-head__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
  margin-top: 7px;
}

.preview-head__task {
  color: var(--text-3);
  font-size: 11.5px;
  margin-top: 7px;
  line-height: 1.55;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.preview-head__actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  flex-wrap: wrap;
  flex: 0 1 auto;
  max-width: 100%;
}

.preview-warnings {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 8px 15px 0;
  flex-shrink: 0;
}

.preview-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding: 8px 15px;
  border-bottom: 1px solid var(--border-subtle);
  background: var(--surface-inset);
  flex-shrink: 0;
}

.preview-body {
  flex: 1;
  min-height: 0;
  padding: 14px 15px 18px;
  overflow-y: auto;
}

.section-card {
  padding: 12px 14px;
  border: 1px solid var(--border-subtle);
  border-radius: 8px;
  background: var(--surface-2);
}

.section-card + .section-card {
  margin-top: 10px;
}

.section-card__head {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-bottom: 9px;
}

.section-card__mark {
  width: 3px;
  height: 14px;
  border-radius: 2px;
  background: var(--accent);
  flex-shrink: 0;
}

.section-card__head h3 {
  flex: 1;
  font-size: 12.5px;
  font-weight: 650;
  color: var(--text-1);
}

.markdown-paper {
  padding: 14px 18px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface-2);
}

.source-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.source-card {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  width: 100%;
  padding: 9px 10px;
  border: 1px solid var(--border-subtle);
  border-radius: 7px;
  background: var(--surface-2);
  text-align: left;
  color: var(--text-2);
  transition: border-color 110ms ease, background 110ms ease;
}

.source-card:hover {
  border-color: var(--border-strong);
  background: var(--surface-3);
}

.source-card__icon {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  display: grid;
  place-items: center;
  background: var(--surface-1);
  border: 1px solid var(--border-subtle);
  color: var(--text-3);
  flex-shrink: 0;
}

.source-card__title {
  font-size: 12.5px;
  font-weight: 550;
  color: var(--text-1);
  overflow-wrap: anywhere;
}

.source-card__meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
  margin-top: 5px;
}

.source-card__ids {
  margin-top: 5px;
  color: var(--text-4);
  font-size: 9.5px;
  overflow-wrap: anywhere;
}

.compare-form {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 12px;
}

.compare-current {
  height: 30px;
  display: flex;
  align-items: center;
  padding: 0 9px;
  border: 1px solid var(--border-subtle);
  border-radius: 5px;
  background: var(--surface-2);
  color: var(--text-2);
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.diff-wrap {
  min-height: 160px;
}

.mini-btn {
  width: 25px;
  height: 25px;
  display: grid;
  place-items: center;
  border-radius: 4px;
  color: var(--text-3);
  flex-shrink: 0;
}

.mini-btn:hover {
  background: var(--surface-3);
  color: var(--text-1);
}

.mini-btn--danger:hover {
  background: var(--danger-soft);
  color: var(--danger);
}

.gap-2 { gap: 2px; }
.min0 { min-width: 0; }

@media (max-width: 1280px) {
  .context-layout {
    grid-template-columns: 288px minmax(0, 1fr);
  }
}
</style>
