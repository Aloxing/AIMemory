<script setup lang="ts">
import { t } from '@/i18n'

import { computed, nextTick, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import Icon from './Icon.vue'

export interface SelectOption {
  value: string | number
  label: string
  disabled?: boolean
}

const props = withDefaults(
  defineProps<{
    modelValue?: string | number | null
    options: SelectOption[]
    placeholder?: string
    disabled?: boolean
    size?: 'sm' | 'md'
    invalid?: boolean
    ariaLabel?: string
  }>(),
  { disabled: false, size: 'md', invalid: false },
)

const emit = defineEmits<{ (e: 'update:modelValue', value: string): void }>()

const uid = `ai-select-${Math.random().toString(36).slice(2, 10)}`
const listboxId = `${uid}-listbox`

const open = ref(false)
const activeIndex = ref(-1)
const triggerRef = ref<HTMLButtonElement | null>(null)
const menuRef = ref<HTMLDivElement | null>(null)
const menuStyle = ref<Record<string, string>>({})

const normalizedValue = computed(() => {
  if (props.modelValue === undefined || props.modelValue === null) return ''
  return String(props.modelValue)
})

const selectedOption = computed(() =>
  props.options.find((option) => String(option.value) === normalizedValue.value),
)

const displayLabel = computed(() => {
  if (selectedOption.value) return selectedOption.value.label
  if (props.placeholder !== undefined) return props.placeholder
  return t('请选择')
})

const enabledOptions = computed(() =>
  props.options
    .map((option, index) => ({ option, index }))
    .filter((item) => !item.option.disabled),
)

function updatePosition() {
  const trigger = triggerRef.value
  if (!trigger) return
  const rect = trigger.getBoundingClientRect()
  const viewportWidth = window.innerWidth
  const viewportHeight = window.innerHeight
  const width = Math.min(Math.max(rect.width, 160), viewportWidth - 16)
  const spaceBelow = viewportHeight - rect.bottom - 8
  const spaceAbove = rect.top - 8
  const openUp = spaceBelow < 180 && spaceAbove > spaceBelow
  const maxHeight = Math.min(300, Math.max(120, openUp ? spaceAbove : spaceBelow))
  const left = Math.max(8, Math.min(rect.left, viewportWidth - width - 8))
  menuStyle.value = openUp
    ? {
        left: `${left}px`,
        bottom: `${viewportHeight - rect.top + 4}px`,
        width: `${width}px`,
        maxHeight: `${maxHeight}px`,
      }
    : {
        left: `${left}px`,
        top: `${rect.bottom + 4}px`,
        width: `${width}px`,
        maxHeight: `${maxHeight}px`,
      }
}

function scrollActiveIntoView() {
  if (!open.value) return
  const option = menuRef.value?.querySelector<HTMLElement>(`[data-option-index="${activeIndex.value}"]`)
  option?.scrollIntoView({ block: 'nearest' })
}

function onViewportChange() {
  updatePosition()
}

function onWindowBlur() {
  closeMenu(false)
}

function onDocumentPointerDown(event: PointerEvent) {
  if (!open.value) return
  const target = event.target as Node | null
  if (!target) return
  if (triggerRef.value?.contains(target) || menuRef.value?.contains(target)) return
  closeMenu(false)
}

function attachListeners() {
  window.addEventListener('resize', updatePosition)
  window.addEventListener('scroll', onViewportChange, true)
  window.addEventListener('blur', onWindowBlur)
  document.addEventListener('pointerdown', onDocumentPointerDown, true)
}

function detachListeners() {
  window.removeEventListener('resize', updatePosition)
  window.removeEventListener('scroll', onViewportChange, true)
  window.removeEventListener('blur', onWindowBlur)
  document.removeEventListener('pointerdown', onDocumentPointerDown, true)
}

function openMenu() {
  if (props.disabled) return
  const selectedIndex = props.options.findIndex(
    (option) => String(option.value) === normalizedValue.value && !option.disabled,
  )
  activeIndex.value = selectedIndex >= 0 ? selectedIndex : (enabledOptions.value[0]?.index ?? -1)
  updatePosition()
  open.value = true
}

function closeMenu(refocus = false) {
  if (!open.value) return
  open.value = false
  activeIndex.value = -1
  if (refocus) {
    nextTick(() => triggerRef.value?.focus({ preventScroll: true }))
  }
}

function toggleMenu() {
  if (props.disabled) return
  if (open.value) closeMenu(true)
  else openMenu()
}

function choose(index: number) {
  const option = props.options[index]
  if (!option || option.disabled) return
  const value = String(option.value)
  if (value !== normalizedValue.value) emit('update:modelValue', value)
  closeMenu(true)
}

function hoverOption(index: number, disabled?: boolean) {
  if (!open.value || disabled) return
  activeIndex.value = index
}

function moveActive(delta: 1 | -1) {
  const enabled = enabledOptions.value
  if (!enabled.length) {
    activeIndex.value = -1
    return
  }
  const currentPosition = enabled.findIndex((item) => item.index === activeIndex.value)
  if (currentPosition < 0) {
    activeIndex.value = delta > 0 ? enabled[0].index : enabled[enabled.length - 1].index
    return
  }
  const nextPosition = (currentPosition + delta + enabled.length) % enabled.length
  activeIndex.value = enabled[nextPosition].index
}

function firstEnabled() {
  activeIndex.value = enabledOptions.value[0]?.index ?? -1
}

function lastEnabled() {
  activeIndex.value = enabledOptions.value[enabledOptions.value.length - 1]?.index ?? -1
}

let typeBuffer = ''
let typeBufferTimer: ReturnType<typeof setTimeout> | undefined

function clearTypeBuffer() {
  typeBuffer = ''
  if (typeBufferTimer) {
    clearTimeout(typeBufferTimer)
    typeBufferTimer = undefined
  }
}

function onTypeahead(character: string) {
  typeBuffer += character.toLowerCase()
  if (typeBufferTimer) clearTimeout(typeBufferTimer)
  typeBufferTimer = setTimeout(clearTypeBuffer, 500)

  const enabled = enabledOptions.value
  if (!enabled.length) return
  const currentPosition = enabled.findIndex((item) => item.index === activeIndex.value)
  const start = currentPosition < 0 ? -1 : currentPosition
  for (let step = 1; step <= enabled.length; step++) {
    const item = enabled[(start + step + enabled.length) % enabled.length]
    if (item.option.label.toLowerCase().startsWith(typeBuffer)) {
      if (!open.value) openMenu()
      activeIndex.value = item.index
      return
    }
  }
}

function onTriggerKeydown(event: KeyboardEvent) {
  if (props.disabled) return
  const { key } = event

  if (!open.value) {
    if (key === 'ArrowDown' || key === 'ArrowUp') {
      event.preventDefault()
      openMenu()
      return
    }
    if (key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) {
      onTypeahead(key)
    }
    return
  }

  switch (key) {
    case 'ArrowDown':
      event.preventDefault()
      moveActive(1)
      break
    case 'ArrowUp':
      event.preventDefault()
      moveActive(-1)
      break
    case 'Home':
      event.preventDefault()
      firstEnabled()
      break
    case 'End':
      event.preventDefault()
      lastEnabled()
      break
    case 'Enter':
    case ' ':
      event.preventDefault()
      if (activeIndex.value >= 0) choose(activeIndex.value)
      break
    case 'Escape':
      event.preventDefault()
      event.stopPropagation()
      closeMenu(true)
      break
    case 'Tab':
      closeMenu(false)
      break
    default:
      if (key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) {
        event.preventDefault()
        onTypeahead(key)
      }
  }
}

function noop() {}

watch(open, async (isOpen) => {
  if (isOpen) {
    attachListeners()
    await nextTick()
    updatePosition()
    scrollActiveIntoView()
  } else {
    detachListeners()
    clearTypeBuffer()
  }
})

watch(activeIndex, () => {
  if (open.value) nextTick(scrollActiveIntoView)
})

watch(
  () => props.disabled,
  (disabled) => {
    if (disabled) closeMenu(false)
  },
)

onBeforeUnmount(() => {
  detachListeners()
  clearTypeBuffer()
})

onDeactivated(() => {
  closeMenu(false)
  clearTypeBuffer()
})
</script>

<template>
  <div class="select-wrap" :class="[`select-wrap--${size}`, { 'is-invalid': invalid }]">
    <button
      ref="triggerRef"
      type="button"
      class="select-wrap__trigger"
      :class="{ 'is-open': open }"
      role="combobox"
      aria-haspopup="listbox"
      :aria-expanded="open"
      :aria-controls="listboxId"
      :aria-activedescendant="open && activeIndex >= 0 ? `${listboxId}-opt-${activeIndex}` : undefined"
      :aria-label="ariaLabel"
      :disabled="disabled"
      @click="toggleMenu"
      @keydown="onTriggerKeydown"
    >
      <span class="select-wrap__value" :class="{ 'is-placeholder': !selectedOption }">{{ displayLabel }}</span>
      <Icon name="chevron-down" :size="13" class="select-wrap__chevron" :class="{ 'is-open': open }" />
    </button>

    <Teleport to="body">
      <Transition name="select-pop">
        <div
          v-if="open"
          :id="listboxId"
          ref="menuRef"
          class="select-menu"
          role="listbox"
          :style="menuStyle"
          @mousedown.prevent="noop"
        >
          <div v-if="!options.length" class="select-menu__empty">{{ t("暂无选项") }}</div>
          <div
            v-for="(option, index) in options"
            :id="`${listboxId}-opt-${index}`"
            :key="`${option.value}-${index}`"
            class="select-menu__option"
            :class="{
              'is-active': activeIndex === index,
              'is-selected': String(option.value) === normalizedValue,
            }"
            :data-option-index="index"
            role="option"
            :aria-selected="String(option.value) === normalizedValue"
            :aria-disabled="option.disabled ? 'true' : undefined"
            :title="option.label"
            @mouseenter="hoverOption(index, option.disabled)"
            @click="choose(index)"
          >
            <Icon name="check" :size="13" class="select-menu__check" />
            <span class="select-menu__label">{{ option.label }}</span>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<style scoped lang="scss">
.select-wrap {
  position: relative;
  width: 100%;
  min-width: 0;
}

.select-wrap__trigger {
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

.select-wrap--sm .select-wrap__trigger {
  height: 26px;
  gap: 6px;
  padding: 0 7px;
  font-size: 12px;
}

.select-wrap__trigger:hover:not(:disabled) {
  border-color: var(--border-strong);
}

.select-wrap__trigger:focus,
.select-wrap__trigger.is-open {
  outline: none;
  border-color: var(--border-focus);
  box-shadow: 0 0 0 2px var(--accent-soft);
  background: var(--surface-1);
}

.select-wrap__trigger:disabled {
  opacity: 0.6;
  background: var(--surface-2);
  cursor: not-allowed;
}

.is-invalid .select-wrap__trigger {
  border-color: var(--danger-border);
}

.select-wrap__value {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.select-wrap__value.is-placeholder {
  color: var(--text-4);
}

.select-wrap__chevron {
  flex-shrink: 0;
  color: var(--text-3);
  transition: transform 130ms ease;
}

.select-wrap__chevron.is-open {
  transform: rotate(180deg);
}

.select-menu {
  position: fixed;
  z-index: 1500;
  box-sizing: border-box;
  padding: 4px;
  overflow-y: auto;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-md);
  background: var(--surface-1);
  box-shadow: var(--shadow-md);
  overscroll-behavior: contain;
}

.select-menu__option {
  display: flex;
  align-items: center;
  gap: 7px;
  min-height: 29px;
  padding: 4px 8px;
  border-radius: var(--radius-sm);
  color: var(--text-2);
  font-size: 12.5px;
  line-height: 1.35;
  cursor: pointer;
  user-select: none;
}

.select-menu__option.is-active {
  background: var(--surface-2);
  color: var(--text-1);
}

.select-menu__option.is-selected {
  color: var(--text-1);
  font-weight: 550;
}

.select-menu__option[aria-disabled='true'] {
  opacity: 0.5;
  color: var(--text-4);
  cursor: not-allowed;
}

.select-menu__check {
  flex-shrink: 0;
  color: var(--text-1);
  opacity: 0;
}

.select-menu__option.is-selected .select-menu__check {
  opacity: 1;
}

.select-menu__label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.select-menu__empty {
  padding: 8px;
  color: var(--text-4);
  font-size: 12px;
  text-align: center;
}

.select-pop-enter-active,
.select-pop-leave-active {
  transition: opacity 100ms ease, transform 120ms cubic-bezier(0.22, 1, 0.36, 1);
}

.select-pop-enter-from,
.select-pop-leave-to {
  opacity: 0;
  transform: translateY(-4px) scale(0.98);
}
</style>
