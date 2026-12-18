#Requires -Version 7.0
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot
try {
    Write-Host "==> [1/3] Building frontend (frontend/dist)..." -ForegroundColor Cyan
    Push-Location (Join-Path $repoRoot "frontend")
    try {
        if (-not (Test-Path "node_modules")) {
            bun install
        }
        bun run build
    } finally {
        Pop-Location
    }

    Write-Host "==> [2/3] Running Go unit tests..." -ForegroundColor Cyan
    go test ./...

    Write-Host "==> [3/3] Building dist/maidoro.exe (windowsgui, single binary)..." -ForegroundColor Cyan
    $distDir = Join-Path $repoRoot "dist"
    if (-not (Test-Path $distDir)) {
        New-Item -ItemType Directory -Path $distDir | Out-Null
    }
    $outExe = Join-Path $distDir "maidoro.exe"
    go build -trimpath -ldflags "-s -w -H windowsgui" -o $outExe .

    $info = Get-Item $outExe
    $sizeMB = [math]::Round($info.Length / 1MB, 2)
    Write-Host "==> Build succeeded: $outExe ($sizeMB MB)" -ForegroundColor Green
} finally {
    Pop-Location
}
