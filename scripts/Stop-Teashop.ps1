<#
.SYNOPSIS
    Stops the TeaShop processes started by scripts/Start-Teashop.ps1.
#>
param([switch]$Quiet)

$ErrorActionPreference = "SilentlyContinue"
$root = Split-Path -Parent $PSScriptRoot
$pidFile = Join-Path $root "bin\teashop.pids"

if (Test-Path $pidFile) {
    Get-Content $pidFile | ForEach-Object {
        $parts = $_.Trim() -split "\s+", 2
        if ($parts.Count -ge 1 -and $parts[0]) {
            $id = [int]$parts[0]
            $proc = Get-Process -Id $id -ErrorAction SilentlyContinue
            if ($proc) {
                Stop-Process -Id $id -Force -ErrorAction SilentlyContinue
                if (-not $Quiet) { Write-Host ("  - stopped pid {0}" -f $id) }
            }
        }
    }
    Remove-Item $pidFile -Force -ErrorAction SilentlyContinue
} else {
    if (-not $Quiet) { Write-Host "bin\teashop.pids not found; stopping processes by name." }
    foreach ($n in @("user-service","catalog-service","cart-service","order-service","payment-service","review-service","gateway")) {
        Get-Process -Name $n -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    }
}
if (-not $Quiet) { Write-Host "TeaShop services stopped." -ForegroundColor Green }