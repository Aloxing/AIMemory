#Requires -Version 5.1
param(
    [string]$Version = "1.0.0"
)

# Packages the already-built Tauri desktop executable and Go Core Service into a
# portable ZIP. Build the app first:
#   cd desktop
#   pnpm tauri build --no-bundle
# This script intentionally does not modify the Tauri output directory.

$ErrorActionPreference = "Stop"
$root = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$releaseDir = Join-Path $root "release"
$stage = Join-Path $releaseDir "AIMemory-$Version-win-x64"
$zip = Join-Path $releaseDir "AIMemory-$Version-win-x64.zip"
$desktopExe = Join-Path $root "desktop\src-tauri\target\release\aimemory-desktop.exe"
$coreExe = Join-Path $root "core\bin\aimemory.exe"

if (-not (Test-Path $desktopExe)) {
    throw "找不到桌面可执行文件：$desktopExe。请先在 desktop 目录运行 pnpm tauri build --no-bundle。"
}
if (-not (Test-Path $coreExe)) {
    throw "找不到 Go Core Service：$coreExe。请先在 core 目录运行 go build -o bin\aimemory.exe .\cmd\aimemory。"
}
if (-not (Test-Path $releaseDir)) {
    New-Item -ItemType Directory -Path $releaseDir | Out-Null
}
if (Test-Path $stage) {
    $resolvedStage = (Resolve-Path $stage).Path
    if (-not $resolvedStage.StartsWith($releaseDir, [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "拒绝删除不在 release 目录下的路径：$resolvedStage"
    }
    Remove-Item -Recurse -Force -LiteralPath $resolvedStage
}
New-Item -ItemType Directory -Force -Path (Join-Path $stage "binaries") | Out-Null

Copy-Item -LiteralPath $desktopExe -Destination (Join-Path $stage "AIMemory.exe")
Copy-Item -LiteralPath $coreExe -Destination (Join-Path $stage "binaries\aimemory.exe")

$readme = @"
AIMemory $Version - Windows x64 portable
========================================

Run:
  AIMemory.exe

The desktop app starts the bundled Go Core Service automatically and shuts it
down when the app exits. Data is stored locally in:
  %LOCALAPPDATA%\AIMemoryData

Do not separate AIMemory.exe from the binaries\ folder. This is a portable
build; no installer or registry entries are required.

First-run checklist:
  1. Create a project.
  2. Import a provider request/response JSON on the Conversations page, or add
     knowledge manually.
  3. Create an API key under API & MCP if another AI client should use REST or
     MCP. The desktop app prefers loopback port 8787 and falls back to a random
     port if 8787 is already occupied.
  4. For the model proxy, add a provider and model under Models, create an API
     key with model:invoke, then call /v1/chat/completions, /v1/responses, or
     /v1/models on the running service. Optional X-AIMemory-Context-Length and
     X-AIMemory-Reasoning-Effort headers control per-request input context and
     thinking effort; /v1/models also returns context length and capabilities.
  5. For a guaranteed fixed MCP/REST port, run the standalone core service with
     a fixed --port (the source repository includes the README and OpenAPI
     guidance).

Known limits in this version: the model proxy forwards same-protocol OpenAI /
DeepSeek Chat and Responses (and OpenAI-compatible Chat) only; cross-protocol
conversion (Anthropic/Gemini), request retries, the model tool executor, project
import, PostgreSQL/pgvector, and vector search are not implemented. The in-app
About page lists the exact current capabilities and limits.
"@
Set-Content -LiteralPath (Join-Path $stage "README.txt") -Value $readme -Encoding UTF8

if (Test-Path $zip) {
    Remove-Item -Force -LiteralPath $zip
}
Compress-Archive -Path (Join-Path $stage "*") -DestinationPath $zip -CompressionLevel Optimal
Write-Host "Portable folder: $stage"
Write-Host "Portable zip:    $zip ($([math]::Round((Get-Item $zip).Length / 1MB, 2)) MB)"
