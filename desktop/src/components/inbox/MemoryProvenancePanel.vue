<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import BaseButton from '@/components/base/BaseButton.vue'
import BaseBadge from '@/components/base/BaseBadge.vue'
import Icon from '@/components/base/Icon.vue'
import { KNOWLEDGE_CATEGORIES, KNOWLEDGE_STATUSES } from '@/types/knowledge'
import type { MemoryInboxItem } from '@/types/memory'
import { useAppStore } from '@/stores/app'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{
  item: MemoryInboxItem | null
  sourceConversationTitle?: string | null
}>()

const router = useRouter()
const app = useAppStore()

const isKnowledge = computed(() => props.item?.kind === 'knowledge')
const projectName = computed(() => props.item?.projectName || '未归属项目')
const categoryLabel = computed(() => {
  const item = props.item
  if (!item) return ''
  return KNOWLEDGE_CATEGORIES[item.category] || item.category || '未分类'
})
const statusLabel = computed(() => {
  const item = props.item
  if (!item) return ''
  if (item.kind === 'knowledge') return KNOWLEDGE_STATUSES[item.status] || item.status || '—'
  return item.status === 'active' ? '活跃' : item.status === 'archived' ? '已归档' : item.status || '—'
})
const sourceLabel = computed(() => props.sourceConversationTitle || '打开来源对话')

function openProject() {
  if (props.item?.projectId) void router.push(`/projects/${props.item.projectId}`)
}

function openSourceConversation() {
  if (props.item?.sourceConversationId) void router.push(`/conversations/${props.item.sourceConversationId}`)
}

function openKnowledge() {
  if (props.item?.kind === 'knowledge') void router.push({ path: '/knowledge', query: { open: props.item.id } })
}

function editKnowledge() {
  if (props.item?.kind !== 'knowledge') return
  void router.push({ path: '/knowledge', query: { open: props.item.id, edit: '1' } })
}

function useContext() {
  if (!props.item?.projectId) return
  void router.push({ path: '/context', query: { project_id: props.item.projectId } })
}

function openConversation() {
  if (props.item?.kind === 'conversation') void router.push(`/conversations/${props.item.id}`)
}
</script>

<template>
  <aside class="memory-provenance" aria-label="出处与上下文">
    <header class="prov-head">
      <div>
        <h2 class="prov-title">出处</h2>
        <p class="prov-subtitle">随阅读项更新</p>
      </div>
      <button
        type="button"
        class="prov-close"
        title="隐藏出处 (Ctrl J)"
        aria-label="隐藏出处"
        @click="app.toggleInspector()"
      >
        <Icon name="x" :size="14" />
      </button>
    </header>

    <div v-if="!item" class="prov-empty">
      <Icon name="book" :size="20" />
      <p>选择一条记忆，查看它的项目、来源与时间。</p>
    </div>

    <div v-else class="prov-body scroll-y">
      <section class="prov-section">
        <h4>对象</h4>
        <dl class="prov-fields">
          <div>
            <dt>所属项目</dt>
            <dd>
              <button v-if="item.projectId" type="button" class="prov-link" @click="openProject">{{ projectName }}</button>
              <span v-else class="prov-muted">{{ projectName }}</span>
            </dd>
          </div>
          <div>
            <dt>类型</dt>
            <dd>{{ isKnowledge ? '知识节点' : '对话' }}</dd>
          </div>
          <div v-if="isKnowledge">
            <dt>分类</dt>
            <dd>{{ categoryLabel }}</dd>
          </div>
          <div>
            <dt>状态</dt>
            <dd>{{ statusLabel }}</dd>
          </div>
          <div v-if="isKnowledge && item.version !== null">
            <dt>版本</dt>
            <dd class="mono">v{{ item.version }}</dd>
          </div>
          <div v-if="isKnowledge && item.node?.confidence !== null && item.node?.confidence !== undefined">
            <dt>置信度</dt>
            <dd class="mono">{{ item.node.confidence }}</dd>
          </div>
          <div>
            <dt>更新时间</dt>
            <dd class="mono">{{ formatDateTime(item.updatedAt) }}</dd>
          </div>
        </dl>
      </section>

      <section v-if="isKnowledge" class="prov-section">
        <h4>来源</h4>
        <dl class="prov-fields">
          <div>
            <dt>来源对话</dt>
            <dd>
              <button v-if="item.sourceConversationId" type="button" class="prov-link prov-source" @click="openSourceConversation">
                {{ sourceLabel }}
              </button>
              <span v-else class="prov-muted">未关联来源对话</span>
            </dd>
          </div>
          <div v-if="item.node?.source_message_ids?.length">
            <dt>来源消息</dt>
            <dd class="mono">{{ item.node.source_message_ids.length }} 条</dd>
          </div>
        </dl>
      </section>

      <section v-else class="prov-section">
        <h4>来源</h4>
        <dl class="prov-fields">
          <div>
            <dt>消息数</dt>
            <dd class="mono">{{ item.messageCount ?? '—' }} 条</dd>
          </div>
          <div>
            <dt>来源模型</dt>
            <dd>{{ item.sourceModel || '未记录' }}</dd>
          </div>
          <div>
            <dt>协议</dt>
            <dd class="mono">{{ item.sourceProtocol || '未记录' }}</dd>
          </div>
          <div>
            <dt>写入方</dt>
            <dd>{{ item.actor || '未记录' }}</dd>
          </div>
        </dl>
      </section>

      <section v-if="item.tags.length" class="prov-section">
        <h4>标签</h4>
        <div class="prov-tags">
          <BaseBadge v-for="tag in item.tags" :key="tag" tone="muted" mono>{{ tag }}</BaseBadge>
        </div>
      </section>

      <div class="prov-actions">
        <template v-if="isKnowledge">
          <BaseButton variant="primary" icon="layers" :disabled="!item.projectId" @click="useContext">用于上下文</BaseButton>
          <BaseButton icon="edit" @click="editKnowledge">编辑</BaseButton>
        </template>
        <BaseButton v-else variant="primary" icon="message" @click="openConversation">打开完整对话</BaseButton>
      </div>

      <button v-if="isKnowledge" type="button" class="prov-detail-link" @click="openKnowledge">
        <Icon name="external" :size="12" />
        <span>查看完整知识页</span>
      </button>

      <p class="prov-note">数据来自本地 AIMemory Core · SQLite</p>
    </div>
  </aside>
</template>

<style scoped lang="scss">
.memory-provenance {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  height: 100%;
  background: var(--surface-2);
  border-left: 1px solid var(--border);
  overflow: hidden;
}

.prov-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 20px 18px 14px;
  flex-shrink: 0;
}

.prov-title {
  font-size: 17px;
  font-weight: 650;
  letter-spacing: -0.01em;
  color: var(--text-1);
}

.prov-subtitle {
  margin-top: 3px;
  color: var(--text-4);
  font-size: 11px;
}

.prov-close {
  width: 26px;
  height: 26px;
  display: grid;
  place-items: center;
  border-radius: 6px;
  color: var(--text-3);
  flex-shrink: 0;
}

.prov-close:hover {
  background: var(--surface-3);
  color: var(--text-1);
}

.prov-body {
  flex: 1;
  min-height: 0;
  padding: 0 18px 18px;
}

.prov-empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 20px 28px;
  text-align: center;
  color: var(--text-3);
  font-size: 12.5px;
  line-height: 1.6;
}

.prov-empty .icon {
  color: var(--text-4);
}

.prov-section {
  margin-top: 18px;
}

.prov-section h4 {
  margin-bottom: 8px;
  color: var(--text-4);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.02em;
}

.prov-fields {
  display: flex;
  flex-direction: column;
  gap: 0;
}

.prov-fields > div {
  display: grid;
  grid-template-columns: 86px minmax(0, 1fr);
  gap: 10px;
  padding: 6px 0;
  border-bottom: 1px dashed var(--border-subtle);
}

.prov-fields > div:last-child {
  border-bottom: none;
}

.prov-fields dt {
  color: var(--text-3);
  font-size: 12px;
  line-height: 1.55;
}

.prov-fields dd {
  margin: 0;
  color: var(--text-2);
  font-size: 12.5px;
  line-height: 1.55;
  word-break: break-word;
  min-width: 0;
}

.prov-muted {
  color: var(--text-4);
}

.prov-link {
  color: var(--accent);
  text-align: left;
  text-decoration: none;
  line-height: 1.55;
  font-size: inherit;
  word-break: break-word;
}

.prov-link:hover {
  color: var(--accent-strong);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.prov-source {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.prov-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.prov-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 22px;
}

.prov-actions :deep(.btn) {
  height: 34px;
}

.prov-actions :deep(.btn:first-child) {
  flex: 1;
}

.prov-detail-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin-top: 13px;
  color: var(--text-3);
  font-size: 12px;
}

.prov-detail-link:hover {
  color: var(--accent);
}

.prov-note {
  margin-top: 18px;
  padding-top: 12px;
  border-top: 1px dashed var(--border-subtle);
  color: var(--text-4);
  font-size: 11px;
  line-height: 1.55;
}
</style>
