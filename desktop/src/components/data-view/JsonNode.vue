<script setup lang="ts">
import { t } from '@/i18n'

import { computed, ref } from 'vue'

const props = withDefaults(
  defineProps<{
    name?: string
    value: any
    depth?: number
    defaultDepth?: number
    root?: boolean
  }>(),
  { depth: 0, defaultDepth: 1, root: false },
)

const isObject = computed(() => props.value !== null && typeof props.value === 'object')
const isArray = computed(() => Array.isArray(props.value))
const entries = computed<Array<[string, any]>>(() => {
  if (!isObject.value) return []
  if (isArray.value) return (props.value as any[]).map((v, i) => [String(i), v])
  return Object.entries(props.value)
})
const open = ref(props.depth < props.defaultDepth)
const primitiveType = computed(() => {
  if (props.value === null) return 'null'
  if (props.value === undefined) return 'undefined'
  return typeof props.value
})
const primitiveText = computed(() => {
  if (props.value === null) return 'null'
  if (props.value === undefined) return 'undefined'
  if (typeof props.value === 'string') return JSON.stringify(props.value)
  return String(props.value)
})
const summary = computed(() => {
  if (isArray.value) return `Array(${(props.value as any[]).length})`
  return `{${entries.value.length}}`
})
const isEmpty = computed(() => entries.value.length === 0)

function toggle() {
  if (isObject.value && !isEmpty.value) open.value = !open.value
}
</script>

<template>
  <div class="json-node" :class="{ 'is-root': root }">
    <div class="json-node__line" :class="{ 'is-expandable': isObject && !isEmpty }" @click="toggle">
      <button
        v-if="isObject && !isEmpty"
        type="button"
        class="json-node__twisty"
        :aria-expanded="open"
        :aria-label="open ? t('折叠') : t('展开')"
        @click.stop="toggle"
      >
        <span :class="{ 'is-open': open }">▸</span>
      </button>
      <span v-else class="json-node__spacer" />
      <span v-if="name !== undefined" class="json-node__key">{{ name }}</span>
      <span v-if="name !== undefined" class="json-node__colon">:</span>
      <template v-if="!isObject">
        <span class="json-node__primitive" :class="`json-${primitiveType}`">{{ primitiveText }}</span>
      </template>
      <template v-else>
        <span class="json-node__bracket">{{ isArray ? '[' : '{' }}</span>
        <template v-if="!open">
          <span class="json-node__summary"> {{ isEmpty ? '' : summary }} </span>
          <span class="json-node__bracket">{{ isArray ? ']' : '}' }}</span>
        </template>
        <span v-if="!open && !isEmpty" class="json-node__fold">…</span>
      </template>
    </div>
    <div v-if="isObject && open && !isEmpty" class="json-node__children">
      <JsonNode
        v-for="([key, val], idx) in entries"
        :key="`${key}-${idx}`"
        :name="isArray ? undefined : key"
        :value="val"
        :depth="depth + 1"
        :default-depth="defaultDepth"
      />
      <span class="json-node__bracket json-node__close">{{ isArray ? ']' : '}' }}</span>
    </div>
  </div>
</template>

<style scoped lang="scss">
.json-node {
  font-family: var(--font-mono);
  font-size: 11.5px;
  line-height: 1.65;
  color: var(--text-2);
  min-width: 0;
}

.json-node__line {
  display: flex;
  align-items: baseline;
  gap: 3px;
  padding: 0 2px;
  border-radius: 3px;
  min-width: 0;
}

.json-node__line.is-expandable {
  cursor: pointer;
}

.json-node__line.is-expandable:hover {
  background: var(--surface-2);
}

.json-node__twisty {
  width: 13px;
  height: 16px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--text-4);
  flex-shrink: 0;
  font-size: 10px;
}

.json-node__twisty span {
  display: inline-block;
  transition: transform 100ms ease;
}

.json-node__twisty span.is-open {
  transform: rotate(90deg);
}

.json-node__spacer {
  width: 13px;
  flex-shrink: 0;
}

.json-node__key {
  color: var(--info);
  overflow-wrap: anywhere;
}

.json-node__colon {
  color: var(--text-4);
}

.json-node__bracket {
  color: var(--text-3);
}

.json-node__summary {
  color: var(--text-4);
  font-size: 10.5px;
}

.json-node__fold {
  color: var(--text-4);
}

.json-node__primitive {
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.json-string { color: var(--success); }
.json-number { color: var(--warning); }
.json-boolean { color: var(--purple); }
.json-null,
.json-undefined { color: var(--text-4); font-style: italic; }

.json-node__children {
  padding-left: 15px;
  border-left: 1px solid var(--border-subtle);
  margin-left: 6px;
}

.json-node__close {
  display: block;
  padding-left: 2px;
}
</style>
