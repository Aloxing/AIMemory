<script setup lang="ts">
import { t } from '@/i18n'

import { nextTick, onActivated, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import Icon from './Icon.vue'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    title?: string
    subtitle?: string
    width?: string
    size?: 'sm' | 'md' | 'lg' | 'xl'
    closeOnBackdrop?: boolean
  }>(),
  { width: '', size: 'md', closeOnBackdrop: true },
)

const emit = defineEmits<{ (e: 'update:modelValue', value: boolean): void }>()
const panel = ref<HTMLElement | null>(null)

function close() {
  emit('update:modelValue', false)
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.stopPropagation()
    close()
  }
}

watch(
  () => props.modelValue,
  async (open) => {
    if (open) {
      window.addEventListener('keydown', onKeydown)
      await nextTick()
      const el = panel.value?.querySelector<HTMLElement>('[data-autofocus], input:not([type=hidden]), textarea, select, button')
      if (el && !panel.value?.contains(document.activeElement)) el.focus({ preventScroll: true })
    } else {
      window.removeEventListener('keydown', onKeydown)
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))

onDeactivated(() => {
  if (props.modelValue) close()
  window.removeEventListener('keydown', onKeydown)
})

onActivated(() => {
  if (props.modelValue) window.addEventListener('keydown', onKeydown)
})

function widthValue(): string {
  if (props.width) return props.width
  const sizes: Record<string, string> = { sm: '420px', md: '540px', lg: '720px', xl: '940px' }
  return sizes[props.size]
}
</script>

<template>
  <Teleport to="body">
    <Transition name="dialog">
      <div v-if="modelValue" class="dialog-root" role="presentation">
        <div class="dialog-backdrop" @mousedown="closeOnBackdrop && close()" />
        <div class="dialog-wrap" @mousedown.self="closeOnBackdrop && close()">
          <section
            ref="panel"
            class="dialog-panel"
            :style="{ width: widthValue() }"
            role="dialog"
            aria-modal="true"
            :aria-label="title"
          >
            <header class="dialog-head">
              <div class="dialog-head__titles">
                <h2 v-if="title">{{ title }}</h2>
                <p v-if="subtitle">{{ subtitle }}</p>
              </div>
              <button type="button" class="dialog-close" :aria-label='t("关闭")' @click="close">
                <Icon name="x" :size="15" />
              </button>
            </header>
            <div class="dialog-body">
              <slot />
            </div>
            <footer v-if="$slots.footer" class="dialog-foot">
              <slot name="footer" />
            </footer>
          </section>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped lang="scss">
.dialog-root {
  position: fixed;
  inset: 0;
  z-index: 1000;
  display: grid;
  place-items: center;
}

.dialog-backdrop {
  position: absolute;
  inset: 0;
  background: var(--overlay);
}

.dialog-wrap {
  position: relative;
  z-index: 1;
  max-width: calc(100vw - 40px);
  max-height: calc(100vh - 56px);
  display: flex;
}

.dialog-panel {
  display: flex;
  flex-direction: column;
  max-width: 100%;
  max-height: calc(100vh - 56px);
  background: var(--surface-1);
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-lg);
  overflow: hidden;
  animation: scale-in 180ms cubic-bezier(0.16, 1, 0.3, 1);
}

.dialog-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  padding: 15px 18px 12px;
  border-bottom: 1px solid var(--border-subtle);
  flex-shrink: 0;
}

.dialog-head h2 {
  font-size: 15px;
  font-weight: 650;
  letter-spacing: -0.01em;
  line-height: 1.35;
}

.dialog-head p {
  color: var(--text-3);
  font-size: 12px;
  margin-top: 3px;
}

.dialog-close {
  width: 26px;
  height: 26px;
  display: grid;
  place-items: center;
  border-radius: 5px;
  color: var(--text-3);
  flex-shrink: 0;
  transition: background 110ms ease, color 110ms ease;
}

.dialog-close:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.dialog-body {
  padding: 16px 18px;
  overflow-y: auto;
  overflow-x: hidden;
  min-height: 0;
  flex: 1;
}

.dialog-foot {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 11px 18px;
  border-top: 1px solid var(--border-subtle);
  background: var(--surface-2);
  flex-shrink: 0;
}

.dialog-enter-active,
.dialog-leave-active {
  transition: opacity 160ms ease;
}

.dialog-enter-from,
.dialog-leave-to {
  opacity: 0;
}
</style>
