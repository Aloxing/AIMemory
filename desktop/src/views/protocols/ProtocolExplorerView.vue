<script setup lang="ts">
import { t } from '@/i18n'

import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseInput from '@/components/base/BaseInput.vue'
import BaseSelect from '@/components/base/BaseSelect.vue'
import BaseTextarea from '@/components/base/BaseTextarea.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseDialog from '@/components/base/BaseDialog.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import JsonViewer from '@/components/data-view/JsonViewer.vue'
import { protocolService } from '@/services/protocol.service'
import { apiErrorMessage } from '@/services/http'
import { useToastStore } from '@/stores/toast'
import type { ChannelDefinition, ParameterDescriptor, ProtocolDefinition, Registry } from '@/types/protocol'
import { TOOL_LIFECYCLE } from '@/types/tool'
import { parseListInput } from '@/utils/format'
import { TOOL_STATUS_LABELS, VISIBILITY_LABELS } from '@/utils/labels'

const route = useRoute()
const router = useRouter()
const toast = useToastStore()
const registry = ref<Registry | null>(null)
const protocols = ref<ProtocolDefinition[]>([])
const loading = ref(true)
const error = ref('')
const parameterSearch = ref('')
const parameterClass = ref('')

const sections = [
  { key: 'roles', label: t('Roles'), icon: 'shield', hint: t('角色体系') },
  { key: 'channels', label: t('Channels'), icon: 'layers', hint: t('通道体系') },
  { key: 'content-parts', label: t('Content Parts'), icon: 'braces', hint: t('内容块') },
  { key: 'canonical-items', label: t('Canonical Items'), icon: 'list', hint: t('统一项目流') },
  { key: 'reasoning', label: t('Reasoning'), icon: 'brain', hint: t('思考模式') },
  { key: 'tool-calls', label: t('Tool Calls'), icon: 'wrench', hint: t('工具调用') },
  { key: 'parameters', label: t('Parameters'), icon: 'terminal', hint: t('参数体系') },
  { key: 'multimodal', label: t('Multimodal'), icon: 'sparkles', hint: t('多模态') },
  { key: 'adapters', label: t('Protocol Adapters'), icon: 'globe', hint: t('协议适配') },
]

const allowedSections = sections.map((s) => s.key)
const activeSection = computed({
  get: () => {
    const s = String(route.query.section || 'roles')
    return allowedSections.includes(s) ? s : 'roles'
  },
  set: (value: string) => {
    void router.replace({ query: { ...route.query, section: value } })
  },
})
const activeSectionMeta = computed(() => sections.find((s) => s.key === activeSection.value) || sections[0])
const sectionStats = computed(() => {
  const reg = registry.value
  if (!reg) return []
  return [
    { section: 'roles', label: t('Roles'), value: reg.roles.length, icon: 'shield' },
    { section: 'channels', label: t('Channels'), value: reg.channels.length, icon: 'layers' },
    { section: 'content-parts', label: t('Content Parts'), value: reg.content_part_types.length, icon: 'braces' },
    { section: 'canonical-items', label: t('Item Types'), value: reg.item_types.length, icon: 'list' },
    { section: 'parameters', label: t('Parameters'), value: reg.parameters.length, icon: 'terminal' },
    { section: 'adapters', label: t('Adapters'), value: reg.adapters.length, icon: 'globe' },
  ]
})

const protocolIds = computed(() => protocols.value.map((p) => p.id))
const selectedProtocolId = computed({
  get: () => {
    const q = String(route.query.protocol || '')
    if (q && protocolIds.value.includes(q)) return q
    return protocols.value[0]?.id || ''
  },
  set: (value: string) => {
    void router.replace({ query: { ...route.query, section: 'adapters', protocol: value } })
  },
})
const selectedProtocol = computed(() => protocols.value.find((p) => p.id === selectedProtocolId.value) || null)
const selectedAdapter = computed(() => registry.value?.adapters.find((a) => a.protocol === selectedProtocolId.value) || null)

const classificationLabels: Record<string, string> = {
  basic: t('基础参数'), message: t('消息参数'), sampling: t('采样参数'), output: t('输出参数'),
  reasoning: t('推理参数'), tools: t('工具参数'), streaming: t('流式参数'), multimodal: t('多模态参数'), vendor: t('供应商扩展'),
}

const parameterClasses = computed(() => Array.from(new Set((registry.value?.parameters || []).map((p) => p.classification))))

const filteredParameters = computed(() => {
  const q = parameterSearch.value.trim().toLowerCase()
  return (registry.value?.parameters || []).filter((p) => {
    if (parameterClass.value && p.classification !== parameterClass.value) return false
    if (!q) return true
    return `${p.name} ${p.canonical_field} ${p.description} ${p.protocols.join(' ')}`.toLowerCase().includes(q)
  })
})

const classOptions = computed(() => [
  { value: '', label: t('全部分类') },
  ...parameterClasses.value.map((c) => ({ value: c, label: classificationLabels[c] || c })),
])

async function load(showSpinner = true) {
  if (showSpinner) loading.value = true
  error.value = ''
  try {
    const [reg, list] = await Promise.all([protocolService.registry(), protocolService.list()])
    registry.value = reg
    protocols.value = list
  } catch (err) {
    error.value = apiErrorMessage(err)
  } finally {
    loading.value = false
  }
}

onMounted(() => load())

function setSection(key: string) {
  activeSection.value = key
}

function toggleParamProtocol(p: ParameterDescriptor) {
  if (p.protocols.includes('*')) return t('全部协议')
  return p.protocols.join(', ')
}

// ---------------------------------------------------------------------------
// Channels
// ---------------------------------------------------------------------------
const channelDialog = ref(false)
const editingChannel = ref<ChannelDefinition | null>(null)
const channelSaving = ref(false)
const channelForm = reactive({ name: '', display_name: '', description: '', visibility: 'normal', sort_order: '100', raw: '' })

const visibilityOptions = [
  { value: 'normal', label: t('正常显示') },
  { value: 'collapsed', label: t('折叠显示') },
  { value: 'hidden', label: t('默认隐藏') },
]

function openChannel(channel?: ChannelDefinition) {
  editingChannel.value = channel ?? null
  channelForm.name = channel?.name ?? ''
  channelForm.display_name = channel?.display_name ?? ''
  channelForm.description = channel?.description ?? ''
  channelForm.visibility = channel?.visibility ?? 'normal'
  channelForm.sort_order = String(channel?.sort_order ?? 100)
  channelForm.raw = (channel?.raw_provider_channels || []).join(', ')
  channelDialog.value = true
}

async function saveChannel() {
  if (!channelForm.name.trim()) {
    toast.error(t('通道名称不能为空'))
    return
  }
  if (!channelForm.display_name.trim()) {
    toast.error(t('显示名称不能为空'))
    return
  }
  channelSaving.value = true
  try {
    const raw = parseListInput(channelForm.raw)
    if (editingChannel.value) {
      await protocolService.updateChannel(editingChannel.value.id, {
        display_name: channelForm.display_name.trim(), description: channelForm.description,
        visibility: channelForm.visibility, sort_order: Number(channelForm.sort_order) || 0,
        raw_provider_channels: raw,
      } as any)
      toast.success(t('通道已更新'), channelForm.display_name.trim())
    } else {
      await protocolService.createChannel({
        name: channelForm.name.trim(), display_name: channelForm.display_name.trim(), description: channelForm.description,
        visibility: channelForm.visibility, sort_order: Number(channelForm.sort_order) || 0, raw_provider_channels: raw,
      })
      toast.success(t('自定义通道已创建'), channelForm.name.trim())
    }
    channelDialog.value = false
    await load(false)
  } catch (err) {
    toast.error(t('保存通道失败'), apiErrorMessage(err))
  } finally {
    channelSaving.value = false
  }
}

const toolStatusDescription = (status: string) => {
  const descriptions: Record<string, string> = {
    pending: t('等待校验或调度'),
    validated: t('参数 Schema 校验通过'),
    awaiting_approval: t('高风险操作，等待人工审批'),
    running: t('正在执行'),
    success: t('执行成功并保存结果'),
    failed: t('执行失败'),
    timeout: t('执行超时'),
    cancelled: t('调用被取消'),
  }
  return descriptions[status] || ''
}

function sectionTitle(): string {
  const map: Record<string, string> = {
    roles: t('Role 体系'), channels: t('Channel 通道体系'), 'content-parts': t('Content Parts 内容块'), 'canonical-items': 'Canonical Item Stream',
    reasoning: t('思考模式与推理配置'), 'tool-calls': t('工具调用与生命周期'), parameters: t('统一模型 API 参数体系'), multimodal: t('多模态内容'), adapters: t('协议适配器'),
  }
  return map[activeSection.value] || ''
}

useLiveRefresh(() => load(false), {
  enabled: () => !loading.value && !channelDialog.value && !channelSaving.value,
})
</script>

<template>
  <div class="page page--fit">
    <PageHeader
      :title='t("协议浏览器")'
      :subtitle='t("查看 AIMemory 的 Canonical 数据模型、统一参数体系、推理值域和各供应商协议适配器的真实状态。")'
    >
      <template #actions>
        <BaseButton icon="refresh" :loading="loading" @click="load()">{{ t("刷新") }}</BaseButton>
      </template>
    </PageHeader>

    <ErrorBanner v-if="error" :message="error" @retry="load()" />
    <div v-if="loading && !registry" class="panel" style="padding: 28px">
      <div class="loading-line"><span class="spinner" /> {{ t("正在读取协议注册表…") }}</div>
    </div>

    <div v-else-if="registry" class="fit-region">
    <div class="protocol-stats">
      <button
        v-for="stat in sectionStats"
        :key="stat.section"
        type="button"
        class="protocol-stat panel"
        :class="{ 'is-active': activeSection === stat.section }"
        @click="setSection(stat.section)"
      >
        <span class="protocol-stat__icon"><Icon :name="stat.icon" :size="15" /></span>
        <span class="protocol-stat__copy">
          <strong>{{ stat.value }}</strong>
          <span>{{ stat.label }}</span>
        </span>
      </button>
    </div>
    <div class="explorer">
      <aside class="explorer-nav panel">
        <div class="explorer-nav__title">{{ t("Categories") }}</div>
        <button
          v-for="s in sections"
          :key="s.key"
          type="button"
          class="explorer-nav__item"
          :class="{ 'is-active': activeSection === s.key }"
          @click="setSection(s.key)"
        >
          <Icon :name="s.icon" :size="15" />
          <span class="grow">
            <span class="explorer-nav__label">{{ s.label }}</span>
            <span class="explorer-nav__hint">{{ s.hint }}</span>
          </span>
          <Icon v-if="activeSection === s.key" name="chevron-right" :size="12" />
        </button>
        <div class="explorer-nav__foot">
          <div class="callout callout--info">
            <Icon name="shield" :size="13" />
            <span>{{ t("未知字段不会在标准化过程中被删除，而是保存在原始 payload 与 raw 文件中。") }}</span>
          </div>
        </div>
      </aside>

      <div class="explorer-content panel">
        <header class="explorer-content__head">
          <div>
            <div class="eyebrow">{{ activeSectionMeta.label }}</div>
            <h2>{{ sectionTitle() }}</h2>
          </div>
          <span class="chip chip--mono">{{ t("canonical schema v1") }}</span>
        </header>

        <!-- Roles -->
        <div v-if="activeSection === 'roles'" class="explorer-pane">
          <div class="callout callout--info">
            <Icon name="info" :size="14" />
            <span>{{ t("Role 与 Tool Call 是独立概念。Tool Call 是交互项目，由不同协议适配成 content part / item；供应商自定义角色必须保留原始角色名。") }}</span>
          </div>
          <div class="table-wrap mt-12">
            <table class="data-table">
              <thead><tr><th>{{ t("Role ID") }}</th><th>{{ t("名称") }}</th><th>{{ t("说明") }}</th><th>{{ t("来源") }}</th></tr></thead>
              <tbody>
                <tr v-for="role in registry.roles" :key="role.id">
                  <td class="mono">{{ role.id }}</td>
                  <td>{{ role.name }}</td>
                  <td>{{ role.description }}</td>
                  <td><BaseBadge :tone="role.built_in ? 'accent' : 'purple'">{{ role.built_in ? t('预置') : t('自定义') }}</BaseBadge></td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="rules-grid mt-12">
            <div class="rule-card panel"><strong>{{ t("System ≠ Developer") }}</strong><span>{{ t("system 与 developer 必须分开保存，不允许合并。") }}</span></div>
            <div class="rule-card panel"><strong>{{ t("Function Legacy") }}</strong><span>{{ t("旧式 function 协议由 function_legacy 角色承载，并保留原始字段。") }}</span></div>
            <div class="rule-card panel"><strong>{{ t("Provider Role") }}</strong><span>{{ t("无法识别的角色映射为 custom，原始 role 保存在 metadata / raw_payload。") }}</span></div>
          </div>
        </div>

        <!-- Channels -->
        <div v-else-if="activeSection === 'channels'" class="explorer-pane">
          <div class="row-between wrap mb-12">
            <div class="callout callout--info grow" style="border: none; background: transparent; padding: 0">
              <Icon name="info" :size="14" />
              <span>{{ t("Channel 独立于 Role；它是 AIMemory 内部统一概念，不同供应商原生支持的通道并不相同，导出时按目标协议映射。") }}</span>
            </div>
            <BaseButton size="sm" variant="primary" icon="plus" @click="openChannel()">{{ t("新建自定义通道") }}</BaseButton>
          </div>
          <div class="table-wrap">
            <table class="data-table channel-table">
              <thead><tr><th>{{ t("Name") }}</th><th>{{ t("显示名") }}</th><th>{{ t("说明") }}</th><th>{{ t("可见性") }}</th><th>{{ t("排序") }}</th><th>{{ t("原始供应商通道") }}</th><th></th></tr></thead>
              <tbody>
                <tr v-for="ch in registry.channels" :key="ch.id">
                  <td><span class="mono">{{ ch.name }}</span> <BaseBadge v-if="ch.is_custom" tone="purple">{{ t("自定义") }}</BaseBadge></td>
                  <td>{{ ch.display_name }}</td>
                  <td style="max-width: 260px">{{ ch.description }}</td>
                  <td><BaseBadge :tone="ch.visibility === 'normal' ? 'muted' : ch.visibility === 'collapsed' ? 'warning' : 'muted'">{{ VISIBILITY_LABELS[ch.visibility] || ch.visibility }}</BaseBadge></td>
                  <td class="num">{{ ch.sort_order }}</td>
                  <td>
                    <div class="row wrap gap-4">
                      <span v-for="raw in ch.raw_provider_channels" :key="raw" class="chip chip--mono">{{ raw }}</span>
                      <span v-if="!ch.raw_provider_channels?.length" class="dim">—</span>
                    </div>
                  </td>
                  <td><button type="button" class="mini-btn" :title='t("编辑通道元数据")' @click="openChannel(ch)"><Icon name="edit" :size="14" /></button></td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="field-hint mt-8">{{ t("通道名称不可修改，避免破坏已有消息的 channel 引用。内置通道可以调整显示名、描述、可见性与排序。") }}</div>
        </div>

        <!-- Content parts -->
        <div v-else-if="activeSection === 'content-parts'" class="explorer-pane">
          <div class="callout callout--info">
            <Icon name="info" :size="14" />
            <span>{{ t("Content 不能只是字符串。消息由有序的 Content Parts 组成；每个 Part 都保存 type、sequence、provider_type、raw_payload 与 metadata。") }}</span>
          </div>
          <div class="descriptor-grid mt-12">
            <article v-for="part in registry.content_part_types" :key="part.name" class="descriptor-card panel">
              <div class="row-between">
                <strong class="mono">{{ part.name }}</strong>
                <BaseBadge tone="muted">{{ part.category }}</BaseBadge>
              </div>
              <p>{{ part.description }}</p>
              <div class="descriptor-card__store"><Icon name="database" :size="12" /> {{ part.storage }}</div>
            </article>
          </div>
        </div>

        <!-- Canonical items -->
        <div v-else-if="activeSection === 'canonical-items'" class="explorer-pane">
          <div class="callout callout--info">
            <Icon name="info" :size="14" />
            <span>{{ t("Item Stream 用于兼容 OpenAI Responses 等非 Message List 协议，保留交互顺序与结构。每个 Item 有独立 sequence、item_type、payload、provider_type 与 raw_payload。") }}</span>
          </div>
          <div class="descriptor-grid mt-12">
            <article v-for="item in registry.item_types" :key="item.name" class="descriptor-card panel">
              <div class="row-between">
                <strong class="mono">{{ item.name }}</strong>
                <BaseBadge tone="muted">{{ item.category }}</BaseBadge>
              </div>
              <p>{{ item.description }}</p>
              <div class="descriptor-card__store"><Icon name="database" :size="12" /> {{ item.storage }}</div>
            </article>
          </div>
        </div>

        <!-- Reasoning -->
        <div v-else-if="activeSection === 'reasoning'" class="explorer-pane">
          <div class="callout callout--purple">
            <Icon name="brain" :size="14" />
            <span>{{ t("推理配置不是 Boolean。开启、关闭、自适应、强度、预算、摘要与可见性是独立维度；模型未提供推理数据时，不能把它显示为完整推理过程。") }}</span>
          </div>
          <div class="reasoning-grid mt-12">
            <section class="panel descriptor-card">
              <div class="eyebrow">{{ t("Mode") }}</div>
              <div v-for="v in registry.reasoning.modes" :key="v.name" class="value-row">
                <code class="code-inline">{{ v.name }}</code>
                <div><strong>{{ v.display_name || v.name }}</strong><p>{{ v.description }}</p></div>
              </div>
            </section>
            <section class="panel descriptor-card">
              <div class="eyebrow">{{ t("Effort") }}</div>
              <div v-for="v in registry.reasoning.efforts" :key="v.name" class="value-row">
                <code class="code-inline">{{ v.name }}</code>
                <div><strong>{{ v.display_name || v.name }}</strong><p>{{ v.description }}</p></div>
              </div>
            </section>
            <section class="panel descriptor-card">
              <div class="eyebrow">{{ t("Summary & Visibility") }}</div>
              <div v-for="v in registry.reasoning.summaries" :key="v.name" class="value-row">
                <code class="code-inline">{{ v.name }}</code>
                <div><strong>{{ v.display_name || v.name }}</strong><p>{{ v.description }}</p></div>
              </div>
              <div v-for="v in registry.reasoning.visibility" :key="v.name" class="value-row">
                <code class="code-inline">{{ v.name }}</code>
                <div><strong>{{ v.display_name || v.name }}</strong><p>{{ v.description }}</p></div>
              </div>
            </section>
          </div>
          <section class="panel mt-12" style="padding: 13px">
            <div class="eyebrow mb-8">{{ t("Rules") }}</div>
            <ul class="rule-list">
              <li v-for="rule in registry.reasoning.rules" :key="rule"><Icon name="shield" :size="13" /><span>{{ rule }}</span></li>
            </ul>
          </section>
        </div>

        <!-- Tool calls -->
        <div v-else-if="activeSection === 'tool-calls'" class="explorer-pane">
          <div class="callout callout--info">
            <Icon name="info" :size="14" />
            <span>{{ t("Tool Call 与 Tool Result 是独立记录，必须保留 call_id 与完整生命周期。Schema 校验与高风险审批不能绕过权限系统。") }}</span>
          </div>
          <div class="reasoning-grid mt-12">
            <section class="panel descriptor-card">
              <div class="eyebrow">{{ t("Lifecycle") }}</div>
              <div v-for="status in TOOL_LIFECYCLE" :key="status" class="value-row">
                <code class="code-inline">{{ status }}</code>
                <div><strong>{{ TOOL_STATUS_LABELS[status] || status }}</strong><p>{{ toolStatusDescription(status) }}</p></div>
              </div>
            </section>
            <section class="panel descriptor-card">
              <div class="eyebrow">{{ t("Canonical mapping") }}</div>
              <div v-for="name in ['tool_call', 'tool_result', 'function_call', 'function_call_output']" :key="name" class="value-row">
                <code class="code-inline">{{ name }}</code>
                <div>
                  <strong>{{ registry.content_part_types.find((c) => c.name === name)?.display_name || registry.item_types.find((i) => i.name === name)?.display_name || name }}</strong>
                  <p>{{ registry.content_part_types.find((c) => c.name === name)?.description || registry.item_types.find((i) => i.name === name)?.description }}</p>
                </div>
              </div>
            </section>
          </div>
          <div class="callout callout--warning mt-12">
            <Icon name="alert" :size="14" />
            <span>{{ t("当前版本已完整导入工具调用和工具结果并保存生命周期；模型工具执行器（真正运行命令行、修改文件等）尚未实现。MCP 工具通过独立 JSON-RPC 端点执行且同样受 scope 与项目授权约束。") }}</span>
          </div>
        </div>

        <!-- Parameters -->
        <div v-else-if="activeSection === 'parameters'" class="explorer-pane">
          <div class="filter-bar">
            <div style="width: min(280px, 100%)">
              <BaseInput v-model="parameterSearch" icon="search" :placeholder='t("搜索参数名或说明…")' />
            </div>
            <BaseSelect v-model="parameterClass" :options="classOptions" style="width: 170px" />
            <div class="grow" />
            <span class="muted" style="font-size: 11.5px">{{ filteredParameters.length }} / {{ registry.parameters.length }} {{ t("个参数") }}</span>
          </div>
          <div class="callout callout--info mb-12">
            <Icon name="info" :size="14" />
            <span>{{ t("每个参数必须归类为通用、协议、供应商、模型专属或只读响应参数。不支持的参数不得静默发送；未知参数与供应商扩展字段保存在 raw_payload。") }}</span>
          </div>
          <div class="table-wrap">
            <table class="data-table">
              <thead><tr><th>{{ t("参数") }}</th><th>{{ t("分类") }}</th><th>{{ t("Canonical 字段") }}</th><th>{{ t("适用协议") }}</th><th>{{ t("说明") }}</th></tr></thead>
              <tbody>
                <tr v-for="p in filteredParameters" :key="p.name">
                  <td class="mono">{{ p.name }}</td>
                  <td><BaseBadge :tone="p.classification === 'vendor' ? 'purple' : p.classification === 'reasoning' ? 'purple' : 'muted'">{{ classificationLabels[p.classification] || p.classification }}</BaseBadge></td>
                  <td class="mono">{{ p.canonical_field }}</td>
                  <td class="mono" style="font-size: 10.5px; max-width: 260px">{{ toggleParamProtocol(p) }}</td>
                  <td style="min-width: 240px; color: var(--text-3); font-size: 11.5px">{{ p.description }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <!-- Multimodal -->
        <div v-else-if="activeSection === 'multimodal'" class="explorer-pane">
          <div class="callout callout--info">
            <Icon name="info" :size="14" />
            <span>{{ t("图片、音频、视频与文件的二进制不会直接写入消息 JSON。数据库保存附件元数据与引用，实际字节位于附件目录。") }}</span>
          </div>
          <div class="descriptor-grid mt-12">
            <article v-for="m in registry.multimodal" :key="m.name" class="descriptor-card panel">
              <div class="row-between">
                <strong>{{ m.display_name || m.name }}</strong>
                <code class="code-inline">{{ m.storage }}</code>
              </div>
              <p>{{ m.description }}</p>
            </article>
          </div>
          <div class="panel mt-12" style="padding: 13px">
            <div class="row-between mb-8">
              <div class="eyebrow">{{ t("Attachment storage layout") }}</div>
              <span class="chip chip--mono">{{ t("data/attachments/") }}</span>
            </div>
            <div class="code-block">{{ t("attachments/ ├── images/ ← image/png, image/jpeg, ... ├── audio/ ← audio/mpeg, audio/wav, ... ├── video/ ← video/mp4, video/webm └── documents/ ← application/pdf, text/*, ...") }}</div>
          </div>
        </div>

        <!-- Adapters -->
        <div v-else-if="activeSection === 'adapters'" class="explorer-pane">
          <div class="protocol-picker">
            <button
              v-for="p in protocols"
              :key="p.id"
              type="button"
              class="protocol-chip"
              :class="{ 'is-active': selectedProtocolId === p.id }"
              @click="selectedProtocolId = p.id"
            >
              <span>{{ p.display_name }}</span>
              <code>{{ p.api_version || 'v?' }}</code>
            </button>
          </div>
          <template v-if="selectedProtocol">
            <div class="adapter-grid mt-12">
              <section class="panel descriptor-card">
                <div class="row-between">
                  <div>
                    <div class="eyebrow">{{ t("Protocol") }}</div>
                    <h3>{{ selectedProtocol.display_name }}</h3>
                  </div>
                  <BaseBadge tone="info" mono>{{ selectedProtocol.id }}</BaseBadge>
                </div>
                <p class="mt-8">{{ selectedProtocol.description }}</p>
                <div class="kv-grid mt-8">
                  <div class="kv"><span class="kv__label">{{ t("Endpoint") }}</span><span class="kv__value mono">{{ selectedProtocol.endpoint || '—' }}</span></div>
                  <div class="kv"><span class="kv__label">{{ t("API Version") }}</span><span class="kv__value mono">{{ selectedProtocol.api_version || '—' }}</span></div>
                  <div class="kv"><span class="kv__label">{{ t("Authentication") }}</span><span class="kv__value mono">{{ selectedProtocol.authentication_type || '—' }}</span></div>
                </div>
                <div class="row wrap gap-4 mt-12">
                  <span v-for="([k, v]) in Object.entries(selectedProtocol.features)" :key="k" class="chip">{{ k }}: {{ Array.isArray(v) ? v.slice(0, 3).join(', ') : String(v).slice(0, 40) }}</span>
                </div>
              </section>
              <section class="panel descriptor-card">
                <div class="row-between">
                  <div class="eyebrow">{{ t("Adapter status") }}</div>
                  <BaseBadge :tone="selectedAdapter?.import_status === 'implemented' ? 'success' : 'muted'">{{ selectedAdapter?.import_status || 'unknown' }}</BaseBadge>
                </div>
                <div class="adapter-status-grid mt-12">
                  <div><span class="kv__label">{{ t("导入规范化") }}</span><strong>{{ selectedAdapter?.import_status === 'implemented' ? t('已实现') : selectedAdapter?.import_status === 'raw_only' ? t('仅保留原始数据') : t('未实现') }}</strong></div>
                  <div><span class="kv__label">{{ t("反向请求转换") }}</span><strong class="warning-text">{{ selectedAdapter?.request_conversion === 'implemented' ? t('已实现') : t('尚未实现') }}</strong></div>
                  <div><span class="kv__label">{{ t("流式事件转换") }}</span><strong class="warning-text">{{ selectedAdapter?.stream_conversion === 'implemented' ? t('已实现') : t('尚未实现') }}</strong></div>
                </div>
                <p class="field-hint mt-12">{{ selectedAdapter?.notes }}</p>
                <div class="eyebrow mt-12">{{ t("Request shape") }}</div>
                <div class="field-hint">{{ selectedAdapter?.request_shape }}</div>
                <div class="eyebrow mt-12">{{ t("Content / item mapping") }}</div>
                <ul class="mapping-list">
                  <li v-for="m in selectedAdapter?.content_mapping || []" :key="m"><Icon name="check" :size="12" /> {{ m }}</li>
                </ul>
              </section>
            </div>
            <div class="schema-grid mt-12">
              <section class="panel" style="padding: 13px">
                <div class="row-between mb-8">
                  <div class="eyebrow">{{ t("Request Schema") }}</div>
                  <span class="chip chip--mono">{{ t("JSON Schema") }}</span>
                </div>
                <JsonViewer :value="selectedProtocol.request_schema" :default-depth="1" max-height="320px" />
              </section>
              <section class="panel" style="padding: 13px">
                <div class="row-between mb-8">
                  <div class="eyebrow">{{ t("Response Schema") }}</div>
                  <span class="chip chip--mono">{{ t("JSON Schema") }}</span>
                </div>
                <JsonViewer :value="selectedProtocol.response_schema" :default-depth="1" max-height="320px" />
              </section>
            </div>
            <div class="callout callout--warning mt-12">
              <Icon name="alert" :size="14" />
              <span>{{ t("协议适配器的导入路径已实现并允许缺少字段、未知字段与原始 payload 保留。反向请求转换、跨协议流式响应转换与不兼容参数报告还处于后续阶段；模型代理 API 提供同协议转发与 SSE 透传。") }}</span>
            </div>
          </template>
          <EmptyState v-else icon="braces" :title='t("没有协议定义")' compact />
        </div>
      </div>
    </div>
    </div>

    <BaseDialog v-model="channelDialog" :title="editingChannel ? t('编辑通道') : t('新建自定义通道')" :subtitle='t("Channel 是内部统一概念，导出时由协议适配器映射到目标协议")' size="md">
      <div class="form-grid">
        <div class="field">
          <label class="field-label">{{ t("通道名称") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="channelForm.name" :disabled="!!editingChannel" mono :placeholder='t("例如 work_notes")' data-autofocus />
          <div v-if="!editingChannel" class="field-hint">{{ t("小写、无空格；创建后不可修改。") }}</div>
        </div>
        <div class="field">
          <label class="field-label">{{ t("显示名称") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="channelForm.display_name" :placeholder='t("界面显示名称")' />
        </div>
        <div class="field">
          <label class="field-label">{{ t("可见性") }}</label>
          <BaseSelect v-model="channelForm.visibility" :options="visibilityOptions" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("排序") }}</label>
          <BaseInput v-model="channelForm.sort_order" type="number" />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("原始供应商通道（别名）") }}</label>
          <BaseInput v-model="channelForm.raw" :placeholder='t("逗号分隔，例如 commentary, progress")' />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("描述") }}</label>
          <BaseTextarea v-model="channelForm.description" :rows="3" :placeholder='t("这个通道承载什么内容？")' />
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="channelSaving" @click="channelDialog = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="channelSaving" icon="save" @click="saveChannel">{{ t("保存通道") }}</BaseButton>
      </template>
    </BaseDialog>
  </div>
</template>

<style scoped lang="scss">
.protocol-stats {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 12px;
  flex-shrink: 0;
}

.protocol-stat {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  text-align: left;
  border-radius: var(--radius-lg);
  transition: background 120ms ease, border-color 120ms ease, color 120ms ease;
}

.protocol-stat:hover {
  background: var(--surface-2);
  border-color: var(--border-strong);
}

.protocol-stat.is-active {
  background: var(--accent-soft);
  border-color: var(--accent-border);
}

.protocol-stat__icon {
  width: 30px;
  height: 30px;
  border-radius: 8px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  color: var(--text-3);
  background: var(--surface-inset);
  border: 1px solid var(--border-subtle);
}

.protocol-stat.is-active .protocol-stat__icon {
  color: var(--accent-strong);
  border-color: var(--accent-border);
  background: var(--accent-soft);
}

.protocol-stat__copy {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.protocol-stat__copy strong {
  color: var(--text-1);
  font-family: var(--font-mono);
  font-size: 17px;
  font-weight: 650;
  line-height: 1.1;
}

.protocol-stat__copy span {
  color: var(--text-3);
  font-size: 10.5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.explorer {
  display: grid;
  grid-template-columns: 208px minmax(0, 1fr);
  gap: 12px;
  align-items: stretch;
  flex: 1 1 auto;
  min-height: 0;
  overflow: hidden;
}

.explorer-nav {
  padding: 8px;
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: auto;
}

.explorer-nav__title {
  padding: 7px 8px 6px;
  font-size: 10px;
  font-weight: 650;
  letter-spacing: 0.09em;
  text-transform: uppercase;
  color: var(--text-4);
}

.explorer-nav__item {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  padding: 8px 9px;
  border-radius: 5px;
  text-align: left;
  color: var(--text-2);
  font-size: 12px;
  transition: background 110ms ease, color 110ms ease;
}

.explorer-nav__item:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.explorer-nav__item.is-active {
  background: var(--accent-soft);
  color: var(--accent-strong);
}

.explorer-nav__label {
  display: block;
  font-weight: 550;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.explorer-nav__hint {
  display: block;
  color: var(--text-4);
  font-size: 10.5px;
  margin-top: 1px;
}

.explorer-nav__item.is-active .explorer-nav__hint {
  color: var(--accent-strong);
  opacity: 0.75;
}

.explorer-nav__foot {
  padding: 10px 3px 2px;
  margin-top: auto;
}

.explorer-nav__foot .callout {
  font-size: 10.5px;
  line-height: 1.55;
  padding: 8px 9px;
}

.explorer-content {
  min-width: 0;
  min-height: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.explorer-content__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 13px 16px;
  border-bottom: 1px solid var(--border-subtle);
  flex-shrink: 0;
}

.explorer-content__head h2 {
  font-size: 16px;
  font-weight: 650;
  letter-spacing: -0.01em;
  margin-top: 2px;
}

.explorer-pane {
  padding: 14px 16px 18px;
  min-width: 0;
  flex: 1 1 auto;
  min-height: 0;
  overflow: auto;
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.channel-table {
  table-layout: auto;
  min-width: 880px;
}

.channel-table td:nth-child(3) {
  min-width: 260px;
  max-width: 380px;
  white-space: normal;
  line-height: 1.55;
  color: var(--text-2);
}

.channel-table th,
.channel-table td {
  vertical-align: top;
}

.descriptor-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 9px;
}

.descriptor-card {
  padding: 12px;
  min-width: 0;
}

.descriptor-card strong {
  font-size: 12.5px;
  color: var(--text-1);
}

.descriptor-card p {
  margin-top: 7px;
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.6;
}

.descriptor-card h3 {
  font-size: 14px;
  font-weight: 650;
  margin-top: 2px;
}

.descriptor-card__store {
  display: flex;
  align-items: center;
  gap: 5px;
  color: var(--text-4);
  font-size: 10.5px;
  margin-top: 10px;
  padding-top: 8px;
  border-top: 1px solid var(--border-subtle);
  font-family: var(--font-mono);
}

.rules-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: 9px;
}

.rule-card {
  padding: 11px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.rule-card strong {
  font-size: 12px;
}

.rule-card span {
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.55;
}

.reasoning-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(250px, 1fr));
  gap: 10px;
}

.value-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 8px 0;
  border-bottom: 1px dashed var(--border-subtle);
}

.value-row:last-child {
  border-bottom: none;
}

.value-row .code-inline {
  flex-shrink: 0;
  margin-top: 1px;
  min-width: 78px;
  text-align: center;
}

.value-row strong {
  font-size: 11.5px;
  color: var(--text-1);
}

.value-row p {
  margin-top: 2px;
  font-size: 11.5px;
}

.rule-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.rule-list li {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  color: var(--text-2);
  font-size: 11.5px;
  line-height: 1.6;
}

.rule-list li svg {
  flex-shrink: 0;
  margin-top: 2px;
  color: var(--purple);
}

.protocol-picker {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.protocol-chip {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 30px;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: var(--surface-2);
  color: var(--text-2);
  font-size: 12px;
  transition: background 110ms ease, border-color 110ms ease, color 110ms ease;
}

.protocol-chip code {
  font-family: var(--font-mono);
  font-size: 10px;
  color: var(--text-4);
}

.protocol-chip:hover {
  border-color: var(--border-strong);
  color: var(--text-1);
}

.protocol-chip.is-active {
  background: var(--accent-soft);
  border-color: var(--accent-border);
  color: var(--accent-strong);
}

.protocol-chip.is-active code {
  color: var(--accent-strong);
}

.adapter-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
  gap: 10px;
}

.adapter-status-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 9px;
}

.adapter-status-grid > div {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 8px;
  border: 1px solid var(--border-subtle);
  border-radius: 5px;
  background: var(--surface-inset);
}

.adapter-status-grid strong {
  font-size: 11.5px;
}

.mapping-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 6px;
}

.mapping-list li {
  display: flex;
  gap: 7px;
  align-items: flex-start;
  color: var(--text-2);
  font-size: 11.5px;
  line-height: 1.55;
}

.mapping-list li svg {
  color: var(--success);
  flex-shrink: 0;
  margin-top: 2px;
}

.schema-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
  gap: 10px;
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

@media (max-width: 1120px) {
  .protocol-stats {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .explorer {
    grid-template-columns: 180px minmax(0, 1fr);
  }
}
</style>
