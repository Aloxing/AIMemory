#!/usr/bin/env node
// Builds the Go Core Service before Tauri dev/build. The desktop app bundles the
// resulting executable as a resource so users do not need Go to run AIMemory.
import { spawnSync } from 'node:child_process'
import { existsSync, statSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const desktopDir = path.resolve(here, '..')
const coreDir = path.resolve(desktopDir, '..', 'core')
const exeName = process.platform === 'win32' ? 'aimemory.exe' : 'aimemory'
const outPath = path.join(coreDir, 'bin', exeName)

console.log(`[prepare-backend] go build -> ${outPath}`)
const result = spawnSync('go', ['build', '-o', outPath, './cmd/aimemory'], {
  cwd: coreDir,
  stdio: 'inherit',
  shell: process.platform === 'win32',
})

if (result.error) {
  console.error('[prepare-backend] failed to start go:', result.error)
  process.exit(1)
}
if (result.status !== 0) {
  console.error(`[prepare-backend] go build exited with code ${result.status}`)
  process.exit(result.status ?? 1)
}
if (!existsSync(outPath)) {
  console.error('[prepare-backend] Go build did not produce the expected binary')
  process.exit(1)
}
console.log(`[prepare-backend] ok (${(statSync(outPath).size / 1024 / 1024).toFixed(1)} MB)`)
