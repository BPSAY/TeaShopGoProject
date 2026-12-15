'use strict';
var API = '/api';
var app = document.getElementById('app');
var SECRET = window.__TEASHOP_SECRET || 'super-secret-change-me';
var DELIVERY_METHODS = [
  { id: 'courier', label: 'Courier delivery', hint: '1-3 days' },
  { id: 'pickup',  label: 'Store pickup',    hint: 'today, free' },
  { id: 'express', label: 'Express delivery', hint: 'next day' }
];
var state = {
  token: localStorage.getItem('ts_token') || '',
  refresh: localStorage.getItem('ts_refresh') || '',
  user: safeJson(localStorage.getItem('ts_user')),
  categories: [],
  pendingPayment: null,
  deliveryMethod: localStorage.getItem('ts_delivery_method') || 'courier'
};
function safeJson(s) { try { return s ? JSON.parse(s) : null; } catch (e) { return null; } }
function saveState() {
  localStorage.setItem('ts_token', state.token || '');
  localStorage.setItem('ts_refresh', state.refresh || '');
  localStorage.setItem('ts_user', state.user ? JSON.stringify(state.user) : '');
  localStorage.setItem('ts_delivery_method', state.deliveryMethod || 'courier');
}
function clearAuth() { state.token = ""; state.refresh = ""; state.user = null; state.pendingPayment = null; saveState(); }
function isStaff() { return !!(state.user && (state.user.role === "manager" || state.user.role === "admin")); }
function isAdmin() { return !!(state.user && state.user.role === "admin"); }
var ESC_MAP = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };
function esc(s) { return String(s == null ? "" : s).replace(/[&<>"']/g, function (c) { return ESC_MAP[c]; }); }
function money(n) { try { return new Intl.NumberFormat("en-US", { style: "currency", currency: "USD", minimumFractionDigits: 2 }).format(Number(n) || 0); } catch (e) { return (Number(n) || 0).toFixed(2) + " USD"; } }
function dt(x) { try { return new Date(x).toLocaleString("en-US"); } catch (e) { return String(x || ""); } }
function el(id) { return document.getElementById(id); }
function toast(msg, type) { var t = document.createElement("div"); t.className = "toast " + (type || "info"); t.textContent = msg; el("toasts").appendChild(t); setTimeout(function () { t.remove(); }, 3600); }
function apiLog(method, path, status) {
  var list = el("api-log-list"); if (!list) return;
  var ok = status >= 200 && status < 400;
  var li = document.createElement("li");
  li.innerHTML = '<span class="method m-' + method.toLowerCase() + '">' + method + '</span> ' + esc(path) + ' <span class="' + (ok ? "st-ok" : "st-err") + '">' + status + "</span>";
  list.insertBefore(li, list.firstChild);
  while (list.children.length > 60) { list.removeChild(list.lastChild); }
}
async function tryRefresh() {
  if (!state.refresh) return false;
  try {
    var r = await fetch(API + "/auth/refresh", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ refresh_token: state.refresh }) });
    if (!r.ok) return false;
    var d = await r.json(); state.token = d.access_token; state.refresh = d.refresh_token; saveState(); return true;
  } catch (e) { return false; }
}
async function api(method, path, body, opts) {
  opts = opts || {};
  var headers = {};
  if (body !== undefined && body !== null) headers["Content-Type"] = "application/json";
  if (state.token && !opts.noauth) headers["Authorization"] = "Bearer " + state.token;
  var res;
  try { res = await fetch(API + path, { method: method, headers: headers, body: (body !== undefined && body !== null) ? JSON.stringify(body) : undefined }); }
  catch (e) { apiLog(method, path, 0); throw new Error("Backend is unreachable. Are the services running?"); }
  apiLog(method, path, res.status);
  var text = await res.text(); var data = null;
  try { data = text ? JSON.parse(text) : null; } catch (e) { data = text; }
  if (!res.ok) {
    if (res.status === 401 && state.refresh && !opts.noRetry) { var ok = await tryRefresh(); if (ok) return api(method, path, body, Object.assign({}, opts, { noRetry: true })); }
    // Token invalid/expired and it could not be refreshed: stop retrying, drop the
    // stale session and send the user to sign in again instead of failing with a
    // confusing error (this keeps the checkout flow reliable).
    if (res.status === 401 && !opts.noauth) { clearAuth(); toast("Your session has expired. Please sign in again.", "err"); location.hash = "#/login"; throw new Error("Your session has expired. Please sign in again."); }
    var msg = (data && data.error && data.error.message) ? data.error.message : ("HTTP " + res.status);
    throw new Error(msg);
  }
  return data;
}
async function hmacHex(secret, text) {
  var enc = new TextEncoder();
  var key = await crypto.subtle.importKey("raw", enc.encode(secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  var sig = await crypto.subtle.sign("HMAC", key, enc.encode(text));
  var bytes = new Uint8Array(sig), out = "";
  for (var i = 0; i < bytes.length; i++) out += bytes[i].toString(16).padStart(2, "0");
  return out;
}
function parseHash() {
  var h = location.hash || "#/catalog";
  var rest = h.replace(/^#\//, "");
  var qi = rest.indexOf("?");
  var path = qi >= 0 ? rest.slice(0, qi) : rest;
  var params = {};
  if (qi >= 0) rest.slice(qi + 1).split("&").forEach(function (kv) { if (!kv) return; var p = kv.split("="); params[decodeURIComponent(p[0])] = decodeURIComponent(p[1] || ""); });
  return { path: path.split("/"), params: params };
}
function statusPill(st) { return '<span class="pill ' + st + '">' + esc(st) + "</span>"; }
function deliveryLabel(method) { var m = DELIVERY_METHODS.filter(function (d) { return d.id === method; })[0]; return m ? m.label : "Courier delivery"; }
function navHtml() {
  var cur = location.hash || "#/catalog";
  var items = [["#/catalog", "Catalog"], ["#/cart", "Cart"], ["#/orders", "Orders"], ["#/admin", "Management"]];
  return items.map(function (x) { var active = cur.indexOf(x[0]) === 0 ? "active" : ""; return '<a href="' + x[0] + '" class="' + active + '">' + x[1] + "</a>"; }).join("");
}
function userHtml() {
  if (!state.user) return '<a href="#/login" class="btn small ghost light">Sign in</a> <a href="#/register" class="btn small">Sign up</a>';
  return '<span class="who">' + esc(state.user.full_name || state.user.email) + '</span> <span class="badge-role">' + esc(state.user.role) + '</span> <button class="btn small ghost light" data-act="logout">Sign out</button>';
}
function chrome() { el("nav").innerHTML = navHtml(); el("userbox").innerHTML = userHtml(); }
window.addEventListener("hashchange", render);
window.addEventListener("load", render);
async function render() {
  chrome();
  var r = parseHash(); var p = r.path;
  try {
    if (p[0] === "product" && p[1]) await viewProduct(Number(p[1]));
    else if (p[0] === "cart") await viewCart();
    else if (p[0] === "orders") await viewOrders();
    else if (p[0] === "order" && p[1]) await viewOrder(Number(p[1]));
    else if (p[0] === "login") viewLogin();
    else if (p[0] === "register") viewRegister();
    else if (p[0] === "admin") await viewAdmin();
    else await viewCatalog(r.params);
  } catch (e) { app.innerHTML = '<div class="card empty">Error: ' + esc(e.message) + "</div>"; toast(e.message, "err"); }
}
async function loadCategories() { if (state.categories.length) return; try { var c = await api("GET", "/categories", null, { noauth: true }); state.categories = c.items || []; } catch (e) {} }
async function viewCatalog(params) {
  await loadCategories();
  var chips = '<a class="chip ' + (!params.category_id ? "active" : "") + '" href="#/catalog">All</a>' + state.categories.map(function (c) { var act = String(params.category_id) === String(c.id) ? "active" : ""; return '<a class="chip ' + act + '" href="#/catalog?category_id=' + c.id + '">' + esc(c.name) + "</a>"; }).join("");
  app.innerHTML = "<h1>Tea catalog</h1>" +
    '<p class="subtitle">Live catalog served by catalog-service through the API Gateway.</p>' +
    '<div class="toolbar"><form data-form="search" style="display:flex;gap:8px;flex:1"><input name="search" placeholder="Search by name..." value="' + esc(params.search || "") + '" style="max-width:320px"><button class="btn" type="submit">Search</button></form>' +
    (isStaff() ? '<span class="hint">Signed in as ' + esc(state.user.role) + " &mdash; inactive products are visible</span>" : "") + "</div>" +
    '<div class="chips" style="margin-bottom:18px">' + chips + '</div><div id="prods" class="grid"><div class="empty">Loading...</div></div>';
  var url = "/products?limit=60";
  if (params.category_id) url += "&category_id=" + params.category_id;
  if (params.search) url += "&search=" + encodeURIComponent(params.search);
  if (isStaff()) url += "&all=true";
  var data; try { data = await api("GET", url, null, { noauth: !state.token }); } catch (e) { el("prods").innerHTML = '<div class="empty">Could not load products: ' + esc(e.message) + "</div>"; return; }
  var items = data.items || [];
  if (!items.length) { el("prods").innerHTML = '<div class="empty">No products found</div>'; return; }
  el("prods").innerHTML = items.map(function (p) {
    var stockCls = p.stock_qty <= 0 ? "out" : (p.stock_qty < 10 ? "low" : "");
    var stockTxt = p.stock_qty <= 0 ? "out of stock" : ("in stock: " + p.stock_qty);
    return '<div class="card product ' + (p.is_active ? "" : "inactive") + '"><div class="thumb">&#127861;</div><div class="name">' + esc(p.name) + '</div><div class="desc">' + esc(p.description) + '</div><div class="row"><span class="price">' + money(p.price) + '</span><span class="stock ' + stockCls + '">' + stockTxt + '</span></div><div class="btn-row"><a class="btn small ghost" href="#/product/' + p.id + '">Details</a><button class="btn small" data-act="add" data-id="' + p.id + '" ' + (p.stock_qty <= 0 || !p.is_active ? "disabled" : "") + ">Add to cart</button></div></div>";
  }).join("");
}
async function viewProduct(id) {
  var p; try { p = await api("GET", "/products/" + id, null, { noauth: !state.token }); } catch (e) { app.innerHTML = '<div class="card empty">Product not found</div>'; return; }
  var rev = null; try { rev = await api("GET", "/products/" + id + "/reviews", null, { noauth: true }); } catch (e) {}
  var reviews = (rev && rev.items) || []; var avg = rev ? Number(rev.average_rating || 0).toFixed(1) : "-";
  app.innerHTML = '<a href="#/catalog" class="muted">&larr; Back to catalog</a><div class="grid-2" style="margin-top:14px"><div class="card"><div class="thumb big">&#127861;</div></div><div class="card"><h1 style="margin-top:0">' + esc(p.name) + '</h1><p class="muted">' + esc(p.description) + '</p><div class="kv"><span>Weight</span><b>' + p.weight_g + ' g</b></div><div class="kv"><span>Stock</span><b>' + p.stock_qty + ' units</b></div><div class="kv"><span>Rating</span><b>&#9733; ' + avg + " (" + reviews.length + ')</b></div><div class="total-row">' + money(p.price) + '</div><div class="btn-row" style="margin-top:12px"><button class="btn" data-act="add" data-id="' + p.id + '" ' + (p.stock_qty <= 0 ? "disabled" : "") + ">Add to cart</button></div></div></div><h2>Reviews</h2>" +
    (reviews.length ? reviews.map(function (r) { return '<div class="card" style="margin-bottom:10px"><b>&#9733; ' + r.rating + '/5</b> <span class="muted">' + dt(r.created_at) + '</span><div>' + esc(r.comment) + "</div></div>"; }).join("") : '<div class="empty">No reviews yet</div>');
}
function deliveryOptions() {
  return DELIVERY_METHODS.map(function (d) { var active = state.deliveryMethod === d.id ? "active" : ""; return '<button type="button" class="chip ' + active + '" data-act="delivery" data-method="' + d.id + '">' + esc(d.label) + ' <span class="muted">(' + esc(d.hint) + ")</span></button>"; }).join("");
}
function deliveryAddressBlock() {
  var isPickup = state.deliveryMethod === "pickup";
  return '<div class="card delivery-card"><h2 style="margin-top:0">Delivery</h2><div class="chips" style="margin-bottom:12px">' + deliveryOptions() + "</div>" +
    (isPickup ? '<div class="hint">Pickup from the TeaShop store. The address field is optional.</div>' : '<label>Delivery address</label><input name="address" placeholder="12 Tea Street, Springfield" required>') +
    '<label>Comment (optional)</label><input name="comment" placeholder="e.g. leave at the door"><div class="btn-row" style="margin-top:14px"><button class="btn" type="submit" data-act="checkout">Place order</button></div>' +
    '<p class="muted" style="font-size:12px;margin:10px 0 0">Delivery method: <b>' + esc(deliveryLabel(state.deliveryMethod)) + "</b></p></div>";
}
async function viewCart() {
  if (!state.user) { app.innerHTML = loginPrompt(); return; }
  var c; try { c = await api("GET", "/cart"); } catch (e) { app.innerHTML = '<div class="card empty">' + esc(e.message) + "</div>"; return; }
  var items = c.items || []; var body;
  if (!items.length) { body = '<div class="card empty">Your cart is empty. <a href="#/catalog">Go to the catalog</a></div>'; }
  else {
    body = "<table><tr><th>Product</th><th>Price</th><th>Qty</th><th>Total</th><th></th></tr>" +
      items.map(function (it) {
        return "<tr><td>" + esc(it.product_name || ("product #" + it.product_id)) + "</td><td>" + money(it.price) + '</td><td><button class="btn small ghost" data-act="qdec" data-id="' + it.id + '" data-qty="' + it.quantity + '">&minus;</button> ' + it.quantity + ' <button class="btn small ghost" data-act="qinc" data-id="' + it.id + '" data-qty="' + it.quantity + '">+</button></td><td>' + money(it.line_total) + '</td><td class="right"><button class="btn small danger" data-act="del" data-id="' + it.id + '">Remove</button></td></tr>';
      }).join("") + '</table><div class="total-row">Total: ' + money(c.total) + '</div><div class="btn-row" style="justify-content:flex-end;margin-top:8px"><button class="btn ghost" data-act="clear">Clear cart</button></div><form data-form="order">' + deliveryAddressBlock() + "</form>";
  }
  app.innerHTML = '<h1>Cart</h1><p class="subtitle">Cart items live in cart-service (cart_db).</p>' + body;
}
async function viewOrders() {
  if (!state.user) { app.innerHTML = loginPrompt(); return; }
  var d; try { d = await api("GET", "/orders?limit=50"); } catch (e) { app.innerHTML = '<div class="card empty">' + esc(e.message) + "</div>"; return; }
  var items = d.items || [];
  var body = items.length ?
    "<table><tr><th>#</th><th>Status</th><th>Delivery</th><th>Total</th><th>Created</th><th>Address</th><th></th></tr>" +
      items.map(function (o) {
        return "<tr><td>#" + o.id + "</td><td>" + statusPill(o.status) + "</td><td>" + esc(deliveryLabel(o.delivery_method)) + "</td><td>" + money(o.total_price) + "</td><td>" + dt(o.created_at) + "</td><td>" + esc(o.delivery_address) + '</td><td class="right"><a class="btn small ghost" href="#/order/' + o.id + '">Open</a></td></tr>';
      }).join("") + "</table>"
    : '<div class="card empty">No orders yet</div>';
  app.innerHTML = '<h1>Orders</h1><p class="subtitle">' + (isStaff() ? "All orders are listed (manager / admin)." : "Your orders.") + "</p>" + body;
}
async function viewOrder(id) {
  if (!state.user) { app.innerHTML = loginPrompt(); return; }
  var o; try { o = await api("GET", "/orders/" + id); } catch (e) { app.innerHTML = '<div class="card empty">' + esc(e.message) + "</div>"; return; }
  var rows = (o.items || []).map(function (it) {
    return "<tr><td>product #" + it.product_id + "</td><td>" + it.quantity + " &times; " + money(it.unit_price) + "</td><td>" + money(it.line_total) + '</td><td class="right">' + ((o.status === "delivered" && state.user) ? '<button class="btn small ghost" data-act="review" data-pid="' + it.product_id + '">Write review</button>' : "") + "</td></tr>";
  }).join("");
  var actions = "";
  if (o.status === "new") {
    actions += '<div class="card" style="margin-top:16px"><h2 style="margin-top:0">Payment</h2><div class="toolbar"><select id="pmethod"><option value="card">Card</option><option value="sbp">Bank transfer</option><option value="cash_on_delivery">Cash on delivery</option></select><button class="btn" data-act="pay" data-id="' + o.id + '">Create payment</button></div>' + payBlock() + "</div>";
    actions += '<div class="btn-row" style="margin-top:12px"><button class="btn danger" data-act="cancel" data-id="' + o.id + '">Cancel order</button></div>';
  }
  if (isStaff()) {
    var trans = { new: ["paid", "cancelled"], paid: ["processing", "cancelled"], processing: ["shipped"], shipped: ["delivered"] }[o.status] || [];
    if (trans.length) actions += '<div class="card" style="margin-top:16px"><h2 style="margin-top:0">Change status (manager / admin)</h2><div class="btn-row">' + trans.map(function (s) { return '<button class="btn small ghost" data-act="status" data-id="' + o.id + '" data-status="' + s + '">&rarr; ' + s + "</button>"; }).join("") + "</div></div>";
  }
  app.innerHTML = '<a href="#/orders" class="muted">&larr; Back to orders</a><div class="card" style="margin-top:14px"><div class="section-title"><h1 style="margin:0">Order #' + o.id + "</h1>" + statusPill(o.status) + "</div>" +
    '<div class="kv"><span>Total</span><b>' + money(o.total_price) + '</b></div><div class="kv"><span>Delivery method</span><b>' + esc(deliveryLabel(o.delivery_method)) + '</b></div><div class="kv"><span>Delivery address</span><b>' + esc(o.delivery_address) + '</b></div><div class="kv"><span>Comment</span><b>' + esc(o.comment || "-") + '</b></div><div class="kv"><span>Created</span><b>' + dt(o.created_at) + '</b></div><h2>Items</h2><table><tr><th>Product</th><th>Qty &times; price</th><th>Total</th><th></th></tr>' + rows + "</table></div>" + actions;
}
function payBlock() {
  if (!state.pendingPayment) return "";
  var pp = state.pendingPayment;
  return '<div class="hint" style="margin-top:12px">Payment created: <b>' + esc(pp.tx) + "</b>, amount " + money(pp.amount) + '.</div><div class="btn-row" style="margin-top:8px"><button class="btn accent" data-act="confirmpay" data-tx="' + esc(pp.tx) + '" data-oid="' + pp.oid + '" data-amt="' + pp.amount + '">Confirm payment (webhook)</button></div>';
}
function loginPrompt() { return '<div class="card empty">Please <a href="#/login">sign in</a> or <a href="#/register">create an account</a> first.</div>'; }
function viewLogin() {
  app.innerHTML = '<div class="card form-card" style="margin:0 auto"><h1 style="margin-top:0">Sign in</h1><form data-form="login"><label>Email</label><input name="email" type="email" required value="admin@teashop.local"><label>Password</label><input name="password" type="password" required value="admin123"><div class="btn-row" style="margin-top:16px"><button class="btn" type="submit">Sign in</button></div></form><p class="muted" style="margin-bottom:4px">Demo accounts (admin123 / secret123):</p><div class="demo-users"><button class="btn small ghost" data-act="quicklogin" data-email="admin@teashop.local" data-pass="admin123">Administrator</button><button class="btn small ghost" data-act="quicklogin" data-email="customer@example.com" data-pass="secret123">Customer</button></div><p class="muted" style="margin-top:12px;font-size:12px">No customer account? <a href="#/register">Sign up</a> &mdash; the demo button creates one automatically.</p></div>';
}
function viewRegister() {
  app.innerHTML = '<div class="card form-card" style="margin:0 auto"><h1 style="margin-top:0">Create an account</h1><form data-form="register"><label>Full name</label><input name="full_name" required placeholder="John Doe"><label>Email</label><input name="email" type="email" required placeholder="you@example.com"><label>Phone (optional)</label><input name="phone" placeholder="+1 555 0100"><label>Password (min 6 chars)</label><input name="password" type="password" required value="secret123"><div class="btn-row" style="margin-top:16px"><button class="btn" type="submit">Create account</button></div></form></div>';
}
async function doLogin(email, password) {
  var d = await api("POST", "/auth/login", { email: email, password: password }, { noauth: true });
  state.token = d.access_token; state.refresh = d.refresh_token; state.user = d.user; saveState();
  toast("Welcome, " + state.user.full_name, "ok"); location.hash = "#/catalog"; render();
}
async function viewAdmin() {
  if (!isStaff()) { app.innerHTML = '<div class="card empty">Only managers and administrators have access. <a href="#/login">Sign in as admin</a>.</div>'; return; }
  await loadCategories();
  var users = []; if (isAdmin()) { try { var u = await api("GET", "/users?limit=100"); users = u.items || []; } catch (e) {} }
  var prods = []; try { var p = await api("GET", "/products?limit=100&all=true", null, { noauth: !state.token }); prods = p.items || []; } catch (e) {}
  var usersHtml = isAdmin() ?
    '<h2>Users</h2><table><tr><th>ID</th><th>Email</th><th>Name</th><th>Role</th><th></th></tr>' +
      users.map(function (x) { return "<tr><td>" + x.id + "</td><td>" + esc(x.email) + "</td><td>" + esc(x.full_name) + '</td><td><select data-role-for="' + x.id + '" onchange="changeRole(' + x.id + ',this.value)">' + ["customer", "manager", "admin"].map(function (r) { return '<option value="' + r + '" ' + (x.role === r ? "selected" : "") + ">" + r + "</option>"; }).join("") + '</select></td><td class="right"><button class="btn small danger" data-act="udel" data-id="' + x.id + '">Delete</button></td></tr>'; }).join("") + "</table>"
    : '<p class="muted">The user list is available to administrators only.</p>';
  var catOptions = state.categories.map(function (c) { return '<option value="' + c.id + '">' + esc(c.name) + "</option>"; }).join("");
  var prodsHtml = "<table><tr><th>ID</th><th>Name</th><th>Price</th><th>Stock</th><th>Active</th><th></th></tr>" + prods.map(function (p) { return "<tr><td>" + p.id + "</td><td>" + esc(p.name) + "</td><td>" + money(p.price) + "</td><td>" + p.stock_qty + "</td><td>" + (p.is_active ? "yes" : "no") + '</td><td class="right"><button class="btn small ghost" data-act="pstock" data-id="' + p.id + '" data-qty="' + p.stock_qty + '">Stock</button> <button class="btn small danger" data-act="pdel" data-id="' + p.id + '">Delete</button></td></tr>'; }).join("") + "</table>";
  app.innerHTML = "<h1>Management</h1><p class=\"subtitle\">Role: " + esc(state.user.role) + "</p>" + usersHtml +
    '<h2>Categories</h2><div class="toolbar"><form data-form="cnew" style="display:flex;gap:8px;flex-wrap:wrap;align-items:end"><div><label>Name</label><input name="name" required placeholder="Pu-erh"></div><div><label>Slug</label><input name="slug" required placeholder="pu-erh"></div><button class="btn small" type="submit">+ Category</button></form></div><div class="chips" style="margin-bottom:12px">' + state.categories.map(function (c) { return '<span class="chip">' + esc(c.name) + "</span>"; }).join("") + '</div><h2>Products</h2>' + prodsHtml +
    '<h2>Add product</h2><form data-form="pnew" class="card"><div class="grid-2"><div><label>Name</label><input name="name" required><label>Slug</label><input name="slug" required></div><div><label>Price</label><input name="price" type="number" step="0.01" required value="500"><label>Category</label><select name="category_id">' + catOptions + '</select></div></div><div class="grid-2"><div><label>Stock</label><input name="stock_qty" type="number" value="10"></div><div><label>Weight, g</label><input name="weight_g" type="number" value="100"></div></div><label>Description</label><textarea name="description" rows="2"></textarea><div class="btn-row" style="margin-top:12px"><button class="btn" type="submit">Create product</button></div></form>';
}
async function changeRole(id, role) { try { await api("PATCH", "/users/" + id + "/role", { role: role }); toast("Role updated", "ok"); } catch (e) { toast(e.message, "err"); } }
document.addEventListener("submit", async function (e) {
  var f = e.target.closest("[data-form]"); if (!f) return; e.preventDefault();
  var fd = new FormData(f); var kind = f.getAttribute("data-form");
  try {
    if (kind === "search") { var s = fd.get("search") || ""; location.hash = "#/catalog" + (s ? ("?search=" + encodeURIComponent(s)) : ""); }
    else if (kind === "login") { await doLogin(fd.get("email"), fd.get("password")); }
    else if (kind === "register") { var d = await api("POST", "/auth/register", { full_name: fd.get("full_name"), email: fd.get("email"), phone: fd.get("phone"), password: fd.get("password") }, { noauth: true }); state.token = d.access_token; state.refresh = d.refresh_token; state.user = d.user; saveState(); toast("Account created", "ok"); location.hash = "#/catalog"; render(); }
    else if (kind === "order") {
      var method = state.deliveryMethod || "courier";
      var address = (fd.get("address") || "").trim();
      if (method !== "pickup" && !address) {
        toast("Please enter a delivery address to place a " + deliveryLabel(method).toLowerCase() + " order.", "err");
        var af = f.querySelector('input[name="address"]'); if (af) af.focus();
        return;
      }
      var btn = f.querySelector('[data-act="checkout"]');
      if (btn) { btn.disabled = true; btn.textContent = "Placing order..."; }
      try {
        var o = await api("POST", "/orders", { delivery_address: method === "pickup" ? (address || "TeaShop store pickup") : address, delivery_method: method, comment: fd.get("comment") || "" });
        state.pendingPayment = null;
        toast("Order #" + o.id + " placed (" + deliveryLabel(o.delivery_method) + ", total " + money(o.total_price) + ").", "ok");
        location.hash = "#/order/" + o.id; render();
      } finally {
        if (btn) { btn.disabled = false; btn.textContent = "Place order"; }
      }
    }
    else if (kind === "cnew") { var c = await api("POST", "/categories", { name: fd.get("name"), slug: fd.get("slug"), description: "" }); toast("Category created", "ok"); state.categories.push(c); render(); }
    else if (kind === "pnew") { await api("POST", "/products", { category_id: Number(fd.get("category_id")), name: fd.get("name"), slug: fd.get("slug"), description: fd.get("description") || "", price: Number(fd.get("price")), stock_qty: Number(fd.get("stock_qty")), weight_g: Number(fd.get("weight_g")), image_url: "", is_active: true }); toast("Product created", "ok"); render(); }
  } catch (err) { toast(err.message, "err"); }
});
document.addEventListener("click", async function (e) {
  var b = e.target.closest("[data-act]"); if (!b) return;
  var act = b.getAttribute("data-act"); var id = b.getAttribute("data-id");
  try {
    if (act === "logout") { clearAuth(); toast("Signed out"); location.hash = "#/catalog"; render(); }
    else if (act === "delivery") { state.deliveryMethod = b.getAttribute("data-method"); saveState(); render(); }
    else if (act === "add") { if (!state.user) { toast("Please sign in first", "err"); location.hash = "#/login"; render(); return; } await api("POST", "/cart/items", { product_id: Number(id), quantity: 1 }); toast("Added to cart", "ok"); }
    else if (act === "qinc") { await api("PATCH", "/cart/items/" + id, { quantity: Number(b.getAttribute("data-qty")) + 1 }); render(); }
    else if (act === "qdec") { var q = Number(b.getAttribute("data-qty")) - 1; if (q <= 0) await api("DELETE", "/cart/items/" + id); else await api("PATCH", "/cart/items/" + id, { quantity: q }); render(); }
    else if (act === "del") { await api("DELETE", "/cart/items/" + id); toast("Removed", "ok"); render(); }
    else if (act === "clear") { await api("DELETE", "/cart"); toast("Cart cleared", "ok"); render(); }
    else if (act === "pay") { var method = el("pmethod") ? el("pmethod").value : "card"; var p = await api("POST", "/payments", { order_id: Number(id), method: method }); state.pendingPayment = { tx: p.transaction_id, oid: p.order_id, amount: p.amount }; toast("Payment created", "ok"); render(); }
    else if (act === "confirmpay") { var tx = b.getAttribute("data-tx"), oid = b.getAttribute("data-oid"), amt = Number(b.getAttribute("data-amt")); var payload = tx + "|" + oid + "|" + amt.toFixed(2) + "|paid"; var sig = await hmacHex(SECRET, payload); await api("POST", "/payments/webhook", { transaction_id: tx, order_id: oid, status: "paid", amount: amt, signature: sig }, { noauth: true }); state.pendingPayment = null; toast("Payment confirmed - order is paid", "ok"); render(); }
    else if (act === "cancel") { await api("POST", "/orders/" + id + "/cancel"); toast("Order cancelled", "ok"); render(); }
    else if (act === "status") { await api("PATCH", "/orders/" + id + "/status", { status: b.getAttribute("data-status") }); toast("Status updated", "ok"); render(); }
    else if (act === "review") { var rating = prompt("Rating 1-5:", "5"); if (!rating) return; var comment = prompt("Comment:", "Great tea!") || ""; await api("POST", "/products/" + b.getAttribute("data-pid") + "/reviews", { rating: Number(rating), comment: comment }); toast("Thanks for your review!", "ok"); }
    else if (act === "udel") { if (!confirm("Delete user #" + id + "?")) return; await api("DELETE", "/users/" + id); toast("User deleted", "ok"); render(); }
    else if (act === "pdel") { if (!confirm("Delete product #" + id + "?")) return; await api("DELETE", "/products/" + id); toast("Product deleted", "ok"); render(); }
    else if (act === "pstock") { var nv = prompt("New stock amount:", b.getAttribute("data-qty")); if (nv === null) return; await api("PATCH", "/products/" + id + "/stock", { stock_qty: Number(nv) }); toast("Stock updated", "ok"); render(); }
    else if (act === "quicklogin") { var email = b.getAttribute("data-email"), pass = b.getAttribute("data-pass"); try { await doLogin(email, pass); } catch (err) { if (email !== "admin@teashop.local") { var reg = await api("POST", "/auth/register", { full_name: "Demo Customer", email: email, phone: "", password: pass }, { noauth: true }); state.token = reg.access_token; state.refresh = reg.refresh_token; state.user = reg.user; saveState(); toast("Demo customer created", "ok"); location.hash = "#/catalog"; render(); } else { throw err; } } }
  } catch (err) { toast(err.message, "err"); }
});
(function(){ var t = document.getElementById("api-log-toggle"); if (t) t.addEventListener("click", function () { el("api-log").classList.toggle("collapsed"); }); var br = document.getElementById("brand"); if (br) br.addEventListener("click", function () { location.hash = "#/catalog"; }); })();
window.changeRole = changeRole;