<script setup lang="ts">
withDefaults(
  defineProps<{
    modelValue?: string
    placeholder?: string
    disabled?: boolean
    rows?: number
    mono?: boolean
    resize?: 'none' | 'vertical' | 'both'
    invalid?: boolean
  }>(),
  { disabled: false, rows: 4, mono: false, resize: 'vertical', invalid: false },
)

defineEmits<{ (e: 'update:modelValue', value: string): void }>()
</script>

<template>
  <textarea
    class="textarea"
    :class="{ 'textarea--mono': mono, 'is-invalid': invalid }"
    :value="modelValue ?? ''"
    :rows="rows"
    :placeholder="placeholder"
    :disabled="disabled"
    :style="{ resize }"
    spellcheck="false"
    @input="$emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
  />
</template>

<style scoped lang="scss">
.textarea {
  width: 100%;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: var(--surface-inset);
  color: var(--text-1);
  padding: 7px 9px;
  font-size: 12.5px;
  line-height: 1.6;
  min-height: 64px;
  transition: border-color 110ms ease, box-shadow 110ms ease;
}

.textarea::placeholder {
  color: var(--text-4);
}

.textarea:hover:not(:disabled) {
  border-color: var(--border-strong);
}

.textarea:focus {
  outline: none;
  border-color: var(--border-focus);
  box-shadow: 0 0 0 2px var(--accent-soft);
  background: var(--surface-1);
}

.textarea:disabled {
  opacity: 0.6;
}

.textarea--mono {
  font-family: var(--font-mono);
  font-size: 12px;
  line-height: 1.65;
}

.is-invalid {
  border-color: var(--danger-border);
}
</style>
