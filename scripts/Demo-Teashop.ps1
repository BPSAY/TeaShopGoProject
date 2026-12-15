<#
.SYNOPSIS
    TeaShop end-to-end demo scenario through the API Gateway (http://localhost:8080).
.DESCRIPTION
    Guest -> register/login -> catalog -> cart -> order -> payment -> webhook (HMAC) ->
    manager (statuses/products/categories) -> review -> admin (roles/users) -> access checks.
    Requires the running project (scripts\Start-Teashop.ps1) and network access to localhost.
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\scripts\Demo-Teashop.ps1
#>
param(
    [string]$BaseUrl = "http://localhost:8080",
    [string]$JwtSecret = "super-secret-change-me",
    [string]$AdminEmail = "admin@teashop.local",
    [string]$AdminPassword = "admin123"
)

$ErrorActionPreference = "Stop"
$script:Failures = 0

function Api {
    param([string]$Method, [string]$Path, $Body = $null, [string]$Token = "", [hashtable]$Headers = @{})
    $h = @{}
    if ($Token) { $h["Authorization"] = "Bearer $Token" }
    foreach ($k in $Headers.Keys) { $h[$k] = $Headers[$k] }
    $p = @{ Method = $Method; Uri = "$BaseUrl$Path"; UseBasicParsing = $true; TimeoutSec = 15; Headers = $h }
    if ($null -ne $Body) {
        $p.ContentType = "application/json"
        $p.Body = ($Body | ConvertTo-Json -Depth 8 -Compress)
        $h["Content-Type"] = "application/json"
    }
    try {
        $resp = Invoke-WebRequest @p -ErrorAction Stop
        $d = $null; try { $d = $resp.Content | ConvertFrom-Json } catch {}
        return [pscustomobject]@{ Status = [int]$resp.StatusCode; Data = $d; Error = $null }
    } catch {
        $status = 0; $data = $null; $err = $_.Exception.Message
        try {
            if ($_.Exception.Response) {
                $status = [int]$_.Exception.Response.StatusCode.value__
                $sr = New-Object System.IO.StreamReader($_.Exception.Response.GetResponseStream())
                $raw = $sr.ReadToEnd()
                if ($raw) { try { $data = $raw | ConvertFrom-Json } catch { $data = $raw } }
            }
        } catch {}
        return [pscustomobject]@{ Status = $status; Data = $data; Error = $err }
    }
}

function Expect {
    param($Resp, [int[]]$Status, [string]$What)
    if ($Status -notcontains $Resp.Status) {
        $script:Failures++
        Write-Host ("  FAIL {0}: status {1}, expected {2}" -f $What, $Resp.Status, ($Status -join "/")) -ForegroundColor Red
        if ($Resp.Data) { Write-Host ("       response: " + ($Resp.Data | ConvertTo-Json -Depth 6 -Compress)) -ForegroundColor DarkYellow }
    } else {
        Write-Host ("  OK   {0} [{1}]" -f $What, $Resp.Status) -ForegroundColor Green
    }
}

function HmacHex([string]$secret, [string]$text) {
    $h = [System.Security.Cryptography.HMACSHA256]::new([Text.Encoding]::UTF8.GetBytes($secret))
    return ([BitConverter]::ToString($h.ComputeHash([Text.Encoding]::UTF8.GetBytes($text)))).Replace("-", "").ToLower()
}

Write-Host "== 0. Health ==" -ForegroundColor Cyan
Expect (Api GET "/health") @(200) "GET /health"

Write-Host "== 1. Guest: catalog ==" -ForegroundColor Cyan
$cats = Api GET "/api/categories"
Expect $cats @(200) "GET /api/categories"
$prods = Api GET "/api/products?limit=50"
Expect $prods @(200) "GET /api/products"
$items = @($prods.Data.items)
if ($items.Count -eq 0) { Write-Host "  No products in the catalog - check the seeds (Setup-Teashop.ps1)." -ForegroundColor Red; exit 1 }
$productId = $items[0].id
Expect (Api GET "/api/products/$productId") @(200) "GET /api/products/$productId"
Expect (Api POST "/api/cart/items" @{ product_id = $productId; quantity = 1 }) @(401) "cart without a token -> 401"
Expect (Api GET "/api/internal/orders/1") @(404) "internal hidden through the gateway"

Write-Host "== 2. Customer registration and login ==" -ForegroundColor Cyan
$email = "demo_$([DateTimeOffset]::UtcNow.ToUnixTimeSeconds())@example.com"
$reg = Api POST "/api/auth/register" @{ email = $email; password = "secret123"; full_name = "Demo Customer"; phone = "+79990001122" }
Expect $reg @(201) "POST /api/auth/register"
$login = Api POST "/api/auth/login" @{ email = $email; password = "secret123" }
Expect $login @(200) "POST /api/auth/login"
$customerToken = $login.Data.access_token
$customerId = $login.Data.user.id
Expect (Api GET "/api/auth/me" $null $customerToken) @(200) "GET /api/auth/me"

Write-Host "== 3. Cart ==" -ForegroundColor Cyan
Expect (Api POST "/api/cart/items" @{ product_id = $productId; quantity = 2 } $customerToken) @(201) "POST /api/cart/items"
$cartNow = Api GET "/api/cart" $null $customerToken
Expect $cartNow @(200) "GET /api/cart"
$cartItemId = $cartNow.Data.items[0].id
Expect (Api PATCH "/api/cart/items/$cartItemId" @{ quantity = 3 } $customerToken) @(200) "PATCH /api/cart/items/{id}"

Write-Host "== 4. Order ==" -ForegroundColor Cyan
$order = Api POST "/api/orders" @{ delivery_address = "12 Tea Street, Springfield"; comment = "Demo order" } $customerToken
Expect $order @(201) "POST /api/orders"
$orderId = $order.Data.id
$orderTotal = [double]$order.Data.total_price
Expect (Api GET "/api/orders/$orderId" $null $customerToken) @(200) "GET /api/orders/$orderId"
Expect (Api GET "/api/cart" $null $customerToken) @(200) "cart cleared after the order"

Write-Host "== 5. Payment and webhook ==" -ForegroundColor Cyan
$pay = Api POST "/api/payments" @{ order_id = $orderId; method = "card" } $customerToken
Expect $pay @(201) "POST /api/payments"
$txId = $pay.Data.transaction_id
$payload = "{0}|{1}|{2}|{3}" -f $txId, $orderId, ($orderTotal.ToString("0.00", [Globalization.CultureInfo]::InvariantCulture)), "paid"
$signature = HmacHex $JwtSecret $payload
$whBody = @{ transaction_id = $txId; order_id = $orderId; status = "paid"; amount = $orderTotal; signature = $signature }
Expect (Api POST "/api/payments/webhook" $whBody) @(200) "POST /api/payments/webhook (paid)"
Expect (Api POST "/api/payments/webhook" $whBody) @(200) "webhook repeated (idempotency)"
$whBad = @{ transaction_id = $txId; order_id = $orderId; status = "paid"; amount = $orderTotal; signature = "bad" }
Expect (Api POST "/api/payments/webhook" $whBad) @(401) "webhook with a bad signature -> 401"
$orderAfter = Api GET "/api/orders/$orderId" $null $customerToken
Expect $orderAfter @(200) "GET /api/orders/$orderId after payment"
if ($orderAfter.Data.status -ne "paid") { $script:Failures++; Write-Host "  FAIL order status = $($orderAfter.Data.status), expected paid" -ForegroundColor Red }

Write-Host "== 6. Manager: categories, products, statuses ==" -ForegroundColor Cyan
$adminLogin = Api POST "/api/auth/login" @{ email = $AdminEmail; password = $AdminPassword }
Expect $adminLogin @(200) "administrator login"
$adminToken = $adminLogin.Data.access_token

# Promote the customer to manager
Expect (Api PATCH "/api/users/$customerId/role" @{ role = "manager" } $adminToken) @(200) "PATCH /api/users/{id}/role -> manager"
$mgrLogin = Api POST "/api/auth/login" @{ email = $email; password = "secret123" }
Expect $mgrLogin @(200) "manager login"
$managerToken = $mgrLogin.Data.access_token
$slug = "demo-tea-$([DateTimeOffset]::UtcNow.ToUnixTimeSeconds())"
$cat = Api POST "/api/categories" @{ name = "Demo category"; slug = $slug; description = "Category for the demo" } $managerToken
Expect $cat @(201) "POST /api/categories (manager)"
$categoryId = $cat.Data.id
$newProd = Api POST "/api/products" @{ category_id = $categoryId; name = "Demo tea"; slug = "demo-product-$slug"; description = "Tea for the demo"; price = 555.50; stock_qty = 10; weight_g = 100 } $managerToken
Expect $newProd @(201) "POST /api/products (manager)"
$newProdId = $newProd.Data.id
Expect (Api PATCH "/api/products/$newProdId/stock" @{ stock_qty = 25 } $managerToken) @(200) "PATCH /api/products/{id}/stock"
$st = Api PATCH "/api/orders/$orderId/status" @{ status = "processing" } $managerToken
Expect $st @(200) "PATCH /api/orders/{id}/status -> processing (manager)"
Expect (Api POST "/api/orders/$orderId/cancel" $null $customerToken) @(409) "cancelling an order in processing is forbidden"

Write-Host "== 7. Review and delivery stages ==" -ForegroundColor Cyan
$review = Api POST "/api/products/$newProdId/reviews" @{ rating = 5; comment = "Great demo tea" } $customerToken
Expect $review @(201) "POST /api/products/{id}/reviews"
Expect (Api GET "/api/products/$newProdId/reviews") @(200) "GET /api/products/{id}/reviews"
Expect (Api PATCH "/api/orders/$orderId/status" @{ status = "shipped" } $managerToken) @(200) "processing -> shipped"
Expect (Api PATCH "/api/orders/$orderId/status" @{ status = "delivered" } $managerToken) @(200) "shipped -> delivered"

Write-Host "== 8. Administrator ==" -ForegroundColor Cyan
Expect (Api GET "/api/users?limit=5" $null $adminToken) @(200) "GET /api/users (admin)"
Expect (Api GET "/api/users?limit=5" $null $customerToken) @(403) "GET /api/users (not admin) -> 403"
Expect (Api PATCH "/api/users/$customerId/role" @{ role = "customer" } $adminToken) @(200) "revert role to customer"
Expect (Api DELETE "/api/products/$newProdId" $null $adminToken) @(200) "DELETE /api/products/{id} (admin)"
Expect (Api DELETE "/api/categories/$categoryId" $null $adminToken) @(200) "DELETE /api/categories/{id} (admin)"

Write-Host ""
if ($script:Failures -eq 0) {
    Write-Host "DEMO SCENARIO PASSED SUCCESSFULLY." -ForegroundColor Green
    exit 0
} else {
    Write-Host ("DEMO SCENARIO: failures - " + $script:Failures) -ForegroundColor Red
    exit 1
}