<script setup lang="ts">
import { t } from '@/i18n'

import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import TimeOrderToggle from '@/components/common/TimeOrderToggle.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import { useTimeOrder, useTimeOrderPreference } from '@/composables/useTimeOrder'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseInput from '@/components/base/BaseInput.vue'
import BaseSelect from '@/components/base/BaseSelect.vue'
import BaseTextarea from '@/components/base/BaseTextarea.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseTabs from '@/components/base/BaseTabs.vue'
import BaseDialog from '@/components/base/BaseDialog.vue'
import BasePagination from '@/components/base/BasePagination.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import MarkdownView from '@/components/common/MarkdownView.vue'
import JsonViewer from '@/components/data-view/JsonViewer.vue'
import KeyValueViewer from '@/components/data-view/KeyValueViewer.vue'
import { knowledgeService } from '@/services/knowledge.service'
import { projectService } from '@/services/project.service'
import { conversationService } from '@/services/conversation.service'
import { apiErrorMessage } from '@/services/http'
import { useAppStore } from '@/stores/app'
import { useToastStore } from '@/stores/toast'
import type { KnowledgeNode, KnowledgeRelation, KnowledgeVersion } from '@/types/knowledge'
import type { Project } from '@/types/project'
import { KNOWLEDGE_CATEGORIES, KNOWLEDGE_STATUSES } from '@/types/knowledge'
import type { Conversation } from '@/types/canonical'
import { formatDateTime, formatNumber, parseListInput, relativeTime } from '@/utils/format'
import { KNOWLEDGE_STATUS_TONE } from '@/utils/labels'

const route = useRoute()
const router = useRouter()
const app = useAppStore()
const toast = useToastStore()

const nodes = ref<KnowledgeNode[]>([])
const orderedNodes = useTimeOrder(nodes, (node) => node.updated_at)
const total = ref(0)
const page = ref(1)
const pageSize = 32
const { timeOrder } = useTimeOrderPreference()
const projects = ref<Project[]>([])
const conversations = ref<Conversation[]>([])
const loading = ref(false)
const error = ref('')
const search = ref('')
const projectFilter = ref('')
const categoryFilter = ref('')
const statusFilter = ref('')
let searchTimer: number | undefined

const projectOptions = computed(() => [{ value: '', label: t('全部项目') }, ...projects.value.map((p) => ({ value: p.id, label: p.name }))])
const categoryOptions = computed(() => [{ value: '', label: t('全部分类') }, ...Object.entries(KNOWLEDGE_CATEGORIES).map(([value, label]) => ({ value, label }))])
const statusOptions = computed(() => [{ value: '', label: t('全部状态') }, ...Object.entries(KNOWLEDGE_STATUSES).map(([value, label]) => ({ value, label }))])
const formProjectOptions = computed(() => projects.value.map((p) => ({ value: p.id, label: p.name })))
const formStatusOptions = computed(() => Object.entries(KNOWLEDGE_STATUSES).map(([value, label]) => ({ value, label })))
const formCategoryOptions = computed(() => Object.entries(KNOWLEDGE_CATEGORIES).map(([value, label]) => ({ value, label })))
const relationTypeOptions = [
  { value: 'related_to', label: t('related_to（相关）') },
  { value: 'depends_on', label: t('depends_on（依赖）') },
  { value: 'supersedes', label: t('supersedes（替代）') },
  { value: 'contradicts', label: t('contradicts（冲突）') },
  { value: 'derived_from', label: t('derived_from（派生自）') },
]

async function load(showSpinner = true) {
  if (showSpinner) loading.value = true
  error.value = ''
  try {
    const [list, projs] = await Promise.all([
      knowledgeService.list({
        project_id: projectFilter.value || undefined, category: categoryFilter.value || undefined,
        status: statusFilter.value || undefined, q: search.value.trim() || undefined,
        limit: pageSize, offset: (page.value - 1) * pageSize, order: timeOrder.value,
      }),
      projects.value.length ? Promise.resolve({ items: projects.value, total: projects.value.length }) : projectService.list(),
    ])
    nodes.value = list.items
    total.value = list.total ?? list.items.length
    projects.value = projs.items
    if (!list.items.length && page.value > 1 && total.value > 0) {
      page.value = Math.max(1, Math.ceil(total.value / pageSize))
      return load(false)
    }
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
}

function onSearchInput() {
  if (searchTimer) window.clearTimeout(searchTimer)
  page.value = 1
  searchTimer = window.setTimeout(() => void load(), 240)
}

function reloadFirstPage() {
  page.value = 1
  void load()
}

function changePage(next: number) {
  page.value = next
  void load()
}

onMounted(async () => {
  if (typeof route.query.project_id === 'string') projectFilter.value = route.query.project_id
  await load()
  await openFromQuery()
  openCreateFromQuery()
})

function openCreateFromQuery() {
  if (route.name !== 'knowledge') return
  if (route.query.new !== '1') return
  openCreate()
  const query = { ...route.query }
  delete query.new
  void router.replace({ path: route.path, query })
}

async function openFromQuery() {
  if (route.name !== 'knowledge') return
  const id = typeof route.query.open === 'string' ? route.query.open : ''
  if (!id) return
  const shouldEdit = route.query.edit === '1'
  await openNodeById(id)
  if (shouldEdit && selected.value) openEdit(selected.value)
  const query = { ...route.query }
  delete query.open
  delete query.edit
  void router.replace({ path: route.path, query })
}

watch(
  () => route.query.open,
  async (id) => {
    if (route.name !== 'knowledge') return
    if (typeof id === 'string' && id) await openFromQuery()
  },
)

watch(
  () => route.query.new,
  () => {
    if (route.name !== 'knowledge') return
    openCreateFromQuery()
  },
)

// ---------------------------------------------------------------------------
// Editor
// ---------------------------------------------------------------------------
const editorOpen = ref(false)
const editing = ref<KnowledgeNode | null>(null)
const saving = ref(false)
const formError = ref('')
const form = reactive({ project_id: '', title: '', content: '', category: 'fact', status: 'active', confidence: '', tags: '' })
// When the editor is opened from the detail dialog, remember where to return
// so the two dialogs are never shown at the same time.
const editorReturn = ref<{ id: string; tab: string } | null>(null)

function openCreate(projectId = '') {
  editing.value = null
  form.project_id = projectId || projectFilter.value || projects.value[0]?.id || ''
  form.title = ''
  form.content = ''
  form.category = 'fact'
  form.status = 'active'
  form.confidence = ''
  form.tags = ''
  formError.value = ''
  editorOpen.value = true
}

function openEdit(node: KnowledgeNode) {
  editing.value = node
  form.project_id = node.project_id || ''
  form.title = node.title
  form.content = node.content
  form.category = node.category
  form.status = node.status
  form.confidence = node.confidence === null ? '' : String(node.confidence)
  form.tags = (node.tags || []).join(', ')
  formError.value = ''
  // Editing from the detail dialog replaces it instead of stacking a second
  // modal on top. Cancel/save returns to the same tab it was opened from.
  if (detailOpen.value) {
    editorReturn.value = { id: node.id, tab: detailTab.value }
    detailOpen.value = false
  } else {
    editorReturn.value = null
  }
  editorOpen.value = true
}

async function reopenDetailAfterEditor(updated?: KnowledgeNode | null) {
  const target = editorReturn.value
  editorReturn.value = null
  if (!target) return
  const node =
    updated?.id === target.id
      ? updated
      : selected.value?.id === target.id
        ? selected.value
        : nodes.value.find((n) => n.id === target.id)
  if (node) {
    await openDetail(node, target.tab)
  } else {
    await openNodeById(target.id, target.tab)
  }
}

async function closeEditor() {
  editorOpen.value = false
  await reopenDetailAfterEditor()
}

const editorDialogOpen = computed({
  get: () => editorOpen.value,
  set: (open: boolean) => {
    if (open) editorOpen.value = true
    else void closeEditor()
  },
})

async function save() {
  if (!form.project_id) {
    formError.value = t('请选择所属项目')
    return
  }
  if (!form.title.trim() || !form.content.trim()) {
    formError.value = t('标题与内容不能为空')
    return
  }
  let confidence: number | null = null
  if (form.confidence !== '') {
    const n = Number(form.confidence)
    if (Number.isNaN(n) || n < 0 || n > 1) {
      formError.value = t('置信度应为 0 到 1 之间的数字')
      return
    }
    confidence = n
  }
  saving.value = true
  formError.value = ''
  try {
    const payload = {
      project_id: form.project_id, title: form.title.trim(), content: form.content,
      category: form.category, status: form.status, confidence, tags: parseListInput(form.tags),
    }
    let updated: KnowledgeNode | null = null
    if (editing.value) {
      updated = await knowledgeService.update(editing.value.id, payload)
      toast.success(t('知识已更新'), t('版本 v{0}', updated.version))
    } else {
      await knowledgeService.create(payload)
      toast.success(t('知识已创建'))
    }
    editorOpen.value = false
    await load(false)
    await reopenDetailAfterEditor(updated)
  } catch (err) {
    formError.value = apiErrorMessage(err)
  } finally {
    saving.value = false
  }
}

// ---------------------------------------------------------------------------
// Detail drawer/dialog
// ---------------------------------------------------------------------------
const detailOpen = ref(false)
const selected = ref<KnowledgeNode | null>(null)
const detailTab = ref('details')
const versions = ref<KnowledgeVersion[]>([])
const relations = ref<KnowledgeRelation[]>([])
const candidates = ref<KnowledgeNode[]>([])
const detailLoading = ref(false)
const relationForm = reactive({ to_knowledge_id: '', relation_type: 'related_to' })
const relationSaving = ref(false)
const sourceConversation = ref<Conversation | null>(null)

const detailTabs = computed(() => [
  { key: 'details', label: t('详情') },
  { key: 'relations', label: t('关联'), count: relations.value.length },
  { key: 'versions', label: t('版本历史'), count: versions.value.length },
])

const candidateOptions = computed(() =>
  candidates.value.filter((k) => k.id !== selected.value?.id && k.project_id === selected.value?.project_id).map((k) => ({ value: k.id, label: k.title })),
)

async function openNodeById(id: string, tab = 'details') {
  try {
    const node = await knowledgeService.get(id)
    await openDetail(node, tab)
  } catch (err) {
    toast.error(t('无法打开知识节点'), apiErrorMessage(err))
  }
}

async function openDetail(node: KnowledgeNode, tab = 'details') {
  selected.value = node
  detailTab.value = tab
  detailOpen.value = true
  await loadDetailExtras(node)
  app.layout.inspectorVisible = true
  app.persistLayout()
  setInspector(node)
}

async function loadDetailExtras(node: KnowledgeNode) {
  detailLoading.value = true
  try {
    const [vers, rels, cands, convs] = await Promise.all([
      knowledgeService.versions(node.id),
      knowledgeService.relations(node.id),
      node.project_id ? knowledgeService.list({ project_id: node.project_id, limit: 200 }) : Promise.resolve({ items: [], total: 0 }),
      node.source_conversation_id ? conversationService.get(node.source_conversation_id).catch(() => null) : Promise.resolve(null),
    ])
    versions.value = vers
    relations.value = rels
    candidates.value = cands.items
    sourceConversation.value = convs
    relationForm.to_knowledge_id = candidateOptions.value[0]?.value || ''
  } catch (err) {
    toast.error(t('加载知识详情失败'), apiErrorMessage(err))
  } finally {
    detailLoading.value = false
  }
}

function setInspector(node: KnowledgeNode) {
  app.setInspector({
    kind: 'Knowledge',
    title: node.title,
    subtitle: t('{0} · {1} · v{2}', KNOWLEDGE_CATEGORIES[node.category] || node.category, KNOWLEDGE_STATUSES[node.status] || node.status, node.version),
    properties: [
      { label: t('ID'), value: node.id, mono: true },
      { label: t('Project'), value: node.project_name || node.project_id || '—' },
      { label: t('Category'), value: node.category },
      { label: t('Status'), value: node.status },
      { label: t('Confidence'), value: node.confidence === null ? '—' : node.confidence },
      { label: t('Version'), value: node.version },
      { label: t('Source conversation'), value: node.source_conversation_id || '—', mono: true },
      { label: t('Source messages'), value: (node.source_message_ids || []).join(', ') || '—', mono: true },
      { label: t('Updated'), value: formatDateTime(node.updated_at) },
    ],
    raw: node,
    rawLabel: t('Knowledge Node JSON'),
  })
}

const detailProperties = computed(() => {
  const node = selected.value
  if (!node) return []
  return [
    { label: t('项目'), value: node.project_name || projects.value.find((p) => p.id === node.project_id)?.name || node.project_id || '—' },
    { label: t('分类'), value: KNOWLEDGE_CATEGORIES[node.category] || node.category },
    { label: t('状态'), value: KNOWLEDGE_STATUSES[node.status] || node.status, tone: node.status === 'active' ? 'success' : node.status === 'conflict' ? 'danger' : 'muted' },
    { label: t('版本'), value: `v${node.version}` },
    { label: t('置信度'), value: node.confidence === null ? '—' : node.confidence },
    { label: t('来源对话'), value: node.source_conversation_id || '—', mono: true },
    { label: t('来源消息'), value: (node.source_message_ids || []).join(', ') || '—', mono: true },
    { label: t('创建时间'), value: formatDateTime(node.created_at) },
    { label: t('更新时间'), value: formatDateTime(node.updated_at) },
  ] as any[]
})

async function addRelation() {
  if (!selected.value || !relationForm.to_knowledge_id) {
    toast.error(t('请选择要关联的知识'))
    return
  }
  relationSaving.value = true
  try {
    await knowledgeService.createRelation(selected.value.id, { ...relationForm })
    relations.value = await knowledgeService.relations(selected.value.id)
    toast.success(t('知识关联已创建'))
  } catch (err) {
    toast.error(t('创建关联失败'), apiErrorMessage(err))
  } finally {
    relationSaving.value = false
  }
}

async function removeRelation(rel: KnowledgeRelation) {
  try {
    await knowledgeService.removeRelation(rel.id)
    if (selected.value) relations.value = await knowledgeService.relations(selected.value.id)
    toast.success(t('关联已移除'))
  } catch (err) {
    toast.error(t('移除关联失败'), apiErrorMessage(err))
  }
}

// ---------------------------------------------------------------------------
// Delete
// ---------------------------------------------------------------------------
const deleteTarget = ref<KnowledgeNode | null>(null)
const deleting = ref(false)

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await knowledgeService.remove(deleteTarget.value.id)
    if (selected.value?.id === deleteTarget.value.id) {
      detailOpen.value = false
      selected.value = null
    }
    toast.success(t('知识已删除'), deleteTarget.value.title)
    deleteTarget.value = null
    await load(false)
  } catch (err) {
    toast.error(t('删除知识失败'), apiErrorMessage(err))
  } finally {
    deleting.value = false
  }
}

function relationTargetTitle(rel: KnowledgeRelation): string {
  const otherId = rel.from_knowledge_id === selected.value?.id ? rel.to_knowledge_id : rel.from_knowledge_id
  return rel.to_title || candidates.value.find((k) => k.id === otherId)?.title || otherId
}

function relationDirection(rel: KnowledgeRelation): string {
  return rel.from_knowledge_id === selected.value?.id ? '→' : '←'
}

function versionNode(v: KnowledgeVersion): KnowledgeNode | null {
  try {
    return typeof v.snapshot === 'string' ? JSON.parse(v.snapshot) : (v.snapshot as KnowledgeNode)
  } catch {
    return null
  }
}

function applyProjectFilter(value: string) {
  projectFilter.value = value
  reloadFirstPage()
}

watch(timeOrder, () => reloadFirstPage())

useLiveRefresh(() => load(false), {
  enabled: () => !loading.value && !editorOpen.value && !detailOpen.value && !saving.value && !relationSaving.value,
})
</script>

<template>
  <div class="page page--fit">
    <PageHeader
      :title='t("知识")'
      :subtitle='t("知识必须归属于项目并保留来源。被否决的历史方案不会被 Context Builder 当作当前有效方案；每次修改都会产生新版本快照。")'
    >
      <template #actions>
        <BaseButton icon="refresh" :loading="loading" @click="load()">{{ t("刷新") }}</BaseButton>
        <TimeOrderToggle />
        <BaseButton variant="primary" icon="plus" @click="openCreate()">{{ t("新建知识") }}</BaseButton>
      </template>
    </PageHeader>

    <ErrorBanner v-if="error" :message="error" @retry="load()" />

    <div class="filter-bar panel">
      <div style="width: min(280px, 100%)">
        <BaseInput v-model="search" icon="search" :placeholder='t("搜索知识标题与内容…")' @update:model-value="onSearchInput" />
      </div>
      <BaseSelect :model-value="projectFilter" :options="projectOptions" style="width: 180px" @update:model-value="applyProjectFilter" />
        <BaseSelect v-model="categoryFilter" :options="categoryOptions" style="width: 150px" @update:model-value="reloadFirstPage" />
        <BaseSelect v-model="statusFilter" :options="statusOptions" style="width: 140px" @update:model-value="reloadFirstPage" />
        <div class="grow" />
        <span class="muted" style="font-size: 11.5px">{{ t("共") }} {{ total }} {{ t("条 · 当前第") }} {{ page }} {{ t("页") }}</span>
    </div>

    <div v-if="loading && !nodes.length" class="panel" style="padding: 26px">
      <div class="loading-line"><span class="spinner" /> {{ t("正在加载知识…") }}</div>
    </div>

    <EmptyState
      v-else-if="!nodes.length"
      icon="book"
      :title='t("还没有知识节点")'
      :description='t("把项目事实、架构、数据库、API、决策与已解决问题保存下来。AI 通过 REST/MCP 查询这些知识时，会同时看到分类、状态、版本与来源。")'
    >
      <BaseButton variant="primary" icon="plus" @click="openCreate()">{{ t("创建第一条知识") }}</BaseButton>
    </EmptyState>

    <div v-else class="fit-region">
      <div class="fit-list knowledge-list">
        <div class="fit-list__body knowledge-scroll">
          <div class="knowledge-grid">
      <article v-for="node in orderedNodes" :key="node.id" class="knowledge-card panel">
        <div class="row-between">
          <div class="row wrap gap-4">
            <BaseBadge tone="purple">{{ KNOWLEDGE_CATEGORIES[node.category] || node.category }}</BaseBadge>
            <BaseBadge :tone="(KNOWLEDGE_STATUS_TONE[node.status] as any) || 'muted'" dot>{{ KNOWLEDGE_STATUSES[node.status] || node.status }}</BaseBadge>
            <span class="chip chip--muted">{{ t("v") }}{{ node.version }}</span>
          </div>
          <div class="row gap-2" @click.stop>
            <button type="button" class="mini-btn" :title='t("编辑知识")' @click="openEdit(node)"><Icon name="edit" :size="14" /></button>
            <button type="button" class="mini-btn mini-btn--danger" :title='t("删除知识")' @click="deleteTarget = node"><Icon name="trash" :size="14" /></button>
          </div>
        </div>
        <button type="button" class="knowledge-card__title" @click="openDetail(node)">{{ node.title }}</button>
        <p class="knowledge-card__content">{{ node.content }}</p>
        <div class="knowledge-card__meta">
          <span class="row gap-4"><Icon name="folder" :size="11" />{{ node.project_name || t('未关联项目') }}</span>
          <span v-if="node.confidence !== null" class="row gap-4"><Icon name="shield" :size="11" /> {{ t("置信度") }} {{ node.confidence }}</span>
          <span v-if="node.source_conversation_id" class="row gap-4"><Icon name="message" :size="11" /> {{ t("有对话来源") }}</span>
        </div>
        <div v-if="(node.tags || []).length" class="row wrap gap-4 mt-8">
          <span v-for="tag in node.tags" :key="tag" class="chip">#{{ tag }}</span>
        </div>
        <div class="knowledge-card__foot">
          <span>{{ t("更新于") }} {{ relativeTime(node.updated_at) }}</span>
          <button type="button" class="link-btn" @click="openDetail(node)">{{ t("查看详情") }} <Icon name="chevron-right" :size="12" /></button>
        </div>
      </article>
          </div>
        </div>
      </div>
      <BasePagination :page="page" :total="total" :page-size="pageSize" @update:page="changePage" />
    </div>

    <!-- Editor -->
    <BaseDialog v-model="editorDialogOpen" :title="editing ? t('编辑知识') : t('新建知识节点')" :subtitle='t("保存知识会保留历史版本；状态、来源与分类决定它是否进入上下文")' size="lg">
      <div class="form-grid">
        <div class="field span-2">
          <label class="field-label">{{ t("标题") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="form.title" :placeholder='t("简洁、可检索的知识标题")' data-autofocus />
        </div>
        <div class="field">
          <label class="field-label">{{ t("所属项目") }} <span class="danger-text">*</span></label>
          <BaseSelect v-model="form.project_id" :options="formProjectOptions" :disabled="!!editing" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("分类") }}</label>
          <BaseSelect v-model="form.category" :options="formCategoryOptions" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("状态") }}</label>
          <BaseSelect v-model="form.status" :options="formStatusOptions" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("置信度（0–1）") }}</label>
          <BaseInput v-model="form.confidence" type="number" min="0" max="1" step="0.05" :placeholder='t("可留空")' />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("标签") }}</label>
          <BaseInput v-model="form.tags" :placeholder='t("逗号分隔")' />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("内容") }} <span class="danger-text">*</span></label>
          <BaseTextarea v-model="form.content" :rows="11" :placeholder='t("事实、约束、决策、代码片段、解决方案… 支持 Markdown 展示")' />
        </div>
      </div>
      <div v-if="formError" class="callout callout--danger mt-12"><Icon name="alert" :size="14" /><span>{{ formError }}</span></div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="saving" @click="closeEditor">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="saving" icon="save" @click="save">{{ editing ? t('保存并生成新版本') : t('创建知识') }}</BaseButton>
      </template>
    </BaseDialog>

    <!-- Detail -->
    <BaseDialog
      v-model="detailOpen"
      :title="selected?.title || t('知识详情')"
      :subtitle="selected ? `${selected.project_name || t('未关联项目')} · v${selected.version} · ${formatDateTime(selected.updated_at)}` : ''"
      size="xl"
    >
      <template v-if="selected">
        <BaseTabs v-model="detailTab" :tabs="detailTabs" compact />
        <div class="detail-body scroll-y">
          <div v-if="detailLoading" class="loading-line"><span class="spinner" /> {{ t("加载版本与关联…") }}</div>
          <template v-else>
            <div v-if="detailTab === 'details'" class="detail-two-col">
              <section>
                <div class="row wrap gap-6 mb-12">
                  <BaseBadge tone="purple">{{ KNOWLEDGE_CATEGORIES[selected.category] || selected.category }}</BaseBadge>
                  <BaseBadge :tone="(KNOWLEDGE_STATUS_TONE[selected.status] as any) || 'muted'" dot>{{ KNOWLEDGE_STATUSES[selected.status] || selected.status }}</BaseBadge>
                  <span class="chip chip--muted">{{ t("v") }}{{ selected.version }}</span>
                  <span v-for="tag in selected.tags" :key="tag" class="chip">#{{ tag }}</span>
                </div>
                <article class="knowledge-content panel">
                  <MarkdownView :source="selected.content" />
                </article>
                <div v-if="sourceConversation" class="source-conversation panel mt-12">
                  <div class="row-between">
                    <div class="row gap-8 min0">
                      <Icon name="message" :size="14" />
                      <div class="min0">
                        <div class="eyebrow">{{ t("来源对话") }}</div>
                        <button type="button" class="source-link" @click="router.push(`/conversations/${sourceConversation.id}`)">{{ sourceConversation.title }}</button>
                      </div>
                    </div>
                    <button type="button" class="link-btn" @click="router.push(`/conversations/${sourceConversation.id}`)">{{ t("打开") }} <Icon name="external" :size="12" /></button>
                  </div>
                  <div v-if="(selected.source_message_ids || []).length" class="row wrap gap-4 mt-8">
                    <span v-for="mid in selected.source_message_ids" :key="mid" class="chip chip--mono">{{ mid }}</span>
                  </div>
                </div>
              </section>
              <aside>
                <section class="panel">
                  <div class="panel-header"><span class="panel-title">{{ t("Properties") }}</span></div>
                  <div class="panel-body">
                    <KeyValueViewer :items="detailProperties" :columns="1" />
                  </div>
                </section>
                <section v-if="selected.metadata && Object.keys(selected.metadata).length" class="panel mt-12">
                  <div class="panel-header"><span class="panel-title">{{ t("Metadata") }}</span></div>
                  <div class="panel-body"><JsonViewer :value="selected.metadata" :default-depth="1" max-height="200px" /></div>
                </section>
              </aside>
            </div>

            <div v-else-if="detailTab === 'relations'" class="relation-pane">
              <div class="callout callout--info mb-12">
                <Icon name="info" :size="14" />
                <span>{{ t("知识关联限定在同一项目内，防止跨项目数据泄露。常见关系：依赖、替代、冲突、派生。") }}</span>
              </div>
              <div v-if="relations.length" class="relation-list">
                <div v-for="rel in relations" :key="rel.id" class="relation-row panel">
                  <div class="row grow min0">
                    <span class="relation-dir">{{ relationDirection(rel) }}</span>
                    <span class="chip chip--purple">{{ rel.relation_type }}</span>
                    <div class="min0">
                      <div class="relation-title">{{ relationTargetTitle(rel) }}</div>
                      <div class="relation-id mono">{{ rel.from_knowledge_id }} → {{ rel.to_knowledge_id }}</div>
                    </div>
                  </div>
                  <div class="row gap-4">
                    <button type="button" class="mini-btn" :title='t("打开关联知识")' @click="openNodeById(rel.from_knowledge_id === selected.id ? rel.to_knowledge_id : rel.from_knowledge_id)">
                      <Icon name="panel-right" :size="14" />
                    </button>
                    <button type="button" class="mini-btn mini-btn--danger" :title='t("移除关联")' @click="removeRelation(rel)"><Icon name="x" :size="14" /></button>
                  </div>
                </div>
              </div>
              <EmptyState v-else icon="link" :title='t("还没有知识关联")' :description='t("把它与项目内其他相关知识连接起来，帮助后续 AI 理解方案之间的关系。")' compact />
              <div class="relation-add panel">
                <div class="eyebrow mb-8">{{ t("添加关联") }}</div>
                <div class="relation-add__row">
                  <div style="flex: 1; min-width: 190px">
                    <BaseSelect v-model="relationForm.to_knowledge_id" :options="candidateOptions" :placeholder='t("选择同项目的目标知识")' />
                  </div>
                  <div style="flex: 1; min-width: 160px">
                    <BaseSelect v-model="relationForm.relation_type" :options="relationTypeOptions" />
                  </div>
                  <BaseButton variant="primary" icon="plus" :loading="relationSaving" :disabled="!candidateOptions.length" @click="addRelation">{{ t("添加") }}</BaseButton>
                </div>
                <div v-if="!candidateOptions.length" class="field-hint mt-8">{{ t("当前项目中没有其他可关联的知识节点。") }}</div>
              </div>
            </div>

            <div v-else class="version-pane">
              <div v-if="!versions.length" class="panel"><EmptyState icon="clock" :title='t("没有版本记录")' compact /></div>
              <div v-else class="version-list">
                <details v-for="v in versions" :key="v.id" class="version-row panel" :open="v.version === selected.version">
                  <summary class="version-row__head">
                    <span class="chip chip--accent">{{ t("v") }}{{ v.version }}</span>
                    <span class="version-row__title">{{ versionNode(v)?.title || t('（快照）') }}</span>
                    <span v-if="v.version === selected.version" class="chip chip--accent">{{ t("当前") }}</span>
                    <span class="grow" />
                    <span class="dim" style="font-size: 10.5px">{{ formatDateTime(v.created_at, { seconds: true }) }}</span>
                  </summary>
                  <div class="version-row__body">
                    <div class="row wrap gap-4 mb-8">
                      <BaseBadge tone="purple">{{ KNOWLEDGE_CATEGORIES[versionNode(v)?.category || ''] || versionNode(v)?.category || '—' }}</BaseBadge>
                      <BaseBadge :tone="(KNOWLEDGE_STATUS_TONE[versionNode(v)?.status || ''] as any) || 'muted'">{{ KNOWLEDGE_STATUSES[versionNode(v)?.status || ''] || versionNode(v)?.status || '—' }}</BaseBadge>
                      <span class="dim" style="font-size: 10.5px">{{ formatNumber((versionNode(v)?.content || '').length) }} {{ t("字符") }}</span>
                    </div>
                    <JsonViewer :value="v.snapshot" :default-depth="1" max-height="300px" />
                  </div>
                </details>
              </div>
            </div>
          </template>
        </div>
      </template>
      <template #footer>
        <BaseButton variant="ghost" @click="detailOpen = false">{{ t("关闭") }}</BaseButton>
        <BaseButton v-if="selected" icon="edit" @click="openEdit(selected)">{{ t("编辑知识") }}</BaseButton>
        <BaseButton v-if="selected" variant="primary" icon="layers" @click="router.push({ path: '/context', query: { project_id: selected.project_id || '' } })">{{ t("用于上下文") }}</BaseButton>
      </template>
    </BaseDialog>

    <ConfirmDialog
      :model-value="!!deleteTarget"
      :title='t("删除知识节点")'
      :message="t('确定删除「{0}」吗？', deleteTarget?.title || '')"
      :detail='t("知识会被软删除，历史版本与关联记录保留；后续上下文组装不再引用它。")'
      :confirm-label='t("删除知识")'
      danger
      :loading="deleting"
      @update:model-value="!$event && (deleteTarget = null)"
      @confirm="confirmDelete"
    />
  </div>
</template>

<style scoped lang="scss">
.filter-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding: 9px 10px;
  margin-bottom: 13px;
}

.knowledge-grid {
  display: grid;
  grid-template-columns: 1fr;
  gap: 12px;
  padding: 2px 2px 12px;
}

.knowledge-card {
  padding: 13px;
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.knowledge-card__title {
  display: block;
  text-align: left;
  color: var(--text-1);
  font-size: 14px;
  font-weight: 650;
  line-height: 1.45;
  margin-top: 10px;
  padding: 0;
}

.knowledge-card__title:hover {
  color: var(--accent-strong);
}

.knowledge-card__content {
  margin-top: 6px;
  color: var(--text-2);
  font-size: 12px;
  line-height: 1.65;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  display: -webkit-box;
  -webkit-line-clamp: 5;
  -webkit-box-orient: vertical;
  overflow: hidden;
  flex: 1;
}

.knowledge-card__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 5px 12px;
  color: var(--text-3);
  font-size: 10.5px;
  margin-top: 11px;
}

.knowledge-card__meta .row {
  font-size: 10.5px;
  color: var(--text-3);
}

.knowledge-card__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: var(--text-4);
  font-size: 10.5px;
  margin-top: 11px;
  padding-top: 9px;
  border-top: 1px solid var(--border-subtle);
}

.link-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--text-3);
  font-size: 11px;
  padding: 3px 4px;
  border-radius: 4px;
}

.link-btn:hover {
  color: var(--text-1);
  background: var(--surface-2);
}

.mini-btn {
  width: 25px;
  height: 25px;
  display: grid;
  place-items: center;
  border-radius: 4px;
  color: var(--text-3);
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

.detail-body {
  max-height: min(64vh, 620px);
  margin-top: 10px;
  padding-right: 2px;
}

.detail-two-col {
  display: grid;
  grid-template-columns: minmax(0, 1.6fr) minmax(250px, 0.8fr);
  gap: 14px;
  align-items: start;
}

.knowledge-content {
  padding: 14px;
}

.source-conversation {
  padding: 11px;
}

.source-link {
  display: block;
  text-align: left;
  color: var(--text-1);
  font-size: 12.5px;
  font-weight: 600;
  margin-top: 2px;
}

.source-link:hover {
  color: var(--accent-strong);
}

.relation-pane,
.version-pane {
  padding-bottom: 2px;
}

.relation-list,
.version-list {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.relation-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 10px;
  flex-wrap: wrap;
}

.relation-dir {
  width: 24px;
  height: 24px;
  display: grid;
  place-items: center;
  border-radius: 5px;
  background: var(--purple-soft);
  border: 1px solid var(--purple-border);
  color: var(--purple);
  font-family: var(--font-mono);
  flex-shrink: 0;
}

.relation-title {
  font-size: 12.5px;
  font-weight: 550;
  color: var(--text-1);
}

.relation-id {
  color: var(--text-4);
  font-size: 9.5px;
  margin-top: 2px;
  overflow-wrap: anywhere;
}

.relation-add {
  margin-top: 12px;
  padding: 12px;
}

.relation-add__row {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  align-items: center;
}

.version-row__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
  padding: 9px 10px;
  cursor: pointer;
}

.version-row__title {
  font-size: 12.5px;
  font-weight: 550;
  color: var(--text-1);
}

.version-row__body {
  padding: 0 10px 10px;
  border-top: 1px solid var(--border-subtle);
  padding-top: 10px;
}

@media (max-width: 1100px) {
  .detail-two-col {
    grid-template-columns: 1fr;
  }
}
</style>
