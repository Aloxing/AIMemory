<script setup lang="ts">
withDefaults(defineProps<{ modelValue?: boolean; disabled?: boolean; label?: string }>(), {
  modelValue: false,
  disabled: false,
})
const emit = defineEmits<{ (e: 'update:modelValue', value: boolean): void }>()
</script>

<template>
  <label class="checkbox" :class="{ 'is-disabled': disabled }">
    <input
      type="checkbox"
      :checked="modelValue"
      :disabled="disabled"
      @change="emit('update:modelValue', ($event.target as HTMLInputElement).checked)"
    />
    <span class="checkbox__box">
      <svg viewBox="0 0 12 12" width="10" height="10"><path d="m2 6.2 2.4 2.4L9.8 3.2" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" /></svg>
    </span>
    <span v-if="label || $slots.default" class="checkbox__label"><slot>{{ label }}</slot></span>
  </label>
</template>

<style scoped lang="scss">
.checkbox {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  cursor: pointer;
  user-select: none;
  font-size: 12.5px;
  color: var(--text-2);
  line-height: 1.4;
}

.checkbox input {
  position: absolute;
  opacity: 0;
  pointer-events: none;
}

.checkbox__box {
  width: 14px;
  height: 14px;
  display: grid;
  place-items: center;
  border-radius: 3px;
  border: 1px solid var(--border-strong);
  background: var(--surface-inset);
  color: var(--accent-contrast);
  flex-shrink: 0;
  transition: background 110ms ease, border-color 110ms ease;
}

.checkbox__box svg {
  opacity: 0;
  transform: scale(0.7);
  transition: opacity 110ms ease, transform 110ms ease;
}

.checkbox input:checked + .checkbox__box {
  background: var(--accent);
  border-color: var(--accent);
}

.checkbox input:checked + .checkbox__box svg {
  opacity: 1;
  transform: scale(1);
}

.checkbox input:focus-visible + .checkbox__box {
  outline: 2px solid var(--focus-ring);
  outline-offset: 1px;
}

.checkbox:hover .checkbox__box {
  border-color: var(--accent-border);
}

.checkbox.is-disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
</style>
