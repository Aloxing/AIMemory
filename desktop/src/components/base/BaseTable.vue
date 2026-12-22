<script setup lang="ts">
import { t } from '@/i18n'

export interface TableColumn {
  key: string
  label: string
  width?: string
  align?: 'left' | 'right' | 'center'
  mono?: boolean
}

withDefaults(
  defineProps<{
    columns: TableColumn[]
    rows: any[]
    rowKey?: string
    loading?: boolean
    emptyText?: string
    clickable?: boolean
    maxHeight?: string
  }>(),
  { rowKey: 'id', loading: false, emptyText: t('暂无数据'), clickable: false },
)
const emit = defineEmits<{ (e: 'row-click', row: any): void }>()

function keyOf(row: any, idx: number): string | number {
  return row?.id ?? row?.key ?? idx
}
</script>

<template>
  <div class="base-table">
    <div v-if="loading" class="base-table__loading"><span class="spinner" /> {{ t("加载中…") }}</div>
    <div v-else-if="!rows.length" class="table-empty">{{ emptyText }}</div>
    <div v-else class="scroll-x" :style="{ maxHeight: maxHeight || 'none' }">
      <table class="data-table">
        <thead>
          <tr>
            <th
              v-for="col in columns"
              :key="col.key"
              :style="{ width: col.width, textAlign: col.align || 'left' }"
            >
              {{ col.label }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(row, idx) in rows"
            :key="keyOf(row, idx)"
            :class="{ clickable }"
            @click="clickable && emit('row-click', row)"
          >
            <td
              v-for="col in columns"
              :key="col.key"
              :style="{ textAlign: col.align || 'left' }"
              :class="{ mono: col.mono }"
            >
              <slot :name="`cell-${col.key}`" :row="row" :value="row[col.key]">
                {{ row[col.key] ?? '—' }}
              </slot>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<style scoped lang="scss">
.base-table {
  min-width: 0;
}

.base-table .clickable {
  cursor: pointer;
}

.base-table__loading {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--text-3);
  font-size: 12px;
  padding: 26px 16px;
}
</style>
