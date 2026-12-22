<script setup lang="ts">
import { t } from '@/i18n'

import { computed, nextTick, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import BaseButton from './BaseButton.vue'
import Icon from './Icon.vue'

type PickerType = 'date' | 'datetime'

const props = withDefaults(
  defineProps<{
    modelValue?: string | null
    type?: PickerType
    placeholder?: string
    disabled?: boolean
    invalid?: boolean
    size?: 'sm' | 'md'
    clearable?: boolean
    ariaLabel?: string
  }>(),
  { type: 'date', disabled: false, invalid: false, size: 'md', clearable: true },
)

const emit = defineEmits<{ (e: 'update:modelValue', value: string): void }>()

const WEEKDAYS = [t('一'), t('二'), t('三'), t('四'), t('五'), t('六'), t('日')]
const HOURS = Array.from({ length: 24 }, (_, index) => index)
const MINUTES = Array.from({ length: 60 }, (_, index) => index)

const open = ref(false)
const triggerRef = ref<HTMLButtonElement | null>(null)
const panelRef = ref<HTMLElement | null>(null)
const hourTriggerRef = ref<HTMLButtonElement | null>(null)
const minuteTriggerRef = ref<HTMLButtonElement | null>(null)
const panelStyle = ref<Record<string, string>>({ visibility: 'hidden' })

const viewYear = ref(new Date().getFullYear())
const viewMonth = ref(new Date().getMonth())
const draftDate = ref<Date | null>(null)
const draftHour = ref(0)
const draftMinute = ref(0)
const focusedDayKey = ref('')
const todayKey = ref(formatDateKey(new Date()))
const timeMenu = ref<'hour' | 'minute' | null>(null)

function pad(value: number) {
  return String(value).padStart(2, '0')
}

function formatDateKey(date: Date) {
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

function formatDateLabel(date: Date) {
  return t('{0}年{1}月{2}日', date.getFullYear(), date.getMonth() + 1, date.getDate())
}

function parseDateKey(key: string): Date | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(key)
  if (!match) return null
  const year = Number(match[1])
  const month = Number(match[2]) - 1
  const day = Number(match[3])
  const date = new Date(year, month, day)
  if (date.getFullYear() !== year || date.getMonth() !== month || date.getDate() !== day) return null
  return date
}

function parseStoredValue(value?: string | null): Date | null {
  if (!value) return null
  const match = /^(\d{4})-(\d{2})-(\d{2})(?:[T ](\d{2}):(\d{2}))?/.exec(value.trim())
  if (!match) return null
  const year = Number(match[1])
  const month = Number(match[2]) - 1
  const day = Number(match[3])
  const hour = Number(match[4] ?? 0)
  const minute = Number(match[5] ?? 0)
  const date = new Date(year, month, day, hour, minute)
  if (
    date.getFullYear() !== year ||
    date.getMonth() !== month ||
    date.getDate() !== day ||
    date.getHours() !== hour ||
    date.getMinutes() !== minute
  ) {
    return null
  }
  return date
}

const hasValue = computed(() => !!parseStoredValue(props.modelValue))

const displayLabel = computed(() => {
  const value = parseStoredValue(props.modelValue)
  if (!value) {
    return props.placeholder ?? (props.type === 'datetime' ? t('选择日期时间') : t('选择日期'))
  }
  const date = formatDateLabel(value)
  return props.type === 'datetime' ? `${date} ${pad(value.getHours())}:${pad(value.getMinutes())}` : date
})

const monthLabel = computed(() => t('{0}年{1}月', viewYear.value, viewMonth.value + 1))

const calendarDays = computed(() => {
  const firstDay = new Date(viewYear.value, viewMonth.value, 1)
  const offset = (firstDay.getDay() + 6) % 7
  const start = new Date(viewYear.value, viewMonth.value, 1 - offset)
  return Array.from({ length: 42 }, (_, index) => {
    const date = new Date(start.getFullYear(), start.getMonth(), start.getDate() + index)
    const key = formatDateKey(date)
    return {
      key,
      date,
      day: date.getDate(),
      inMonth: date.getMonth() === viewMonth.value,
      isToday: key === todayKey.value,
    }
  })
})

const selectedKey = computed(() => (draftDate.value ? formatDateKey(draftDate.value) : ''))
const canClear = computed(() => !!(props.modelValue || draftDate.value))
const canConfirm = computed(() => !!draftDate.value)

function initializeDraft() {
  const now = new Date()
  todayKey.value = formatDateKey(now)
  const value = parseStoredValue(props.modelValue)
  timeMenu.value = null
  if (value) {
    draftDate.value = new Date(value.getFullYear(), value.getMonth(), value.getDate(), value.getHours(), value.getMinutes())
    draftHour.value = value.getHours()
    draftMinute.value = value.getMinutes()
    viewYear.value = value.getFullYear()
    viewMonth.value = value.getMonth()
    focusedDayKey.value = formatDateKey(value)
    return
  }
  draftDate.value = null
  draftHour.value = now.getHours()
  draftMinute.value = now.getMinutes()
  viewYear.value = now.getFullYear()
  viewMonth.value = now.getMonth()
  focusedDayKey.value = formatDateKey(now)
}

function updatePosition() {
  const trigger = triggerRef.value
  const panel = panelRef.value
  if (!trigger || !panel) return
  const triggerRect = trigger.getBoundingClientRect()
  const panelRect = panel.getBoundingClientRect()
  const panelWidth = panelRect.width || 300
  const panelHeight = panelRect.height || 360
  const spaceBelow = window.innerHeight - triggerRect.bottom - 8
  const spaceAbove = triggerRect.top - 8
  const openUp = spaceBelow < panelHeight && spaceAbove > spaceBelow
  let top = openUp ? triggerRect.top - panelHeight - 6 : triggerRect.bottom + 6
  top = Math.max(8, Math.min(top, window.innerHeight - panelHeight - 8))
  const left = Math.max(8, Math.min(triggerRect.left, window.innerWidth - panelWidth - 8))
  panelStyle.value = { left: `${left}px`, top: `${top}px`, visibility: 'visible' }
}

function focusDay(key: string) {
  if (!key) return
  const button = panelRef.value?.querySelector<HTMLElement>(`[data-day="${key}"]`)
  button?.focus({ preventScroll: true })
}

function attachListeners() {
  window.addEventListener('resize', updatePosition)
  window.addEventListener('scroll', updatePosition, true)
  window.addEventListener('blur', onWindowBlur)
  document.addEventListener('pointerdown', onDocumentPointerDown, true)
}

function detachListeners() {
  window.removeEventListener('resize', updatePosition)
  window.removeEventListener('scroll', updatePosition, true)
  window.removeEventListener('blur', onWindowBlur)
  document.removeEventListener('pointerdown', onDocumentPointerDown, true)
}

function onWindowBlur() {
  closePanel(false)
}

function onDocumentPointerDown(event: PointerEvent) {
  if (!open.value) return
  const target = event.target as Node | null
  if (!target) return
  if (triggerRef.value?.contains(target) || panelRef.value?.contains(target)) return
  closePanel(false)
}

function openPanel() {
  if (props.disabled) return
  initializeDraft()
  panelStyle.value = { visibility: 'hidden' }
  open.value = true
}

function closePanel(refocus = false) {
  if (!open.value) return
  open.value = false
  timeMenu.value = null
  if (refocus) {
    nextTick(() => triggerRef.value?.focus({ preventScroll: true }))
  }
}

function togglePanel() {
  if (props.disabled) return
  if (open.value) closePanel(true)
  else openPanel()
}

function onTriggerKeydown(event: KeyboardEvent) {
  if (props.disabled) return
  if (event.key === 'Escape' && open.value) {
    event.preventDefault()
    event.stopPropagation()
    closePanel(true)
    return
  }
  if (!open.value && event.key === 'ArrowDown') {
    event.preventDefault()
    openPanel()
  }
}

function onPanelKeydown(event: KeyboardEvent) {
  if (event.key !== 'Escape') return
  event.preventDefault()
  event.stopPropagation()
  if (timeMenu.value) {
    const previousMenu = timeMenu.value
    timeMenu.value = null
    nextTick(() => {
      if (previousMenu === 'hour') hourTriggerRef.value?.focus({ preventScroll: true })
      else minuteTriggerRef.value?.focus({ preventScroll: true })
    })
    return
  }
  closePanel(true)
}

function onPanelClick(event: MouseEvent) {
  if (!timeMenu.value) return
  const target = event.target as HTMLElement | null
  if (!target?.closest('.time-select')) timeMenu.value = null
}

function onGridKeydown(event: KeyboardEvent) {
  const target = event.target as HTMLElement | null
  const dayButton = target?.closest<HTMLElement>('[data-day]')
  if (!dayButton) return
  let delta = 0
  if (event.key === 'ArrowLeft') delta = -1
  else if (event.key === 'ArrowRight') delta = 1
  else if (event.key === 'ArrowUp') delta = -7
  else if (event.key === 'ArrowDown') delta = 7
  if (!delta) return
  event.preventDefault()
  const current = parseDateKey(dayButton.dataset.day || '')
  if (!current) return
  const next = new Date(current.getFullYear(), current.getMonth(), current.getDate() + delta)
  viewYear.value = next.getFullYear()
  viewMonth.value = next.getMonth()
  focusedDayKey.value = formatDateKey(next)
  nextTick(() => focusDay(focusedDayKey.value))
}

function shiftMonth(delta: number) {
  timeMenu.value = null
  const current = parseDateKey(focusedDayKey.value) ?? new Date(viewYear.value, viewMonth.value, 1)
  const target = new Date(viewYear.value, viewMonth.value + delta, 1)
  const maxDay = new Date(target.getFullYear(), target.getMonth() + 1, 0).getDate()
  const focus = new Date(target.getFullYear(), target.getMonth(), Math.min(current.getDate(), maxDay))
  viewYear.value = focus.getFullYear()
  viewMonth.value = focus.getMonth()
  focusedDayKey.value = formatDateKey(focus)
}

function shiftYear(delta: number) {
  timeMenu.value = null
  const current = parseDateKey(focusedDayKey.value) ?? new Date(viewYear.value, viewMonth.value, 1)
  const targetYear = viewYear.value + delta
  const maxDay = new Date(targetYear, viewMonth.value + 1, 0).getDate()
  const focus = new Date(targetYear, viewMonth.value, Math.min(current.getDate(), maxDay))
  viewYear.value = targetYear
  focusedDayKey.value = formatDateKey(focus)
}

function selectDay(cell: { key: string; date: Date }) {
  timeMenu.value = null
  const hour = props.type === 'datetime' ? draftHour.value : 0
  const minute = props.type === 'datetime' ? draftMinute.value : 0
  const picked = new Date(cell.date.getFullYear(), cell.date.getMonth(), cell.date.getDate(), hour, minute)
  draftDate.value = picked
  focusedDayKey.value = formatDateKey(picked)
  viewYear.value = picked.getFullYear()
  viewMonth.value = picked.getMonth()
  if (props.type === 'date') {
    emit('update:modelValue', formatDateKey(picked))
    closePanel(true)
    return
  }
  nextTick(() => focusDay(focusedDayKey.value))
}

function selectToday() {
  timeMenu.value = null
  const now = new Date()
  const hour = props.type === 'datetime' ? draftHour.value : 0
  const minute = props.type === 'datetime' ? draftMinute.value : 0
  const picked = new Date(now.getFullYear(), now.getMonth(), now.getDate(), hour, minute)
  draftDate.value = picked
  viewYear.value = picked.getFullYear()
  viewMonth.value = picked.getMonth()
  focusedDayKey.value = formatDateKey(picked)
  if (props.type === 'date') {
    emit('update:modelValue', formatDateKey(picked))
    closePanel(true)
    return
  }
  nextTick(() => focusDay(focusedDayKey.value))
}

function toggleTimeMenu(kind: 'hour' | 'minute') {
  timeMenu.value = timeMenu.value === kind ? null : kind
}

function onTimeMenuKeydown(event: KeyboardEvent) {
  const menu = event.currentTarget as HTMLElement | null
  if (!menu) return
  const options = Array.from(menu.querySelectorAll<HTMLButtonElement>('.time-select__option'))
  if (!options.length) return
  const currentIndex = options.indexOf(document.activeElement as HTMLButtonElement)
  let nextIndex = -1

  if (event.key === 'ArrowDown') nextIndex = currentIndex < 0 ? 0 : (currentIndex + 1) % options.length
  else if (event.key === 'ArrowUp') nextIndex = currentIndex < 0 ? options.length - 1 : (currentIndex - 1 + options.length) % options.length
  else if (event.key === 'Home') nextIndex = 0
  else if (event.key === 'End') nextIndex = options.length - 1

  if (nextIndex >= 0) {
    event.preventDefault()
    options[nextIndex]?.focus({ preventScroll: true })
    options[nextIndex]?.scrollIntoView({ block: 'nearest' })
  }
}

function chooseHour(hour: number) {
  draftHour.value = hour
  timeMenu.value = null
  if (draftDate.value) {
    draftDate.value = new Date(
      draftDate.value.getFullYear(),
      draftDate.value.getMonth(),
      draftDate.value.getDate(),
      hour,
      draftMinute.value,
    )
  }
  nextTick(() => hourTriggerRef.value?.focus({ preventScroll: true }))
}

function chooseMinute(minute: number) {
  draftMinute.value = minute
  timeMenu.value = null
  if (draftDate.value) {
    draftDate.value = new Date(
      draftDate.value.getFullYear(),
      draftDate.value.getMonth(),
      draftDate.value.getDate(),
      draftHour.value,
      minute,
    )
  }
  nextTick(() => minuteTriggerRef.value?.focus({ preventScroll: true }))
}

function applyDate() {
  if (!draftDate.value) return
  if (props.type === 'datetime') {
    emit('update:modelValue', `${formatDateKey(draftDate.value)}T${pad(draftHour.value)}:${pad(draftMinute.value)}`)
    closePanel(true)
    return
  }
  emit('update:modelValue', formatDateKey(draftDate.value))
  closePanel(true)
}

function clearValue() {
  timeMenu.value = null
  emit('update:modelValue', '')
  closePanel(true)
}

watch(open, async (isOpen) => {
  if (isOpen) {
    attachListeners()
    await nextTick()
    updatePosition()
    focusDay(focusedDayKey.value)
  } else {
    detachListeners()
  }
})

watch(timeMenu, async (kind) => {
  if (!kind) return
  await nextTick()
  const value = kind === 'hour' ? draftHour.value : draftMinute.value
  const attribute = kind === 'hour' ? 'data-hour' : 'data-minute'
  const option = panelRef.value?.querySelector<HTMLElement>(`[${attribute}="${value}"]`)
  option?.focus({ preventScroll: true })
  option?.scrollIntoView({ block: 'nearest' })
})

onBeforeUnmount(() => {
  detachListeners()
})

onDeactivated(() => {
  closePanel(false)
})
</script>

<template>
  <div class="date-picker" :class="[`date-picker--${size}`, { 'is-invalid': invalid }]">
    <button
      ref="triggerRef"
      type="button"
      class="date-picker__trigger"
      :class="{ 'is-open': open }"
      aria-haspopup="dialog"
      :aria-expanded="open"
      :aria-label="ariaLabel"
      :disabled="disabled"
      @click="togglePanel"
      @keydown="onTriggerKeydown"
    >
      <Icon name="calendar" :size="14" class="date-picker__icon" />
      <span class="date-picker__value" :class="{ 'is-placeholder': !hasValue }">{{ displayLabel }}</span>
      <Icon name="chevron-down" :size="13" class="date-picker__chevron" :class="{ 'is-open': open }" />
    </button>

    <Teleport to="body">
      <Transition name="date-pop">
        <section
          v-if="open"
          ref="panelRef"
          class="date-panel"
          :style="panelStyle"
          role="dialog"
          :aria-label="type === 'datetime' ? t('选择日期时间') : t('选择日期')"
          @keydown="onPanelKeydown"
          @click="onPanelClick"
        >
          <header class="date-panel__head">
            <button type="button" class="date-panel__nav" :aria-label='t("上一年")' @click="shiftYear(-1)">
              <Icon name="chevrons-left" :size="14" />
            </button>
            <button type="button" class="date-panel__nav" :aria-label='t("上个月")' @click="shiftMonth(-1)">
              <Icon name="chevron-left" :size="14" />
            </button>
            <span class="date-panel__month">{{ monthLabel }}</span>
            <button type="button" class="date-panel__nav" :aria-label='t("下个月")' @click="shiftMonth(1)">
              <Icon name="chevron-right" :size="14" />
            </button>
            <button type="button" class="date-panel__nav" :aria-label='t("下一年")' @click="shiftYear(1)">
              <Icon name="chevrons-right" :size="14" />
            </button>
          </header>

          <div class="date-panel__weekdays" aria-hidden="true">
            <span v-for="weekday in WEEKDAYS" :key="weekday">{{ weekday }}</span>
          </div>

          <div class="date-panel__grid" @keydown="onGridKeydown">
            <button
              v-for="cell in calendarDays"
              :key="cell.key"
              type="button"
              class="date-panel__day"
              :class="{
                'is-outside': !cell.inMonth,
                'is-today': cell.isToday,
                'is-selected': cell.key === selectedKey,
              }"
              :data-day="cell.key"
              :tabindex="cell.key === focusedDayKey ? 0 : -1"
              :aria-label="formatDateLabel(cell.date)"
              :aria-current="cell.isToday ? 'date' : undefined"
              :aria-pressed="cell.key === selectedKey"
              @click="selectDay(cell)"
            >
              {{ cell.day }}
            </button>
          </div>

          <div v-if="type === 'datetime'" class="date-panel__time">
            <span class="date-panel__time-label"><Icon name="clock" :size="13" /> {{ t("时间") }}</span>
            <div class="date-panel__time-controls">
              <div class="time-select">
                <button
                  ref="hourTriggerRef"
                  type="button"
                  class="time-select__trigger"
                  aria-haspopup="listbox"
                  :aria-label='t("小时")'
                  :aria-expanded="timeMenu === 'hour'"
                  @click="toggleTimeMenu('hour')"
                >
                  <span>{{ pad(draftHour) }}</span>
                  <Icon name="chevron-down" :size="11" />
                </button>
                <div
                  v-if="timeMenu === 'hour'"
                  class="time-select__menu"
                  role="listbox"
                  :aria-label='t("小时")'
                  @keydown="onTimeMenuKeydown"
                >
                  <button
                    v-for="hour in HOURS"
                    :key="hour"
                    type="button"
                    class="time-select__option"
                    :class="{ 'is-selected': hour === draftHour }"
                    role="option"
                    :aria-selected="hour === draftHour"
                    :data-hour="hour"
                    @click="chooseHour(hour)"
                  >
                    {{ pad(hour) }}
                  </button>
                </div>
              </div>
              <span class="date-panel__time-sep">:</span>
              <div class="time-select">
                <button
                  ref="minuteTriggerRef"
                  type="button"
                  class="time-select__trigger"
                  aria-haspopup="listbox"
                  :aria-label='t("分钟")'
                  :aria-expanded="timeMenu === 'minute'"
                  @click="toggleTimeMenu('minute')"
                >
                  <span>{{ pad(draftMinute) }}</span>
                  <Icon name="chevron-down" :size="11" />
                </button>
                <div
                  v-if="timeMenu === 'minute'"
                  class="time-select__menu"
                  role="listbox"
                  :aria-label='t("分钟")'
                  @keydown="onTimeMenuKeydown"
                >
                  <button
                    v-for="minute in MINUTES"
                    :key="minute"
                    type="button"
                    class="time-select__option"
                    :class="{ 'is-selected': minute === draftMinute }"
                    role="option"
                    :aria-selected="minute === draftMinute"
                    :data-minute="minute"
                    @click="chooseMinute(minute)"
                  >
                    {{ pad(minute) }}
                  </button>
                </div>
              </div>
            </div>
          </div>

          <footer class="date-panel__foot">
            <BaseButton
              size="sm"
              variant="ghost"
              :disabled="!clearable || !canClear"
              @click="clearValue"
            >{{ t("清除") }}</BaseButton>
            <div class="date-panel__foot-right">
              <BaseButton size="sm" variant="ghost" @click="selectToday">{{ t("今天") }}</BaseButton>
              <BaseButton
                v-if="type === 'datetime'"
                size="sm"
                variant="primary"
                :disabled="!canConfirm"
                @click="applyDate"
              >{{ t("确定") }}</BaseButton>
            </div>
          </footer>
        </section>
      </Transition>
    </Teleport>
  </div>
</template>

<style scoped lang="scss">
.date-picker {
  position: relative;
  width: 100%;
  min-width: 0;
}

.date-picker__trigger {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  height: 30px;
  padding: 0 9px;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--surface-inset);
  color: var(--text-1);
  font-size: 12.5px;
  line-height: 1.5;
  text-align: left;
  transition: border-color 110ms ease, box-shadow 110ms ease, background 110ms ease;
}

.date-picker--sm .date-picker__trigger {
  height: 26px;
  padding: 0 7px;
  gap: 6px;
  font-size: 12px;
}

.date-picker__trigger:hover:not(:disabled) {
  border-color: var(--border-strong);
}

.date-picker__trigger:focus,
.date-picker__trigger.is-open {
  outline: none;
  border-color: var(--border-focus);
  box-shadow: 0 0 0 2px var(--accent-soft);
  background: var(--surface-1);
}

.date-picker__trigger:disabled {
  opacity: 0.6;
  background: var(--surface-2);
  cursor: not-allowed;
}

.is-invalid .date-picker__trigger {
  border-color: var(--danger-border);
}

.date-picker__icon {
  flex-shrink: 0;
  color: var(--text-3);
}

.date-picker__value {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.date-picker__value.is-placeholder {
  color: var(--text-4);
}

.date-picker__chevron {
  flex-shrink: 0;
  color: var(--text-3);
  transition: transform 130ms ease;
}

.date-picker__chevron.is-open {
  transform: rotate(180deg);
}

.date-panel {
  position: fixed;
  z-index: 1500;
  width: 304px;
  max-height: calc(100vh - 16px);
  padding: 12px;
  overflow-y: auto;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-lg);
  background: var(--surface-1);
  box-shadow: var(--shadow-md);
  color: var(--text-1);
  box-sizing: border-box;
}

.date-panel__head {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-bottom: 10px;
}

.date-panel__nav {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  border-radius: var(--radius-sm);
  color: var(--text-3);
  transition: background 110ms ease, color 110ms ease;
}

.date-panel__nav:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.date-panel__month {
  flex: 1;
  text-align: center;
  font-size: 12.5px;
  font-weight: 650;
  letter-spacing: 0.01em;
}

.date-panel__weekdays,
.date-panel__grid {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 2px;
}

.date-panel__weekdays {
  margin-bottom: 4px;
}

.date-panel__weekdays span {
  display: grid;
  place-items: center;
  height: 22px;
  color: var(--text-4);
  font-size: 10.5px;
  font-weight: 550;
}

.date-panel__day {
  display: grid;
  place-items: center;
  height: 30px;
  border-radius: var(--radius-md);
  color: var(--text-2);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  transition: background 100ms ease, color 100ms ease, box-shadow 100ms ease;
}

.date-panel__day:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.date-panel__day.is-outside {
  color: var(--text-4);
}

.date-panel__day.is-today:not(.is-selected) {
  box-shadow: inset 0 0 0 1px var(--accent-border);
  color: var(--text-1);
}

.date-panel__day.is-selected {
  background: var(--accent);
  color: var(--accent-contrast);
  font-weight: 650;
}

.date-panel__day.is-selected:hover {
  background: var(--accent-strong);
  color: var(--accent-contrast);
}

.date-panel__day:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: -1px;
}

.date-panel__time {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px solid var(--border-subtle);
}

.date-panel__time-label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--text-3);
  font-size: 11.5px;
}

.date-panel__time-controls {
  display: flex;
  align-items: center;
  gap: 5px;
}

.date-panel__time-sep {
  color: var(--text-3);
  font-size: 12px;
}

.time-select {
  position: relative;
}

.time-select__trigger {
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  width: 58px;
  height: 28px;
  padding: 0 7px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--surface-inset);
  color: var(--text-1);
  font-family: var(--font-mono);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  transition: border-color 110ms ease, box-shadow 110ms ease;
}

.time-select__trigger:hover {
  border-color: var(--border-strong);
}

.time-select__trigger:focus,
.time-select__trigger[aria-expanded='true'] {
  outline: none;
  border-color: var(--border-focus);
  box-shadow: 0 0 0 2px var(--accent-soft);
}

.time-select__trigger svg {
  color: var(--text-3);
}

.time-select__menu {
  position: absolute;
  left: 0;
  bottom: calc(100% + 4px);
  z-index: 2;
  width: max(100%, 58px);
  max-height: 166px;
  padding: 4px;
  overflow-y: auto;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-md);
  background: var(--surface-1);
  box-shadow: var(--shadow-md);
  overscroll-behavior: contain;
}

.time-select__option {
  display: block;
  width: 100%;
  height: 26px;
  border-radius: var(--radius-sm);
  color: var(--text-2);
  font-family: var(--font-mono);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  text-align: center;
}

.time-select__option:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.time-select__option.is-selected {
  background: var(--accent-soft);
  color: var(--text-1);
  font-weight: 650;
}

.time-select__option:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: -1px;
}

.date-panel__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px solid var(--border-subtle);
}

.date-panel__foot-right {
  display: flex;
  align-items: center;
  gap: 6px;
}

.date-pop-enter-active,
.date-pop-leave-active {
  transition: opacity 100ms ease, transform 120ms cubic-bezier(0.22, 1, 0.36, 1);
}

.date-pop-enter-from,
.date-pop-leave-to {
  opacity: 0;
  transform: translateY(-4px) scale(0.98);
}
</style>
