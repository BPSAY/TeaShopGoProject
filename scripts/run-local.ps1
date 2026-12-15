# Run all services locally (without Docker)
# Before running:
# 1) Install Go and SQL Server
# 2) Run database/init_all_databases.sql in SSMS
# 3) Edit the connection settings below

$DB_HOST = "localhost"
$DB_PORT = "1433"
$DB_USER = "sa"
$DB_PASSWORD = "YourStrong!Passw0rd"   # <-- REPLACE WITH YOUR PASSWORD
$JWT_SECRET = "super-secret-change-me"

# For a named instance (for example .\SQLEXPRESS) you can use DB_URL instead:
# $USE_DB_URL = $true
# $DB_URL_TEMPLATE = "sqlserver://sa:YourStrong!Passw0rd@localhost/SQLEXPRESS?database={DB}&encrypt=disable&TrustServerCertificate=true"

$root = Split-Path -Parent $PSScriptRoot
if (-not (Test-Path "$root/services")) { $root = (Get-Location).Path }

function Start-ServiceWindow($name, $path, $port, $dbName, $extraEnv) {
    $cmd = "`$env:APP_PORT='$port'; `$env:DB_HOST='$DB_HOST'; `$env:DB_PORT='$DB_PORT'; `$env:DB_USER='$DB_USER'; `$env:DB_PASSWORD='$DB_PASSWORD'; `$env:DB_NAME='$dbName'; `$env:JWT_SECRET='$JWT_SECRET'; $extraEnv cd '$root/$path'; Write-Host 'Starting $name on port $port...'; go run ."
    Start-Process powershell -ArgumentList "-NoExit", "-Command", $cmd
}

Start-ServiceWindow "user-service"    "services/user-service"    "8081" "user_db"    ""
Start-ServiceWindow "catalog-service" "services/catalog-service" "8082" "catalog_db" ""
Start-ServiceWindow "cart-service"    "services/cart-service"    "8083" "cart_db"    "`$env:CATALOG_SERVICE_URL='http://localhost:8082';"
Start-ServiceWindow "order-service"   "services/order-service"   "8084" "order_db"   "`$env:CART_SERVICE_URL='http://localhost:8083'; `$env:CATALOG_SERVICE_URL='http://localhost:8082';"
Start-ServiceWindow "payment-service" "services/payment-service" "8085" "payment_db" "`$env:ORDER_SERVICE_URL='http://localhost:8084';"
Start-ServiceWindow "review-service"  "services/review-service"  "8086" "review_db"  ""

Start-Sleep -Seconds 2

$cmdGw = "`$env:APP_PORT='8080'; `$env:USER_SERVICE_URL='http://localhost:8081'; `$env:CATALOG_SERVICE_URL='http://localhost:8082'; `$env:CART_SERVICE_URL='http://localhost:8083'; `$env:ORDER_SERVICE_URL='http://localhost:8084'; `$env:PAYMENT_SERVICE_URL='http://localhost:8085'; `$env:REVIEW_SERVICE_URL='http://localhost:8086'; cd '$root/gateway'; Write-Host 'Starting API Gateway on port 8080...'; go run ."
Start-Process powershell -ArgumentList "-NoExit", "-Command", $cmdGw

Write-Host "All services started. Gateway: http://localhost:8080"
Write-Host "Health check: http://localhost:8080/health"