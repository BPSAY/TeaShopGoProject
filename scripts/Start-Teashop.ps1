<#
.SYNOPSIS
    Builds and starts all TeaShop services locally (without Docker) in separate windows/processes.
.DESCRIPTION
    Uses the .env from the repository root (created by scripts/Setup-Teashop.ps1) or environment
    variables. Each service reads .env itself; here they are started from the shared working folder.
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\scripts\Start-Teashop.ps1
.EXAMPLE
    .\scripts\Start-Teashop.ps1 -NoBuild   # do not rebuild the binaries
#>
param(
    [switch]$NoBuild,
    [switch]$Hidden,
    [string]$RepoRoot = ""
)

$ErrorActionPreference = "Stop"
if (-not $RepoRoot) { $RepoRoot = Split-Path -Parent $PSScriptRoot }
$RepoRoot = (Resolve-Path $RepoRoot).Path
$bin = Join-Path $RepoRoot "bin"
$pidFile = Join-Path $bin "teashop.pids"
New-Item -ItemType Directory -Force -Path $bin | Out-Null

$modules = @(
    @{ Name = "user-service";    Dir = "services\user-service";    Exe = "user-service.exe";    Port = 8081 },
    @{ Name = "catalog-service"; Dir = "services\catalog-service"; Exe = "catalog-service.exe"; Port = 8082 },
    @{ Name = "cart-service";    Dir = "services\cart-service";    Exe = "cart-service.exe";    Port = 8083 },
    @{ Name = "order-service";   Dir = "services\order-service";   Exe = "order-service.exe";   Port = 8084 },
    @{ Name = "payment-service"; Dir = "services\payment-service"; Exe = "payment-service.exe"; Port = 8085 },
    @{ Name = "review-service";  Dir = "services\review-service";  Exe = "review-service.exe";  Port = 8086 },
    @{ Name = "gateway";         Dir = "gateway";                   Exe = "gateway.exe";         Port = 8080 }
)

if (-not $NoBuild) {
    Write-Host "==> Building binaries into $bin ..." -ForegroundColor Cyan
    foreach ($m in $modules) {
        Push-Location (Join-Path $RepoRoot $m.Dir)
        & go build -o (Join-Path $bin $m.Exe) . 2>&1 | Out-String | Write-Host
        if ($LASTEXITCODE -ne 0) { Pop-Location; throw "Build failed for $($m.Name)" }
        Pop-Location
    }
}

# Stop previously started processes
if (Test-Path $pidFile) {
    Get-Content $pidFile | ForEach-Object { if ($_.Trim()) { & (Join-Path $PSScriptRoot "Stop-Teashop.ps1") -Quiet } }
    Remove-Item $pidFile -Force -ErrorAction SilentlyContinue
}

$started = @()
foreach ($m in $modules) {
    $exe = Join-Path $bin $m.Exe
    if (-not (Test-Path $exe)) { throw "Missing $exe. Run without -NoBuild." }
    $out = Join-Path $bin "$($m.Name).log"
    $err = Join-Path $bin "$($m.Name).err.log"
    $style = if ($Hidden) { "Hidden" } else { "Normal" }
    $p = Start-Process -FilePath $exe -WorkingDirectory $RepoRoot -WindowStyle $style -PassThru -RedirectStandardOutput $out -RedirectStandardError $err
    $started += "$($p.Id) $($m.Name)"
    Write-Host ("  + {0} (pid {1}, port {2})" -f $m.Name, $p.Id, $m.Port)
}
Set-Content -Path $pidFile -Value $started -Encoding UTF8

# Wait for the gateway to start responding
Write-Host "==> Waiting for the API Gateway..." -ForegroundColor Cyan
$ok = $false
for ($i = 0; $i -lt 40; $i++) {
    try {
        $r = Invoke-WebRequest -Uri "http://127.0.0.1:8080/health" -UseBasicParsing -TimeoutSec 2
        if ($r.StatusCode -eq 200) { $ok = $true; break }
    } catch { Start-Sleep -Milliseconds 500 }
}
if (-not $ok) {
    Write-Host "!! Gateway did not respond. Check the logs in $bin\*.err.log" -ForegroundColor Red
    Write-Host "Check .env (create it: .\scripts\Setup-Teashop.ps1)."
    return
}

# Wait for the backend (services connect to SQL Server - may take up to ~30 s)
Write-Host "==> Waiting for the services (connecting to SQL Server)..." -ForegroundColor Cyan
$backendOk = $false
for ($i = 0; $i -lt 90; $i++) {
    try {
        $r = Invoke-WebRequest -Uri "http://127.0.0.1:8080/api/categories" -UseBasicParsing -TimeoutSec 3
        if ($r.StatusCode -eq 200) { $backendOk = $true; break }
    } catch { Start-Sleep -Milliseconds 1000 }
}

if ($backendOk) {
    Write-Host "==> TeaShop is running: http://localhost:8080  (logs in $bin)" -ForegroundColor Green
} else {
    Write-Host "!! The backend is not responding (services did not connect to SQL Server)." -ForegroundColor Red
    foreach ($n in @('user-service','catalog-service','cart-service','order-service','payment-service','review-service')) {
        $ef = Join-Path $bin "$n.err.log"
        if (Test-Path $ef) {
            $tail = (Get-Content $ef -Tail 4) -join ' '
            if ($tail.Trim()) { Write-Host ("  {0}: {1}" -f $n, $tail) -ForegroundColor DarkYellow }
        }
    }
    Write-Host "Check the connection: .\scripts\Test-TeashopConnection.ps1" -ForegroundColor Yellow
}