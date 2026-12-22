<script setup lang="ts">
import { t } from '@/i18n'

import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import TimeOrderToggle from '@/components/common/TimeOrderToggle.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import { useTimeOrder } from '@/composables/useTimeOrder'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseInput from '@/components/base/BaseInput.vue'
import BaseTextarea from '@/components/base/BaseTextarea.vue'
import BaseSelect from '@/components/base/BaseSelect.vue'
import BaseSwitch from '@/components/base/BaseSwitch.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseTabs from '@/components/base/BaseTabs.vue'
import BaseDialog from '@/components/base/BaseDialog.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import ToolCallBlock from '@/components/conversation/ToolCallBlock.vue'
import { toolService } from '@/services/tool.service'
import { projectService } from '@/services/project.service'
import { apiErrorMessage } from '@/services/http'
import { useAppStore } from '@/stores/app'
import { useToastStore } from '@/stores/toast'
import type { ToolCall } from '@/types/canonical'
import type { ToolDefinition } from '@/types/tool'
import type { Project } from '@/types/project'
import { formatDateTime, parseJsonInput, prettyJson } from '@/utils/format'
import { TOOL_LIFECYCLE, } from '@/types/tool'
import { TOOL_STATUS_LABELS, TOOL_STATUS_TONE } from '@/utils/labels'

const route = useRoute()
const router = useRouter()
const app = useAppStore()
const toast = useToastStore()

const definitions = ref<ToolDefinition[]>([])
const calls = ref<ToolCall[]>([])
const projects = ref<Project[]>([])
const loading = ref(false)
const error = ref('')
const defSearch = ref('')
const callSearch = ref('')
const statusFilter = ref('')

const activeTab = computed({
  get: () => (route.query.tab === 'calls' ? 'calls' : 'definitions'),
  set: (value: string) => {
    void router.replace({ query: { ...route.query, tab: value } })
  },
})

const tabs = computed(() => [
  { key: 'definitions', label: t('工具定义'), count: definitions.value.length },
  { key: 'calls', label: t('Tool Calls'), count: calls.value.length },
])

const projectOptions = computed(() => [{ value: '', label: t('全局工具（所有项目可用）') }, ...projects.value.map((p) => ({ value: p.id, label: p.name }))])
const projectNameById = computed(() => new Map(projects.value.map((p) => [p.id, p.name])))

const filteredDefinitions = computed(() => {
  const q = defSearch.value.trim().toLowerCase()
  return definitions.value.filter((d) => !q || `${d.name} ${d.description} ${d.source}`.toLowerCase().includes(q))
})
const orderedDefinitions = useTimeOrder(filteredDefinitions, (definition) => definition.updated_at || definition.created_at)

const statusOptions = computed(() => [
  { value: '', label: t('全部状态') },
  ...TOOL_LIFECYCLE.map((s) => ({ value: s, label: TOOL_STATUS_LABELS[s] || s })),
])

const filteredCalls = computed(() => {
  const q = callSearch.value.trim().toLowerCase()
  return calls.value.filter((c) => {
    if (statusFilter.value && c.status !== statusFilter.value) return false
    if (!q) return true
    return `${c.call_id} ${c.tool_name} ${c.id} ${c.run_id || ''} ${c.conversation_id || ''}`.toLowerCase().includes(q)
  })
})

interface CallGroup {
  key: string
  label: string
  sub: string
  calls: ToolCall[]
  maxParallel: number
}

const callGroups = computed<CallGroup[]>(() => {
  const groups = new Map<string, ToolCall[]>()
  for (const call of filteredCalls.value) {
    const key = call.run_id ? `run:${call.run_id}` : call.message_id ? `msg:${call.message_id}` : call.conversation_id ? `conv:${call.conversation_id}` : 'unassigned'
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key)!.push(call)
  }
  const out: CallGroup[] = []
  for (const [key, list] of groups.entries()) {
    list.sort((a, b) => a.created_at.localeCompare(b.created_at))
    const byMessage = new Map<string, number>()
    for (const c of list) {
      const mk = c.message_id || c.call_id
      byMessage.set(mk, (byMessage.get(mk) || 0) + 1)
    }
    const maxParallel = Math.max(1, ...byMessage.values())
    let label = t('未关联 Run 的工具调用')
    let sub = ''
    if (key.startsWith('run:')) {
      label = t('Run {0}', key.slice(4))
      sub = list[0]?.conversation_id || ''
    } else if (key.startsWith('msg:')) {
      label = t('Message {0}', key.slice(4))
      sub = list[0]?.conversation_id || ''
    } else if (key.startsWith('conv:')) {
      label = t('Conversation {0}', key.slice(5))
      sub = key.slice(5)
    }
    out.push({ key, label, sub, calls: list, maxParallel })
  }
  return out
})
const orderedCallGroups = useTimeOrder(callGroups, (group) => group.calls[0]?.created_at)

const callsSummary = computed(() => ({
  success: calls.value.filter((c) => c.status === 'success').length,
  failed: calls.value.filter((c) => c.status === 'failed' || c.status === 'timeout').length,
  pending: calls.value.filter((c) => c.status === 'pending' || c.status === 'validated' || c.status === 'awaiting_approval' || c.status === 'running').length,
}))

async function load(showSpinner = true) {
  if (showSpinner) loading.value = true
  error.value = ''
  try {
    const [defs, list, projs] = await Promise.all([
      toolService.definitions(),
      toolService.calls(),
      projectService.list().catch(() => ({ items: [] as Project[], total: 0 })),
    ])
    definitions.value = defs
    calls.value = list
    projects.value = projs.items
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
}

onMounted(() => load())

function inspectDefinition(def: ToolDefinition) {
  app.layout.inspectorVisible = true
  app.persistLayout()
  app.setInspector({
    kind: 'Tool Definition',
    title: def.name,
    subtitle: def.source === 'builtin' ? t('API / MCP 内置工具') : (def.project_id ? t('项目：{0}', projectNameById.value.get(def.project_id) || def.project_id) : t('全局自定义工具')),
    properties: [
      { label: t('ID'), value: def.id, mono: true },
      { label: t('Source'), value: def.source || 'custom' },
      { label: t('Version'), value: def.version },
      { label: t('Enabled'), value: def.enabled ? t('是') : t('否'), tone: def.enabled ? 'success' : 'muted' },
      { label: t('Project'), value: def.project_id ? projectNameById.value.get(def.project_id) || def.project_id : t('全局') },
      { label: t('Updated'), value: formatDateTime(def.updated_at) },
    ],
    raw: def,
    rawLabel: t('Tool Definition JSON'),
  })
}

// ---------------------------------------------------------------------------
// Definition dialog
// ---------------------------------------------------------------------------
const defDialog = ref(false)
const editingDef = ref<ToolDefinition | null>(null)
const defSaving = ref(false)
const defError = ref('')
const defForm = reactive({ name: '', description: '', project_id: '', version: '1', enabled: true, schema: '{\n  "type": "object",\n  "properties": {}\n}' })

function openCreateDef() {
  editingDef.value = null
  defForm.name = ''
  defForm.description = ''
  defForm.project_id = ''
  defForm.version = '1'
  defForm.enabled = true
  defForm.schema = '{\n  "type": "object",\n  "properties": {}\n}'
  defError.value = ''
  defDialog.value = true
}

function openEditDef(def: ToolDefinition) {
  if (def.source === 'builtin') {
    toast.info(t('内置 MCP 工具定义不可修改'), t('它由核心服务提供，并在启动时自动校验。'))
    return
  }
  editingDef.value = def
  defForm.name = def.name
  defForm.description = def.description
  defForm.project_id = def.project_id || ''
  defForm.version = String(def.version)
  defForm.enabled = def.enabled
  defForm.schema = prettyJson(def.input_schema)
  defError.value = ''
  defDialog.value = true
}

async function saveDef() {
  if (!defForm.name.trim()) {
    defError.value = t('工具名称不能为空')
    return
  }
  let schema: unknown
  try {
    schema = parseJsonInput(defForm.schema, 'Input Schema')
  } catch (err) {
    defError.value = (err as Error).message
    return
  }
  if (!schema || typeof schema !== 'object' || Array.isArray(schema)) {
    defError.value = t('Input Schema 必须是 JSON 对象')
    return
  }
  const version = Number(defForm.version)
  if (!Number.isFinite(version) || version < 1) {
    defError.value = t('版本号必须是正整数')
    return
  }
  defSaving.value = true
  defError.value = ''
  try {
    if (editingDef.value) {
      await toolService.updateDefinition(editingDef.value.id, {
        name: defForm.name.trim(), description: defForm.description, input_schema: schema, version: Math.round(version), enabled: defForm.enabled,
      })
      toast.success(t('工具定义已更新'), defForm.name.trim())
    } else {
      await toolService.createDefinition({
        project_id: defForm.project_id, name: defForm.name.trim(), description: defForm.description, input_schema: schema, version: Math.round(version), enabled: defForm.enabled,
      })
      toast.success(t('自定义工具定义已创建'), defForm.name.trim())
    }
    defDialog.value = false
    await load(false)
  } catch (err) {
    defError.value = apiErrorMessage(err)
  } finally {
    defSaving.value = false
  }
}

// ---------------------------------------------------------------------------
// Delete definition
// ---------------------------------------------------------------------------
const deleteTarget = ref<ToolDefinition | null>(null)
const deleting = ref(false)

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await toolService.removeDefinition(deleteTarget.value.id)
    toast.success(t('工具定义已删除'), deleteTarget.value.name)
    deleteTarget.value = null
    await load(false)
  } catch (err) {
    toast.error(t('删除工具定义失败'), apiErrorMessage(err))
  } finally {
    deleting.value = false
  }
}

function statusDotClass(status: string): string {
  if (status === 'success') return 'dot--success'
  if (status === 'failed' || status === 'timeout') return 'dot--danger'
  if (status === 'running') return 'dot--accent'
  if (status === 'awaiting_approval') return 'dot--warning'
  return 'dot--warning'
}

function openConversation(id: string | null) {
  if (id) void router.push(`/conversations/${id}`)
}

function openRun(id: string | null) {
  if (id) void router.push(`/runs/${id}`)
}

useLiveRefresh(() => load(false), {
  enabled: () => !loading.value && !defDialog.value && !defSaving.value,
})
</script>

<template>
  <div class="page page--fit">
    <PageHeader
      :title='t("工具调用")'
      :subtitle='t("Tool Definition、Tool Call、Tool Result 与执行日志分离保存。工具调用保留 call_id、参数 Schema、状态生命周期与关联消息，不绕过权限系统。")'
    >
      <template #actions>
        <BaseButton icon="refresh" :loading="loading" @click="load()">{{ t("刷新") }}</BaseButton>
        <TimeOrderToggle />
        <BaseButton v-if="activeTab === 'definitions'" variant="primary" icon="plus" @click="openCreateDef">{{ t("新建工具定义") }}</BaseButton>
        <BaseButton v-else icon="upload" @click="router.push({ path: '/conversations', query: { import: '1' } })">{{ t("导入运行记录") }}</BaseButton>
      </template>
    </PageHeader>

    <ErrorBanner v-if="error" :message="error" @retry="load()" />

    <div class="tool-tabs">
      <BaseTabs v-model="activeTab" :tabs="tabs" />
    </div>

    <!-- Definitions -->
    <template v-if="activeTab === 'definitions'">
      <div class="callout callout--info mb-12">
        <Icon name="info" :size="14" />
        <span>{{ t("内置 MCP 工具由 Go Core Service 提供，可通过") }} <code class="code-inline">POST /mcp</code> {{ t("调用，并遵循 API Key scope 与项目授权。自定义工具定义目前用于记录 Schema 与版本，模型工具执行器尚未实现。") }}</span>
      </div>
      <div class="filter-bar">
        <div style="width: min(300px, 100%)">
          <BaseInput v-model="defSearch" icon="search" :placeholder='t("搜索工具名称、描述或来源…")' />
        </div>
        <div class="grow" />
        <span class="muted" style="font-size: 11.5px">{{ t("内置") }} {{ definitions.filter((d) => d.source === 'builtin').length }} {{ t("个 · 自定义") }} {{ definitions.filter((d) => d.source !== 'builtin').length }} {{ t("个") }}</span>
      </div>
      <div v-if="loading && !definitions.length" class="panel" style="padding: 24px"><div class="loading-line"><span class="spinner" /> {{ t("正在加载工具定义…") }}</div></div>
      <EmptyState v-else-if="!filteredDefinitions.length" icon="wrench" :title='t("没有匹配的工具定义")' :description='t("调整搜索关键词，或创建自定义工具定义。")' compact />
      <div v-else class="fit-region">
        <div class="definition-grid fit-list__body">
        <article v-for="def in orderedDefinitions" :key="def.id" class="definition-card panel">
          <div class="row-between">
            <div class="row gap-8 min0">
              <span class="definition-card__icon" :class="{ 'is-builtin': def.source === 'builtin' }"><Icon :name="def.source === 'builtin' ? 'shield' : 'wrench'" :size="15" /></span>
              <div class="min0">
                <h3 class="mono truncate">{{ def.name }}</h3>
                <div class="definition-card__sub">{{ t("v") }}{{ def.version }} · {{ def.source === 'builtin' ? t('内置 MCP 工具') : (def.project_id ? (projectNameById.get(def.project_id) || t('项目工具')) : t('全局自定义')) }}</div>
              </div>
            </div>
            <BaseBadge :tone="def.enabled ? 'success' : 'muted'" dot>{{ def.enabled ? t('启用') : t('停用') }}</BaseBadge>
          </div>
          <p class="definition-card__desc">{{ def.description || t('暂无描述') }}</p>
          <div class="definition-card__schema">
            <span class="mono">{{ t("input_schema:") }}</span>
            <code>{{ JSON.stringify(def.input_schema).slice(0, 110) }}{{ JSON.stringify(def.input_schema).length > 110 ? '…' : '' }}</code>
          </div>
          <div class="definition-card__foot">
            <button type="button" class="link-btn" @click="inspectDefinition(def)"><Icon name="panel-right" :size="13" /> {{ t("在 Inspector 查看") }}</button>
            <div class="row gap-4">
              <BaseButton v-if="def.source !== 'builtin'" size="sm" icon="edit" @click="openEditDef(def)">{{ t("编辑") }}</BaseButton>
              <button v-if="def.source !== 'builtin'" type="button" class="mini-btn mini-btn--danger" :title='t("删除工具定义")' @click="deleteTarget = def"><Icon name="trash" :size="14" /></button>
            </div>
          </div>
        </article>
        </div>
      </div>
    </template>

    <!-- Calls -->
    <template v-else>
      <div class="call-summary">
        <div class="call-summary__item"><span class="dot dot--success" /><strong>{{ callsSummary.success }}</strong><span>{{ t("成功") }}</span></div>
        <div class="call-summary__item"><span class="dot dot--danger" /><strong>{{ callsSummary.failed }}</strong><span>{{ t("失败 / 超时") }}</span></div>
        <div class="call-summary__item"><span class="dot dot--warning" /><strong>{{ callsSummary.pending }}</strong><span>{{ t("待处理 / 运行中") }}</span></div>
        <div class="grow" />
        <span class="muted" style="font-size: 11.5px">{{ t("按 Run 分组展示调用链；同一 Run 内共享同一消息的调用视为并行调用") }}</span>
      </div>
      <div class="filter-bar">
        <div style="width: min(300px, 100%)">
          <BaseInput v-model="callSearch" icon="search" :placeholder='t("搜索 call_id、工具名或 ID…")' />
        </div>
        <BaseSelect v-model="statusFilter" :options="statusOptions" style="width: 170px" />
        <div class="grow" />
        <span class="muted" style="font-size: 11.5px">{{ t("显示") }} {{ filteredCalls.length }} / {{ calls.length }} {{ t("个调用") }}</span>
      </div>
      <div v-if="loading && !calls.length" class="panel" style="padding: 24px"><div class="loading-line"><span class="spinner" /> {{ t("正在加载工具调用…") }}</div></div>
      <EmptyState
        v-else-if="!calls.length"
        icon="wrench"
        :title='t("尚无工具调用记录")'
        :description='t("导入包含 tool_calls / tool_use / function_call 的 Provider 响应后，系统会保存每次调用、结果与 call_id。")'
      >
        <BaseButton variant="primary" icon="upload" @click="router.push({ path: '/conversations', query: { import: '1' } })">{{ t("导入对话") }}</BaseButton>
      </EmptyState>
      <EmptyState v-else-if="!callGroups.length" icon="search" :title='t("没有匹配的工具调用")' :description='t("调整搜索或状态筛选。")' compact />
      <div v-else class="fit-region">
        <div class="call-groups fit-list__body">
        <section v-for="group in orderedCallGroups" :key="group.key" class="call-group panel">
          <header class="call-group__head">
            <div class="row gap-8 min0">
              <span class="call-group__icon"><Icon name="wrench" :size="14" /></span>
              <div class="min0">
                <div class="row gap-6">
                  <strong class="mono call-group__label">{{ group.label }}</strong>
                  <BaseBadge v-if="group.maxParallel > 1" tone="warning">{{ t("并行调用 ×") }} {{ group.maxParallel }}</BaseBadge>
                  <BaseBadge v-else tone="muted">{{ t("顺序") }}</BaseBadge>
                </div>
                <div class="call-group__sub">
                  {{ group.sub || t('无关联对话') }} · {{ group.calls.length }} {{ t("个调用") }} </div>
              </div>
            </div>
            <div class="row gap-4">
              <BaseButton v-if="group.key.startsWith('run:')" size="sm" variant="ghost" @click="openRun(group.key.slice(4))">{{ t("查看 Run") }}</BaseButton>
              <BaseButton v-if="group.sub" size="sm" variant="ghost" @click="openConversation(group.sub)">{{ t("打开对话") }}</BaseButton>
            </div>
          </header>
          <div class="call-chain">
            <div v-for="(call, idx) in group.calls" :key="call.id" class="chain-node" :class="{ 'is-parallel': group.maxParallel > 1 }">
              <div class="chain-node__dot" :class="statusDotClass(call.status)" />
              <span class="chain-node__order mono">{{ idx + 1 }}</span>
              <span class="chain-node__name mono">{{ call.tool_name }}</span>
              <BaseBadge :tone="(TOOL_STATUS_TONE[call.status] as any) || 'muted'">{{ TOOL_STATUS_LABELS[call.status] || call.status }}</BaseBadge>
              <span v-if="call.result" class="chain-node__result">{{ t("result:") }} {{ call.result.status }}</span>
              <span class="chain-node__time">{{ formatDateTime(call.created_at) }}</span>
            </div>
          </div>
          <div class="call-group__details">
            <ToolCallBlock v-for="call in group.calls" :key="call.id" :call="call" />
          </div>
        </section>
        </div>
      </div>
      <div class="callout callout--warning mt-12">
        <Icon name="alert" :size="14" />
        <span>{{ t("当前版本支持完整保存与查看工具调用生命周期（含导入的 Tool Call / Result / 执行日志），但尚未实现模型工具执行器与自动审批流程。MCP 工具的执行由独立 MCP Server 完成，并受") }} <code class="code-inline">tool:execute</code> {{ t("/ 对应业务 scope 控制。") }}</span>
      </div>
    </template>

    <BaseDialog
      v-model="defDialog"
      :title="editingDef ? t('编辑工具定义') : t('新建工具定义')"
      :subtitle='t("Tool Definition 记录名称、描述、输入 JSON Schema 与版本")'
      size="lg"
    >
      <div class="form-grid">
        <div class="field">
          <label class="field-label">{{ t("工具名称") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="defForm.name" mono :placeholder='t("例如 get_release_notes")' data-autofocus />
        </div>
        <div class="field">
          <label class="field-label">{{ t("版本") }}</label>
          <BaseInput v-model="defForm.version" type="number" min="1" />
        </div>
        <div v-if="!editingDef" class="field span-2">
          <label class="field-label">{{ t("适用范围") }}</label>
          <BaseSelect v-model="defForm.project_id" :options="projectOptions" />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("描述") }}</label>
          <BaseTextarea v-model="defForm.description" :rows="2" :placeholder='t("这个工具做什么、何时使用、边界是什么")' />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("Input Schema（JSON Schema）") }}</label>
          <BaseTextarea v-model="defForm.schema" :rows="9" mono />
          <div class="field-hint">{{ t("必须为 JSON 对象；用于参数校验与向模型/外部 AI 描述工具输入。") }}</div>
        </div>
        <div class="field span-2">
          <div class="row-between">
            <label class="field-label">{{ t("启用") }}</label>
            <BaseSwitch v-model="defForm.enabled" :label='t("启用工具定义")' />
          </div>
        </div>
      </div>
      <div v-if="defError" class="callout callout--danger mt-12"><Icon name="alert" :size="14" /><span>{{ defError }}</span></div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="defSaving" @click="defDialog = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="defSaving" icon="save" @click="saveDef">{{ editingDef ? t('保存修改') : t('创建工具定义') }}</BaseButton>
      </template>
    </BaseDialog>

    <ConfirmDialog
      :model-value="!!deleteTarget"
      :title='t("删除工具定义")'
      :message="t('确定删除「{0}」吗？', deleteTarget?.name || '')"
      :detail='t("删除只影响工具定义记录，不会删除已保存的历史 Tool Call 与 Tool Result。")'
      :confirm-label='t("删除")'
      danger
      :loading="deleting"
      @update:model-value="!$event && (deleteTarget = null)"
      @confirm="confirmDelete"
    />
  </div>
</template>

<style scoped lang="scss">
.tool-tabs {
  margin-bottom: 14px;
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.definition-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  align-content: start;
  gap: 10px;
  padding: 2px 2px 12px;
}

.definition-card {
  padding: 12px;
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.definition-card__icon {
  width: 30px;
  height: 30px;
  border-radius: 7px;
  display: grid;
  place-items: center;
  background: var(--surface-2);
  border: 1px solid var(--border);
  color: var(--text-3);
  flex-shrink: 0;
}

.definition-card__icon.is-builtin {
  background: var(--accent-soft);
  border-color: var(--accent-border);
  color: var(--accent-strong);
}

.definition-card h3 {
  font-size: 12px;
  font-weight: 650;
  color: var(--text-1);
  letter-spacing: -0.01em;
}

.definition-card__sub {
  color: var(--text-4);
  font-size: 10px;
  margin-top: 2px;
}

.definition-card__desc {
  color: var(--text-2);
  font-size: 12px;
  line-height: 1.6;
  margin-top: 10px;
  min-height: 38px;
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.definition-card__schema {
  margin-top: 8px;
  padding: 7px 8px;
  background: var(--code-bg);
  border: 1px solid var(--code-border);
  border-radius: 5px;
  font-family: var(--font-mono);
  font-size: 10px;
  color: var(--text-4);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.definition-card__schema code {
  color: var(--text-3);
}

.definition-card__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 11px;
  padding-top: 9px;
  border-top: 1px solid var(--border-subtle);
}

.link-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--text-3);
  font-size: 11px;
  height: 25px;
  padding: 0 6px;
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

.min0 {
  min-width: 0;
}

.call-summary {
  display: flex;
  align-items: center;
  gap: 22px;
  flex-wrap: wrap;
  padding: 11px 13px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface-1);
  margin-bottom: 12px;
}

.call-summary__item {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--text-3);
  font-size: 11.5px;
}

.call-summary__item strong {
  color: var(--text-1);
  font-size: 16px;
  font-weight: 650;
  font-variant-numeric: tabular-nums;
}

.call-groups {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 2px 2px 12px;
}

.call-group {
  overflow: hidden;
  flex-shrink: 0;
}

.call-group__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 10px 12px;
  border-bottom: 1px solid var(--border-subtle);
  background: var(--surface-2);
}

.call-group__icon {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  display: grid;
  place-items: center;
  background: var(--warning-soft);
  border: 1px solid var(--warning-border);
  color: var(--warning);
  flex-shrink: 0;
}

.call-group__label {
  font-size: 11.5px;
  font-weight: 650;
}

.call-group__sub {
  color: var(--text-3);
  font-size: 10.5px;
  margin-top: 2px;
  font-family: var(--font-mono);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 56ch;
}

.call-chain {
  display: flex;
  align-items: center;
  gap: 0;
  flex-wrap: wrap;
  padding: 10px 12px;
  border-bottom: 1px solid var(--border-subtle);
  background: var(--surface-inset);
}

.chain-node {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 26px;
  padding: 0 9px;
  border: 1px solid var(--border-subtle);
  border-radius: 5px;
  background: var(--surface-1);
  color: var(--text-2);
  font-size: 10.5px;
  margin: 2px 0;
  position: relative;
}

.chain-node:not(:last-child) {
  margin-right: 18px;
}

.chain-node:not(:last-child)::after {
  content: '';
  position: absolute;
  right: -19px;
  top: 50%;
  width: 18px;
  height: 1px;
  background: var(--border-strong);
}

.chain-node.is-parallel:not(:last-child)::after {
  background: repeating-linear-gradient(90deg, var(--warning) 0 3px, transparent 3px 6px);
}

.chain-node__dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  flex-shrink: 0;
}

.chain-node__order {
  color: var(--text-4);
  font-size: 9.5px;
}

.chain-node__name {
  color: var(--text-1);
  font-weight: 550;
  max-width: 170px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chain-node__result {
  color: var(--text-4);
  font-size: 9.5px;
}

.chain-node__time {
  color: var(--text-4);
  font-size: 9.5px;
  white-space: nowrap;
}

.call-group__details {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
}
</style>
