<script setup lang="ts">
import { t } from '@/i18n'

import { computed } from 'vue'
import Icon from './Icon.vue'

const props = withDefaults(defineProps<{ page: number; total: number; pageSize?: number; compact?: boolean; showSinglePage?: boolean }>(), { pageSize: 32, compact: false, showSinglePage: false })
const emit = defineEmits<{ (e: 'update:page', value: number): void }>()
const pageCount = computed(() => Math.max(1, Math.ceil(props.total / props.pageSize)))

type PageItem = number | 'ellipsis'
const pages = computed<PageItem[]>(() => {
  const count = pageCount.value
  if (count <= 7) return Array.from({ length: count }, (_, index) => index + 1)
  const current = Math.min(Math.max(props.page, 1), count)
  const items: PageItem[] = [1]
  const start = Math.max(2, current - 1)
  const end = Math.min(count - 1, current + 1)
  if (start > 2) items.push('ellipsis')
  for (let page = start; page <= end; page += 1) items.push(page)
  if (end < count - 1) items.push('ellipsis')
  items.push(count)
  return items
})

function goTo(page: number) {
  const next = Math.min(Math.max(page, 1), pageCount.value)
  if (next !== props.page) emit('update:page', next)
}
</script>

<template>
  <div v-if="total > 0 && (showSinglePage || total > pageSize)" class="pagination" :class="{ 'pagination--compact': compact }">
    <template v-if="compact">
      <button type="button" class="pagination__nav" :disabled="page <= 1" :aria-label='t("上一页")' :title='t("上一页")' @click="goTo(page - 1)">
        <Icon name="chevron-left" :size="13" />
      </button>
      <span class="pagination__position">{{ page }} / {{ pageCount }}</span>
      <button type="button" class="pagination__nav" :disabled="page >= pageCount" :aria-label='t("下一页")' :title='t("下一页")' @click="goTo(page + 1)">
        <Icon name="chevron-right" :size="13" />
      </button>
    </template>
    <template v-else>
    <span class="pagination__summary">{{ t("共") }} {{ total }} {{ t("条") }}</span>
    <div class="pagination__controls">
      <button type="button" class="pagination__nav" :disabled="page <= 1" :aria-label='t("上一页")' :title='t("上一页")' @click="goTo(page - 1)">
        <Icon name="chevron-left" :size="13" />
      </button>
      <template v-for="(item, index) in pages" :key="`${item}-${index}`">
        <span v-if="item === 'ellipsis'" class="pagination__ellipsis">…</span>
        <button
          v-else
          type="button"
          class="pagination__page"
          :class="{ 'is-active': item === page }"
          :aria-current="item === page ? 'page' : undefined"
          @click="goTo(item)"
        >
          {{ item }}
        </button>
      </template>
      <button type="button" class="pagination__nav" :disabled="page >= pageCount" :aria-label='t("下一页")' :title='t("下一页")' @click="goTo(page + 1)">
        <Icon name="chevron-right" :size="13" />
      </button>
    </div>
    <span class="pagination__position">{{ t("第") }} {{ page }} / {{ pageCount }} {{ t("页") }}</span>
    </template>
  </div>
</template>

<style scoped lang="scss">
.pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 9px 12px;
  border-top: 1px solid var(--border-subtle);
  background: var(--surface-1);
  font-size: 11.5px;
  color: var(--text-3);
  flex-shrink: 0;
}

.pagination__summary,
.pagination__position {
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.pagination__position {
  color: var(--text-4);
}

.pagination__controls {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  flex-wrap: wrap;
}

.pagination__nav,
.pagination__page {
  height: 26px;
  min-width: 26px;
  padding: 0 7px;
  display: grid;
  place-items: center;
  border: 1px solid transparent;
  border-radius: 7px;
  background: transparent;
  color: var(--text-3);
  font: inherit;
  font-variant-numeric: tabular-nums;
  transition: background 120ms ease, border-color 120ms ease, color 120ms ease;
}

.pagination__nav {
  width: 26px;
  padding: 0;
  border-color: var(--border);
  background: var(--surface-2);
  color: var(--text-2);
}

.pagination__nav:hover:not(:disabled),
.pagination__page:hover:not(.is-active) {
  background: var(--surface-2);
  border-color: var(--border);
  color: var(--text-1);
}

.pagination__nav:focus-visible,
.pagination__page:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: 1px;
}

.pagination__page.is-active {
  background: var(--accent-soft);
  border-color: var(--accent-border);
  color: var(--accent-strong);
  font-weight: 650;
}

.pagination__nav:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

.pagination__ellipsis {
  min-width: 18px;
  text-align: center;
  color: var(--text-4);
}

.pagination--compact {
  justify-content: center;
  gap: 8px;
  padding: 7px 8px;
}

.pagination--compact .pagination__position {
  min-width: 44px;
  text-align: center;
  color: var(--text-2);
  font-weight: 600;
}
</style>
