<script setup lang="ts">
import Icon from './Icon.vue'

withDefaults(
  defineProps<{
    variant?: 'default' | 'primary' | 'ghost' | 'danger' | 'subtle'
    size?: 'sm' | 'md'
    icon?: string
    iconRight?: string
    loading?: boolean
    disabled?: boolean
    type?: 'button' | 'submit' | 'reset'
    active?: boolean
  }>(),
  { variant: 'default', size: 'md', loading: false, disabled: false, type: 'button', active: false },
)

defineEmits<{ (e: 'click', event: MouseEvent): void }>()
</script>

<template>
  <button
    class="btn"
    :class="[`btn--${variant}`, `btn--${size}`, { 'is-loading': loading, 'is-active': active }]"
    :type="type"
    :disabled="disabled || loading"
    @click="$emit('click', $event)"
  >
    <span v-if="loading" class="btn__spinner" />
    <Icon v-else-if="icon" :name="icon" :size="size === 'sm' ? 13 : 14" />
    <span v-if="$slots.default" class="btn__label"><slot /></span>
    <Icon v-if="iconRight && !loading" :name="iconRight" :size="size === 'sm' ? 12 : 13" />
  </button>
</template>

<style scoped lang="scss">
.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 30px;
  padding: 0 11px;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--text-1);
  font-size: 12.5px;
  font-weight: 500;
  white-space: nowrap;
  transition: background 110ms ease, border-color 110ms ease, color 110ms ease, box-shadow 110ms ease;
  user-select: none;
}

.btn:hover:not(:disabled) {
  background: var(--surface-2);
  border-color: var(--border-strong);
}

.btn:active:not(:disabled) {
  background: var(--surface-3);
}

.btn:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: 1px;
}

.btn:disabled {
  opacity: 0.48;
}

.btn--sm {
  height: 26px;
  padding: 0 8px;
  font-size: 11.5px;
  gap: 5px;
  border-radius: var(--radius-sm);
}

.btn--primary {
  background: var(--accent);
  border-color: var(--accent);
  color: var(--accent-contrast);
  font-weight: 600;
}

.btn--primary:hover:not(:disabled) {
  background: var(--accent-strong);
  border-color: var(--accent-strong);
}

.btn--primary:active:not(:disabled) {
  background: var(--accent);
  opacity: 0.9;
}

.btn--ghost {
  background: transparent;
  border-color: transparent;
  color: var(--text-2);
}

.btn--ghost:hover:not(:disabled) {
  background: var(--surface-2);
  border-color: var(--border);
  color: var(--text-1);
}

.btn--subtle {
  background: var(--surface-2);
  border-color: var(--border-subtle);
  color: var(--text-2);
}

.btn--subtle:hover:not(:disabled) {
  color: var(--text-1);
}

.btn--danger {
  background: transparent;
  border-color: var(--danger-border);
  color: var(--danger);
}

.btn--danger:hover:not(:disabled) {
  background: var(--danger);
  border-color: var(--danger);
  color: #fff;
}

.btn.is-active {
  background: var(--accent-soft);
  border-color: var(--accent-border);
  color: var(--accent-strong);
}

.btn__spinner {
  width: 12px;
  height: 12px;
  border-radius: 50%;
  border: 1.6px solid currentColor;
  border-right-color: transparent;
  animation: spin 700ms linear infinite;
  opacity: 0.8;
}

.btn__label {
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
