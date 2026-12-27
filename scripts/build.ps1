#Requires -Version 7.0
param(
    [int]$WebmSize = 448,
    [int]$WebmCrf = 32,
    [int]$WebmJobs = 4,
    [string]$Version = "",
    [switch]$SkipTests,
    [switch]$Package
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
$argsList = @(
    (Join-Path $PSScriptRoot "build.mjs"),
    "--os", "windows",
    "--arch", "amd64",
    "--webm-size", "$WebmSize",
    "--webm-crf", "$WebmCrf"
)
if (-not [string]::IsNullOrWhiteSpace($Version)) {
    $argsList += @("--version", $Version)
}
if ($SkipTests) {
    $argsList += "--skip-tests"
}
if ($Package) {
    $argsList += "--package"
}

Push-Location $repoRoot
try {
    & bun @argsList
    if ($LASTEXITCODE -ne 0) {
        exit $LASTEXITCODE
    }
} finally {
    Pop-Location
}
