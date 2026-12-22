<script setup lang="ts">
import { t } from '@/i18n'

import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { useServiceStatus } from '@/composables/useServiceStatus'
import { useLiveRefresh } from '@/composables/useLiveRefresh'
import { systemService } from '@/services/system.service'
import { formatBytes } from '@/utils/format'

const app = useAppStore()
const router = useRouter()
useServiceStatus(15000)

const status = computed(() => app.serviceStatus)
const online = computed(() => Boolean(status.value) && !app.serviceError)
const serviceLabel = computed(() => (online.value ? t('Core 在线') : t('Core 离线')))
const endpointLabel = computed(() => {
  const value = status.value
  if (!value) return '—'
  return `${value.bind_loopback_only ? t('仅本机 ') : ''}${value.host}:${value.port}`
})

const brief = ref({
  mcpTools: null as number | null,
  apiKeys: null as number | null,
  runs: null as number | null,
  toolCalls: null as number | null,
})
const briefLoading = ref(false)

async function loadBrief() {
  if (briefLoading.value) return
  briefLoading.value = true
  try {
    const [dashboard, keys, mcp] = await Promise.allSettled([
      systemService.dashboard(),
      systemService.apiKeys(),
      systemService.mcpInfo(),
    ])
    if (dashboard.status === 'fulfilled') {
      brief.value.runs = dashboard.value.run_count
      brief.value.toolCalls = dashboard.value.tool_call_count
    }
    if (keys.status === 'fulfilled') {
      brief.value.apiKeys = keys.value.items.filter((key) => key.enabled && !key.revoked_at).length
    }
    if (mcp.status === 'fulfilled') {
      brief.value.mcpTools = mcp.value.tools.length
    }
  } finally {
    briefLoading.value = false
  }
}

onMounted(() => {
  void loadBrief()
})

useLiveRefresh(() => loadBrief(), { enabled: () => !briefLoading.value })

function go(path: string) {
  void router.push(path)
}
</script>

<template>
  <footer class="statusbar">
    <div class="statusbar__group">
      <button type="button" class="status-item status-item--clickable" :title="app.serviceError || t('刷新服务状态')" @click="app.refreshStatus()">
        <span class="dot" :class="online ? 'dot--success' : 'dot--danger'" />
        <span>{{ serviceLabel }}</span>
      </button>
      <span class="statusbar__sep" />
      <span class="status-item" :title="status?.api_base_url || t('Core Service')">
        <span class="statusbar__value mono">{{ endpointLabel }}</span>
      </span>
      <span class="statusbar__sep" />
      <span
        class="status-item"
        :title="app.liveConnected ? t('数据变更后当前页面会自动刷新') : t('自动刷新连接中断，正在重试')"
      >
        <span class="dot" :class="app.liveConnected ? 'dot--success' : 'dot--warning'" />
        <span>{{ t("自动刷新") }}</span>
      </span>
      <span class="statusbar__sep statusbar__optional" />
      <span class="status-item statusbar__optional" :title="status?.database_path || ''">
        <span>{{ t("SQLite") }}</span>
        <span class="statusbar__value mono">{{ t("v") }}{{ status?.schema_version ?? '—' }}</span>
      </span>
      <span class="statusbar__sep statusbar__optional" />
      <span class="status-item statusbar__optional">
        <span>{{ t("存储") }}</span>
        <span class="statusbar__value">{{ formatBytes(status?.storage_bytes) }}</span>
      </span>
    </div>
    <div class="statusbar__group">
      <span v-if="app.serviceError" class="statusbar__error" :title="app.serviceError">{{ app.serviceError }}</span>
      <template v-else>
        <button type="button" class="status-item status-item--clickable" :title='t("查看 MCP 工具")' @click="go('/api?tab=mcp')">
          <span>{{ t("MCP") }}</span>
          <span class="statusbar__value">{{ brief.mcpTools ?? '—' }}</span>
          <span>{{ t("工具") }}</span>
        </button>
        <span class="statusbar__sep" />
        <button type="button" class="status-item status-item--clickable" :title='t("查看 API Keys")' @click="go('/api?tab=keys')">
          <span>{{ t("有效 API Key") }}</span>
          <span class="statusbar__value">{{ brief.apiKeys ?? '—' }}</span>
        </button>
        <span class="statusbar__sep" />
        <button type="button" class="status-item status-item--clickable" :title='t("查看模型运行")' @click="go('/runs')">
          <span>{{ t("模型运行") }}</span>
          <span class="statusbar__value">{{ brief.runs ?? '—' }}</span>
        </button>
        <span class="statusbar__sep" />
        <button type="button" class="status-item status-item--clickable" :title='t("查看工具调用")' @click="go('/tools')">
          <span>{{ t("工具调用") }}</span>
          <span class="statusbar__value">{{ brief.toolCalls ?? '—' }}</span>
        </button>
      </template>
      <span class="statusbar__sep" />
        <span class="statusbar__value mono">{{ t("AIMemory v") }}{{ status?.version ?? '1.1.0' }}</span>
    </div>
  </footer>
</template>

<style scoped lang="scss">
.statusbar {
  grid-area: status;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  height: 28px;
  padding: 0 12px;
  background: var(--bg-topbar);
  border-top: 1px solid var(--border-subtle);
  color: var(--text-3);
  font-size: 12px;
  user-select: none;
  z-index: 10;
  min-width: 0;
}

.statusbar__group {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  white-space: nowrap;
}

.status-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--text-3);
  font-size: 12px;
  height: 24px;
  padding: 0 2px;
}

.status-item--clickable:hover {
  color: var(--text-1);
}

.statusbar__value {
  color: var(--text-2);
}

.statusbar__sep {
  width: 1px;
  height: 12px;
  background: var(--border);
  flex-shrink: 0;
}

.statusbar__error {
  color: var(--danger);
  max-width: 280px;
  overflow: hidden;
  text-overflow: ellipsis;
}

@media (max-width: 1180px) {
  .statusbar__optional {
    display: none;
  }
}
</style>
