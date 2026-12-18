#!/usr/bin/env node
// Self-contained browser smoke test for AIMemory.
//
// Prerequisites (development only):
//   1. Core Service on http://127.0.0.1:8787 with the development token.
//   2. Vite dev server on http://127.0.0.1:1420 (`pnpm dev`).
//   3. A Chromium-compatible browser (Edge/Chrome); override with BROWSER_PATH.
//
// The script creates one uniquely named project and cleans up everything it
// created through the real API in a finally block. Screenshots and a failure
// screenshot are written under .tmp/qa-e2e by default.
import { chromium } from 'playwright-core'
import fs from 'node:fs'
import path from 'node:path'

const FRONTEND = (process.env.AIMEMORY_FRONTEND || 'http://127.0.0.1:1420').replace(/\/$/, '')
const CORE = (process.env.AIMEMORY_CORE || 'http://127.0.0.1:8787').replace(/\/$/, '')
const TOKEN = process.env.AIMEMORY_TOKEN || 'aimemory-dev-token-0123456789abcdef'
const OUT_DIR = process.env.QA_OUT_DIR || '.tmp/qa-e2e'
fs.mkdirSync(OUT_DIR, { recursive: true })

function browserPath() {
  const candidates = [
    process.env.BROWSER_PATH,
    'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
    'C:/Program Files/Microsoft/Edge/Application/msedge.exe',
    'C:/Program Files/Google/Chrome/Application/chrome.exe',
    'C:/Program Files (x86)/Google/Chrome/Application/chrome.exe',
  ].filter(Boolean)
  for (const candidate of candidates) {
    if (fs.existsSync(candidate)) return candidate
  }
  throw new Error('找不到 Edge/Chrome。请设置 BROWSER_PATH 后重试。')
}

const stamp = Date.now().toString(36)
const names = {
  project: `E2E 自动化项目 ${stamp}`,
  knowledge: `E2E 自动化知识 ${stamp}`,
  conversation: `E2E 导入对话 ${stamp}`,
  snapshot: `E2E 上下文快照 ${stamp}`,
  apiKey: `E2E 临时 API Key ${stamp}`,
}
const searchToken = `KESTREL${stamp}`
const cleanups = []
let projectId = ''
let knowledgeId = ''
let apiKeyId = ''
let importedRunId = ''
let browser
let page

function step(name) { console.log(`\n[qa] ${name}`) }

async function api(method, apiPath, body) {
  const res = await fetch(`${CORE}/api/v1${apiPath}`, {
    method,
    headers: {
      'X-AIMemory-Token': TOKEN,
      ...(body ? { 'Content-Type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  })
  const text = await res.text()
  if (!res.ok) throw new Error(`${method} ${apiPath} -> ${res.status} ${text.slice(0, 300)}`)
  return text
}

async function waitForJsonResponse(action, predicate) {
  const responsePromise = page.waitForResponse((r) => predicate(r) && r.request().method() !== 'OPTIONS', { timeout: 20000 })
  await action()
  const response = await responsePromise
  const text = await response.text()
  if (response.status() >= 400) throw new Error(`request failed: ${response.status()} ${response.url()} :: ${text.slice(0, 400)}`)
  return { response, data: text ? JSON.parse(text) : null }
}

async function chooseSelect(trigger, optionLabel) {
  await trigger.click()
  const menu = page.locator('.select-menu')
  await menu.waitFor({ state: 'visible' })
  await menu.locator('.select-menu__option', { hasText: optionLabel }).first().click()
  await menu.waitFor({ state: 'detached' })
}

async function newProject(page) {
  step('创建临时项目（UI）')
  await page.goto(`${FRONTEND}/#/projects`, { waitUntil: 'networkidle' })
  await page.getByPlaceholder('搜索名称、描述、技术栈或标签…').waitFor({ state: 'visible' })
  await page.getByRole('button', { name: '新建项目', exact: true }).first().click()
  const nameInput = page.getByPlaceholder('例如：游戏服务器')
  await nameInput.waitFor({ state: 'visible' })
  await nameInput.fill(names.project)
  await page.getByPlaceholder('项目目标、背景与范围…').fill('QA 自动化临时项目，结束后由 API 清理。')
  await page.getByPlaceholder('Go, MySQL, Redis（逗号分隔）').fill('Go, SQLite')
  const { data } = await waitForJsonResponse(
    () => page.locator('.dialog-panel').getByRole('button', { name: '创建项目', exact: true }).click(),
    (r) => r.url().endsWith('/api/v1/projects') && r.request().method() === 'POST',
  )
  projectId = data.id
  cleanups.push(() => api('DELETE', `/projects/${projectId}`))
  await page.waitForURL(/\/projects\/prj_/, { timeout: 15000 })
  await page.waitForTimeout(500)
  if (!(await page.locator('body').innerText()).includes(names.project)) throw new Error('项目创建后未出现在详情页')
  await page.screenshot({ path: path.join(OUT_DIR, '01-project-created.png') })
}

async function projectSettingsLayout(page) {
  step('项目设置响应式布局')
  await page.goto(`${FRONTEND}/#/projects/${projectId}?tab=settings`, { waitUntil: 'networkidle' })
  await page.locator('.settings-layout').waitFor({ state: 'visible', timeout: 10000 })
  const inspector = page.locator('.inspector-wrap')
  if (await inspector.count()) {
    await page.getByRole('button', { name: '切换 Inspector', exact: true }).click()
    await inspector.waitFor({ state: 'detached' })
    await page.waitForTimeout(200)
  }
  const layout = await page.evaluate(() => {
    const rect = (selector) => {
      const el = document.querySelector(selector)
      if (!el) return null
      const box = el.getBoundingClientRect()
      return { x: box.x, right: box.right, y: box.y, width: box.width, height: box.height }
    }
    return {
      tab: rect('.settings-tab'),
      layout: rect('.settings-layout'),
      main: rect('.settings-layout > .settings-panel'),
      side: rect('.settings-side'),
    }
  })
  if (!layout.tab || !layout.layout || !layout.main || !layout.side) {
    throw new Error(`项目设置布局节点缺失: ${JSON.stringify(layout)}`)
  }
  if (Math.abs(layout.tab.width - layout.layout.width) > 2) {
    throw new Error(`项目设置卡片没有铺满内容区: tab=${layout.tab.width} layout=${layout.layout.width}`)
  }
  if (layout.side.x <= layout.main.x || Math.abs(layout.side.right - layout.layout.right) > 2) {
    throw new Error(`项目设置右侧卡片未贴合布局: ${JSON.stringify(layout)}`)
  }
  await page.screenshot({ path: path.join(OUT_DIR, '01b-project-settings-layout.png') })
}

async function projectExportSaveAs(page) {
  step('导出文件另存为')
  await page.evaluate(() => {
    window.__aimemoryExportStub = { calls: [], files: [] }
    Object.defineProperty(window, 'showSaveFilePicker', {
      configurable: true,
      value: async (options = {}) => {
        window.__aimemoryExportStub.calls.push(options.suggestedName || '')
        return {
          name: options.suggestedName || 'aimemory-export',
          createWritable: async () => ({
            write: async (data) => {
              const blob = data instanceof Blob ? data : new Blob([data])
              window.__aimemoryExportStub.files.push({
                name: options.suggestedName || 'aimemory-export',
                type: blob.type,
                text: await blob.text(),
              })
            },
            close: async () => {},
            abort: async () => {},
          }),
        }
      },
    })
  })
  await page.getByRole('button', { name: '导出项目 JSON', exact: true }).click()
  await page.waitForFunction(() => window.__aimemoryExportStub?.files?.length > 0, null, { timeout: 15000 })
  const saved = await page.evaluate(() => window.__aimemoryExportStub)
  const expected = `aimemory-project-${projectId}.json`
  if (!saved.calls.includes(expected)) {
    throw new Error(`另存为对话框未使用预期文件名: ${JSON.stringify(saved.calls)}`)
  }
  if (!saved.files[0]?.text?.includes(names.project)) throw new Error('另存为写入的项目导出内容不正确')
  if (!saved.files[0]?.type?.includes('json')) throw new Error(`项目导出 Blob 类型异常: ${saved.files[0]?.type}`)
  await page.screenshot({ path: path.join(OUT_DIR, '01c-project-export-save-as.png') })
}

async function liveRefreshFlow(page) {
  step('数据变更自动刷新')
  const autoName = `E2E 自动刷新项目 ${stamp}`
  await page.goto(`${FRONTEND}/#/projects`, { waitUntil: 'networkidle' })
  await page.getByPlaceholder('搜索名称、描述、技术栈或标签…').waitFor({ state: 'visible', timeout: 10000 })
  // Let the global version poller establish its baseline before mutating.
  await page.waitForTimeout(2300)
  const created = JSON.parse(await api('POST', '/projects', {
    name: autoName, description: 'QA 自动刷新测试', status: 'active',
  }))
  cleanups.push(() => api('DELETE', `/projects/${created.id}`).catch(() => {}))
  await page.locator('.project-card').filter({ hasText: autoName }).first().waitFor({ state: 'visible', timeout: 10000 })
  await page.screenshot({ path: path.join(OUT_DIR, '01d-live-refresh.png') })
}

async function stableRefreshFlow(page) {
  step('无数据变更时不重复刷新')
  const hits = []
  const tracked = new Set([
    '/api/v1/dashboard',
    '/api/v1/models',
    '/api/v1/providers',
    '/api/v1/model-profiles',
    '/api/v1/protocols',
  ])
  const onRequest = (request) => {
    const url = request.url()
    if (!url.startsWith(`${CORE}/api/v1/`)) return
    const path = new URL(url).pathname
    if (tracked.has(path)) hits.push(path)
  }
  page.on('request', onRequest)
  try {
    await page.goto(`${FRONTEND}/#/`, { waitUntil: 'networkidle' })
    await page.getByRole('heading', { name: '总览', exact: true }).waitFor({ state: 'visible', timeout: 10000 })
    await page.waitForTimeout(900)
    hits.length = 0
    await page.waitForTimeout(2200)
    if (hits.length) throw new Error(`总览在无数据变更时仍重复刷新: ${hits.join(', ')}`)

    await page.locator('.sidebar .nav-item[aria-label="模型中心"]').click()
    await page.getByRole('heading', { name: '模型中心', exact: true }).waitFor({ state: 'visible', timeout: 10000 })
    await page.waitForTimeout(1500)
    hits.length = 0
    await page.waitForTimeout(2200)
    if (hits.length) {
      throw new Error(`模型中心在无数据变更时仍重复刷新: ${hits.join(', ')}`)
    }
  } finally {
    page.off('request', onRequest)
  }
}

async function createKnowledge(page) {
  step('创建临时知识（UI）')
  await page.goto(`${FRONTEND}/#/knowledge`, { waitUntil: 'networkidle' })
  await page.getByPlaceholder('搜索知识标题与内容…').waitFor({ state: 'visible' })
  await page.getByRole('button', { name: '新建知识', exact: true }).click()
  const projectSelect = page.locator('.dialog-panel .select-wrap__trigger').nth(0)
  await projectSelect.waitFor({ state: 'visible' })
  await chooseSelect(projectSelect, names.project)
  await page.getByPlaceholder('简洁、可检索的知识标题').fill(names.knowledge)
  await page.getByPlaceholder('事实、约束、决策、代码片段、解决方案… 支持 Markdown 展示').fill(
    `由 QA 自动创建的知识节点。检索标记：${searchToken}。内容型事实用于验证上下文来源。`,
  )
  const { data } = await waitForJsonResponse(
    () => page.locator('.dialog-panel').getByRole('button', { name: '创建知识', exact: true }).click(),
    (r) => r.url().endsWith('/api/v1/knowledge') && r.request().method() === 'POST',
  )
  knowledgeId = data.id
  cleanups.push(() => api('DELETE', `/knowledge/${data.id}`))
  await page.locator('.dialog-root').waitFor({ state: 'detached' })
  await page.waitForTimeout(400)
  if (!(await page.locator('body').innerText()).includes(names.knowledge)) throw new Error('知识创建后未出现在列表')
}

async function knowledgeDetailEditFlow(page) {
  step('知识详情与编辑器互斥显示')
  await page.goto(`${FRONTEND}/#/knowledge`, { waitUntil: 'networkidle' })
  const card = page.locator('.knowledge-card').filter({ hasText: names.knowledge }).first()
  await card.waitFor({ state: 'visible', timeout: 10000 })
  await card.getByRole('button', { name: '查看详情', exact: true }).click()
  const detail = page.locator(`.dialog-panel[aria-label="${names.knowledge}"]`)
  await detail.waitFor({ state: 'visible', timeout: 10000 })
  if ((await page.locator('.dialog-root').count()) !== 1) throw new Error('打开知识详情后存在多个模态框')

  // Editing from the detail dialog must replace it, not stack another modal.
  await detail.getByRole('button', { name: '编辑知识', exact: true }).click()
  const editor = page.locator('.dialog-panel[aria-label="编辑知识"]')
  await editor.waitFor({ state: 'visible', timeout: 5000 })
  await page.waitForTimeout(350)
  if ((await page.locator('.dialog-root').count()) !== 1 || (await detail.count()) !== 0) {
    throw new Error('从知识详情点击“编辑知识”后，详情与编辑器同时显示')
  }
  await page.screenshot({ path: path.join(OUT_DIR, '01e-knowledge-editor-only.png') })

  // Escape closes only the editor and reopens detail; it must not close both.
  await page.keyboard.press('Escape')
  await detail.waitFor({ state: 'visible', timeout: 10000 })
  await page.waitForTimeout(350)
  if ((await page.locator('.dialog-root').count()) !== 1 || !(await detail.isVisible())) {
    throw new Error('Escape 关闭编辑器后详情未正确恢复')
  }

  // Cancel returns to the knowledge detail dialog, still with only one modal.
  await detail.getByRole('button', { name: '编辑知识', exact: true }).click()
  await editor.waitFor({ state: 'visible', timeout: 5000 })
  await editor.getByRole('button', { name: '取消', exact: true }).click()
  await detail.waitFor({ state: 'visible', timeout: 10000 })
  await page.waitForTimeout(350)
  if ((await page.locator('.dialog-root').count()) !== 1) throw new Error('取消编辑后存在多个模态框')

  // Saving from the detail dialog also returns to detail with the new version.
  await detail.getByRole('button', { name: '编辑知识', exact: true }).click()
  await editor.waitFor({ state: 'visible', timeout: 5000 })
  const editedName = `${names.knowledge}（已编辑）`
  await editor.getByPlaceholder('简洁、可检索的知识标题').fill(editedName)
  const { data: updated } = await waitForJsonResponse(
    () => editor.getByRole('button', { name: '保存并生成新版本', exact: true }).click(),
    (r) => r.url().endsWith(`/api/v1/knowledge/${knowledgeId}`) && r.request().method() === 'PATCH',
  )
  if (updated.version < 2) throw new Error('编辑保存后知识版本号未递增')
  names.knowledge = editedName
  const updatedDetail = page.locator(`.dialog-panel[aria-label="${editedName}"]`)
  await updatedDetail.waitFor({ state: 'visible', timeout: 10000 })
  await page.waitForTimeout(350)
  if ((await page.locator('.dialog-root').count()) !== 1) throw new Error('保存编辑后存在多个模态框')
  await updatedDetail.locator('.dialog-foot').getByRole('button', { name: '关闭', exact: true }).click()
  await page.locator('.dialog-root').waitFor({ state: 'detached', timeout: 10000 })
}

async function importConversation(page) {
  step('通过 UI 导入对话')
  await page.goto(`${FRONTEND}/#/conversations`, { waitUntil: 'networkidle' })
  await page.getByPlaceholder('搜索对话标题与消息…').waitFor({ state: 'visible' })
  await page.getByRole('button', { name: '导入对话', exact: true }).first().click()
  const projectSelect = page.locator('.dialog-panel .select-wrap__trigger').nth(1)
  await projectSelect.waitFor({ state: 'visible' })
  await chooseSelect(projectSelect, names.project)
  await page.getByPlaceholder('例如：用户分片方案讨论').fill(names.conversation)
  const envelope = {
    request: {
      model: 'gpt-4o-mini',
      reasoning_effort: 'high',
      messages: [{ role: 'user', content: `请确认检索标记 ${searchToken} 并说明数据分片。` }],
    },
    response: {
      model: 'gpt-4o-mini',
      choices: [{
        index: 0,
        finish_reason: 'stop',
        message: {
          role: 'assistant',
          reasoning_content: `推理记录：先确认 ${searchToken} 与分片策略，再给出最终回答。`,
          content: `检索标记 ${searchToken} 已确认：使用一致性哈希划分分片。`,
        },
      }],
      usage: { prompt_tokens: 12, completion_tokens: 20, total_tokens: 32, completion_tokens_details: { reasoning_tokens: 7 } },
    },
  }
  await page.locator('.dialog-panel textarea').fill(JSON.stringify(envelope))
  const { data } = await waitForJsonResponse(
    () => page.locator('.dialog-panel').getByRole('button', { name: '导入并标准化', exact: true }).click(),
    (r) => r.url().endsWith('/api/v1/conversations/import') && r.request().method() === 'POST',
  )
  cleanups.push(() => api('DELETE', `/conversations/${data.conversation.id}`))
  importedRunId = data.run.id
  await page.waitForURL(/\/conversations\/conv_/, { timeout: 15000 })
  await page.waitForTimeout(800)
  const body = await page.locator('body').innerText()
  if (!body.includes(names.conversation)) throw new Error('导入后未打开对话详情')
  if (!body.includes(`KESTREL`) && !body.includes(names.conversation)) throw new Error('导入的对话正文不可见')
  await page.screenshot({ path: path.join(OUT_DIR, '02-conversation-imported.png') })
}

async function reasoningDeepLink(page) {
  step('推理深链 ?run= 载入 Provider 返回记录')
  await page.goto(`${FRONTEND}/#/reasoning?run=${importedRunId}`, { waitUntil: 'networkidle' })
  await page.getByText(`推理记录：先确认 ${searchToken}`, { exact: false }).first().waitFor({ state: 'visible', timeout: 10000 })
  const body = await page.locator('body').innerText()
  if (body.includes('模型未返回推理数据')) throw new Error('推理页面在 ?run= 深链下错误显示没有推理记录')
  await page.screenshot({ path: path.join(OUT_DIR, '03-reasoning.png') })
}

async function memoryInboxFlow(page) {
  step('记忆收件箱：筛选、阅读、出处与来源')
  await page.goto(`${FRONTEND}/#/inbox`, { waitUntil: 'networkidle' })
  await page.locator('.memory-row').first().waitFor({ state: 'visible', timeout: 10000 })

  if (!(await page.locator('.memory-provenance').count())) {
    await page.keyboard.press('Control+J')
    await page.locator('.memory-provenance').waitFor({ state: 'visible', timeout: 5000 })
  }

  await page.locator('.inbox-chip').filter({ hasText: '对话' }).click()
  const conversationRow = page.locator('.memory-row').filter({ hasText: names.conversation }).first()
  await conversationRow.waitFor({ state: 'visible', timeout: 10000 })
  await conversationRow.click()
  await page.locator('.reader-title').filter({ hasText: names.conversation }).waitFor({ state: 'visible', timeout: 10000 })
  await page.locator('.thread-message').first().waitFor({ state: 'visible', timeout: 10000 })

  await page.locator('.inbox-chip').filter({ hasText: '知识' }).click()
  const knowledgeRow = page.locator('.memory-row').filter({ hasText: names.knowledge }).first()
  await knowledgeRow.waitFor({ state: 'visible', timeout: 10000 })
  await knowledgeRow.click()
  await page.locator('.reader-title').filter({ hasText: names.knowledge }).waitFor({ state: 'visible', timeout: 10000 })
  await page.screenshot({ path: path.join(OUT_DIR, '02b-memory-inbox.png') })

  await page.locator('.memory-provenance').getByRole('button', { name: '编辑', exact: true }).click()
  const editor = page.locator('.dialog-panel[aria-label="编辑知识"]')
  await editor.waitFor({ state: 'visible', timeout: 5000 })
  await page.keyboard.press('Escape')
  await page.locator(`.dialog-panel[aria-label="${names.knowledge}"]`).waitFor({ state: 'visible', timeout: 10000 })
  await page.goto(`${FRONTEND}/#/inbox`, { waitUntil: 'networkidle' })
  await page.locator('.memory-row').first().waitFor({ state: 'visible', timeout: 10000 })

  await page.locator('.inbox-search input').fill(names.knowledge)
  await page.locator('.memory-row').filter({ hasText: names.knowledge }).waitFor({ state: 'visible', timeout: 10000 })
  await page.locator('.inbox-search__clear').click()
  await page.locator('.inbox-chip').filter({ hasText: '全部' }).click()

  await page.locator('.inbox-data-link').click()
  await page.getByRole('heading', { name: '分析', exact: true }).waitFor({ state: 'visible', timeout: 10000 })
}

async function globalSearch(page) {
  step('全局搜索')
  await page.evaluate(() => document.activeElement instanceof HTMLElement && document.activeElement.blur())
  await page.keyboard.press('Control+K')
  const input = page.getByPlaceholder('搜索项目、对话、知识与消息…').last()
  await input.waitFor({ state: 'visible' })
  await input.fill(searchToken)
  await page.locator('.result-item').first().waitFor({ state: 'visible', timeout: 10000 })
  const resultCount = await page.locator('.result-item').count()
  if (resultCount === 0) throw new Error('全局搜索未返回新导入数据')
  await page.screenshot({ path: path.join(OUT_DIR, '03-global-search.png') })
  await page.keyboard.press('Escape')
  await page.locator('.dialog-root').waitFor({ state: 'detached' })
  console.log(`global search results: ${resultCount}`)
}

async function contextFlow(page) {
  step('上下文生成、来源与保存快照（UI）')
  await page.goto(`${FRONTEND}/#/context?project_id=${projectId}`, { waitUntil: 'networkidle' })
  const taskInput = page.getByPlaceholder('例如：优化用户数据分片方案，评估迁移成本')
  await taskInput.waitFor({ state: 'visible' })
  await taskInput.fill(
    `QA 任务：检查 ${searchToken} 的分片与来源追溯。`,
  )
  const { data: assembled } = await waitForJsonResponse(
    () => page.getByRole('button', { name: '生成上下文', exact: true }).click(),
    (r) => r.url().endsWith('/api/v1/context/assemble') && r.request().method() === 'POST',
  )
  await page.waitForTimeout(700)
  if (!(await page.locator('body').innerText()).includes('未保存的上下文预览')) throw new Error('上下文预览未出现')
  if (!assembled.context || !assembled.markdown) throw new Error('上下文响应缺少 markdown/context')
  if (assembled.markdown.includes('推理记录：先确认')) throw new Error('上下文组装把 Provider 推理内容带入了最终上下文')
  const segmented = page.locator('.segmented button')
  await segmented.nth(2).click()
  await page.waitForTimeout(300)
  if ((await page.locator('.source-card').count()) === 0) throw new Error('上下文来源列表为空')
  await page.getByPlaceholder('快照标题（留空自动生成）').fill(names.snapshot)
  const { data: saved } = await waitForJsonResponse(
    () => page.getByRole('button', { name: '另存为新快照', exact: true }).click(),
    (r) => r.url().endsWith('/api/v1/context/snapshots') && r.request().method() === 'POST',
  )
  cleanups.push(() => api('DELETE', `/context/snapshots/${saved.id}`))
  await page.waitForTimeout(700)
  if (!(await page.locator('body').innerText()).includes(names.snapshot)) throw new Error('保存的快照未出现在列表')
  await page.screenshot({ path: path.join(OUT_DIR, '04-context-snapshot.png') })
}

async function apiKeyFlow(page) {
  step('创建、撤销并删除 API Key（UI）')
  await page.goto(`${FRONTEND}/#/api?tab=keys`, { waitUntil: 'networkidle' })
  const createKeyButton = page.getByRole('button', { name: '创建 API Key', exact: true }).first()
  await createKeyButton.waitFor({ state: 'visible' })
  await createKeyButton.click()
  await page.getByPlaceholder('例如：Claude Desktop 项目助手').fill(names.apiKey)
  const dateTrigger = page.locator('.dialog-panel .date-picker__trigger')
  await dateTrigger.scrollIntoViewIfNeeded()
  await dateTrigger.click()
  const datePanel = page.locator('.date-panel')
  await datePanel.waitFor({ state: 'visible' })
  await page.keyboard.press('Escape')
  await datePanel.waitFor({ state: 'detached' })
  if (!(await page.locator('.dialog-panel').isVisible())) throw new Error('Escape 关闭日期选择器时误关闭了父对话框')
  await dateTrigger.click()
  await datePanel.waitFor({ state: 'visible' })
  const today = new Date()
  const expiry = new Date(today.getFullYear(), today.getMonth() + 1, 15, 23, 59)
  const expiryDayLabel = `${expiry.getFullYear()}年${expiry.getMonth() + 1}月15日`
  await datePanel.getByRole('button', { name: '下个月', exact: true }).click()
  await datePanel.getByRole('button', { name: expiryDayLabel, exact: true }).click()
  await datePanel.getByRole('button', { name: '确定', exact: true }).click()
  await datePanel.waitFor({ state: 'detached' })
  if (!(await dateTrigger.innerText()).includes(expiryDayLabel)) throw new Error('自定义日期选择器未回写日期')
  const nativeDateControls = await page.locator('.dialog-panel input[type="datetime-local"]').count()
  if (nativeDateControls) throw new Error('API Key 对话框仍包含原生 datetime-local 输入框')
  const { data } = await waitForJsonResponse(
    () => page.locator('.dialog-panel').getByRole('button', { name: '创建 API Key', exact: true }).click(),
    (r) => r.url().endsWith('/api/v1/api-keys') && r.request().method() === 'POST',
  )
  if (!data.plaintext?.startsWith('amk_')) throw new Error('API Key 明文未返回')
  apiKeyId = data.key.id
  cleanups.push(() => apiKeyId ? api('DELETE', `/api-keys/${apiKeyId}`).catch(() => {}) : Promise.resolve())
  await page.waitForTimeout(500)
  if (!(await page.locator('body').innerText()).includes('保存你的 API Key')) throw new Error('API Key 明文对话框未出现')
  await page.screenshot({ path: path.join(OUT_DIR, '05-apikey-secret.png') })
  await page.getByRole('button', { name: '我已保存，关闭', exact: true }).click()
  await page.waitForTimeout(400)
  if (!(await page.locator('body').innerText()).includes(names.apiKey)) throw new Error('API Key 列表中没有新 Key')

  const keyCard = page.locator('.key-card').filter({ hasText: names.apiKey })
  await keyCard.getByRole('button', { name: '撤销', exact: true }).click()
  await page.locator('.dialog-panel').waitFor({ state: 'visible' })
  const { data: revoked } = await waitForJsonResponse(
    () => page.locator('.dialog-panel').getByRole('button', { name: '撤销', exact: true }).click(),
    (r) => r.url().endsWith(`/api/v1/api-keys/${apiKeyId}`) && r.request().method() === 'DELETE',
  )
  if (!revoked?.revoked) throw new Error('API Key 撤销响应不正确')
  await page.waitForTimeout(500)
  await keyCard.waitFor({ state: 'visible' })
  if (!(await keyCard.innerText()).includes('已撤销')) throw new Error('撤销后的 API Key 未显示已撤销状态')
  await keyCard.getByRole('button', { name: '删除', exact: true }).click()
  await page.locator('.dialog-panel').waitFor({ state: 'visible' })
  const { data: purged } = await waitForJsonResponse(
    () => page.locator('.dialog-panel').getByRole('button', { name: '删除', exact: true }).click(),
    (r) => r.url().endsWith(`/api/v1/api-keys/${apiKeyId}/purge`) && r.request().method() === 'DELETE',
  )
  if (!purged?.deleted) throw new Error('已撤销 API Key 删除响应不正确')
  apiKeyId = ''
  await page.waitForTimeout(500)
  if (await page.locator('.key-card').filter({ hasText: names.apiKey }).count()) {
    throw new Error('已撤销的 API Key 删除后仍留在列表中')
  }
  await page.screenshot({ path: path.join(OUT_DIR, '05b-apikey-purged.png') })
}

async function iconTextAlignment(page) {
  step('全局图标与文字对齐')
  const measure = async (selectors) => page.evaluate((list) => {
    const textCenter = (el) => {
      const rects = []
      const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
      let node
      while ((node = walker.nextNode())) {
        if (!node.nodeValue || !node.nodeValue.trim()) continue
        const range = document.createRange()
        range.selectNodeContents(node)
        for (const rect of range.getClientRects()) if (rect.width && rect.height) rects.push(rect)
      }
      if (!rects.length) return null
      const top = Math.min(...rects.map((rect) => rect.top))
      const bottom = Math.max(...rects.map((rect) => rect.bottom))
      return (top + bottom) / 2
    }
    const rows = []
    for (const selector of list) {
      for (const el of Array.from(document.querySelectorAll(selector))) {
        const style = getComputedStyle(el)
        if (style.display === 'none' || style.visibility === 'hidden') continue
        const svg = el.querySelector(':scope > svg.icon')
        if (!svg) continue
        const rect = el.getBoundingClientRect()
        if (!rect.width || !rect.height) continue
        const center = textCenter(el)
        if (center === null) continue
        const iconRect = svg.getBoundingClientRect()
        rows.push({
          selector,
          label: (el.getAttribute('aria-label') || el.innerText || '').trim().replace(/\s+/g, ' ').slice(0, 40),
          delta: Number(((iconRect.top + iconRect.height / 2) - center).toFixed(3)),
        })
      }
    }
    return rows
  }, selectors)
  await page.goto(`${FRONTEND}/#/projects`, { waitUntil: 'networkidle' })
  await page.locator('.topbar').waitFor({ state: 'visible' })
  const controls = await measure(['.btn', '.nav-item', '.search-trigger', '.wtab', '.select-wrap__trigger'])
  if (!controls.length) throw new Error('图标对齐检查没有找到按钮控件')
  await page.goto(`${FRONTEND}/#/api?tab=mcp`, { waitUntil: 'networkidle' })
  await page.locator('.panel-title').first().waitFor({ state: 'visible', timeout: 10000 })
  if (!(await page.locator('body').innerText()).includes('任何对话都必须调用')) {
    throw new Error('MCP 信息缺少通用使用要求')
  }
  const titles = await measure(['.panel-title'])
  const all = [...controls, ...titles]
  const skewed = all.filter((row) => Math.abs(row.delta) > 0.4)
  if (skewed.length) {
    throw new Error(`图标与文字未对齐: ${skewed.map((row) => `${row.label}(${row.delta})`).join(', ')}`)
  }
  console.log(`icon/text pairs checked: ${all.length}`)
}

async function themeAndShortcuts(page) {
  step('主题切换与快捷键')
  await page.goto(`${FRONTEND}/#/settings?section=appearance`, { waitUntil: 'networkidle' })
  await page.locator('.theme-grid').waitFor({ state: 'visible', timeout: 10000 })
  await page.locator('.theme-card').filter({ hasText: '浅色主题' }).click()
  await page.waitForTimeout(250)
  if ((await page.evaluate(() => localStorage.getItem('aimemory.theme.v2'))) !== 'light') {
    throw new Error('外观设置中的浅色主题未生效')
  }
  await page.locator('.theme-card').filter({ hasText: '深色主题' }).click()
  await page.waitForTimeout(200)
  if ((await page.evaluate(() => localStorage.getItem('aimemory.theme.v2'))) !== 'dark') {
    throw new Error('外观设置中的深色主题未生效')
  }

  await page.goto(`${FRONTEND}/#/`, { waitUntil: 'networkidle' })
  await page.getByRole('heading', { name: '总览', exact: true }).waitFor({ state: 'visible', timeout: 10000 })
  const themeButton = page.getByRole('button', { name: '切换主题', exact: true })
  if (await themeButton.count() !== 1) throw new Error('顶部栏主题切换按钮数量异常')
  const navSettings = page.locator('.sidebar button[aria-label="设置"] svg[data-icon="settings"]')
  if (!(await navSettings.count())) {
    throw new Error('侧栏设置入口未使用齿轮图标')
  }
  const themeBefore = await page.evaluate(() => localStorage.getItem('aimemory.theme.v2'))
  await themeButton.click()
  await page.waitForTimeout(300)
  const themeAfter = await page.evaluate(() => localStorage.getItem('aimemory.theme.v2'))
  if (themeAfter === themeBefore) throw new Error('顶部栏主题按钮未改变主题偏好')
  for (let i = 0; i < 4; i++) {
    const mode = await page.evaluate(() => localStorage.getItem('aimemory.theme.v2'))
    if (mode === 'dark') break
    await themeButton.click()
    await page.waitForTimeout(150)
  }
  await page.evaluate(() => document.activeElement instanceof HTMLElement && document.activeElement.blur())
  const widthBefore = await page.locator('.sidebar').evaluate((el) => el.getBoundingClientRect().width)
  await page.keyboard.press('Control+B')
  await page.waitForTimeout(250)
  const widthAfter = await page.locator('.sidebar').evaluate((el) => el.getBoundingClientRect().width)
  if (widthAfter === widthBefore) throw new Error('Ctrl+B 未切换侧栏')
  await page.keyboard.press('Control+B')

  await page.evaluate(() => document.activeElement instanceof HTMLElement && document.activeElement.blur())
  const inspectorBefore = await page.locator('.inspector-wrap, .memory-provenance').count()
  await page.keyboard.press('Control+J')
  await page.waitForTimeout(250)
  const inspectorAfter = await page.locator('.inspector-wrap, .memory-provenance').count()
  if (inspectorAfter === inspectorBefore) throw new Error('Ctrl+J 未切换右侧详情面板')
  await page.screenshot({ path: path.join(OUT_DIR, '06-dashboard.png') })
}

async function routeSweep(page) {
  step('主要路由巡检')
  const routes = ['/', '/inbox', '/insights', '/projects', '/models', '/protocols', '/conversations', '/runs', '/reasoning', '/tools', '/knowledge', '/context', '/api', '/settings']
  for (const route of routes) {
    await page.goto(`${FRONTEND}/#${route}`, { waitUntil: 'domcontentloaded' })
    await page.waitForLoadState('networkidle')
    await page.waitForTimeout(250)
    const errors = await page.locator('.error-banner').allInnerTexts()
    if (errors.length) throw new Error(`route ${route} displays an error banner: ${errors.join(' | ')}`)
    const verticalGap = await page.evaluate(() => {
      const topbar = document.querySelector('.topbar')?.getBoundingClientRect()
      const tabs = document.querySelector('.workspace-tabs')?.getBoundingClientRect()
      return topbar && tabs ? Math.round(tabs.top - topbar.bottom) : null
    })
    if (verticalGap !== null && Math.abs(verticalGap) > 1) {
      throw new Error(`route ${route} has a ${verticalGap}px blank band between the titlebar and workspace tabs`)
    }
    const nativeControls = await page.evaluate(() => ({
      select: document.querySelectorAll('select').length,
      date: document.querySelectorAll('input[type="date"], input[type="datetime-local"], input[type="time"]').length,
    }))
    if (nativeControls.select || nativeControls.date) {
      throw new Error(`route ${route} contains native controls: ${JSON.stringify(nativeControls)}`)
    }
    const squareCards = await page.evaluate(() =>
      Array.from(document.querySelectorAll('.panel, .stat-card, .project-card, .knowledge-card')).filter((el) => {
        const radius = getComputedStyle(el).borderTopLeftRadius
        return !radius || radius === '0px'
      }).length,
    )
    if (squareCards) throw new Error(`route ${route} has ${squareCards} card(s) without rounded corners`)
  }
  console.log(`routes checked: ${routes.length}`)
}

async function main() {
  browser = await chromium.launch({
    executablePath: browserPath(),
    headless: true,
    args: ['--disable-gpu', '--hide-scrollbars'],
  })
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 1 })
  page = await context.newPage()
  const consoleIssues = []
  page.on('console', (msg) => {
    if (msg.type() === 'error') consoleIssues.push(`[console] ${msg.text()}`)
  })
  page.on('pageerror', (err) => consoleIssues.push(`[pageerror] ${err.message}`))

  try {
    await iconTextAlignment(page)
    await themeAndShortcuts(page)
    await newProject(page)
    await projectSettingsLayout(page)
    await projectExportSaveAs(page)
    await liveRefreshFlow(page)
    await stableRefreshFlow(page)
    await createKnowledge(page)
    await knowledgeDetailEditFlow(page)
    await importConversation(page)
    await memoryInboxFlow(page)
    await reasoningDeepLink(page)
    await globalSearch(page)
    await contextFlow(page)
    await apiKeyFlow(page)
    await routeSweep(page)
    if (consoleIssues.length) throw new Error(`browser console errors:\n${consoleIssues.join('\n')}`)
    console.log(`\n[qa] ALL PASSED — screenshots in ${OUT_DIR}`)
  } catch (err) {
    if (page) {
      await page.screenshot({ path: path.join(OUT_DIR, 'failure.png') }).catch(() => {})
      console.error(`\n[qa] FAILED at ${page.url()}`)
      if (consoleIssues.length) console.error(consoleIssues.join('\n'))
    }
    console.error(err)
    process.exitCode = 1
  } finally {
    for (const cleanup of cleanups.reverse()) {
      try {
        await cleanup()
      } catch (err) {
        console.error(`[qa] cleanup failed: ${err.message}`)
      }
    }
    if (browser) await browser.close()
  }
}

await main()
