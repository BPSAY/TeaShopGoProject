<#
.SYNOPSIS
    TeaShop readiness diagnostics: SQL Server, databases, service ports.
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\scripts\Test-TeashopConnection.ps1
#>
param(
    [string]$Server = "",
    [ValidateSet("", "windows", "sql")][string]$Auth = "",
    [string]$User = "",
    [string]$Password = "",
    [string]$RepoRoot = ""
)

$ErrorActionPreference = "Continue"
if (-not $RepoRoot) { $RepoRoot = Split-Path -Parent $PSScriptRoot }

function Step($text) { Write-Host ""; Write-Host ("== " + $text) -ForegroundColor Cyan }
function Ok($text)   { Write-Host ("  [OK]   " + $text) -ForegroundColor Green }
function Warn($text) { Write-Host ("  [WARN] " + $text) -ForegroundColor Yellow }
function Bad($text)  { Write-Host ("  [FAIL] " + $text) -ForegroundColor Red }

$envFile = Join-Path $RepoRoot ".env"
$cfg = @{}
if (Test-Path $envFile) {
    Get-Content $envFile | ForEach-Object {
        $line = $_.Trim()
        if ($line -and -not $line.StartsWith("#") -and $line.Contains("=")) {
            $i = $line.IndexOf("=")
            $cfg[$line.Substring(0, $i).Trim()] = $line.Substring($i + 1).Trim()
        }
    }
    Ok ".env found"
} else {
    Warn ".env not found. Create it: .\scripts\Setup-Teashop.ps1"
}

function Get-Cfg($key, $fallback) { if ($cfg.ContainsKey($key) -and $cfg[$key]) { return $cfg[$key] } return $fallback }
if (-not $Server)   { $Server = Get-Cfg "DB_HOST" "localhost" }
if (-not $Auth)     { $Auth   = Get-Cfg "DB_AUTH" "sql" }
if (-not $User)     { $User   = Get-Cfg "DB_USER" "sa" }
if (-not $Password) { $Password = Get-Cfg "DB_PASSWORD" "" }
$Port = Get-Cfg "DB_PORT" "1433"

Step "Connection settings"
Write-Host ("  server={0}  auth={1}" -f $Server, $Auth)

Step "sqlcmd"
$sqlcmd = Get-Command sqlcmd -ErrorAction SilentlyContinue
if ($sqlcmd) { Ok ("found: " + $sqlcmd.Source) } else { Bad "sqlcmd not found (install the SQL Command Line Utilities or use SSMS)" }

Step "Network access"
$tcp1433 = Test-NetConnection -ComputerName "127.0.0.1" -Port 1433 -WarningAction SilentlyContinue -InformationLevel Quiet -ErrorAction SilentlyContinue
if ($tcp1433) { Ok "port 127.0.0.1:1433 is open" } else {
    if ($Server -match "\\") {
        Warn "TCP 1433 is closed and the server is a named instance."
        Warn "The Go driver needs TCP: SQL Server Configuration Manager -> Protocols for SQLEXPRESS -> TCP/IP = Enabled,"
        Warn "  IPAll -> TCP Dynamic Ports = (empty), TCP Port = 1433; then restart the SQL Server (SQLEXPRESS) service."
        Warn "Alternative: enable the SQL Server Browser service and use DB_HOST=localhost\SQLEXPRESS."
    } else {
        Warn "TCP 1433 is closed: make sure the SQL Server service is running and TCP/IP is enabled."
    }
}

Step "Connecting to SQL Server (sqlcmd)"
$tcpServer = $Server
if ($Port) {
    if ($Server -match '\\') { $tcpServer = 'tcp:' + (($Server -split '\\')[0]) + ',' + $Port }
    elseif ($Server -notmatch ',') { $tcpServer = $Server + ',' + $Port }
}
function SqlExec($srv) {
    $q = "SET NOCOUNT ON; SELECT @@SERVERNAME"
    if ($Auth -eq "windows") { & sqlcmd -S $srv -E -l 8 -h -1 -W -Q $q 2>&1 } else { & sqlcmd -S $srv -U $User -P $Password -l 8 -h -1 -W -Q $q 2>&1 }
}
if ($sqlcmd) {
    $out = SqlExec $tcpServer; $code = $LASTEXITCODE
    if ($code -ne 0 -and $tcpServer -ne $Server) { $out = SqlExec $Server; $code = $LASTEXITCODE }
    $outStr = (($out | Out-String).Trim())
    if ($code -eq 0 -and $outStr -notmatch "error|Msg |Sqlcmd") {
        Ok ("connection works: " + $outStr)
    } else {
        Bad ("connection error: " + $outStr)
        if ($outStr -match "encrypt|SSL|security") {
            Warn "Client TLS/encryption problem (often due to process restrictions). Run in a normal terminal."
        }
    }

    Step "TeaShop databases"
    $sql = "SET NOCOUNT ON; SELECT name FROM sys.databases WHERE name IN (N" + [char]39 + "user_db" + [char]39 + ",N" + [char]39 + "catalog_db" + [char]39 + ",N" + [char]39 + "cart_db" + [char]39 + ",N" + [char]39 + "order_db" + [char]39 + ",N" + [char]39 + "payment_db" + [char]39 + ",N" + [char]39 + "review_db" + [char]39 + ") ORDER BY name"
    if ($Auth -eq "windows") { $dbs = & sqlcmd -S $Server -E -h -1 -W -Q $sql 2>&1 } else { $dbs = & sqlcmd -S $Server -U $User -P $Password -h -1 -W -Q $sql 2>&1 }
    $list = @($dbs | ForEach-Object { ("$_").Trim() } | Where-Object { $_ -and $_ -notmatch "rows affected|Sqlcmd|Msg |error|security" })
    if ($list.Count -eq 6) { Ok ("all 6 databases present: " + ($list -join ", ")) }
    elseif ($list.Count -gt 0) { Warn ("databases found: " + $list.Count + " (" + ($list -join ", ") + "). Run database\init_all_databases.sql") }
    else { Warn "No databases found. Run database\init_all_databases.sql in SSMS 21 (F5) or .\scripts\Setup-Teashop.ps1" }
}

Step "Service ports (8080-8086)"
foreach ($p in 8080..8086) {
    $busy = Test-NetConnection -ComputerName "127.0.0.1" -Port $p -WarningAction SilentlyContinue -InformationLevel Quiet -ErrorAction SilentlyContinue
    if ($busy) { Warn ("port " + $p + " is in use (service already running?)") } else { Ok ("port " + $p + " is free") }
}

Write-Host ""
Write-Host "If everything is OK - start: .\scripts\Start-Teashop.ps1, then .\scripts\Demo-Teashop.ps1" -ForegroundColor Yellow