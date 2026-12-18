param(
    [int]$Port = 8787,
    [string]$DataDir = "",
    [string]$Token = "aimemory-dev-token-0123456789abcdef"
)

# Browser-development helper: builds and starts the Go Core Service with the
# same port/token as desktop/.env.development, then runs the Vite dev server.
# For the real desktop app use `pnpm tauri dev` or `pnpm tauri build` instead.

$ErrorActionPreference = "Stop"
$root = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
if ([string]::IsNullOrWhiteSpace($DataDir)) {
    $DataDir = Join-Path $root ".tmp\dev-data"
}
$DataDir = [System.IO.Path]::GetFullPath($DataDir)
New-Item -ItemType Directory -Force -Path $DataDir | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $root ".tmp") | Out-Null
$exe = Join-Path $root "core\bin\aimemory.exe"

Push-Location (Join-Path $root "core")
try {
    Write-Host "[dev] building Go Core Service..."
    go build -o $exe .\cmd\aimemory
    if ($LASTEXITCODE -ne 0) { throw "go build failed" }
} finally {
    Pop-Location
}

$stdoutLog = Join-Path $root ".tmp\dev-core.out.log"
$stderrLog = Join-Path $root ".tmp\dev-core.err.log"
$core = Start-Process -FilePath $exe -ArgumentList @("--data-dir", $DataDir, "--port", "$Port", "--token", $Token) `
    -PassThru -RedirectStandardOutput $stdoutLog -RedirectStandardError $stderrLog -WindowStyle Hidden
Write-Host "[dev] Core PID $($core.Id), data: $DataDir"

try {
    $ready = $false
    for ($i = 0; $i -lt 40; $i++) {
        Start-Sleep -Milliseconds 250
        try {
            $resp = Invoke-WebRequest -UseBasicParsing -Uri "http://127.0.0.1:$Port/api/v1/health" -TimeoutSec 2
            if ($resp.StatusCode -eq 200) { $ready = $true; break }
        } catch { }
    }
    if (-not $ready) { throw "Core Service did not become ready on port $Port. See $stderrLog" }
    Write-Host "[dev] Core ready at http://127.0.0.1:$Port"

    Push-Location (Join-Path $root "desktop")
    try {
        # .env.development points at port 8787 and the same token.
        pnpm dev
    } finally {
        Pop-Location
    }
} finally {
    if ($core -and -not $core.HasExited) {
        Write-Host "[dev] stopping Core PID $($core.Id)"
        Stop-Process -Id $core.Id -Force -ErrorAction SilentlyContinue
    }
}
