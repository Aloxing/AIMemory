<script setup lang="ts">
import { t } from '@/i18n'

import { computed } from 'vue'
import Icon from '@/components/base/Icon.vue'
import WindowControls from '@/components/layout/WindowControls.vue'
import { useAppStore } from '@/stores/app'
import { useTheme } from '@/composables/useTheme'

const app = useAppStore()
const { theme, cycleTheme } = useTheme()

const themeIcon = computed(() => (theme.value === 'dark' ? 'moon' : theme.value === 'light' ? 'sun' : 'monitor'))
const themeTitle = computed(() => {
  const labels: Record<string, string> = { dark: t('深色主题'), light: t('浅色主题'), system: t('跟随系统') }
  return t('{0} · 点击切换', labels[theme.value])
})
</script>

<template>
  <header class="topbar" data-tauri-drag-region="deep">
    <button
      type="button"
      class="icon-btn topbar__toggle"
      data-tauri-drag-region="false"
      :title='t("展开/收起导航 (Ctrl B)")'
      :aria-label='t("展开/收起导航")'
      @click="app.toggleSidebar()"
    >
      <Icon name="panel-left" :size="17" />
    </button>

    <div class="topbar__center">
      <button type="button" class="search-trigger" @click="app.globalSearchOpen = true">
        <Icon name="search" :size="14" />
        <span class="search-trigger__text">{{ t("搜索项目、对话、知识与消息…") }}</span>
        <kbd>{{ t("Ctrl K") }}</kbd>
      </button>
    </div>

    <div class="topbar__right">
      <button type="button" class="icon-btn" :title="themeTitle" :aria-label='t("切换主题")' @click="cycleTheme">
        <Icon :name="themeIcon" :size="16" />
      </button>
      <button
        type="button"
        class="icon-btn"
        :class="{ 'is-on': app.layout.inspectorVisible }"
        :title='t("显示/隐藏 Inspector (Ctrl J)")'
        :aria-label='t("切换 Inspector")'
        @click="app.toggleInspector()"
      >
        <Icon name="panel-right" :size="16" />
      </button>
      <WindowControls />
    </div>
  </header>
</template>

<style scoped lang="scss">
.topbar {
  grid-area: topbar;
  display: flex;
  align-items: center;
  gap: 14px;
  height: 48px;
  padding: 0 13px 0 12px;
  background: var(--bg-topbar);
  border-bottom: 1px solid var(--border-subtle);
  min-width: 0;
  z-index: 20;
  user-select: none;
}

.topbar__center {
  flex: 1;
  display: flex;
  justify-content: center;
  min-width: 0;
}

.search-trigger {
  width: min(560px, 100%);
  height: 32px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 9px 0 11px;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--surface-inset);
  color: var(--text-3);
  font-size: 13px;
  transition: border-color 110ms ease, background 110ms ease, color 110ms ease;
}

.search-trigger:hover {
  border-color: var(--border-strong);
  background: var(--surface-2);
  color: var(--text-2);
}

.search-trigger__text {
  flex: 1;
  text-align: left;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.search-trigger kbd {
  font-family: var(--font-mono);
  font-size: 10.5px;
  color: var(--text-3);
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 3px;
  padding: 1px 5px;
  white-space: nowrap;
}

.topbar__right {
  display: flex;
  align-items: center;
  align-self: stretch;
  height: 100%;
  gap: 4px;
  flex-shrink: 0;
}

/* Window controls sit flush with the titlebar edge, while browser development
   (where WindowControls is not rendered) keeps the normal right padding. */
.topbar__right :deep(.window-controls) {
  margin-right: -13px;
}

.icon-btn {
  width: 30px;
  height: 30px;
  display: grid;
  place-items: center;
  border-radius: var(--radius-sm);
  color: var(--text-3);
  transition: background 110ms ease, color 110ms ease;
}

.icon-btn:hover {
  background: var(--surface-2);
  color: var(--text-1);
}

.icon-btn.is-on {
  color: var(--accent-strong);
  background: var(--accent-soft);
}
</style>
