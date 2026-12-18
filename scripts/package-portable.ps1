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
AIMemory $Version - Windows x64 便携版
========================================

运行:
  AIMemory.exe

AIMemory 是一款本地记忆管理软件，用于把散落在不同 AI 对话中的项目背景、
历史决策、知识和上下文整理到一起，让不同模型之间的协作可以延续。

首次使用:
  1. 双击 AIMemory.exe 启动。
  2. 创建项目，导入或新建对话，整理项目知识。
  3. 在上下文工作台中选择需要的内容，预览并保存上下文快照。
  4. 需要外部 AI 接入时，创建 API Key 并按需授权项目范围。

数据与隐私:
  项目、对话、知识、文档与备份都保存在本机。
  默认数据目录: %LOCALAPPDATA%\AIMemoryData
  不需要注册账号，也不需要把资料上传到云端。
  删除程序文件不会自动删除本机数据；清理前请先创建备份。

注意:
  请勿将 AIMemory.exe 与 binaries 文件夹分离。

许可:
  PolyForm Noncommercial License 1.0.0
  仅允许非商业用途；商业使用需另行取得版权所有者授权。
  完整条款请查看同目录的 LICENSE 文件。
"@
Set-Content -LiteralPath (Join-Path $stage "README.txt") -Value $readme -Encoding UTF8
Copy-Item -LiteralPath (Join-Path $root "LICENSE") -Destination (Join-Path $stage "LICENSE")

if (Test-Path $zip) {
    Remove-Item -Force -LiteralPath $zip
}
Compress-Archive -Path (Join-Path $stage "*") -DestinationPath $zip -CompressionLevel Optimal
Write-Host "Portable folder: $stage"
Write-Host "Portable zip:    $zip ($([math]::Round((Get-Item $zip).Length / 1MB, 2)) MB)"
