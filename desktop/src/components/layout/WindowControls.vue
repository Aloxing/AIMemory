<script setup lang="ts">
import { t } from '@/i18n'

import { useWindowControls } from '@/composables/useWindowControls'

const { isDesktop, maximized, minimize, toggleMaximize, close } = useWindowControls()
</script>

<template>
  <div v-if="isDesktop" class="window-controls" role="group" :aria-label='t("窗口控制")'>
    <button type="button" class="window-control" :title='t("最小化")' :aria-label='t("最小化窗口")' @click="minimize">
      <svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true">
        <path d="M2.5 8h11" fill="none" stroke="currentColor" stroke-width="1.25" stroke-linecap="round" />
      </svg>
    </button>
    <button
      type="button"
      class="window-control"
      :title="maximized ? t('还原') : t('最大化')"
      :aria-label="maximized ? t('还原窗口') : t('最大化窗口')"
      @click="toggleMaximize"
    >
      <svg v-if="maximized" viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" stroke-width="1.15" stroke-linejoin="round" aria-hidden="true">
        <path d="M2.75 5.25h8v8h-8z" />
        <path d="M5.25 5.25v-2.5h8v8h-2.5" />
      </svg>
      <svg v-else viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" stroke-width="1.15" aria-hidden="true">
        <rect x="2.75" y="2.75" width="10.5" height="10.5" rx="0.4" />
      </svg>
    </button>
    <button type="button" class="window-control window-control--close" :title='t("关闭")' :aria-label='t("关闭窗口")' @click="close">
      <svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" aria-hidden="true">
        <path d="m3.5 3.5 9 9M12.5 3.5l-9 9" />
      </svg>
    </button>
  </div>
</template>

<style scoped lang="scss">
.window-controls {
  display: flex;
  align-items: stretch;
  align-self: stretch;
  height: 100%;
  margin-left: 4px;
  flex-shrink: 0;
}

.window-control {
  width: 46px;
  height: 100%;
  display: grid;
  place-items: center;
  color: var(--text-2);
  border-radius: 0;
  transition: background 110ms ease, color 110ms ease;
}

.window-control:hover {
  background: var(--surface-3);
  color: var(--text-1);
}

.window-control:active {
  background: var(--surface-4);
}

.window-control:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: -3px;
}

.window-control--close:hover {
  background: #d93b3b;
  color: #ffffff;
}

.window-control--close:active {
  background: #b92f2f;
  color: #ffffff;
}
</style>
