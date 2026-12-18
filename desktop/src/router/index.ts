import { createRouter, createWebHashHistory } from 'vue-router'

const pageLoaders = {
  overview: () => import('@/views/dashboard/OverviewDashboardView.vue'),
  inbox: () => import('@/views/inbox/MemoryInboxView.vue'),
  insights: () => import('@/views/dashboard/DashboardView.vue'),
  projects: () => import('@/views/projects/ProjectsView.vue'),
  projectDetail: () => import('@/views/projects/ProjectDetailView.vue'),
  models: () => import('@/views/models/ModelsView.vue'),
  modelDetail: () => import('@/views/models/ModelDetailView.vue'),
  protocols: () => import('@/views/protocols/ProtocolExplorerView.vue'),
  conversations: () => import('@/views/conversations/ConversationExplorer.vue'),
  runs: () => import('@/views/model-runs/RunsView.vue'),
  runDetail: () => import('@/views/model-runs/RunDetailView.vue'),
  reasoning: () => import('@/views/reasoning/ReasoningInspectorView.vue'),
  tools: () => import('@/views/tools/ToolsView.vue'),
  knowledge: () => import('@/views/knowledge/KnowledgeView.vue'),
  context: () => import('@/views/context/ContextWorkbenchView.vue'),
  api: () => import('@/views/api/ApiMcpView.vue'),
  apiKeyUsage: () => import('@/views/api/ApiKeyUsageView.vue'),
  settings: () => import('@/views/settings/SettingsView.vue'),
} as const

/**
 * Load every page module during the boot splash. The router still keeps
 * route-level chunks for production, but a desktop launch should not wait for
 * a chunk request on the first click of each section.
 */
export async function preloadRouteModules(): Promise<void> {
  await Promise.allSettled(Object.values(pageLoaders).map((load) => load()))
}

const routes = [
  {
    path: '/',
    name: 'dashboard',
    component: pageLoaders.overview,
    meta: { title: '总览', icon: 'dashboard' },
  },
  {
    path: '/inbox',
    name: 'inbox',
    component: pageLoaders.inbox,
    meta: { title: '收件箱', icon: 'inbox' },
  },
  {
    path: '/insights',
    name: 'insights',
    component: pageLoaders.insights,
    meta: { title: '分析', icon: 'bar-chart' },
  },
  {
    path: '/projects',
    name: 'projects',
    component: pageLoaders.projects,
    meta: { title: '项目', icon: 'folder' },
  },
  {
    path: '/projects/:id',
    name: 'project-detail',
    component: pageLoaders.projectDetail,
    meta: { title: '项目详情', icon: 'folder', untabbed: true },
  },
  {
    path: '/models',
    name: 'models',
    component: pageLoaders.models,
    meta: { title: '模型中心', icon: 'cpu' },
  },
  {
    path: '/models/:id',
    name: 'model-detail',
    component: pageLoaders.modelDetail,
    meta: { title: '模型详情', icon: 'cpu', untabbed: true },
  },
  {
    path: '/protocols',
    name: 'protocols',
    component: pageLoaders.protocols,
    meta: { title: '协议浏览器', icon: 'braces' },
  },
  {
    path: '/conversations',
    name: 'conversations',
    component: pageLoaders.conversations,
    meta: { title: '对话', icon: 'message' },
  },
  {
    path: '/conversations/:id',
    name: 'conversation-detail',
    component: pageLoaders.conversations,
    meta: { title: '对话详情', icon: 'message', untabbed: true },
  },
  {
    path: '/runs',
    name: 'runs',
    component: pageLoaders.runs,
    meta: { title: '模型运行', icon: 'play2' },
  },
  {
    path: '/runs/:id',
    name: 'run-detail',
    component: pageLoaders.runDetail,
    meta: { title: '运行详情', icon: 'play2', untabbed: true },
  },
  {
    path: '/reasoning',
    name: 'reasoning',
    component: pageLoaders.reasoning,
    meta: { title: '推理', icon: 'brain' },
  },
  {
    path: '/tools',
    name: 'tools',
    component: pageLoaders.tools,
    meta: { title: '工具调用', icon: 'wrench' },
  },
  {
    path: '/knowledge',
    name: 'knowledge',
    component: pageLoaders.knowledge,
    meta: { title: '知识', icon: 'book' },
  },
  {
    path: '/context',
    name: 'context',
    component: pageLoaders.context,
    meta: { title: '上下文', icon: 'layers' },
  },
  {
    path: '/api',
    name: 'api',
    component: pageLoaders.api,
    meta: { title: 'API 与 MCP', icon: 'key' },
  },
  {
    path: '/api/keys/:id/usage',
    name: 'api-key-usage',
    component: pageLoaders.apiKeyUsage,
    meta: { title: 'API Key 用量', icon: 'bar-chart', untabbed: true },
  },
  {
    path: '/settings',
    name: 'settings',
    component: pageLoaders.settings,
    meta: { title: '设置', icon: 'settings' },
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/',
  },
]

export const router = createRouter({
  history: createWebHashHistory(),
  routes,
  scrollBehavior: () => ({ top: 0 }),
})
