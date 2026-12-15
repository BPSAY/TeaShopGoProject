<#
.SYNOPSIS
    Start TeaShop with a single command: diagnostics -> setup (if needed) -> start -> demo.
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\scripts\Run-Teashop.ps1
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\scripts\Run-Teashop.ps1 -SkipDemo
#>
param(
    [switch]$SkipSetup,
    [switch]$SkipDemo,
    [switch]$Hidden
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot

& (Join-Path $PSScriptRoot "Test-TeashopConnection.ps1")

if (-not $SkipSetup -and -not (Test-Path (Join-Path $root ".env"))) {
    Write-Host "== .env not found, running setup ==" -ForegroundColor Cyan
    & (Join-Path $PSScriptRoot "Setup-Teashop.ps1")
}

Write-Host "== Starting services ==" -ForegroundColor Cyan
$startArgs = @{}
if ($Hidden) { $startArgs.Hidden = $true }
& (Join-Path $PSScriptRoot "Start-Teashop.ps1") @startArgs

if (-not $SkipDemo) {
    Write-Host "== Demo scenario ==" -ForegroundColor Cyan
    & (Join-Path $PSScriptRoot "Demo-Teashop.ps1")
}