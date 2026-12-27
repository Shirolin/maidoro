#Requires -Version 7.0
param(
    # Target square resolution for embedded builtin_themes *.webm during build.
    # Set to 0 to embed original unmodified repository WebM assets.
    [int]$WebmSize = 448,
    # VP9 CRF quality (lower = higher quality, larger file; 32 is near-lossless at 448px).
    [int]$WebmCrf = 32,
    # Parallel ffmpeg workers on cache miss.
    [int]$WebmJobs = 4,
    # Optional app version injected into maidoro/internal/app.appVersion (e.g. v0.9.0 or 0.9.0).
    [string]$Version = "",
    # Skip `go test ./...` when doing quick local packaging iterations.
    [switch]$SkipTests
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot
try {
    Write-Host "==> [1/4] Building frontend (frontend/dist)..." -ForegroundColor Cyan
    Push-Location (Join-Path $repoRoot "frontend")
    try {
        if (-not (Test-Path "node_modules")) {
            bun install
        }
        bun run build
    } finally {
        Pop-Location
    }

    if (-not $SkipTests) {
        Write-Host "==> [2/4] Running Go unit tests..." -ForegroundColor Cyan
        go test ./...
    } else {
        Write-Host "==> [2/4] Skipping Go unit tests (-SkipTests)." -ForegroundColor Yellow
    }

    $builtinRoot = Join-Path $repoRoot "internal\assets\builtin_themes"
    $backupRoot = Join-Path $repoRoot ".tmp\webm-backup-$PID"
    $swapped = @()

    try {
        if ($WebmSize -gt 0) {
            if (-not (Get-Command ffmpeg -ErrorAction SilentlyContinue)) {
                throw "ffmpeg not found in PATH. Install ffmpeg or pass -WebmSize 0 to embed original assets."
            }
            $cacheDir = Join-Path $repoRoot ".tmp\webm-cache\${WebmSize}-crf${WebmCrf}"
            New-Item -ItemType Directory -Force -Path $cacheDir | Out-Null
            New-Item -ItemType Directory -Force -Path $backupRoot | Out-Null

            $webmFiles = Get-ChildItem -Path $builtinRoot -Recurse -File -Filter "*.webm"
            $jobs = foreach ($f in $webmFiles) {
                $hash = (Get-FileHash -Algorithm SHA256 -Path $f.FullName).Hash.ToLowerInvariant()
                $rel = $f.FullName.Substring($builtinRoot.Length).TrimStart('\', '/')
                [PSCustomObject]@{
                    Src      = $f.FullName
                    Rel      = $rel
                    Hash     = $hash
                    CacheOut = Join-Path $cacheDir "$hash.webm"
                    Backup   = Join-Path $backupRoot $rel
                }
            }

            $toEncode = @($jobs | Where-Object { -not (Test-Path $_.CacheOut) })
            $cachedCount = $jobs.Count - $toEncode.Count
            Write-Host "==> [3/4] Optimizing $($jobs.Count) builtin WebM assets (${WebmSize}x${WebmSize}, CRF $WebmCrf; cache hit: $cachedCount, encode: $($toEncode.Count))..." -ForegroundColor Cyan

            if ($toEncode.Count -gt 0) {
                $size = $WebmSize
                $crf = $WebmCrf
                $passTmpRoot = Join-Path $repoRoot ".tmp\webm-pass-$PID"
                New-Item -ItemType Directory -Force -Path $passTmpRoot | Out-Null
                try {
                    $toEncode | ForEach-Object -Parallel {
                        $ErrorActionPreference = "Stop"
                        $item = $_
                        $passLog = Join-Path $using:passTmpRoot $item.Hash
                        $tmpOut = "$($item.CacheOut).tmp.$PID.webm"
                        # Decode with libvpx-vp9 explicitly to preserve alpha channel (yuva420p).
                        & ffmpeg -y -v error -c:v libvpx-vp9 -i $item.Src -vf "scale=${using:size}:${using:size}:flags=lanczos" `
                            -c:v libvpx-vp9 -pix_fmt yuva420p -b:v 0 -crf $using:crf -deadline good -cpu-used 2 -row-mt 1 `
                            -pass 1 -passlogfile $passLog -an -f null NUL
                        if ($LASTEXITCODE -ne 0) { throw "ffmpeg pass 1 failed: $($item.Rel)" }
                        & ffmpeg -y -v error -c:v libvpx-vp9 -i $item.Src -vf "scale=${using:size}:${using:size}:flags=lanczos" `
                            -c:v libvpx-vp9 -pix_fmt yuva420p -b:v 0 -crf $using:crf -deadline good -cpu-used 2 -row-mt 1 `
                            -pass 2 -passlogfile $passLog -an $tmpOut
                        if ($LASTEXITCODE -ne 0) { throw "ffmpeg pass 2 failed: $($item.Rel)" }
                        Move-Item -Force -Path $tmpOut -Destination $item.CacheOut
                    } -ThrottleLimit ([Math]::Max(1, $WebmJobs))
                } finally {
                    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $passTmpRoot
                }
            }

            $origTotal = 0L
            $newTotal = 0L
            foreach ($j in $jobs) {
                $origTotal += (Get-Item $j.Src).Length
                $newTotal += (Get-Item $j.CacheOut).Length
                $bkDir = Split-Path -Parent $j.Backup
                if (-not (Test-Path $bkDir)) {
                    New-Item -ItemType Directory -Force -Path $bkDir | Out-Null
                }
                Copy-Item -Force -Path $j.Src -Destination $j.Backup
                $swapped += $j
                Copy-Item -Force -Path $j.CacheOut -Destination $j.Src
            }
            $origMB = [math]::Round($origTotal / 1MB, 2)
            $newMB = [math]::Round($newTotal / 1MB, 2)
            $savedPct = [math]::Round((1 - $newTotal / [Math]::Max(1, $origTotal)) * 100, 1)
            Write-Host "    WebM embedded payload: $origMB MB -> $newMB MB (-$savedPct%)" -ForegroundColor DarkCyan
        } else {
            Write-Host "==> [3/4] Embedding original builtin WebM assets (-WebmSize 0)." -ForegroundColor Cyan
        }

        Write-Host "==> [4/4] Building dist/maidoro.exe (windowsgui) & dist/maidoro-cli.exe (console)..." -ForegroundColor Cyan
        $distDir = Join-Path $repoRoot "dist"
        if (-not (Test-Path $distDir)) {
            New-Item -ItemType Directory -Path $distDir | Out-Null
        }
        $outExe = Join-Path $distDir "maidoro.exe"
        $guiLdflags = "-s -w -H windowsgui"
        if (-not [string]::IsNullOrWhiteSpace($Version)) {
            $cleanVer = $Version.Trim().TrimStart('v', 'V')
            if ($cleanVer) {
                $guiLdflags += " -X maidoro/internal/app.appVersion=$cleanVer"
                Write-Host "    Injecting app version: $cleanVer" -ForegroundColor DarkCyan
            }
        }
        go build -trimpath -ldflags $guiLdflags -o $outExe .
        $cliExe = Join-Path $distDir "maidoro-cli.exe"
        go build -trimpath -ldflags "-s -w" -o $cliExe ./cmd/maidoro-cli

        $info = Get-Item $outExe
        $cliInfo = Get-Item $cliExe
        $sizeMB = [math]::Round($info.Length / 1MB, 2)
        $cliSizeMB = [math]::Round($cliInfo.Length / 1MB, 2)
        Write-Host "==> Build succeeded: $outExe ($sizeMB MB), $cliExe ($cliSizeMB MB)" -ForegroundColor Green
    } finally {
        if ($swapped.Count -gt 0) {
            foreach ($j in $swapped) {
                if (Test-Path $j.Backup) {
                    Copy-Item -Force -Path $j.Backup -Destination $j.Src
                }
            }
        }
        if (Test-Path $backupRoot) {
            Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $backupRoot
        }
    }
} finally {
    Pop-Location
}
