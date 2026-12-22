<script setup lang="ts">
import { t } from '@/i18n'

import { computed } from 'vue'
import Icon from '@/components/base/Icon.vue'
import CopyButton from '@/components/common/CopyButton.vue'
import KeyValueViewer, { type KeyValueItem } from '@/components/data-view/KeyValueViewer.vue'
import JsonViewer from '@/components/data-view/JsonViewer.vue'
import EmptyState from '@/components/data-view/EmptyState.vue'
import type { InspectorPayload } from '@/stores/app'

const props = withDefaults(
  defineProps<{
    inspector: InspectorPayload | null
    title?: string
    closeTitle?: string
  }>(),
  { title: t('Inspector'), closeTitle: t('隐藏数据详情') },
)
const emit = defineEmits<{ (e: 'close'): void }>()

const properties = computed<KeyValueItem[]>(() => {
  if (!props.inspector?.properties) return []
  return props.inspector.properties.map((p) => ({
    label: p.label,
    value: formatValue(p.value),
    mono: p.mono,
    tone: p.tone,
  }))
})

function formatValue(value: unknown): string {
  if (value === null || value === undefined || value === '') return '—'
  if (typeof value === 'boolean') return value ? t('是') : t('否')
  if (typeof value === 'object') {
    try {
      return JSON.stringify(value)
    } catch {
      return String(value)
    }
  }
  return String(value)
}
</script>

<template>
  <div class="inspector-panel">
    <div class="inspector__head">
      <div class="row">
        <Icon name="panel-right" :size="14" class="muted" />
        <span class="inspector__title">{{ title }}</span>
      </div>
      <button
        type="button"
        class="inspector__close"
        :title="closeTitle"
        :aria-label="closeTitle"
        @click="emit('close')"
      >
        <Icon name="x" :size="14" />
      </button>
    </div>
    <div class="inspector__body scroll-y">
      <EmptyState
        v-if="!inspector"
        icon="panel-right"
        :title='t("查看数据细节")'
        :description='t("选择消息、项目、模型、知识或运行记录后，这里会展示属性、来源与原始 JSON。")'
        compact
      />
      <template v-else>
        <div class="inspector-object">
          <div class="row wrap gap-6">
            <span class="chip chip--accent">{{ t(inspector.kind) }}</span>
          </div>
          <h2>{{ inspector.title }}</h2>
          <p v-if="inspector.subtitle">{{ inspector.subtitle }}</p>
        </div>

        <section v-if="properties.length" class="inspector-section">
          <div class="inspector-section__label">
            <span>{{ t("Properties") }}</span>
            <span class="dim">{{ properties.length }}</span>
          </div>
          <KeyValueViewer :items="properties" :columns="1" />
        </section>

        <section v-if="inspector.raw !== undefined" class="inspector-section">
          <div class="inspector-section__label">
            <span>{{ inspector.rawLabel || t('Raw JSON') }}</span>
            <CopyButton :text="JSON.stringify(inspector.raw, null, 2)" :tooltip='t("复制原始 JSON")' />
          </div>
          <JsonViewer :value="inspector.raw" :default-depth="1" max-height="420px" />
        </section>

        <div class="inspector-footer">
          <span class="dim">{{ t("数据来自本地 SQLite Canonical Schema") }}</span>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped lang="scss">
.inspector-panel {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  min-height: 0;
  height: 100%;
  overflow: hidden;
}

.inspector__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 34px;
  padding: 0 10px 0 12px;
  border-bottom: 1px solid var(--border);
  background: var(--bg-tabs);
  flex-shrink: 0;
}

.inspector__title {
  font-size: 11px;
  font-weight: 650;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--text-3);
}

.inspector__close {
  width: 24px;
  height: 24px;
  display: grid;
  place-items: center;
  border-radius: 4px;
  color: var(--text-3);
}

.inspector__close:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.inspector__body {
  padding: 14px 13px 20px;
  flex: 1;
  min-height: 0;
}

.inspector-object {
  padding-bottom: 12px;
  border-bottom: 1px solid var(--border-subtle);
  margin-bottom: 12px;
}

.inspector-object h2 {
  font-size: 14px;
  font-weight: 650;
  line-height: 1.4;
  margin-top: 8px;
  word-break: break-word;
}

.inspector-object p {
  color: var(--text-3);
  font-size: 11.5px;
  margin-top: 4px;
  line-height: 1.5;
  word-break: break-word;
}

.inspector-section {
  margin-bottom: 16px;
}

.inspector-section__label {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 10.5px;
  font-weight: 650;
  letter-spacing: 0.07em;
  text-transform: uppercase;
  color: var(--text-4);
  margin-bottom: 4px;
}

.inspector-footer {
  padding-top: 10px;
  border-top: 1px dashed var(--border-subtle);
  font-size: 10.5px;
}
</style>
