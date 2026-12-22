<script setup lang="ts">
import { t } from '@/i18n'

import { computed, nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import BaseDialog from '@/components/base/BaseDialog.vue'
import Icon from '@/components/base/Icon.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import { systemService } from '@/services/system.service'
import { apiErrorMessage } from '@/services/http'
import type { GlobalSearch } from '@/types/api'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ (e: 'update:modelValue', value: boolean): void }>()

const router = useRouter()
const query = ref('')
const loading = ref(false)
const error = ref('')
const result = ref<GlobalSearch | null>(null)
const inputEl = ref<HTMLInputElement | null>(null)
const activeIndex = ref(-1)
let timer: number | undefined
let requestSeq = 0

interface FlatResult {
  kind: 'message' | 'knowledge' | 'project'
  key: string
  title: string
  subtitle: string
  meta: string
  icon: string
  snippet?: string
  go: () => void
}

const flat = computed<FlatResult[]>(() => {
  const r = result.value
  if (!r) return []
  const out: FlatResult[] = []
  for (const item of r.conversations ?? []) {
    out.push({
      kind: 'message',
      key: `m-${item.message_id}`,
      title: item.snippet || item.conversation_title,
      subtitle: item.conversation_title,
      meta: `${item.role}/${item.channel} · ${formatDateTime(item.created_at)}`,
      icon: 'message',
      go: () => router.push({ path: `/conversations/${item.conversation_id}`, query: { message: item.message_id } }),
    })
  }
  for (const item of r.knowledge ?? []) {
    out.push({
      kind: 'knowledge',
      key: `k-${item.id}`,
      title: item.title,
      subtitle: item.project_name || item.category,
      meta: `${item.category} · ${item.status}`,
      icon: 'book',
      go: () => router.push({ path: '/knowledge', query: { open: item.id } }),
    })
  }
  for (const item of r.projects ?? []) {
    out.push({
      kind: 'project',
      key: `p-${item.id}`,
      title: item.name,
      subtitle: item.description || t('暂无描述'),
      meta: t('项目 · {0}', item.status),
      icon: 'folder',
      go: () => router.push(`/projects/${item.id}`),
    })
  }
  return out
})

const grouped = computed<Array<{ key: string; label: string; items: any[] }>>(() => {
  const r = result.value
  return [
    { key: 'conversations', label: t('消息'), items: (r?.conversations ?? []).map((m, i) => ({ ...m, flatIndex: i })) as any[] },
    {
      key: 'knowledge',
      label: t('知识'),
      items: (r?.knowledge ?? []).map((k, i) => ({
        ...k,
        flatIndex: (r?.conversations?.length ?? 0) + i,
      })) as any[],
    },
    {
      key: 'projects',
      label: t('项目'),
      items: (r?.projects ?? []).map((p, i) => ({
        ...p,
        flatIndex: (r?.conversations?.length ?? 0) + (r?.knowledge?.length ?? 0) + i,
      })) as any[],
    },
  ].filter((g) => g.items.length > 0)
})

function schedule() {
  if (timer) window.clearTimeout(timer)
  const q = query.value.trim()
  error.value = ''
  if (!q) {
    result.value = null
    loading.value = false
    return
  }
  loading.value = true
  timer = window.setTimeout(async () => {
    const seq = ++requestSeq
    try {
      const res = await systemService.search(q, 8)
      if (seq !== requestSeq) return
      result.value = res
    } catch (err) {
      if (seq !== requestSeq) return
      error.value = apiErrorMessage(err)
      result.value = null
    } finally {
      if (seq === requestSeq) loading.value = false
    }
  }, 220)
}

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    query.value = ''
    result.value = null
    error.value = ''
    activeIndex.value = -1
    await nextTick()
    inputEl.value?.focus()
  },
)

watch(query, () => {
  activeIndex.value = -1
  schedule()
})

function move(delta: number) {
  if (!flat.value.length) return
  activeIndex.value = (activeIndex.value + delta + flat.value.length) % flat.value.length
  const el = document.querySelector<HTMLElement>(`[data-search-index="${activeIndex.value}"]`)
  el?.scrollIntoView({ block: 'nearest' })
}

function choose(item: FlatResult) {
  emit('update:modelValue', false)
  void item.go()
}

function onEnter() {
  if (activeIndex.value >= 0 && flat.value[activeIndex.value]) {
    choose(flat.value[activeIndex.value])
  } else if (flat.value[0]) {
    choose(flat.value[0])
  }
}

function groupedKey(kind: string, item: any): string {
  if (kind === 'conversations') return `c-${item.message_id}`
  return `g-${item.id}`
}
</script>

<template>
  <BaseDialog
    :model-value="modelValue"
    width="760px"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <template #default>
      <div class="search-dialog">
        <div class="search-hero">
          <Icon name="search" :size="16" class="search-hero__icon" />
          <input
            ref="inputEl"
            v-model="query"
            class="search-hero__input"
            :placeholder='t("搜索项目、对话、知识与消息…")'
            autocomplete="off"
            spellcheck="false"
            @keydown.down.prevent="move(1)"
            @keydown.up.prevent="move(-1)"
            @keydown.enter.prevent="onEnter"
          />
          <span v-if="loading" class="spinner" />
          <button v-else-if="query" type="button" class="search-clear" :aria-label='t("清空")' @click="query = ''">
            <Icon name="x" :size="14" />
          </button>
        </div>
        <div class="search-body scroll-y">
          <div v-if="!query.trim()" class="search-idle">
            <div class="search-idle__hint"><Icon name="info" :size="14" /> {{ t("输入关键词后，将在当前 SQLite 数据库中检索") }}</div>
            <div class="search-idle__chips">
              <span class="chip">{{ t("对话消息全文 (FTS5 trigram)") }}</span>
              <span class="chip">{{ t("知识标题与内容") }}</span>
              <span class="chip">{{ t("项目名称与描述") }}</span>
            </div>
            <div class="search-keys">
              <span><kbd>↑</kbd><kbd>↓</kbd> {{ t("选择") }}</span>
              <span><kbd>{{ t("Enter") }}</kbd> {{ t("打开") }}</span>
              <span><kbd>{{ t("Esc") }}</kbd> {{ t("关闭") }}</span>
            </div>
          </div>
          <div v-else-if="error" class="error-banner">
            <span>{{ error }}</span>
          </div>
          <div v-else-if="!loading && result && !flat.length">
            <EmptyState icon="search" :title='t("没有匹配结果")' :description='t("尝试更换关键词，或检查对应项目是否已导入/创建。")' compact />
          </div>
          <template v-else-if="result">
            <section v-for="group in grouped" :key="group.key" class="result-group">
              <div class="result-group__label">{{ group.label }}</div>
              <template v-if="group.key === 'conversations'">
                <button
                  v-for="item in group.items"
                  :key="groupedKey(group.key, item)"
                  type="button"
                  class="result-item"
                  :class="{ 'is-active': activeIndex === item.flatIndex }"
                  :data-search-index="item.flatIndex"
                  @mouseenter="activeIndex = item.flatIndex"
                  @click="choose(flat[item.flatIndex])"
                >
                  <span class="result-item__icon"><Icon name="message" :size="14" /></span>
                  <span class="result-item__main">
                    <span class="result-item__title">{{ item.conversation_title }}</span>
                    <span class="result-item__snippet">{{ item.snippet || item.content }}</span>
                  </span>
                  <span class="result-item__meta">{{ item.role }}/{{ item.channel }}</span>
                </button>
              </template>
              <template v-else-if="group.key === 'knowledge'">
                <button
                  v-for="item in group.items"
                  :key="groupedKey(group.key, item)"
                  type="button"
                  class="result-item"
                  :class="{ 'is-active': activeIndex === item.flatIndex }"
                  :data-search-index="item.flatIndex"
                  @mouseenter="activeIndex = item.flatIndex"
                  @click="choose(flat[item.flatIndex])"
                >
                  <span class="result-item__icon"><Icon name="book" :size="14" /></span>
                  <span class="result-item__main">
                    <span class="result-item__title">{{ item.title }}</span>
                    <span class="result-item__snippet">{{ item.content }}</span>
                  </span>
                  <span class="result-item__meta">{{ item.category }} · {{ item.status }}</span>
                </button>
              </template>
              <template v-else>
                <button
                  v-for="item in group.items"
                  :key="groupedKey(group.key, item)"
                  type="button"
                  class="result-item"
                  :class="{ 'is-active': activeIndex === item.flatIndex }"
                  :data-search-index="item.flatIndex"
                  @mouseenter="activeIndex = item.flatIndex"
                  @click="choose(flat[item.flatIndex])"
                >
                  <span class="result-item__icon"><Icon name="folder" :size="14" /></span>
                  <span class="result-item__main">
                    <span class="result-item__title">{{ item.name }}</span>
                    <span class="result-item__snippet">{{ item.description || t('暂无描述') }}</span>
                  </span>
                  <span class="result-item__meta">{{ item.status }}</span>
                </button>
              </template>
            </section>
          </template>
          <div v-else-if="loading" class="loading-line"><span class="spinner" /> {{ t("正在检索本地索引…") }}</div>
        </div>
      </div>
    </template>
  </BaseDialog>
</template>

<style scoped lang="scss">
.search-dialog {
  margin: -16px -18px;
}

.search-hero {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 50px;
  padding: 0 16px;
  border-bottom: 1px solid var(--border);
}

.search-hero__icon {
  color: var(--text-3);
  flex-shrink: 0;
}

.search-hero__input {
  flex: 1;
  min-width: 0;
  border: none;
  background: transparent;
  color: var(--text-1);
  font-size: 14px;
  outline: none;
  height: 100%;
}

.search-hero__input::placeholder {
  color: var(--text-4);
}

.search-clear {
  width: 24px;
  height: 24px;
  display: grid;
  place-items: center;
  border-radius: 4px;
  color: var(--text-3);
}

.search-clear:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.search-body {
  max-height: min(60vh, 520px);
  min-height: 170px;
  padding: 10px;
}

.search-idle {
  padding: 16px 8px 10px;
}

.search-idle__hint {
  display: flex;
  align-items: center;
  gap: 7px;
  color: var(--text-3);
  font-size: 12px;
}

.search-idle__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 12px;
}

.search-keys {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
  margin-top: 22px;
  color: var(--text-4);
  font-size: 11px;
}

.search-keys kbd {
  font-family: var(--font-mono);
  font-size: 10px;
  border: 1px solid var(--border);
  background: var(--surface-2);
  border-radius: 3px;
  padding: 1px 4px;
  margin-right: 3px;
}

.result-group + .result-group {
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px solid var(--border-subtle);
}

.result-group__label {
  padding: 3px 8px 5px;
  font-size: 10px;
  font-weight: 650;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  color: var(--text-4);
}

.result-item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  width: 100%;
  padding: 8px 9px;
  border-radius: 6px;
  text-align: left;
  color: var(--text-2);
  transition: background 100ms ease;
}

.result-item:hover,
.result-item.is-active {
  background: var(--surface-2);
}

.result-item.is-active {
  box-shadow: inset 2px 0 0 var(--accent);
}

.result-item__icon {
  width: 24px;
  height: 24px;
  border-radius: 5px;
  background: var(--surface-3);
  display: grid;
  place-items: center;
  color: var(--text-3);
  flex-shrink: 0;
}

.result-item__main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}

.result-item__title {
  color: var(--text-1);
  font-size: 12.5px;
  font-weight: 550;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.result-item__snippet {
  color: var(--text-3);
  font-size: 11.5px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.result-item__meta {
  color: var(--text-4);
  font-size: 10.5px;
  white-space: nowrap;
  flex-shrink: 0;
  padding-top: 2px;
}
</style>
