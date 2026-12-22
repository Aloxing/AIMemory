<script setup lang="ts">
import { t } from '@/i18n'

import { computed } from 'vue'
import { prettyJson } from '@/utils/format'

const props = withDefaults(
  defineProps<{
    left: any
    right: any
    leftLabel?: string
    rightLabel?: string
    asJson?: boolean
    maxLines?: number
  }>(),
  { leftLabel: t('原始'), rightLabel: t('标准化'), asJson: true, maxLines: 1200 },
)

interface DiffRow {
  type: 'same' | 'add' | 'del' | 'gap'
  leftNo?: number
  rightNo?: number
  leftText?: string
  rightText?: string
}

function toLines(value: any): string[] {
  const text = typeof value === 'string' ? value : props.asJson ? prettyJson(value) : String(value ?? '')
  return text.replace(/\r\n/g, '\n').split('\n')
}

const rows = computed<DiffRow[]>(() => {
  const a = toLines(props.left)
  const b = toLines(props.right)
  if (a.length > props.maxLines || b.length > props.maxLines) {
    return [
      ...a.map<DiffRow>((t, i) => ({ type: 'del', leftNo: i + 1, leftText: t })),
      ...b.map<DiffRow>((t, i) => ({ type: 'add', rightNo: i + 1, rightText: t })),
    ]
  }
  const n = a.length
  const m = b.length
  const dp: Uint16Array[] = Array.from({ length: n + 1 }, () => new Uint16Array(m + 1))
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      dp[i][j] = a[i] === b[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1])
    }
  }
  const out: DiffRow[] = []
  let i = 0
  let j = 0
  while (i < n && j < m) {
    if (a[i] === b[j]) {
      out.push({ type: 'same', leftNo: i + 1, rightNo: j + 1, leftText: a[i], rightText: b[j] })
      i++
      j++
    } else if (dp[i + 1][j] >= dp[i][j + 1]) {
      out.push({ type: 'del', leftNo: i + 1, leftText: a[i] })
      i++
    } else {
      out.push({ type: 'add', rightNo: j + 1, rightText: b[j] })
      j++
    }
  }
  while (i < n) out.push({ type: 'del', leftNo: i + 1, leftText: a[i++] })
  while (j < m) out.push({ type: 'add', rightNo: j + 1, rightText: b[j++] })
  return out
})

const stats = computed(() => {
  let added = 0
  let removed = 0
  for (const r of rows.value) {
    if (r.type === 'add') added++
    if (r.type === 'del') removed++
  }
  return { added, removed }
})
</script>

<template>
  <div class="diff">
    <div class="diff__head">
      <div class="diff__label"><span class="diff__swatch diff__swatch--left" />{{ leftLabel }}</div>
      <div class="diff__label"><span class="diff__swatch diff__swatch--right" />{{ rightLabel }}</div>
      <div class="diff__stats">
        <span class="diff__add">+{{ stats.added }}</span>
        <span class="diff__del">−{{ stats.removed }}</span>
      </div>
    </div>
    <div class="diff__body scroll-y">
      <div v-for="(row, idx) in rows" :key="idx" class="diff__row" :class="`diff__row--${row.type}`">
        <span class="diff__gutter">{{ row.leftNo ?? '' }}</span>
        <span class="diff__gutter">{{ row.rightNo ?? '' }}</span>
        <span class="diff__marker">{{ row.type === 'add' ? '+' : row.type === 'del' ? '−' : ' ' }}</span>
        <span class="diff__text">{{ row.type === 'del' || row.type === 'same' ? row.leftText : row.rightText }}</span>
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.diff {
  border: 1px solid var(--border);
  border-radius: 7px;
  overflow: hidden;
  background: var(--code-bg);
  min-width: 0;
}

.diff__head {
  display: flex;
  align-items: center;
  gap: 18px;
  padding: 7px 11px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-2);
  font-size: 11px;
  color: var(--text-3);
  flex-wrap: wrap;
}

.diff__label {
  display: flex;
  align-items: center;
  gap: 6px;
}

.diff__swatch {
  width: 8px;
  height: 8px;
  border-radius: 2px;
}

.diff__swatch--left { background: var(--danger); }
.diff__swatch--right { background: var(--success); }

.diff__stats {
  margin-left: auto;
  display: flex;
  gap: 10px;
  font-family: var(--font-mono);
  font-size: 11px;
}

.diff__add { color: var(--success); }
.diff__del { color: var(--danger); }

.diff__body {
  max-height: 520px;
  padding: 4px 0;
  overflow: auto;
}

.diff__row {
  display: grid;
  grid-template-columns: 40px 40px 18px minmax(0, 1fr);
  align-items: start;
  font-family: var(--font-mono);
  font-size: 11.5px;
  line-height: 1.65;
  color: var(--text-2);
}

.diff__row--add { background: rgba(74, 184, 134, 0.08); color: var(--text-1); }
.diff__row--del { background: rgba(224, 113, 120, 0.08); color: var(--text-1); }

.diff__gutter {
  color: var(--text-4);
  text-align: right;
  padding-right: 7px;
  user-select: none;
  font-size: 10.5px;
}

.diff__marker {
  color: var(--text-4);
  user-select: none;
}

.diff__row--add .diff__marker { color: var(--success); }
.diff__row--del .diff__marker { color: var(--danger); }

.diff__text {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  padding-right: 10px;
}

.diff__row--add .diff__text { color: var(--success); }
.diff__row--del .diff__text { color: var(--danger); }
</style>
