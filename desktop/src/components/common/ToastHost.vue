<script setup lang="ts">
import { t } from '@/i18n'

import Icon from '@/components/base/Icon.vue'
import { useToastStore } from '@/stores/toast'

const toast = useToastStore()
const iconMap = { success: 'check', error: 'alert', info: 'info', warning: 'alert' } as const
</script>

<template>
  <Teleport to="body">
    <div class="toasts" aria-live="polite" aria-atomic="false">
      <TransitionGroup name="toast">
        <div v-for="item in toast.items" :key="item.id" class="toast-item" :class="`toast-item--${item.kind}`">
          <div class="toast-item__icon"><Icon :name="iconMap[item.kind]" :size="15" /></div>
          <div class="grow">
            <div class="toast-item__message">{{ item.message }}</div>
            <div v-if="item.detail" class="toast-item__detail">{{ item.detail }}</div>
          </div>
          <button type="button" class="toast-item__close" :aria-label='t("关闭")' @click="toast.dismiss(item.id)">
            <Icon name="x" :size="13" />
          </button>
        </div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<style scoped lang="scss">
.toasts {
  position: fixed;
  right: 18px;
  bottom: 42px;
  z-index: 2000;
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-width: min(380px, calc(100vw - 36px));
  pointer-events: none;
}

.toast-item {
  pointer-events: auto;
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 10px 11px;
  background: var(--surface-1);
  border: 1px solid var(--border-strong);
  border-left-width: 3px;
  border-radius: 7px;
  box-shadow: var(--shadow-md);
  animation: toast-in 200ms cubic-bezier(0.16, 1, 0.3, 1);
}

.toast-item--success { border-left-color: var(--success); }
.toast-item--error { border-left-color: var(--danger); }
.toast-item--warning { border-left-color: var(--warning); }
.toast-item--info { border-left-color: var(--accent); }

.toast-item__icon {
  width: 20px;
  height: 20px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  margin-top: 1px;
}

.toast-item--success .toast-item__icon { color: var(--success); }
.toast-item--error .toast-item__icon { color: var(--danger); }
.toast-item--warning .toast-item__icon { color: var(--warning); }
.toast-item--info .toast-item__icon { color: var(--accent); }

.toast-item__message {
  font-size: 12.5px;
  color: var(--text-1);
  line-height: 1.45;
  word-break: break-word;
}

.toast-item__detail {
  margin-top: 3px;
  font-size: 11.5px;
  color: var(--text-3);
  line-height: 1.45;
  word-break: break-word;
}

.toast-item__close {
  color: var(--text-4);
  width: 20px;
  height: 20px;
  display: grid;
  place-items: center;
  border-radius: 4px;
  flex-shrink: 0;
}

.toast-item__close:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.toast-enter-active,
.toast-leave-active {
  transition: opacity 160ms ease, transform 160ms ease;
}

.toast-enter-from,
.toast-leave-to {
  opacity: 0;
  transform: translateX(14px);
}
</style>
