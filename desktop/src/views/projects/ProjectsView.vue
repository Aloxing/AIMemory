<script setup lang="ts">
import { t } from '@/i18n'

import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import TimeOrderToggle from '@/components/common/TimeOrderToggle.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import { useTimeOrder } from '@/composables/useTimeOrder'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseInput from '@/components/base/BaseInput.vue'
import BaseSelect from '@/components/base/BaseSelect.vue'
import BaseTextarea from '@/components/base/BaseTextarea.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseDialog from '@/components/base/BaseDialog.vue'
import BaseCheckbox from '@/components/base/BaseCheckbox.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import { useProjectStore } from '@/stores/projects'
import { useToastStore } from '@/stores/toast'
import { projectService } from '@/services/project.service'
import { apiErrorMessage } from '@/services/http'
import type { Project } from '@/types/project'
import { parseListInput, relativeTime } from '@/utils/format'
import { PROJECT_STATUS_LABELS, PROJECT_STATUS_TONE } from '@/utils/labels'

const route = useRoute()
const router = useRouter()
const store = useProjectStore()
const toast = useToastStore()

const search = ref('')
const statusFilter = ref('')
const dialogOpen = ref(false)
const editing = ref<Project | null>(null)
const saving = ref(false)
const formError = ref('')
const deleteTarget = ref<Project | null>(null)
const deleting = ref(false)
const form = reactive({
  name: '',
  description: '',
  status: 'active',
  tech_stack: '',
  tags: '',
})

const statusOptions = [
  { value: 'active', label: t('进行中') },
  { value: 'paused', label: t('已暂停') },
  { value: 'completed', label: t('已完成') },
  { value: 'archived', label: t('已归档') },
]

const filtered = computed(() => {
  const q = search.value.trim().toLowerCase()
  return store.items.filter((p) => {
    if (statusFilter.value && p.status !== statusFilter.value) return false
    if (!q) return true
    return `${p.name} ${p.description} ${(p.tech_stack || []).join(' ')} ${(p.tags || []).join(' ')}`.toLowerCase().includes(q)
  })
})
const orderedProjects = useTimeOrder(filtered, (project) => project.updated_at)

const activeCount = computed(() => store.items.filter((p) => p.status === 'active').length)
const totalConversations = computed(() => store.items.reduce((sum, p) => sum + (p.conversation_count ?? 0), 0))

onMounted(async () => {
  await store.fetch(true)
  if (route.query.new === '1') {
    openCreate()
    void router.replace({ path: '/projects' })
  }
})

watch(
  () => route.query.new,
  (val) => {
    if (route.name !== 'projects') return
    if (val === '1') {
      openCreate()
      void router.replace({ path: '/projects' })
    }
  },
)

function openCreate() {
  editing.value = null
  form.name = ''
  form.description = ''
  form.status = 'active'
  form.tech_stack = ''
  form.tags = ''
  formError.value = ''
  dialogOpen.value = true
}

function openEdit(p: Project) {
  editing.value = p
  form.name = p.name
  form.description = p.description
  form.status = p.status
  form.tech_stack = (p.tech_stack || []).join(', ')
  form.tags = (p.tags || []).join(', ')
  formError.value = ''
  dialogOpen.value = true
}

async function save() {
  if (!form.name.trim()) {
    formError.value = t('请填写项目名称')
    return
  }
  saving.value = true
  formError.value = ''
  const payload = {
    name: form.name.trim(),
    description: form.description.trim(),
    status: form.status,
    tech_stack: parseListInput(form.tech_stack),
    tags: parseListInput(form.tags),
  }
  try {
    if (editing.value) {
      const updated = await projectService.update(editing.value.id, payload)
      store.upsert(updated)
      toast.success(t('项目已更新'), updated.name)
      dialogOpen.value = false
    } else {
      const created = await projectService.create(payload)
      dialogOpen.value = false
      toast.success(t('项目已创建'), created.name)
      await router.push(`/projects/${created.id}`)
    }
  } catch (err) {
    formError.value = apiErrorMessage(err)
  } finally {
    saving.value = false
  }
}

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await projectService.remove(deleteTarget.value.id)
    toast.success(t('项目已删除'), deleteTarget.value.name)
    deleteTarget.value = null
    await store.reload()
  } catch (err) {
    toast.error(t('删除项目失败'), apiErrorMessage(err))
  } finally {
    deleting.value = false
  }
}

function goDetail(p: Project) {
  void router.push(`/projects/${p.id}`)
}

useLiveRefresh(() => store.reload(), { enabled: () => !dialogOpen.value && !saving.value && !deleting.value })
</script>

<template>
  <div class="page">
    <PageHeader
      :title='t("项目")'
      :subtitle='t("项目是知识管理的最高级组织单位。每个项目聚合对话、文档、知识、决策、任务与上下文快照。")'
    >
      <template #actions>
        <BaseButton icon="refresh" :loading="store.loading" @click="store.reload()">{{ t("刷新") }}</BaseButton>
        <TimeOrderToggle />
        <BaseButton variant="primary" icon="plus" @click="openCreate">{{ t("新建项目") }}</BaseButton>
      </template>
    </PageHeader>

    <div class="summary-strip">
      <div class="summary-item">
        <span class="summary-item__value">{{ store.items.length }}</span>
        <span class="summary-item__label">{{ t("项目总数") }}</span>
      </div>
      <div class="summary-item">
        <span class="summary-item__value">{{ activeCount }}</span>
        <span class="summary-item__label">{{ t("进行中") }}</span>
      </div>
      <div class="summary-item">
        <span class="summary-item__value">{{ totalConversations }}</span>
        <span class="summary-item__label">{{ t("关联对话") }}</span>
      </div>
    </div>

    <ErrorBanner v-if="store.error" :message="store.error" @retry="store.reload()" />

    <div class="filter-bar">
      <div style="width: min(300px, 100%)">
        <BaseInput v-model="search" icon="search" :placeholder='t("搜索名称、描述、技术栈或标签…")' />
      </div>
      <BaseSelect
        v-model="statusFilter"
        style="width: 150px"
        :options="[{ value: '', label: t('全部状态') }, ...statusOptions]"
      />
      <div class="grow" />
      <span class="muted" style="font-size: 11.5px">{{ t("显示") }} {{ filtered.length }} / {{ store.items.length }}</span>
    </div>

    <div v-if="store.loading && !store.items.length" class="panel loading-panel">
      <div class="loading-line"><span class="spinner" /> {{ t("正在加载项目…") }}</div>
    </div>

    <EmptyState
      v-else-if="!store.items.length"
      icon="folder"
      :title='t("还没有项目")'
      :description='t("创建项目后，可以让不同 AI 共享它的目标、架构、数据库设计、决策与历史上下文。")'
    >
      <BaseButton variant="primary" icon="plus" @click="openCreate">{{ t("创建第一个项目") }}</BaseButton>
    </EmptyState>

    <EmptyState
      v-else-if="!filtered.length"
      icon="search"
      :title='t("没有匹配的项目")'
      :description='t("调整搜索关键词或状态筛选。")'
    >
      <BaseButton icon="x" @click="search = ''; statusFilter = ''">{{ t("清除筛选") }}</BaseButton>
    </EmptyState>

    <div v-else class="project-list">
      <article
        v-for="p in orderedProjects"
        :key="p.id"
        class="project-card panel"
        tabindex="0"
        role="button"
        @click="goDetail(p)"
        @keydown.enter="goDetail(p)"
      >
        <div class="project-card__icon"><Icon name="folder" :size="17" /></div>
        <div class="project-card__main">
          <div class="project-card__title-row">
            <h2 class="project-card__name">{{ p.name }}</h2>
            <BaseBadge :tone="(PROJECT_STATUS_TONE[p.status] as any) || 'muted'" dot>
              {{ PROJECT_STATUS_LABELS[p.status] || p.status }}
            </BaseBadge>
            <span class="project-card__id mono">{{ p.id.slice(0, 12) }}…</span>
          </div>
          <div class="project-card__subline">
            <p class="project-card__desc" :title="p.description || undefined">
              {{ p.description || t('暂无描述。进入项目后可补充背景、目标与约束。') }}
            </p>
            <div v-if="(p.tech_stack || []).length" class="project-card__stack">
              <span v-for="tech in (p.tech_stack || []).slice(0, 3)" :key="tech" class="chip chip--mono">{{ tech }}</span>
              <span v-if="(p.tech_stack || []).length > 3" class="chip chip--muted">+{{ (p.tech_stack || []).length - 3 }}</span>
            </div>
          </div>
        </div>

        <div class="project-card__stats">
          <span class="project-card__stat">
            <Icon name="message" :size="13" />
            <span>{{ p.conversation_count ?? 0 }} {{ t("对话") }}</span>
          </span>
          <span class="project-card__stat">
            <Icon name="book" :size="13" />
            <span>{{ p.knowledge_count ?? 0 }} {{ t("知识") }}</span>
          </span>
        </div>
        <span class="project-card__time">{{ relativeTime(p.updated_at) }}</span>
        <div class="project-card__actions">
          <button type="button" class="mini-btn" :title='t("编辑项目")' @click.stop="openEdit(p)">
            <Icon name="edit" :size="14" />
          </button>
          <button type="button" class="mini-btn mini-btn--danger" :title='t("删除项目")' @click.stop="deleteTarget = p">
            <Icon name="trash" :size="14" />
          </button>
        </div>
        <Icon name="chevron-right" :size="14" class="project-card__chevron" />
      </article>
    </div>

    <BaseDialog
      v-model="dialogOpen"
      :title="editing ? t('编辑项目') : t('新建项目')"
      :subtitle="editing ? t('修改项目名称、状态与元数据') : t('项目是知识、对话与上下文的归属单位')"
      size="md"
    >
      <div class="form-grid">
        <div class="field span-2">
          <label class="field-label">{{ t("项目名称") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="form.name" :placeholder='t("例如：游戏服务器")' :invalid="!!formError && !form.name.trim()" data-autofocus />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("描述") }}</label>
          <BaseTextarea v-model="form.description" :rows="3" :placeholder='t("项目目标、背景与范围…")' />
        </div>
        <div class="field">
          <label class="field-label">{{ t("状态") }}</label>
          <BaseSelect v-model="form.status" :options="statusOptions" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("技术栈") }}</label>
          <BaseInput v-model="form.tech_stack" :placeholder='t("Go, MySQL, Redis（逗号分隔）")' />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("标签") }}</label>
          <BaseInput v-model="form.tags" :placeholder='t("game-server, backend（逗号分隔）")' />
        </div>
      </div>
      <div v-if="formError" class="field-error mt-12">{{ formError }}</div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="saving" @click="dialogOpen = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="saving" icon="save" @click="save">
          {{ editing ? t('保存修改') : t('创建项目') }}
        </BaseButton>
      </template>
    </BaseDialog>

    <ConfirmDialog
      :model-value="!!deleteTarget"
      :title='t("删除项目")'
      :message="t('确定要删除项目「{0}」吗？', deleteTarget?.name || '')"
      :detail='t("项目及其对话、知识、文档、任务、决策与快照会被软删除，数据库保留原始记录。此操作不会停止正在运行的本地服务。")'
      :confirm-label='t("删除项目")'
      danger
      :loading="deleting"
      @update:model-value="!$event && (deleteTarget = null)"
      @confirm="confirmDelete"
    />
  </div>
</template>

<style scoped lang="scss">
.summary-strip {
  display: flex;
  gap: 0;
  align-items: stretch;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: var(--surface-1);
  margin-bottom: 14px;
  overflow: hidden;
}

.summary-item {
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding: 10px 16px;
  border-right: 1px solid var(--border-subtle);
}

.summary-item:last-child {
  border-right: none;
}

.summary-item__value {
  font-size: 18px;
  font-weight: 650;
  letter-spacing: -0.02em;
  font-variant-numeric: tabular-nums;
}

.summary-item__label {
  color: var(--text-3);
  font-size: 11.5px;
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
  margin-bottom: 13px;
}

.loading-panel {
  padding: 30px;
}

.project-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.project-card {
  display: grid;
  grid-template-columns: 34px minmax(0, 1fr) auto 66px auto 14px;
  align-items: center;
  gap: 14px;
  padding: 11px 14px;
  cursor: pointer;
  transition: border-color 130ms ease, background 130ms ease;
  min-width: 0;
}

.project-card:hover {
  border-color: var(--border-strong);
  background: var(--surface-2);
}

.project-card__icon {
  width: 34px;
  height: 34px;
  border-radius: 8px;
  display: grid;
  place-items: center;
  color: var(--accent-strong);
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  flex-shrink: 0;
}

.project-card__main {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.project-card__title-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.project-card__name {
  font-size: 14px;
  font-weight: 650;
  line-height: 1.35;
  color: var(--text-1);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
  flex: 0 1 auto;
}

.project-card__id {
  color: var(--text-4);
  font-size: 10px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex-shrink: 0;
}

.project-card__actions {
  display: flex;
  gap: 2px;
  flex-shrink: 0;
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

.project-card__subline {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.project-card__desc {
  margin: 0;
  color: var(--text-2);
  font-size: 12px;
  line-height: 1.5;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
  flex: 1 1 auto;
}

.project-card__stack {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
  max-width: 320px;
  overflow: hidden;
}

.project-card__stack .chip {
  flex-shrink: 0;
  max-width: 100px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.project-card__stats {
  display: flex;
  align-items: center;
  gap: 12px;
  color: var(--text-2);
  font-size: 11.5px;
  flex-shrink: 0;
}

.project-card__stat {
  display: flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;
}

.project-card__time {
  color: var(--text-4);
  font-size: 10.5px;
  white-space: nowrap;
  text-align: right;
}

.project-card__chevron {
  color: var(--text-4);
}

@media (max-width: 1160px) {
  .project-card {
    grid-template-columns: 34px minmax(0, 1fr) auto auto 14px;
    gap: 10px;
  }

  .project-card__stack,
  .project-card__time {
    display: none;
  }
}

@media (max-width: 920px) {
  .project-card {
    grid-template-columns: 34px minmax(0, 1fr) auto 14px;
  }

  .project-card__stats {
    display: none;
  }
}
</style>
