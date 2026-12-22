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
import BaseSwitch from '@/components/base/BaseSwitch.vue'
import BaseCheckbox from '@/components/base/BaseCheckbox.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import BaseTabs from '@/components/base/BaseTabs.vue'
import BaseDialog from '@/components/base/BaseDialog.vue'
import Icon from '@/components/base/Icon.vue'
import ErrorBanner from '@/components/common/ErrorBanner.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import { useModelStore } from '@/stores/models'
import { useToastStore } from '@/stores/toast'
import { modelService } from '@/services/model.service'
import { protocolService } from '@/services/protocol.service'
import { apiErrorMessage } from '@/services/http'
import { CAPABILITY_KEYS, CAPABILITY_LABELS, type CapabilityStatus, type Model, type ModelProfile, type Provider } from '@/types/model'
import type { ProtocolDefinition } from '@/types/protocol'
import { REASONING_EFFORT_LABELS, REASONING_MODE_LABELS } from '@/types/reasoning'
import { formatDateTime, parseJsonInput, prettyJson } from '@/utils/format'
import { CAPABILITY_STATUS_LABELS, CAPABILITY_STATUS_TONE } from '@/utils/labels'

const route = useRoute()
const router = useRouter()
const store = useModelStore()
const toast = useToastStore()

const protocols = ref<ProtocolDefinition[]>([])
const providerSearch = ref('')
const profileSearch = ref('')
const modelSearch = ref('')
const providerFilter = ref('')
const allowedTabs = ['models', 'providers', 'profiles']

const activeTab = computed({
  get: () => {
    const tab = String(route.query.tab || 'models')
    return allowedTabs.includes(tab) ? tab : 'models'
  },
  set: (value: string) => {
    void router.replace({ query: { ...route.query, tab: value } })
  },
})

const tabs = computed(() => [
  { key: 'models', label: t('模型目录'), count: store.models.length },
  { key: 'providers', label: t('供应商'), count: store.providers.length },
  { key: 'profiles', label: t('Model Profiles'), count: store.profiles.length },
])

const providerOptions = computed(() => [
  { value: '', label: t('全部供应商') },
  ...store.providers.map((p) => ({ value: p.id, label: p.name })),
])
const providerFormOptions = computed(() => store.providers.map((p) => ({ value: p.id, label: p.name })))
const protocolOptions = computed(() => protocols.value.map((p) => ({ value: p.id, label: p.display_name })))
const protocolFormOptions = computed(() => [{ value: '', label: t('通用（不绑定协议）') }, ...protocolOptions.value])

const providerName = (id: string) => store.providers.find((p) => p.id === id)?.name || id

const filteredModels = computed(() => {
  const q = modelSearch.value.trim().toLowerCase()
  return store.models.filter((m) => {
    if (providerFilter.value && m.provider_id !== providerFilter.value) return false
    if (!q) return true
    return `${m.display_name} ${m.model_name} ${m.provider_name || ''} ${m.protocols.join(' ')}`.toLowerCase().includes(q)
  })
})
const orderedModels = useTimeOrder(filteredModels, (model) => model.updated_at || model.created_at)

const filteredProviders = computed(() => {
  const q = providerSearch.value.trim().toLowerCase()
  return store.providers.filter((p) => {
    if (!q) return true
    return `${p.name} ${p.base_url} ${p.authentication_type} ${p.supported_protocols.join(' ')}`.toLowerCase().includes(q)
  })
})
const orderedProviders = useTimeOrder(filteredProviders, (provider) => provider.updated_at || provider.created_at)

const filteredProfiles = computed(() => {
  const q = profileSearch.value.trim().toLowerCase()
  return store.profiles.filter((p) => {
    if (!q) return true
    return `${p.name} ${p.description} ${p.protocol || ''}`.toLowerCase().includes(q)
  })
})
const orderedProfiles = useTimeOrder(filteredProfiles, (profile) => profile.updated_at || profile.created_at)

const primaryLabel = computed(() => {
  if (activeTab.value === 'providers') return t('新增供应商')
  if (activeTab.value === 'profiles') return t('新建 Profile')
  return t('新建模型')
})

onMounted(async () => {
  await Promise.all([store.fetch(true), loadProtocols()])
})

async function loadProtocols() {
  try {
    protocols.value = await protocolService.list()
  } catch (err) {
    toast.error(t('读取协议注册表失败'), apiErrorMessage(err))
  }
}

watch(
  () => route.query.new,
  (v) => {
    if (route.name !== 'models') return
    if (v === 'model') openModel()
    if (v === 'provider') openProvider()
    if (v === 'profile') openProfile()
  },
)

function primaryAction() {
  if (activeTab.value === 'providers') openProvider()
  else if (activeTab.value === 'profiles') openProfile()
  else openModel()
}

function capabilityTone(status: string): any {
  return (CAPABILITY_STATUS_TONE[status] as any) || 'muted'
}

function audioStatus(model: Model): CapabilityStatus {
  const input = model.capabilities?.audio_input ?? 'unknown'
  const output = model.capabilities?.audio_output ?? 'unknown'
  if (input === 'supported' || output === 'supported') return 'supported'
  if (input === 'unsupported' && output === 'unsupported') return 'unsupported'
  return 'unknown'
}

// ---------------------------------------------------------------------------
// Model dialog
// ---------------------------------------------------------------------------
const modelDialog = ref(false)
const editingModel = ref<Model | null>(null)
const savingModel = ref(false)
const modelForm = reactive({
  provider_id: '', model_name: '', display_name: '', protocols: [] as string[],
  status: 'enabled', context_length: '', max_output_tokens: '',
})
const capabilityForm = reactive<Record<string, string>>({})

function resetCapabilities() {
  for (const key of CAPABILITY_KEYS) capabilityForm[key] = 'unknown'
}

function openModel() {
  editingModel.value = null
  modelForm.provider_id = store.providers[0]?.id || ''
  modelForm.model_name = ''
  modelForm.display_name = ''
  modelForm.protocols = []
  modelForm.status = 'enabled'
  modelForm.context_length = ''
  modelForm.max_output_tokens = ''
  resetCapabilities()
  modelDialog.value = true
}

function editModel(m: Model) {
  editingModel.value = m
  modelForm.provider_id = m.provider_id
  modelForm.model_name = m.model_name
  modelForm.display_name = m.display_name
  modelForm.protocols = [...m.protocols]
  modelForm.status = m.status
  modelForm.context_length = m.context_length === null ? '' : String(m.context_length)
  modelForm.max_output_tokens = m.max_output_tokens === null ? '' : String(m.max_output_tokens)
  resetCapabilities()
  for (const key of CAPABILITY_KEYS) capabilityForm[key] = m.capabilities?.[key] || 'unknown'
  modelDialog.value = true
}

function toggleModelProtocol(id: string) {
  modelForm.protocols = modelForm.protocols.includes(id)
    ? modelForm.protocols.filter((p) => p !== id)
    : [...modelForm.protocols, id]
}

function optionalInt(text: string): number | null {
  if (text.trim() === '') return null
  const n = Number(text)
  return Number.isFinite(n) ? Math.round(n) : null
}

async function saveModel() {
  if (!modelForm.provider_id) {
    toast.error(t('请选择供应商'))
    return
  }
  if (!modelForm.model_name.trim()) {
    toast.error(t('模型名称不能为空'))
    return
  }
  savingModel.value = true
  try {
    const base = {
      provider_id: modelForm.provider_id,
      model_name: modelForm.model_name.trim(),
      display_name: modelForm.display_name.trim() || modelForm.model_name.trim(),
      protocols: modelForm.protocols,
      status: modelForm.status,
      context_length: optionalInt(modelForm.context_length),
      max_output_tokens: optionalInt(modelForm.max_output_tokens),
    }
    if (editingModel.value) {
      await modelService.updateModel(editingModel.value.id, base)
      toast.success(t('模型已更新'), base.display_name)
    } else {
      await modelService.createModel({ ...base, capabilities: { ...capabilityForm } })
      toast.success(t('模型已创建'), base.display_name)
    }
    modelDialog.value = false
    await store.fetch(true)
  } catch (err) {
    toast.error(t('保存模型失败'), apiErrorMessage(err))
  } finally {
    savingModel.value = false
  }
}

// ---------------------------------------------------------------------------
// Provider dialog
// ---------------------------------------------------------------------------
const providerDialog = ref(false)
const editingProvider = ref<Provider | null>(null)
const savingProvider = ref(false)
const providerForm = reactive({
  name: '', base_url: '', authentication_type: 'bearer', enabled: true,
  supported_protocols: [] as string[], api_key: '', clear_credential: false,
})

function openProvider() {
  editingProvider.value = null
  providerForm.name = ''
  providerForm.base_url = ''
  providerForm.authentication_type = 'bearer'
  providerForm.enabled = true
  providerForm.supported_protocols = []
  providerForm.api_key = ''
  providerForm.clear_credential = false
  providerDialog.value = true
}

function editProvider(p: Provider) {
  editingProvider.value = p
  providerForm.name = p.name
  providerForm.base_url = p.base_url
  providerForm.authentication_type = p.authentication_type
  providerForm.enabled = p.enabled
  providerForm.supported_protocols = [...p.supported_protocols]
  providerForm.api_key = ''
  providerForm.clear_credential = false
  providerDialog.value = true
}

function toggleProviderProtocol(id: string) {
  providerForm.supported_protocols = providerForm.supported_protocols.includes(id)
    ? providerForm.supported_protocols.filter((p) => p !== id)
    : [...providerForm.supported_protocols, id]
}

async function saveProvider() {
  if (!providerForm.name.trim()) {
    toast.error(t('供应商名称不能为空'))
    return
  }
  savingProvider.value = true
  try {
    const payload: any = {
      name: providerForm.name.trim(),
      base_url: providerForm.base_url.trim(),
      authentication_type: providerForm.authentication_type,
      enabled: providerForm.enabled,
      supported_protocols: providerForm.supported_protocols,
    }
    if (providerForm.api_key.trim()) payload.api_key = providerForm.api_key.trim()
    if (providerForm.clear_credential) payload.clear_credential = true
    if (editingProvider.value) {
      delete payload.clear_credential
      if (providerForm.clear_credential) payload.clear_credential = true
      await modelService.updateProvider(editingProvider.value.id, payload)
      toast.success(t('供应商已更新'), payload.name)
    } else {
      delete payload.clear_credential
      await modelService.createProvider(payload)
      toast.success(t('供应商已创建'), payload.name)
    }
    providerDialog.value = false
    await store.fetch(true)
  } catch (err) {
    toast.error(t('保存供应商失败'), apiErrorMessage(err))
  } finally {
    savingProvider.value = false
  }
}

// ---------------------------------------------------------------------------
// Profile dialog
// ---------------------------------------------------------------------------
const profileDialog = ref(false)
const editingProfile = ref<ModelProfile | null>(null)
const savingProfile = ref(false)
const profileForm = reactive({ name: '', description: '', protocol: '', config: '{\n  \n}' })

const authOptions = [
  { value: 'bearer', label: t('Bearer Token') },
  { value: 'x-api-key', label: t('x-api-key header') },
  { value: 'x-goog-api-key', label: t('x-goog-api-key header') },
  { value: 'custom', label: t('自定义 / 其他') },
]
const profileProtocolOptions = protocolFormOptions

function openProfile() {
  editingProfile.value = null
  profileForm.name = ''
  profileForm.description = ''
  profileForm.protocol = ''
  profileForm.config = '{\n  "temperature": 0.7,\n  "reasoning": {\n    "enabled": true,\n    "mode": "provider_default",\n    "effort": "provider_default",\n    "summary": "auto"\n  }\n}'
  profileDialog.value = true
}

function editProfile(p: ModelProfile) {
  editingProfile.value = p
  profileForm.name = p.name
  profileForm.description = p.description
  profileForm.protocol = p.protocol || ''
  profileForm.config = prettyJson(p.config)
  profileDialog.value = true
}

async function saveProfile() {
  if (!profileForm.name.trim()) {
    toast.error(t('Profile 名称不能为空'))
    return
  }
  let config: unknown
  try {
    config = parseJsonInput(profileForm.config, 'Profile Config')
  } catch (err) {
    toast.error((err as Error).message)
    return
  }
  if (!config || typeof config !== 'object' || Array.isArray(config)) {
    toast.error(t('Profile Config 必须是 JSON 对象'))
    return
  }
  savingProfile.value = true
  try {
    if (editingProfile.value) {
      await modelService.updateProfile(editingProfile.value.id, {
        name: profileForm.name.trim(), description: profileForm.description, protocol: profileForm.protocol, config: config as Record<string, any>,
      })
      toast.success(t('Profile 已更新'), profileForm.name.trim())
    } else {
      await modelService.createProfile({
        name: profileForm.name.trim(), description: profileForm.description,
        protocol: profileForm.protocol || null, config: config as Record<string, any>,
      })
      toast.success(t('Profile 已创建'), profileForm.name.trim())
    }
    profileDialog.value = false
    await store.fetch(true)
  } catch (err) {
    toast.error(t('保存 Profile 失败'), apiErrorMessage(err))
  } finally {
    savingProfile.value = false
  }
}

async function duplicateProfile(p: ModelProfile) {
  try {
    const copy = await modelService.duplicateProfile(p.id)
    await store.fetch(true)
    toast.success(t('Profile 已复制'), copy.name)
  } catch (err) {
    toast.error(t('复制 Profile 失败'), apiErrorMessage(err))
  }
}

function reasoningSummary(config: Record<string, any> | undefined): string[] {
  const r = config?.reasoning
  if (!r) return []
  const out: string[] = []
  out.push(t('模式 {0}', REASONING_MODE_LABELS[r.mode] || r.mode || '—'))
  out.push(t('强度 {0}', REASONING_EFFORT_LABELS[r.effort] || r.effort || '—'))
  if (r.summary && r.summary !== 'none') out.push(t('摘要 {0}', r.summary))
  return out
}

function profileParamChips(p: ModelProfile): string[] {
  const out: string[] = []
  const c = p.config || {}
  if (c.temperature !== undefined) out.push(`temperature ${c.temperature}`)
  if (c.top_p !== undefined) out.push(`top_p ${c.top_p}`)
  if (c.max_tokens !== undefined) out.push(`max_tokens ${c.max_tokens}`)
  if (c.parallel_tool_calls !== undefined) out.push(`parallel_tool_calls ${c.parallel_tool_calls}`)
  return out
}

// ---------------------------------------------------------------------------
// Delete
// ---------------------------------------------------------------------------
interface DeleteRequest {
  kind: 'model' | 'provider' | 'profile'
  id: string
  label: string
}

const deleteRequest = ref<DeleteRequest | null>(null)
const deleting = ref(false)

const deleteMessage = computed(() => {
  const r = deleteRequest.value
  if (!r) return ''
  if (r.kind === 'model') return t('确定删除模型「{0}」吗？', r.label)
  if (r.kind === 'provider') return t('确定删除供应商「{0}」吗？', r.label)
  return t('确定删除 Profile「{0}」吗？', r.label)
})

const deleteDetail = computed(() => {
  const r = deleteRequest.value
  if (!r) return ''
  if (r.kind === 'provider') return t('该供应商下的模型与运行记录不会被删除；删除后已保存的密钥引用也会保留供审计，但供应商不再出现在列表中。')
  return t('删除采用软删除；关联历史运行记录不会被修改。')
})

async function confirmDelete() {
  if (!deleteRequest.value) return
  deleting.value = true
  const req = deleteRequest.value
  try {
    if (req.kind === 'model') await modelService.removeModel(req.id)
    else if (req.kind === 'provider') await modelService.removeProvider(req.id)
    else await modelService.removeProfile(req.id)
    deleteRequest.value = null
    await store.fetch(true)
    toast.success(t('已删除'), req.label)
  } catch (err) {
    toast.error(t('删除失败'), apiErrorMessage(err))
  } finally {
    deleting.value = false
  }
}

function openDetail(m: Model) {
  void router.push(`/models/${m.id}`)
}

function viewProtocol(protocol: ProtocolDefinition) {
  void router.push({ path: '/protocols', query: { section: 'adapters', protocol: protocol.id } })
}

useLiveRefresh(
  async () => {
    await Promise.all([store.fetch(true), loadProtocols()])
  },
  {
    enabled: () =>
      !store.loading &&
      !modelDialog.value &&
      !providerDialog.value &&
      !profileDialog.value &&
      !savingModel.value &&
      !savingProvider.value &&
      !savingProfile.value,
  },
)
</script>

<template>
  <div class="page">
    <PageHeader
      :title='t("模型中心")'
      :subtitle='t("供应商、模型目录、能力状态与 Model Profile 分离管理。能力取值统一为 supported / unsupported / unknown；不能仅凭模型名推断。")'
    >
      <template #actions>
        <BaseButton icon="refresh" :loading="store.loading" @click="store.fetch(true)">{{ t("刷新") }}</BaseButton>
        <TimeOrderToggle />
        <BaseButton variant="primary" icon="plus" @click="primaryAction">{{ primaryLabel }}</BaseButton>
      </template>
    </PageHeader>

    <ErrorBanner v-if="store.error" :message="store.error" @retry="store.fetch(true)" />

    <div class="model-tabs">
      <BaseTabs v-model="activeTab" :tabs="tabs" />
    </div>

    <!-- Models -->
    <template v-if="activeTab === 'models'">
      <div class="filter-bar">
        <div style="width: min(300px, 100%)">
          <BaseInput v-model="modelSearch" icon="search" :placeholder='t("搜索模型、协议或供应商…")' />
        </div>
        <BaseSelect v-model="providerFilter" :options="providerOptions" style="width: 190px" />
        <div class="grow" />
        <span class="muted" style="font-size: 11.5px">{{ t("显示") }} {{ filteredModels.length }} / {{ store.models.length }}</span>
      </div>

      <div v-if="store.loading && !store.models.length" class="panel" style="padding: 24px">
        <div class="loading-line"><span class="spinner" /> {{ t("正在加载模型目录…") }}</div>
      </div>
      <EmptyState
        v-else-if="!store.models.length"
        icon="cpu"
        :title='t("尚未登记模型")'
        :description='t("预设供应商已就绪。添加模型并逐项填写能力状态后，协议转换、Profile 选择与参数校验才有可靠依据。")'
      >
        <BaseButton variant="primary" icon="plus" @click="openModel">{{ t("登记第一个模型") }}</BaseButton>
      </EmptyState>
      <EmptyState v-else-if="!filteredModels.length" icon="search" :title='t("没有匹配的模型")' :description='t("调整搜索关键词或供应商筛选。")'>
        <BaseButton icon="x" @click="modelSearch = ''; providerFilter = ''">{{ t("清除筛选") }}</BaseButton>
      </EmptyState>

      <div v-else class="table-wrap">
        <table class="data-table model-table">
          <thead>
            <tr>
              <th style="min-width: 190px">{{ t("模型") }}</th>
              <th>{{ t("供应商") }}</th>
              <th style="min-width: 150px">{{ t("协议") }}</th>
              <th>{{ t("Reasoning") }}</th>
              <th>{{ t("Tool Calling") }}</th>
              <th>{{ t("Vision") }}</th>
              <th>{{ t("Audio") }}</th>
              <th>{{ t("Streaming") }}</th>
              <th>{{ t("Status") }}</th>
              <th style="width: 88px"></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="m in orderedModels" :key="m.id" class="row-click" @click="openDetail(m)">
              <td>
                <div class="model-name-cell">
                  <span class="model-name-cell__icon"><Icon name="cpu" :size="14" /></span>
                  <div class="min0">
                    <div class="model-name">{{ m.display_name }}</div>
                    <div class="model-id mono">{{ m.model_name }}</div>
                  </div>
                </div>
              </td>
              <td>{{ m.provider_name || providerName(m.provider_id) }}</td>
              <td>
                <div class="row wrap gap-4">
                  <span v-for="p in m.protocols.slice(0, 2)" :key="p" class="chip chip--mono" :title="p">{{ p }}</span>
                  <span v-if="m.protocols.length > 2" class="chip chip--muted">+{{ m.protocols.length - 2 }}</span>
                  <span v-if="!m.protocols.length" class="dim">—</span>
                </div>
              </td>
              <td>
                <span class="cap-status" :class="`cap-status--${m.capabilities.reasoning || 'unknown'}`">{{ CAPABILITY_STATUS_LABELS[m.capabilities.reasoning || 'unknown'] }}</span>
              </td>
              <td>
                <span class="cap-status" :class="`cap-status--${m.capabilities.tool_calling || 'unknown'}`">{{ CAPABILITY_STATUS_LABELS[m.capabilities.tool_calling || 'unknown'] }}</span>
              </td>
              <td>
                <span class="cap-status" :class="`cap-status--${m.capabilities.vision || 'unknown'}`">{{ CAPABILITY_STATUS_LABELS[m.capabilities.vision || 'unknown'] }}</span>
              </td>
              <td>
                <span class="cap-status" :class="`cap-status--${audioStatus(m)}`">{{ CAPABILITY_STATUS_LABELS[audioStatus(m)] }}</span>
              </td>
              <td>
                <span class="cap-status" :class="`cap-status--${m.capabilities.streaming || 'unknown'}`">{{ CAPABILITY_STATUS_LABELS[m.capabilities.streaming || 'unknown'] }}</span>
              </td>
              <td>
                <BaseBadge :tone="m.status === 'enabled' ? 'success' : 'muted'" dot>{{ m.status === 'enabled' ? t('启用') : t('停用') }}</BaseBadge>
              </td>
              <td>
                <div class="row gap-2" @click.stop>
                  <button type="button" class="mini-btn" :title='t("编辑模型")' @click="editModel(m)"><Icon name="edit" :size="14" /></button>
                  <button type="button" class="mini-btn mini-btn--danger" :title='t("删除模型")' @click="deleteRequest = { kind: 'model', id: m.id, label: m.display_name }"><Icon name="trash" :size="14" /></button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="table-note"> {{ t("能力值来源于模型目录配置。可在模型详情中维护 API 版本、支持参数、文档来源与验证时间；标记为") }} <strong>{{ t("unknown") }}</strong> {{ t("的能力不会被假定为支持。") }} </div>
    </template>

    <!-- Providers -->
    <template v-else-if="activeTab === 'providers'">
      <div class="filter-bar">
        <div style="width: min(320px, 100%)">
          <BaseInput v-model="providerSearch" icon="search" :placeholder='t("搜索供应商、Base URL 或协议…")' />
        </div>
        <div class="grow" />
        <span class="muted" style="font-size: 11.5px">{{ filteredProviders.length }} {{ t("个供应商 · API Key 仅保存于操作系统凭据存储") }}</span>
      </div>
      <div v-if="!filteredProviders.length" class="panel"><EmptyState icon="cpu" :title='t("没有匹配的供应商")' :description='t("清除筛选，或新增一个兼容服务。")' compact /></div>
      <div v-else class="provider-grid">
        <article v-for="p in orderedProviders" :key="p.id" class="provider-card panel">
          <div class="row-between">
            <div class="row gap-8">
              <span class="provider-card__icon"><Icon name="globe" :size="16" /></span>
              <div class="min0">
                <h3>{{ p.name }}</h3>
                <div class="provider-card__id mono">{{ p.id }}</div>
              </div>
            </div>
            <BaseBadge :tone="p.enabled ? 'success' : 'muted'" dot>{{ p.enabled ? t('启用') : t('停用') }}</BaseBadge>
          </div>
          <div class="provider-card__url mono" :title="p.base_url">{{ p.base_url || t('未配置 Base URL') }}</div>
          <div class="provider-card__row">
            <span class="dim">{{ t("认证方式") }}</span>
            <span class="mono">{{ p.authentication_type }}</span>
          </div>
          <div class="provider-card__row">
            <span class="dim">{{ t("凭据") }}</span>
            <span>
              <span v-if="p.has_credential" class="row gap-4 success-text" style="font-size: 11.5px"><Icon name="shield" :size="12" /> {{ t("已保存引用") }}</span>
              <span v-else class="dim">{{ t("未配置 API Key") }}</span>
            </span>
          </div>
          <div class="provider-card__row">
            <span class="dim">{{ t("模型数") }}</span>
            <span>{{ p.model_count ?? store.models.filter((m) => m.provider_id === p.id).length }}</span>
          </div>
          <div class="provider-card__protocols">
            <span v-for="proto in p.supported_protocols" :key="proto" class="chip chip--mono">{{ proto }}</span>
            <span v-if="!p.supported_protocols.length" class="dim">{{ t("未声明协议") }}</span>
          </div>
          <div class="provider-card__foot">
            <span class="dim">{{ formatDateTime(p.updated_at) }}</span>
            <div class="row gap-4">
              <BaseButton size="sm" icon="edit" @click="editProvider(p)">{{ t("编辑") }}</BaseButton>
              <button type="button" class="mini-btn mini-btn--danger" :title='t("删除供应商")' @click="deleteRequest = { kind: 'provider', id: p.id, label: p.name }"><Icon name="trash" :size="14" /></button>
            </div>
          </div>
        </article>
      </div>
      <div class="callout callout--info mt-16">
        <Icon name="shield" :size="14" />
        <span>{{ t("供应商 API Key 通过系统凭据存储（Windows Credential Manager 等）保存，数据库仅保留") }} <code class="code-inline">credential_ref</code>{{ t("，接口永不返回密钥明文。") }}</span>
      </div>
    </template>

    <!-- Profiles -->
    <template v-else>
      <div class="filter-bar">
        <div style="width: min(320px, 100%)">
          <BaseInput v-model="profileSearch" icon="search" :placeholder='t("搜索 Profile 名称或描述…")' />
        </div>
        <div class="grow" />
        <span class="muted" style="font-size: 11.5px">{{ filteredProfiles.length }} {{ t("个 Profile · 系统预置可复制后修改") }}</span>
      </div>
      <div v-if="!filteredProfiles.length" class="panel"><EmptyState icon="sparkles" :title='t("没有匹配的 Profile")' :description='t("调整搜索关键词，或创建自定义 Profile。")' compact /></div>
      <div v-else class="profile-grid">
        <article v-for="p in orderedProfiles" :key="p.id" class="profile-card panel">
          <div class="row-between">
            <div class="row gap-6 min0">
              <h3 class="truncate">{{ p.name }}</h3>
              <BaseBadge :tone="p.is_system ? 'accent' : 'purple'">{{ p.is_system ? t('系统预置') : t('自定义') }}</BaseBadge>
            </div>
            <div class="row gap-2">
              <button type="button" class="mini-btn" :title='t("复制 Profile")' @click="duplicateProfile(p)"><Icon name="copy" :size="14" /></button>
              <button type="button" class="mini-btn" :title='t("编辑 Profile")' @click="editProfile(p)"><Icon name="edit" :size="14" /></button>
              <button v-if="!p.is_system" type="button" class="mini-btn mini-btn--danger" :title='t("删除 Profile")' @click="deleteRequest = { kind: 'profile', id: p.id, label: p.name }"><Icon name="trash" :size="14" /></button>
            </div>
          </div>
          <p class="profile-card__desc">{{ p.description || t('暂无描述') }}</p>
          <div class="row wrap gap-4">
            <span class="chip">{{ p.protocol || t('通用协议') }}</span>
            <span v-for="item in reasoningSummary(p.config)" :key="item" class="chip chip--purple">{{ item }}</span>
          </div>
          <div v-if="profileParamChips(p).length" class="profile-card__params">
            <span v-for="item in profileParamChips(p)" :key="item" class="chip chip--mono">{{ item }}</span>
          </div>
          <div class="profile-card__foot">
            <span class="dim">{{ t("参数是统一起点，不保证跨供应商完全等价") }}</span>
          </div>
        </article>
      </div>
    </template>

    <!-- Model dialog -->
    <BaseDialog
      v-model="modelDialog"
      :title="editingModel ? t('编辑模型') : t('登记模型')"
      :subtitle="editingModel ? t('修改模型基础信息；能力明细请在模型详情中维护') : t('能力初始值默认 unknown，请根据真实模型与协议验证后填写')"
      size="lg"
    >
      <div class="form-grid">
        <div class="field">
          <label class="field-label">{{ t("供应商") }} <span class="danger-text">*</span></label>
          <BaseSelect v-model="modelForm.provider_id" :options="providerFormOptions" :placeholder='t("选择供应商")' />
        </div>
        <div class="field">
          <label class="field-label">{{ t("状态") }}</label>
          <BaseSelect v-model="modelForm.status" :options="[{ value: 'enabled', label: t('启用') }, { value: 'disabled', label: t('停用') }]" />
        </div>
        <div class="field">
          <label class="field-label">{{ t("模型名 (model_name)") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="modelForm.model_name" :placeholder='t("例如 deepseek-chat")' mono data-autofocus />
        </div>
        <div class="field">
          <label class="field-label">{{ t("显示名称") }}</label>
          <BaseInput v-model="modelForm.display_name" :placeholder='t("列表和 UI 中显示")' />
        </div>
        <div class="field">
          <label class="field-label">{{ t("上下文长度") }}</label>
          <BaseInput v-model="modelForm.context_length" type="number" min="0" :placeholder='t("tokens，可留空")' />
        </div>
        <div class="field">
          <label class="field-label">{{ t("最大输出长度") }}</label>
          <BaseInput v-model="modelForm.max_output_tokens" type="number" min="0" :placeholder='t("tokens，可留空")' />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("支持的协议") }}</label>
          <div class="check-grid">
            <BaseCheckbox
              v-for="p in protocols"
              :key="p.id"
              :model-value="modelForm.protocols.includes(p.id)"
              :label="p.display_name"
              @update:model-value="toggleModelProtocol(p.id)"
            />
          </div>
        </div>
        <div v-if="!editingModel" class="field span-2">
          <label class="field-label">{{ t("能力初始状态（详细 API 版本与来源在模型详情编辑）") }}</label>
          <div class="capability-form-grid">
            <div v-for="key in CAPABILITY_KEYS" :key="key" class="field">
              <label class="field-label">{{ CAPABILITY_LABELS[key] }}</label>
              <BaseSelect
                v-model="capabilityForm[key]"
                :options="[
                  { value: 'unknown', label: t('未知 unknown') },
                  { value: 'supported', label: t('支持 supported') },
                  { value: 'unsupported', label: t('不支持 unsupported') },
                ]"
              />
            </div>
          </div>
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="savingModel" @click="modelDialog = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="savingModel" icon="save" @click="saveModel">
          {{ editingModel ? t('保存修改') : t('创建模型') }}
        </BaseButton>
      </template>
    </BaseDialog>

    <!-- Provider dialog -->
    <BaseDialog
      v-model="providerDialog"
      :title="editingProvider ? t('编辑供应商') : t('新增供应商')"
      :subtitle='t("供应商与协议分离；可同时声明多个受支持协议")'
      size="md"
    >
      <div class="form-grid">
        <div class="field">
          <label class="field-label">{{ t("名称") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="providerForm.name" :placeholder='t("例如：本地 vLLM")' data-autofocus />
        </div>
        <div class="field">
          <label class="field-label">{{ t("认证方式") }}</label>
          <BaseSelect v-model="providerForm.authentication_type" :options="authOptions" />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("Base URL") }}</label>
          <BaseInput v-model="providerForm.base_url" :placeholder='t("https://api.example.com")' mono />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("支持的协议") }}</label>
          <div class="check-grid">
            <BaseCheckbox
              v-for="p in protocols"
              :key="p.id"
              :model-value="providerForm.supported_protocols.includes(p.id)"
              :label="p.display_name"
              @update:model-value="toggleProviderProtocol(p.id)"
            />
          </div>
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("API Key") }} {{ editingProvider ? t('（留空表示保持不变）') : '' }}</label>
          <BaseInput v-model="providerForm.api_key" type="password" autocomplete="off" :placeholder='t("保存到操作系统凭据存储，不写入 SQLite")' mono />
          <div class="field-hint">{{ t("API Key 只在提交时发送一次；数据库仅保存 credential_ref。") }}</div>
        </div>
        <div class="field span-2">
          <div class="row-between">
            <label class="field-label">{{ t("启用供应商") }}</label>
            <BaseSwitch v-model="providerForm.enabled" :label='t("启用供应商")' />
          </div>
          <BaseCheckbox v-if="editingProvider && editingProvider.has_credential" v-model="providerForm.clear_credential" :label='t("清除已保存的 API Key 引用")' />
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="savingProvider" @click="providerDialog = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="savingProvider" icon="save" @click="saveProvider">
          {{ editingProvider ? t('保存修改') : t('创建供应商') }}
        </BaseButton>
      </template>
    </BaseDialog>

    <!-- Profile dialog -->
    <BaseDialog
      v-model="profileDialog"
      :title="editingProfile ? t('编辑 Model Profile') : t('新建 Model Profile')"
      :subtitle='t("Profile 是跨供应商请求的统一配置起点；参数等价性必须由协议适配器与能力校验确认")'
      size="lg"
    >
      <div class="form-grid">
        <div class="field">
          <label class="field-label">{{ t("Profile 名称") }} <span class="danger-text">*</span></label>
          <BaseInput v-model="profileForm.name" :placeholder='t("例如：Code Review Agent")' data-autofocus />
        </div>
        <div class="field">
          <label class="field-label">{{ t("协议绑定") }}</label>
          <BaseSelect v-model="profileForm.protocol" :options="profileProtocolOptions" />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("描述") }}</label>
          <BaseInput v-model="profileForm.description" :placeholder='t("用途、适用模型与注意事项")' />
        </div>
        <div class="field span-2">
          <label class="field-label">{{ t("参数配置（JSON）") }}</label>
          <BaseTextarea v-model="profileForm.config" :rows="13" mono />
          <div class="field-hint">{{ t("统一字段：temperature、top_p、max_tokens、tools、parallel_tool_calls、reasoning{enabled,mode,effort,budget_tokens,summary,visibility}。未经验证的供应商参数不会自动发送。") }}</div>
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="savingProfile" @click="profileDialog = false">{{ t("取消") }}</BaseButton>
        <BaseButton variant="primary" :loading="savingProfile" icon="save" @click="saveProfile">
          {{ editingProfile ? t('保存修改') : t('创建 Profile') }}
        </BaseButton>
      </template>
    </BaseDialog>

    <ConfirmDialog
      :model-value="!!deleteRequest"
      :title='t("确认删除")'
      :message="deleteMessage"
      :detail="deleteDetail"
      :confirm-label='t("删除")'
      danger
      :loading="deleting"
      @update:model-value="!$event && (deleteRequest = null)"
      @confirm="confirmDelete"
    />
  </div>
</template>

<style scoped lang="scss">
.model-tabs {
  margin-bottom: 14px;
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.table-note {
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.6;
  margin-top: 10px;
}

.table-note strong {
  color: var(--text-2);
}

.model-table th,
.model-table td {
  white-space: nowrap;
}

.model-table td {
  vertical-align: middle;
}

.row-click {
  cursor: pointer;
}

.model-name-cell {
  display: flex;
  align-items: center;
  gap: 9px;
  min-width: 0;
}

.model-name-cell__icon {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  display: grid;
  place-items: center;
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  color: var(--accent-strong);
  flex-shrink: 0;
}

.model-name {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text-1);
}

.model-id {
  color: var(--text-4);
  font-size: 10.5px;
  margin-top: 1px;
}

.cap-status {
  display: inline-flex;
  align-items: center;
  height: 19px;
  padding: 0 6px;
  border-radius: 4px;
  font-size: 10.5px;
  font-weight: 550;
  border: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--text-3);
}

.cap-status--supported {
  color: var(--success);
  background: var(--success-soft);
  border-color: var(--success-border);
}

.cap-status--unsupported {
  color: var(--danger);
  background: var(--danger-soft);
  border-color: var(--danger-border);
}

.cap-status--unknown {
  color: var(--text-4);
  background: transparent;
  border-color: var(--border-subtle);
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

.gap-2 { gap: 2px; }

.provider-grid,
.profile-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 12px;
}

.provider-card,
.profile-card {
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.provider-card__icon {
  width: 32px;
  height: 32px;
  border-radius: 7px;
  display: grid;
  place-items: center;
  background: var(--surface-3);
  border: 1px solid var(--border);
  color: var(--text-2);
  flex-shrink: 0;
}

.provider-card h3,
.profile-card h3 {
  font-size: 13.5px;
  font-weight: 650;
  color: var(--text-1);
}

.provider-card__id {
  font-size: 10px;
  color: var(--text-4);
  margin-top: 1px;
}

.provider-card__url {
  background: var(--code-bg);
  border: 1px solid var(--code-border);
  border-radius: 5px;
  padding: 7px 9px;
  color: var(--text-2);
  font-size: 11.5px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.provider-card__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 11.5px;
  color: var(--text-2);
}

.provider-card__protocols {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  min-height: 20px;
}

.provider-card__foot,
.profile-card__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 2px;
  padding-top: 10px;
  border-top: 1px solid var(--border-subtle);
  font-size: 10.5px;
}

.profile-card__desc {
  color: var(--text-2);
  font-size: 12px;
  line-height: 1.6;
  min-height: 38px;
}

.profile-card__params {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.profile-card__foot {
  margin-top: auto;
  color: var(--text-4);
  font-size: 10.5px;
}

.check-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(165px, 1fr));
  gap: 8px 14px;
  padding: 10px;
  background: var(--surface-inset);
  border: 1px solid var(--border-subtle);
  border-radius: 6px;
}

.capability-form-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
  gap: 10px;
}
</style>
