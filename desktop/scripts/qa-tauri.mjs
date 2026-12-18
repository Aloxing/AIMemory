// QA helper for a running Tauri app whose WebView2 was started with
//   WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=9333
// It connects over CDP, reloads the WebView, captures the rendered UI and
// reports console/page errors. This is a developer QA tool only; it is not
// used at runtime by the shipped application.
import { chromium } from 'playwright-core'
import fs from 'node:fs'

const port = process.env.CDP_PORT || '9333'
const outDir = process.env.SHOT_DIR || 'F:/llm-memory-store/.tmp/shots2'
fs.mkdirSync(outDir, { recursive: true })
const browser = await chromium.connectOverCDP(`http://127.0.0.1:${port}`)
const contexts = browser.contexts()
console.log('CDP contexts:', contexts.length)
let target = null
for (const ctx of contexts) {
  for (const p of ctx.pages()) {
    console.log('page:', p.url(), 'title:', await p.title())
    if (!target) target = p
  }
}
if (!target) {
  console.log('No webview page found')
  await browser.close()
  process.exit(1)
}
const messages = []
target.on('console', (m) => {
  if (m.type() === 'error' || m.type() === 'warning') messages.push(`[${m.type()}] ${m.text()}`)
})
target.on('pageerror', (e) => messages.push(`[pageerror] ${e.message}`))
target.on('requestfailed', (r) => messages.push(`[requestfailed] ${r.url()} ${r.failure()?.errorText}`))
await target.reload({ waitUntil: 'domcontentloaded' })
await target.waitForTimeout(3500)
await target.screenshot({ path: `${outDir}/tauri-dashboard.png` })
console.log('URL', target.url())
console.log('TITLE', await target.title())
console.log('BODY', (await target.locator('body').innerText()).slice(0, 1200).replace(/\n+/g, ' | '))
console.log('MESSAGES', JSON.stringify(messages, null, 2))
await browser.close()
