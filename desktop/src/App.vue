<script setup lang="ts">
import { t } from '@/i18n'

import { onBeforeUnmount, onMounted } from 'vue'
import { useAppStore } from '@/stores/app'
import AppShell from '@/components/layout/AppShell.vue'
import WindowControls from '@/components/layout/WindowControls.vue'
import ToastHost from '@/components/common/ToastHost.vue'
import Icon from '@/components/base/Icon.vue'
import { isTauriRuntime } from '@/services/http'

const app = useAppStore()
const desktop = isTauriRuntime()

function retryBoot() {
  window.location.reload()
}

function suppressNativeContextMenu(event: MouseEvent) {
  event.preventDefault()
}

onMounted(() => window.addEventListener('contextmenu', suppressNativeContextMenu))
onBeforeUnmount(() => window.removeEventListener('contextmenu', suppressNativeContextMenu))
</script>

<template>
  <div v-if="app.booting" class="boot-screen" data-tauri-drag-region="deep" role="status" aria-live="polite" :aria-label='t("正在启动 AIMemory")'>
    <div v-if="desktop" class="boot-window-controls" data-tauri-drag-region="false"><WindowControls /></div>
    <div class="boot-brand">
      <div class="boot-logo">
        <img src="/favicon.png" alt="" aria-hidden="true" />
      </div>
      <h1 class="boot-brand__name">{{ t("AIMemory") }}</h1>
    </div>
    <p class="boot-startup-sub">{{ t("正在启动本地记忆服务…") }}</p>
    <div class="boot-bar"><span /></div>
  </div>

  <div v-else-if="app.bootError" class="boot-screen" data-tauri-drag-region="deep">
    <div v-if="desktop" class="boot-window-controls" data-tauri-drag-region="false"><WindowControls /></div>
    <div class="boot-card boot-card--error" data-tauri-drag-region="false">
      <div class="boot-error-icon"><Icon name="alert" :size="22" /></div>
      <h1>{{ t("无法连接本地 Core Service") }}</h1>
      <p class="boot-sub">{{ t("AIMemory 需要 Go 后端服务提供数据。请检查服务进程与启动配置后重试。") }}</p>
      <pre class="boot-error-detail">{{ app.bootError }}</pre>
      <div class="boot-error-hint"> {{ t("桌面模式由 Tauri 自动启动服务；浏览器开发模式需要先运行") }} <code>core/bin/aimemory.exe --port 8787 --token ...</code> {{ t("并配置") }} <code>desktop/.env.development</code>{{ t("。") }}
      </div>
      <button type="button" class="boot-retry" @click="retryBoot">
        <Icon name="refresh" :size="14" /> {{ t("重试") }} </button>
    </div>
  </div>

  <template v-else>
    <AppShell />
    <div v-if="app.prewarming" class="boot-screen boot-overlay" data-tauri-drag-region="deep" role="status" aria-live="polite" :aria-label='t("正在缓存页面内容")'>
      <div v-if="desktop" class="boot-window-controls" data-tauri-drag-region="false"><WindowControls /></div>
      <div class="boot-brand">
        <div class="boot-logo">
          <img src="/favicon.png" alt="" aria-hidden="true" />
        </div>
        <h1 class="boot-brand__name">{{ t("AIMemory") }}</h1>
      </div>
      <p class="boot-startup-sub">{{ app.prewarmLabel || t('正在缓存全部页面内容…') }}</p>
      <div class="boot-bar"><span /></div>
    </div>
    <ToastHost v-if="!app.prewarming" />
  </template>
</template>

<style scoped lang="scss">
.boot-screen {
  position: relative;
  height: 100vh;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background:
    radial-gradient(circle at 50% 43%, var(--accent-softer), transparent 43%),
    var(--bg-app);
}

.boot-overlay {
  position: fixed;
  inset: 0;
  z-index: 1100;
}

.boot-window-controls {
  position: fixed;
  top: 0;
  right: 0;
  height: 48px;
  display: flex;
  z-index: 30;
}

.boot-card {
  width: min(420px, 100%);
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  padding: 34px 32px;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: 14px;
  box-shadow: var(--shadow-lg);
}

.boot-brand {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 16px;
}

.boot-logo {
  width: 64px;
  height: 64px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
}

.boot-logo img {
  width: 100%;
  height: 100%;
  display: block;
  object-fit: contain;
}

.boot-brand__name {
  color: var(--text-1);
  font-size: 28px;
  font-weight: 700;
  line-height: 1;
  letter-spacing: -0.03em;
}

.boot-startup-sub {
  margin: 16px 0 0;
  color: var(--text-3);
  font-size: 13px;
  line-height: 1.6;
  text-align: center;
}

.boot-sub {
  color: var(--text-3);
  font-size: 12.5px;
  line-height: 1.65;
  margin-top: 7px;
  max-width: 38ch;
}

.boot-bar {
  width: 160px;
  height: 2px;
  margin-top: 22px;
  border-radius: 2px;
  background: var(--surface-3);
  overflow: hidden;
}

.boot-bar span {
  display: block;
  width: 45%;
  height: 100%;
  background: var(--accent);
  border-radius: 2px;
  animation: boot-slide 1.25s cubic-bezier(0.22, 1, 0.36, 1) infinite;
}

@keyframes boot-slide {
  0% { transform: translateX(-120%); }
  100% { transform: translateX(260%); }
}

.boot-card--error {
  align-items: flex-start;
  text-align: left;
  width: min(560px, 100%);
}

.boot-card h1 {
  margin-top: 16px;
  font-size: 20px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.boot-error-icon {
  width: 42px;
  height: 42px;
  border-radius: 11px;
  display: grid;
  place-items: center;
  color: var(--danger);
  background: var(--danger-soft);
  border: 1px solid var(--danger-border);
}

.boot-card--error h1 {
  margin-top: 14px;
  font-size: 18px;
}

.boot-error-detail {
  width: 100%;
  margin: 14px 0 0;
  padding: 10px 12px;
  background: var(--code-bg);
  border: 1px solid var(--code-border);
  border-radius: 7px;
  color: var(--danger);
  font-family: var(--font-mono);
  font-size: 11.5px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}

.boot-error-hint {
  margin-top: 14px;
  color: var(--text-3);
  font-size: 12px;
  line-height: 1.7;
}

.boot-error-hint code {
  font-family: var(--font-mono);
  font-size: 11px;
  padding: 1px 4px;
  border-radius: 3px;
  background: var(--surface-3);
  color: var(--text-2);
}

.boot-retry {
  margin-top: 20px;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 32px;
  padding: 0 14px;
  border-radius: 6px;
  background: var(--accent);
  color: var(--accent-contrast);
  font-size: 12.5px;
  font-weight: 600;
}

.boot-retry:hover {
  background: var(--accent-strong);
}
</style>
