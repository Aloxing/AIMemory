<script setup lang="ts">
withDefaults(defineProps<{ modelValue?: boolean; disabled?: boolean; label?: string }>(), {
  modelValue: false,
  disabled: false,
})
const emit = defineEmits<{ (e: 'update:modelValue', value: boolean): void }>()
</script>

<template>
  <button
    type="button"
    class="switch"
    :class="{ 'is-on': modelValue }"
    role="switch"
    :aria-checked="modelValue"
    :aria-label="label"
    :disabled="disabled"
    @click="emit('update:modelValue', !modelValue)"
  >
    <span class="switch__thumb" />
  </button>
</template>

<style scoped lang="scss">
.switch {
  position: relative;
  width: 32px;
  height: 18px;
  border-radius: 999px;
  border: 1px solid var(--border-strong);
  background: var(--surface-3);
  transition: background 140ms ease, border-color 140ms ease;
  flex-shrink: 0;
}

.switch__thumb {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 12px;
  height: 12px;
  border-radius: 50%;
  background: var(--text-3);
  transition: transform 140ms cubic-bezier(0.22, 1, 0.36, 1), background 140ms ease;
}

.switch.is-on {
  background: var(--accent);
  border-color: var(--accent);
}

.switch.is-on .switch__thumb {
  transform: translateX(14px);
  background: var(--accent-contrast);
}

.switch:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: 2px;
}

.switch:disabled {
  opacity: 0.5;
}
</style>
