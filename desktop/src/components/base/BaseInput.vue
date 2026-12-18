<script setup lang="ts">
import Icon from './Icon.vue'

withDefaults(
  defineProps<{
    modelValue?: string | number | null
    type?: string
    placeholder?: string
    disabled?: boolean
    icon?: string
    mono?: boolean
    invalid?: boolean
    size?: 'sm' | 'md'
    autocomplete?: string
    min?: number | string
    max?: number | string
    step?: number | string
  }>(),
  { type: 'text', disabled: false, mono: false, invalid: false, size: 'md' },
)

defineEmits<{ (e: 'update:modelValue', value: string): void; (e: 'enter', event: KeyboardEvent): void }>()
</script>

<template>
  <div class="input-wrap" :class="[`input-wrap--${size}`, { 'is-invalid': invalid, 'has-icon': !!icon }]">
    <Icon v-if="icon" class="input-wrap__icon" :name="icon" :size="14" />
    <input
      class="input-wrap__input"
      :class="{ mono }"
      :type="type"
      :value="modelValue ?? ''"
      :placeholder="placeholder"
      :disabled="disabled"
      :autocomplete="autocomplete"
      :min="min"
      :max="max"
      :step="step"
      @input="$emit('update:modelValue', ($event.target as HTMLInputElement).value)"
      @keydown.enter="$emit('enter', $event)"
    />
  </div>
</template>

<style scoped lang="scss">
.input-wrap {
  position: relative;
  display: flex;
  align-items: center;
  width: 100%;
}

.input-wrap__icon {
  position: absolute;
  left: 9px;
  color: var(--text-3);
  pointer-events: none;
}

.input-wrap__input {
  width: 100%;
  height: 30px;
  padding: 0 9px;
  border-radius: var(--radius-md);
  border: 1px solid var(--border);
  background: var(--surface-inset);
  color: var(--text-1);
  font-size: 12.5px;
  line-height: 1.5;
  transition: border-color 110ms ease, box-shadow 110ms ease, background 110ms ease;
}

.input-wrap.has-icon .input-wrap__input {
  padding-left: 29px;
}

.input-wrap--sm .input-wrap__input {
  height: 26px;
  font-size: 12px;
}

.input-wrap__input::placeholder {
  color: var(--text-4);
}

.input-wrap__input:hover:not(:disabled) {
  border-color: var(--border-strong);
}

.input-wrap__input:focus {
  outline: none;
  border-color: var(--border-focus);
  box-shadow: 0 0 0 2px var(--accent-soft);
  background: var(--surface-1);
}

.input-wrap__input:disabled {
  opacity: 0.6;
  background: var(--surface-2);
}

.input-wrap__input[type='number'] {
  appearance: textfield;
}

.input-wrap__input[type='number']::-webkit-inner-spin-button,
.input-wrap__input[type='number']::-webkit-outer-spin-button {
  margin: 0;
  -webkit-appearance: none;
}

.input-wrap.is-invalid .input-wrap__input {
  border-color: var(--danger-border);
}

.mono {
  font-family: var(--font-mono);
  font-size: 12px;
}
</style>
