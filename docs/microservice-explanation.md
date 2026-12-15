# TeaShop — cart-service explained line by line

This document explains one microservice of the TeaShop project — **cart-service** — in enough
detail to present it to an instructor. It walks through every source file of the service,
line by line (or small logical block by block), and explains the Go syntax, the data types, the
function/control flow, the error handling, and how the service interacts with the other services
and with its database.

> The listings below are the **actual final source code** of the service (copied from the repository).
> If the code changes, re-read the files and update this document so they stay in sync.

---

## 0. What this service is and where it sits

TeaShop is an online tea store built as a set of small Go programs ("microservices") behind a
single entry point (an **API Gateway**). Each microservice owns its **own** database — this is the
"database-per-service" pattern. **cart-service** is responsible for exactly one thing: the shopping
cart of a signed-in customer.

- **Port:** 8083
- **Database:** `cart_db` (Microsoft SQL Server), one table `dbo.cart_items`
- **Framework:** `net/http` + `github.com/go-chi/chi/v5` (a small HTTP router)
- **Auth:** it verifies a **JWT** (JSON Web Token, HS256) that was issued by `user-service`
- **Neighbours:** it calls `catalog-service` to validate and price products; `order-service` calls
  cart-service (through internal endpoints) to read and clear a customer's cart when an order is placed.

Files of the service (relative to `services/cart-service/`):

```text
main.go                              // wires the pieces together and starts the HTTP server
internal/config/config.go            // reads env/.env, builds the DB connection string
internal/database/database.go        // opens the SQL Server connection (with retries)
internal/model/model.go              // the data structures (structs) used by the service
internal/repository/repository.go    // all SQL queries (the "repository" layer)
internal/handler/handler.go          // HTTP handlers, JWT middleware, calls to catalog-service
migrations/001_init.sql              // creates cart_db + the cart_items table
```

---

## 1. The request lifecycle (how a request flows)

Example: the browser asks to add a tea to the cart.

```text
Browser  --POST /api/cart/items + Bearer <JWT>-->  API Gateway (8080)
   Gateway: checks the JWT signature; if valid, forwards the request unchanged
        --POST /api/cart/items + Bearer <JWT>-->  cart-service (8083)
   cart-service:
     1. chi router matches the route to handler.AddItem
     2. AuthMiddleware runs first: re-verifies the JWT, puts the user id/role into the request context
     3. AddItem reads the JSON body {product_id, quantity}
     4. AddItem calls catalog-service GET /api/products/{id} to confirm the product exists and is active
     5. AddItem writes the row into cart_db (MERGE = insert or increase quantity)
     6. AddItem returns 201 Created with the new cart item as JSON
```

The key point: **authentication happens twice** — once at the gateway (a first gate) and again inside
cart-service (the authoritative check). Both must use the **same** JWT secret; otherwise a token that
the gateway accepts will be rejected by the service, or vice versa. (This is exactly the class of bug
that is discussed near the end of this document.)

---

## 2. Beginner-friendly glossary

- **Microservice** — a small program with one responsibility, talking to others over the network.
- **API Gateway** — a single front door that receives all requests and forwards each one to the right service.
- **Endpoint** — a URL + HTTP method that a service exposes (for example `POST /api/cart/items`).
- **Handler** — a Go function with signature `func(w http.ResponseWriter, r *http.Request)` that handles one endpoint.
- **Router** — code that maps an incoming URL/method to a handler (here: chi).
- **Middleware** — a function wrapped around a handler that can run before/after it (here: the JWT check).
- **Context (`context.Context`)** — an object carried through a request that can hold values and cancellation; here it carries the decoded user claims.
- **JWT (JSON Web Token)** — a signed token. It contains claims (user id, role, expiry) and a signature. The signature is produced with a secret key using **HS256**. If the secret differs, verification fails.
- **Claims** — the data inside a JWT (here: `user_id`, `role`, `email`, `type` — access vs refresh — and standard fields like `exp`).
- **Repository layer** — the part of the code that contains SQL; handlers call it instead of writing SQL directly.
- **Struct** — a Go composite type grouping fields (like a row of a table, or a JSON object).
- **JSON struct tag** — the `` `json:"..."` `` annotation that tells Go how to map a field to a JSON key.
- **Pointer (`*T`)** — a value that points to another value; `*http.Request` is the incoming request.
- **Slice (`[]T`)** — a growable list; `[]CartItem` is a list of cart items.
- **`sql.DB`** — a pool of database connections managed by Go's `database/sql` package.
- **MERGE / UPSERT** — a single SQL statement that inserts a row, or updates it if it already exists.

---

## 3. File-by-file walkthrough

### 3.1 `main.go` — the entry point

```go
 1 | package main
 2 | 
 3 | import (
 4 | 	"log"
 5 | 	"net/http"
 6 | 
 7 | 	"github.com/go-chi/chi/v5"
 8 | 	"github.com/go-chi/chi/v5/middleware"
 9 | 
10 | 	"github.com/teashop/cart-service/internal/config"
11 | 	"github.com/teashop/cart-service/internal/database"
12 | 	"github.com/teashop/cart-service/internal/handler"
13 | 	"github.com/teashop/cart-service/internal/repository"
14 | )
15 | 
16 | func main() {
17 | 	cfg := config.Load()
18 | 	db, err := database.Connect(cfg.DatabaseURL())
19 | 	if err != nil {
20 | 		log.Fatalf("db connect: %v", err)
21 | 	}
22 | 	defer db.Close()
23 | 
24 | 	repo := repository.New(db)
25 | 	h := handler.New(repo, cfg.JWTSecret, cfg.CatalogServiceURL)
26 | 
27 | 	r := chi.NewRouter()
28 | 	r.Use(middleware.Logger)
29 | 	r.Use(middleware.Recoverer)
30 | 
31 | 	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
32 | 		w.Header().Set("Content-Type", "application/json")
33 | 		_, _ = w.Write([]byte(`{"status":"ok","service":"cart-service"}`))
34 | 	})
35 | 
36 | 	r.Route("/api", func(r chi.Router) {
37 | 		// Public part of the cart (for an authenticated user).
38 | 		r.Group(func(r chi.Router) {
39 | 			r.Use(h.AuthMiddleware)
40 | 			r.Route("/cart", func(r chi.Router) {
41 | 				r.Get("/", h.GetCart)
42 | 				r.Post("/items", h.AddItem)
43 | 				r.Patch("/items/{id}", h.UpdateItem)
44 | 				r.Delete("/items/{id}", h.DeleteItem)
45 | 				r.Delete("/", h.ClearCart)
46 | 			})
47 | 		})
48 | 
49 | 		// Internal endpoints for order-service (not published through the gateway).
50 | 		r.Get("/internal/cart/items", h.GetCartInternal)
51 | 		r.Delete("/internal/cart/clear", h.ClearCartInternal)
52 | 	})
53 | 
54 | 	addr := ":" + cfg.AppPort
55 | 	log.Printf("cart-service listening on %s", addr)
56 | 	if err := http.ListenAndServe(addr, r); err != nil {
57 | 		log.Fatal(err)
58 | 	}
59 | }
```

Line-by-line:

- **Line 1** `package main` — every runnable Go program lives in a package named `main`.
- **Lines 3–14** `import (...)` — pull in the standard library (`log`, `net/http`) and the project packages. Note that it imports **`internal/...`** packages: Go only lets code inside the same module import a package under `internal/`, which keeps these packages private to the service.
- **Line 16** `func main() {` — the function the Go runtime calls when the program starts.
- **Line 17** `cfg := config.Load()` — `:=` declares a new variable `cfg` and infers its type (`config.Config`). `Load()` reads the environment/.env and returns a filled-in configuration struct.
- **Line 18** `db, err := database.Connect(cfg.DatabaseURL())` — opens the SQL Server connection pool. `cfg.DatabaseURL()` builds the connection string from the config. It returns two values: the pool `db` and an `error` named `err`.
- **Lines 19–22** `if err != nil { log.Fatalf(...) }` — Go has no exceptions; errors are values you must check. `log.Fatalf` prints the error and exits the process with a non-zero code. If the database cannot be reached, the service refuses to start (fail fast).
- **Line 23** `defer db.Close()` — `defer` schedules this call to run when `main` returns. It guarantees the connection pool is closed on shutdown.
- **Line 24** `repo := repository.New(db)` — creates the repository, injecting the database pool into it.
- **Line 25** `h := handler.New(repo, cfg.JWTSecret, cfg.CatalogServiceURL)` — creates the handler, injecting the repository, the **JWT secret** (so it can verify tokens) and the catalog-service URL (so it can call catalog-service). This constructor-injection style is what makes the code testable.
- **Line 27** `r := chi.NewRouter()` — creates the HTTP router.
- **Lines 28–29** `r.Use(middleware.Logger)` and `r.Use(middleware.Recoverer)` — `Use` registers middleware for every request: `Logger` logs each request to stdout, `Recoverer` catches a panic in a handler and turns it into a 500 response instead of crashing the process.
- **Lines 31–34** `r.Get("/health", ...)` — a tiny health-check endpoint that returns `{"status":"ok","service":"cart-service"}`. `_ =` discards the second return value of `Write`.
- **Line 36** `r.Route("/api", func(r chi.Router) { ... })` — groups all routes under the `/api` prefix.
- **Lines 38–47** — a `r.Group(...)` that applies `h.AuthMiddleware` to a set of routes. Inside it, `r.Route("/cart", ...)` defines GET `/api/cart/`, POST `/api/cart/items`, PATCH `/api/cart/items/{id}`, DELETE `/api/cart/items/{id}` and DELETE `/api/cart/`. Every one of these is protected by the JWT middleware, because a cart belongs to a specific user.
- **Lines 49–51** — **internal** endpoints (`/api/internal/cart/items`, `/api/internal/cart/clear`) used by `order-service`. They are intentionally **not** behind the JWT middleware (they are called inside the trusted service network) and are hidden from the public by the gateway, which returns 404 for any path containing `/internal`.
- **Lines 54–58** — builds the address `":" + cfg.AppPort` (for example `:8083`) and calls `http.ListenAndServe`. This call **blocks** while the server runs; if it returns an error, `log.Fatal` exits.

---

### 3.2 `internal/config/config.go` — configuration and the DB connection string

```go
  1 | package config
  2 | 
  3 | import (
  4 | 	"net/url"
  5 | 	"os"
  6 | 	"path/filepath"
  7 | 	"strings"
  8 | )
  9 | 
 10 | // Config is the configuration for cart-service.
 11 | //
 12 | // The SQL Server connection can be configured in two ways:
 13 | //  1. As a full connection string: <PREFIX>_DB_URL or the shared DB_URL
 14 | //     (for example: sqlserver://sa:pass@localhost\\SQLEXPRESS?database=cart_db&encrypt=disable&TrustServerCertificate=true).
 15 | //  2. With individual variables: DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME (+ DB_AUTH=windows to log in
 16 | //     with a Windows account, without a login/password).
 17 | //
 18 | // Service-prefixed variables (CART_DB_*) take precedence over the shared DB_* ones.
 19 | type Config struct {
 20 | 	AppPort           string
 21 | 	DBHost            string
 22 | 	DBPort            string
 23 | 	DBUser            string
 24 | 	DBPassword        string
 25 | 	DBName            string
 26 | 	DBAuth            string
 27 | 	JWTSecret         string
 28 | 	CatalogServiceURL string
 29 | }
 30 | 
 31 | // EnvPrefix is the environment-variable prefix for this service.
 32 | const EnvPrefix = "CART"
 33 | 
 34 | // DefaultJWTSecret is the fallback HMAC key used when JWT_SECRET is not set.
 35 | // It matches .env.example, docker-compose.yml and the setup scripts so that the
 36 | // gateway and every service always share one key even if .env cannot be found.
 37 | const DefaultJWTSecret = "super-secret-change-me"
 38 | 
 39 | func Load() Config {
 40 | 	loadDotEnv()
 41 | 	return Config{
 42 | 		AppPort:           getEnv("APP_PORT", "8083"),
 43 | 		DBHost:            serviceEnv("DB_HOST", "localhost"),
 44 | 		DBPort:            serviceEnv("DB_PORT", "1433"),
 45 | 		DBUser:            serviceEnv("DB_USER", "sa"),
 46 | 		DBPassword:        serviceEnv("DB_PASSWORD", "YourStrong!Passw0rd"),
 47 | 		DBName:            serviceEnv("DB_NAME", "cart_db"),
 48 | 		DBAuth:            strings.ToLower(serviceEnv("DB_AUTH", "sql")),
 49 | 		JWTSecret:         getEnv("JWT_SECRET", DefaultJWTSecret),
 50 | 		CatalogServiceURL: serviceEnv("CATALOG_SERVICE_URL", "http://localhost:8082"),
 51 | 	}
 52 | }
 53 | 
 54 | // DatabaseURL returns the connection string for github.com/microsoft/go-mssqldb.
 55 | func (c Config) DatabaseURL() string {
 56 | 	// 1) Full connection string (highest priority).
 57 | 	if v := serviceEnv("DB_URL", ""); v != "" {
 58 | 		return v
 59 | 	}
 60 | 
 61 | 	host, instance := splitInstance(c.DBHost)
 62 | 	if host == "" {
 63 | 		host = "localhost"
 64 | 	}
 65 | 	port := c.DBPort
 66 | 	hasPort := port != "" && port != "0"
 67 | 
 68 | 	// 2) Windows Authentication (SSPI) - no login or password needed.
 69 | 	//    With a port set we connect over TCP (server=host;port=...), otherwise by instance name.
 70 | 	if c.DBAuth == "windows" || c.DBAuth == "sspi" || c.DBAuth == "integrated" {
 71 | 		srv := host
 72 | 		if instance != "" && !hasPort {
 73 | 			srv = host + "\\" + instance
 74 | 		}
 75 | 		dsn := "server=" + srv
 76 | 		if hasPort {
 77 | 			dsn += ";port=" + port
 78 | 		}
 79 | 		dsn += ";database=" + c.DBName + ";integrated security=SSPI;encrypt=disable;TrustServerCertificate=true"
 80 | 		return dsn
 81 | 	}
 82 | 
 83 | 	// 3) SQL Server authentication (login/password).
 84 | 	u := &url.URL{Scheme: "sqlserver", User: url.UserPassword(c.DBUser, c.DBPassword)}
 85 | 	if hasPort {
 86 | 		u.Host = host + ":" + port
 87 | 	} else if instance != "" {
 88 | 		u.Host = host
 89 | 		u.Path = "/" + instance
 90 | 	} else {
 91 | 		u.Host = host
 92 | 	}
 93 | 	q := url.Values{}
 94 | 	q.Set("database", c.DBName)
 95 | 	q.Set("encrypt", "disable")
 96 | 	q.Set("TrustServerCertificate", "true")
 97 | 	u.RawQuery = q.Encode()
 98 | 	return u.String()
 99 | }
100 | 
101 | // splitInstance splits "host\instance" into host and instance.
102 | func splitInstance(h string) (string, string) {
103 | 	h = strings.TrimSpace(h)
104 | 	if i := strings.Index(h, "\\"); i >= 0 {
105 | 		return h[:i], h[i+1:]
106 | 	}
107 | 	return h, ""
108 | }
109 | 
110 | // serviceEnv reads <PREFIX>_<key>, then the shared <key>, then the fallback.
111 | func serviceEnv(key, fallback string) string {
112 | 	if v := os.Getenv(EnvPrefix + "_" + key); v != "" {
113 | 		return v
114 | 	}
115 | 	return getEnv(key, fallback)
116 | }
117 | 
118 | func getEnv(key, fallback string) string {
119 | 	if v := os.Getenv(key); v != "" {
120 | 		return v
121 | 	}
122 | 	return fallback
123 | }
124 | 
125 | // loadDotEnv loads .env from the working directory or any of its ancestors, and
126 | // also from the executable directory or any of its ancestors, without overriding
127 | // environment variables that are already set. Searching the executable directory
128 | // matters: if the gateway (or a service) is started from an unrelated working
129 | // directory it can still find the shared .env, so every process signs and
130 | // verifies JWTs with the same secret (a mismatch here is a common cause of
131 | // "invalid or expired token" errors on otherwise valid tokens).
132 | func loadDotEnv() {
133 | 	seen := make(map[string]bool)
134 | 	for _, dir := range dotEnvSearchDirs() {
135 | 		if dir == "" || seen[dir] {
136 | 			continue
137 | 		}
138 | 		seen[dir] = true
139 | 		p := filepath.Join(dir, ".env")
140 | 		if b, err := os.ReadFile(p); err == nil {
141 | 			parseDotEnv(string(b))
142 | 			return
143 | 		}
144 | 	}
145 | }
146 | 
147 | // dotEnvSearchDirs returns the working directory and the executable directory,
148 | // each followed by all of their ancestors (from the leaf upwards).
149 | func dotEnvSearchDirs() []string {
150 | 	var dirs []string
151 | 	appendChain := func(start string) {
152 | 		for d := start; ; {
153 | 			dirs = append(dirs, d)
154 | 			parent := filepath.Dir(d)
155 | 			if parent == d {
156 | 				break
157 | 			}
158 | 			d = parent
159 | 		}
160 | 	}
161 | 	if wd, err := os.Getwd(); err == nil {
162 | 		appendChain(wd)
163 | 	}
164 | 	if exe, err := os.Executable(); err == nil {
165 | 		appendChain(filepath.Dir(exe))
166 | 	}
167 | 	return dirs
168 | }
169 | 
170 | // parseDotEnv parses KEY=VALUE, supporting comments (#) and quotes around the value.
171 | func parseDotEnv(content string) {
172 | 	content = strings.TrimPrefix(content, "\ufeff") // strip a UTF-8 BOM if present
173 | 	for _, line := range strings.Split(content, "\n") {
174 | 		line = strings.TrimSpace(line)
175 | 		if line == "" || strings.HasPrefix(line, "#") {
176 | 			continue
177 | 		}
178 | 		line = strings.TrimPrefix(line, "export ")
179 | 		idx := strings.Index(line, "=")
180 | 		if idx <= 0 {
181 | 			continue
182 | 		}
183 | 		key := strings.TrimSpace(line[:idx])
184 | 		val := strings.TrimSpace(line[idx+1:])
185 | 		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
186 | 			val = val[1 : len(val)-1]
187 | 		} else if i := strings.Index(val, " #"); i >= 0 {
188 | 			val = strings.TrimSpace(val[:i])
189 | 		}
190 | 		if key == "" {
191 | 			continue
192 | 		}
193 | 		if os.Getenv(key) == "" {
194 | 			_ = os.Setenv(key, val)
195 | 		}
196 | 	}
197 | }
```

Line-by-line highlights:

- **Line 1** `package config` — a normal (non-`main`) package that can be imported by `main.go`.
- **Lines 3–8** imports: `net/url` (to build a URL-safe connection string), `os` (environment variables and files), `path/filepath` (path joining), `strings` (string helpers).
- **Lines 10–29** the `Config` struct — one field per setting: ports, DB host/port/user/password/name/auth mode, the JWT secret, and the catalog-service URL. Each field is a `string`.
- **Line 32** `const EnvPrefix = "CART"` — this service reads variables prefixed with `CART_` first (for example `CART_DB_HOST`) before the shared `DB_*` ones.
- **Lines 34–47** `Load()` — first calls `loadDotEnv()` (loads a `.env` file if present), then returns a `Config` built from `getEnv("APP_PORT", "8083")` etc. `serviceEnv(...)` is used for DB settings so the service-specific prefix wins.
- **Line 44** `JWTSecret: getEnv("JWT_SECRET", DefaultJWTSecret)` — the JWT secret, falling back to the project-wide default constant (see `DefaultJWTSecret`). This is the value that **must** match the gateway and every other service.
- **`DefaultJWTSecret` constant** — the shared fallback key (`super-secret-change-me`). It matches `.env.example`, `docker-compose.yml` and the setup scripts, so even if `.env` cannot be found, all processes still share one key.
- **Lines 50–94** `DatabaseURL()` — builds the connection string. It has three modes: (1) a full `CART_DB_URL`/`DB_URL` string if provided (highest priority); (2) **Windows Authentication** (SSPI) when `DB_AUTH=windows`, where no user/password is needed; (3) SQL login/password, where it builds a `sqlserver://user:pass@host:port?database=...` URL using `url.URL` and `url.Values`.
- **Lines 97–103** `splitInstance` — splits `host\instance` (a named SQL Server instance) into host and instance name.
- **Lines 106–111** `serviceEnv` — reads `CART_<key>`, then the shared `<key>`, then the fallback.
- **Lines 114–119** `getEnv` — reads an environment variable, else returns the fallback.
- **Lines 122–138** `loadDotEnv` — loads `.env` from the working directory or the executable directory and their parents, without overriding variables already set. It searches **both** the working directory and the executable directory so the shared `.env` (and therefore the shared JWT secret) is found no matter how the process was started.
- **Lines 141–167** `parseDotEnv` — a tiny `.env` parser: it skips blank lines and `#` comments, strips an optional UTF-8 BOM, strips `export `, splits on the first `=`, removes surrounding quotes, and sets the variable only if it is not already set.

---

### 3.3 `internal/database/database.go` — opening the database with retries

```go
 1 | package database
 2 | 
 3 | import (
 4 | 	"database/sql"
 5 | 	"fmt"
 6 | 	"time"
 7 | 
 8 | 	_ "github.com/microsoft/go-mssqldb"
 9 | )
10 | 
11 | func Connect(databaseURL string) (*sql.DB, error) {
12 | 	var db *sql.DB
13 | 	var err error
14 | 	for i := 0; i < 30; i++ {
15 | 		db, err = sql.Open("sqlserver", databaseURL)
16 | 		if err == nil {
17 | 			err = db.Ping()
18 | 		}
19 | 		if err == nil {
20 | 			db.SetMaxOpenConns(10)
21 | 			db.SetMaxIdleConns(5)
22 | 			db.SetConnMaxLifetime(30 * time.Minute)
23 | 			return db, nil
24 | 		}
25 | 		time.Sleep(2 * time.Second)
26 | 	}
27 | 	return nil, fmt.Errorf("database not ready: %w", err)
28 | }
```

- **Line 8** `_ "github.com/microsoft/go-mssqldb"` — a **blank import**. The package is imported only for its side effect: it registers the `"sqlserver"` driver with Go's `database/sql`. The `_` name means "I do not use the imported name directly".
- **Line 11** `func Connect(databaseURL string) (*sql.DB, error)` — returns a connection pool and an error (Go functions often return `(value, error)`).
- **Lines 14–26** a **retry loop** (`for i := 0; i < 30; i++`). On each pass it calls `sql.Open` (which only parses the DSN), then `db.Ping()` (which actually tries to connect). If both succeed, it configures the pool: max 10 open connections, 5 idle, and each connection lives at most 30 minutes. If it fails, it sleeps 2 seconds and tries again (up to 30 times ≈ 60 s). This makes startup robust while SQL Server is still booting (common with Docker/SSMS).
- **Line 27** `return nil, fmt.Errorf("database not ready: %w", err)` — after all retries, return the last error. `%w` wraps the error so callers can inspect it later.

---

### 3.4 `internal/model/model.go` — the data structures

```go
 1 | package model
 2 | 
 3 | import "time"
 4 | 
 5 | type CartItem struct {
 6 | 	ID        int64     `json:"id"`
 7 | 	UserID    int64     `json:"user_id"`
 8 | 	ProductID int64     `json:"product_id"`
 9 | 	Quantity  int       `json:"quantity"`
10 | 	AddedAt   time.Time `json:"added_at"`
11 | 	// Enriched fields (from catalog-service), optional
12 | 	ProductName string  `json:"product_name,omitempty"`
13 | 	Price       float64 `json:"price,omitempty"`
14 | 	LineTotal   float64 `json:"line_total,omitempty"`
15 | }
16 | 
17 | type CartResponse struct {
18 | 	Items []CartItem `json:"items"`
19 | 	Total float64    `json:"total"`
20 | }
21 | 
22 | type AddItemRequest struct {
23 | 	ProductID int64 `json:"product_id"`
24 | 	Quantity  int   `json:"quantity"`
25 | }
26 | 
27 | type UpdateItemRequest struct {
28 | 	Quantity int `json:"quantity"`
29 | }
30 | 
31 | type ProductInfo struct {
32 | 	ID       int64   `json:"id"`
33 | 	Name     string  `json:"name"`
34 | 	Price    float64 `json:"price"`
35 | 	IsActive bool    `json:"is_active"`
36 | 	StockQty int     `json:"stock_qty"`
37 | }
```

- **Lines 5–15** `CartItem` — one row of `cart_items`. `ID`, `UserID`, `ProductID` are `int64` (a 64-bit integer, matching SQL `BIGINT`); `Quantity` is `int`; `AddedAt` is `time.Time`. The `` `json:"..."` `` tags control the JSON keys. Lines 12–14 are **enriched** fields (`ProductName`, `Price`, `LineTotal`) that are **not** stored in `cart_db` — they are filled in at read time from catalog-service, and `omitempty` means they disappear from the JSON when zero.
- **Lines 17–20** `CartResponse` — the shape of `GET /api/cart`: a list of items plus the grand total.
- **Lines 22–25** `AddItemRequest` — the JSON body of `POST /api/cart/items`.
- **Lines 27–29** `UpdateItemRequest` — the JSON body of `PATCH /api/cart/items/{id}`.
- **Lines 31–37** `ProductInfo` — the subset of a catalog product that cart-service cares about (`id`, `name`, `price`, `is_active`, `stock_qty`). It is the **decoded** response from catalog-service.

---
### 3.5 `internal/repository/repository.go` — every SQL query

```go
 1 | package repository
 2 | 
 3 | import (
 4 | 	"context"
 5 | 	"database/sql"
 6 | 	"errors"
 7 | 
 8 | 	"github.com/teashop/cart-service/internal/model"
 9 | )
10 | 
11 | var ErrNotFound = errors.New("not found")
12 | 
13 | type Repository struct {
14 | 	db *sql.DB
15 | }
16 | 
17 | func New(db *sql.DB) *Repository { return &Repository{db: db} }
18 | 
19 | func (r *Repository) GetByUser(ctx context.Context, userID int64) ([]model.CartItem, error) {
20 | 	rows, err := r.db.QueryContext(ctx, `
21 | 		SELECT id, user_id, product_id, quantity, added_at
22 | 		FROM dbo.cart_items WHERE user_id=@p1 ORDER BY id`, userID)
23 | 	if err != nil {
24 | 		return nil, err
25 | 	}
26 | 	defer rows.Close()
27 | 	var items []model.CartItem
28 | 	for rows.Next() {
29 | 		var it model.CartItem
30 | 		if err := rows.Scan(&it.ID, &it.UserID, &it.ProductID, &it.Quantity, &it.AddedAt); err != nil {
31 | 			return nil, err
32 | 		}
33 | 		items = append(items, it)
34 | 	}
35 | 	return items, rows.Err()
36 | }
37 | 
38 | func (r *Repository) AddItem(ctx context.Context, userID, productID int64, quantity int) (model.CartItem, error) {
39 | 	// Upsert: if item exists, increase quantity.
40 | 	var it model.CartItem
41 | 	err := r.db.QueryRowContext(ctx, `
42 | 		MERGE dbo.cart_items AS target
43 | 		USING (SELECT @p1 AS user_id, @p2 AS product_id, @p3 AS quantity) AS source
44 | 		ON target.user_id = source.user_id AND target.product_id = source.product_id
45 | 		WHEN MATCHED THEN
46 | 			UPDATE SET quantity = target.quantity + source.quantity
47 | 		WHEN NOT MATCHED THEN
48 | 			INSERT (user_id, product_id, quantity) VALUES (source.user_id, source.product_id, source.quantity)
49 | 		OUTPUT INSERTED.id, INSERTED.user_id, INSERTED.product_id, INSERTED.quantity, INSERTED.added_at;`,
50 | 		userID, productID, quantity,
51 | 	).Scan(&it.ID, &it.UserID, &it.ProductID, &it.Quantity, &it.AddedAt)
52 | 	return it, err
53 | }
54 | 
55 | func (r *Repository) UpdateQuantity(ctx context.Context, userID, itemID int64, quantity int) (model.CartItem, error) {
56 | 	var it model.CartItem
57 | 	err := r.db.QueryRowContext(ctx, `
58 | 		UPDATE dbo.cart_items
59 | 		SET quantity=@p1
60 | 		OUTPUT INSERTED.id, INSERTED.user_id, INSERTED.product_id, INSERTED.quantity, INSERTED.added_at
61 | 		WHERE id=@p2 AND user_id=@p3`, quantity, itemID, userID,
62 | 	).Scan(&it.ID, &it.UserID, &it.ProductID, &it.Quantity, &it.AddedAt)
63 | 	if errors.Is(err, sql.ErrNoRows) {
64 | 		return it, ErrNotFound
65 | 	}
66 | 	return it, err
67 | }
68 | 
69 | func (r *Repository) DeleteItem(ctx context.Context, userID, itemID int64) error {
70 | 	res, err := r.db.ExecContext(ctx, `DELETE FROM dbo.cart_items WHERE id=@p1 AND user_id=@p2`, itemID, userID)
71 | 	if err != nil {
72 | 		return err
73 | 	}
74 | 	n, _ := res.RowsAffected()
75 | 	if n == 0 {
76 | 		return ErrNotFound
77 | 	}
78 | 	return nil
79 | }
80 | 
81 | func (r *Repository) Clear(ctx context.Context, userID int64) error {
82 | 	_, err := r.db.ExecContext(ctx, `DELETE FROM dbo.cart_items WHERE user_id=@p1`, userID)
83 | 	return err
84 | }
```

- **Line 11** `var ErrNotFound = errors.New("not found")` — a **sentinel error**. Handlers compare against it with `errors.Is(...)` to turn "no rows" into a 404, instead of leaking SQL details.
- **Lines 13–17** `Repository` holds a `*sql.DB`; `New` is its constructor (dependency injection again).
- **Lines 19–36** `GetByUser` — selects all rows for one `user_id`, ordered by id. `QueryContext` returns `rows`; `defer rows.Close()` frees them; the `for rows.Next()` loop `Scan`s each row into a `CartItem` and appends it. `rows.Err()` at the end reports any error that happened during iteration. The SQL uses `@p1`, the parameter placeholder of the mssql driver — always pass values as arguments (never build SQL by string concatenation) to prevent SQL injection.
- **Lines 38–53** `AddItem` — the interesting one. It uses a **MERGE** (an "upsert"): `USING (SELECT @p1 AS user_id, @p2 AS product_id, @p3 AS quantity)` builds a one-row source; `ON target.user_id = source.user_id AND target.product_id = source.product_id` decides when the row already exists; `WHEN MATCHED THEN UPDATE SET quantity = target.quantity + source.quantity` increases the quantity; `WHEN NOT MATCHED THEN INSERT ...` inserts a new row; `OUTPUT INSERTED....` returns the resulting row, which is `Scan`ned into `it`. So adding the same product twice just increments the quantity.
- **Lines 55–67** `UpdateQuantity` — sets an absolute `quantity` for one item **that belongs to this user** (`WHERE id=@p2 AND user_id=@p3` — this ownership check is a security measure). If no row matches, `Scan` returns `sql.ErrNoRows`, which is translated into `ErrNotFound`.
- **Lines 69–79** `DeleteItem` — deletes one row of this user; `RowsAffected()` tells how many rows changed; 0 means `ErrNotFound`.
- **Lines 81–84** `Clear` — deletes all rows of this user (used after checkout).

---

### 3.6 `internal/handler/handler.go` — HTTP handlers, auth, and the catalog call

```go
  1 | package handler
  2 | 
  3 | import (
  4 | 	"context"
  5 | 	"encoding/json"
  6 | 	"errors"
  7 | 	"fmt"
  8 | 	"io"
  9 | 	"net/http"
 10 | 	"strconv"
 11 | 	"strings"
 12 | 	"time"
 13 | 
 14 | 	"github.com/go-chi/chi/v5"
 15 | 	"github.com/golang-jwt/jwt/v5"
 16 | 
 17 | 	"github.com/teashop/cart-service/internal/model"
 18 | 	"github.com/teashop/cart-service/internal/repository"
 19 | )
 20 | 
 21 | type Handler struct {
 22 | 	repo              *repository.Repository
 23 | 	jwtSecret         []byte
 24 | 	catalogServiceURL string
 25 | 	httpClient        *http.Client
 26 | }
 27 | 
 28 | func New(repo *repository.Repository, jwtSecret, catalogServiceURL string) *Handler {
 29 | 	return &Handler{
 30 | 		repo:              repo,
 31 | 		jwtSecret:         []byte(jwtSecret),
 32 | 		catalogServiceURL: strings.TrimRight(catalogServiceURL, "/"),
 33 | 		httpClient:        &http.Client{Timeout: 5 * time.Second},
 34 | 	}
 35 | }
 36 | 
 37 | type ctxKey string
 38 | 
 39 | const userCtxKey ctxKey = "user"
 40 | 
 41 | type Claims struct {
 42 | 	UserID int64  `json:"user_id"`
 43 | 	Role   string `json:"role"`
 44 | 	Email  string `json:"email"`
 45 | 	Type   string `json:"type"`
 46 | 	jwt.RegisteredClaims
 47 | }
 48 | 
 49 | func (h *Handler) GetCart(w http.ResponseWriter, r *http.Request) {
 50 | 	claims := claimsFromContext(r.Context())
 51 | 	if claims == nil {
 52 | 		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
 53 | 		return
 54 | 	}
 55 | 	items, err := h.repo.GetByUser(r.Context(), claims.UserID)
 56 | 	if err != nil {
 57 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get cart")
 58 | 		return
 59 | 	}
 60 | 	if items == nil {
 61 | 		items = []model.CartItem{}
 62 | 	}
 63 | 	enriched, total := h.enrichItems(r.Context(), items)
 64 | 	writeJSON(w, http.StatusOK, model.CartResponse{Items: enriched, Total: total})
 65 | }
 66 | 
 67 | func (h *Handler) AddItem(w http.ResponseWriter, r *http.Request) {
 68 | 	claims := claimsFromContext(r.Context())
 69 | 	if claims == nil {
 70 | 		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
 71 | 		return
 72 | 	}
 73 | 	var req model.AddItemRequest
 74 | 	if err := decodeJSON(r, &req); err != nil {
 75 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
 76 | 		return
 77 | 	}
 78 | 	if req.ProductID <= 0 || req.Quantity <= 0 {
 79 | 		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "product_id and quantity must be positive")
 80 | 		return
 81 | 	}
 82 | 	product, err := h.fetchProduct(r.Context(), req.ProductID)
 83 | 	if err != nil {
 84 | 		writeError(w, http.StatusBadRequest, "PRODUCT_INVALID", err.Error())
 85 | 		return
 86 | 	}
 87 | 	if !product.IsActive {
 88 | 		writeError(w, http.StatusBadRequest, "PRODUCT_INVALID", "product is not active")
 89 | 		return
 90 | 	}
 91 | 
 92 | 	item, err := h.repo.AddItem(r.Context(), claims.UserID, req.ProductID, req.Quantity)
 93 | 	if err != nil {
 94 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to add item")
 95 | 		return
 96 | 	}
 97 | 	writeJSON(w, http.StatusCreated, item)
 98 | }
 99 | 
100 | func (h *Handler) UpdateItem(w http.ResponseWriter, r *http.Request) {
101 | 	claims := claimsFromContext(r.Context())
102 | 	if claims == nil {
103 | 		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
104 | 		return
105 | 	}
106 | 	id, err := parseID(r)
107 | 	if err != nil {
108 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
109 | 		return
110 | 	}
111 | 	var req model.UpdateItemRequest
112 | 	if err := decodeJSON(r, &req); err != nil {
113 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
114 | 		return
115 | 	}
116 | 	if req.Quantity <= 0 {
117 | 		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "quantity must be positive")
118 | 		return
119 | 	}
120 | 	item, err := h.repo.UpdateQuantity(r.Context(), claims.UserID, id, req.Quantity)
121 | 	if err != nil {
122 | 		if errors.Is(err, repository.ErrNotFound) {
123 | 			writeError(w, http.StatusNotFound, "NOT_FOUND", "cart item not found")
124 | 			return
125 | 		}
126 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update item")
127 | 		return
128 | 	}
129 | 	writeJSON(w, http.StatusOK, item)
130 | }
131 | 
132 | func (h *Handler) DeleteItem(w http.ResponseWriter, r *http.Request) {
133 | 	claims := claimsFromContext(r.Context())
134 | 	if claims == nil {
135 | 		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
136 | 		return
137 | 	}
138 | 	id, err := parseID(r)
139 | 	if err != nil {
140 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
141 | 		return
142 | 	}
143 | 	if err := h.repo.DeleteItem(r.Context(), claims.UserID, id); err != nil {
144 | 		if errors.Is(err, repository.ErrNotFound) {
145 | 			writeError(w, http.StatusNotFound, "NOT_FOUND", "cart item not found")
146 | 			return
147 | 		}
148 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete item")
149 | 		return
150 | 	}
151 | 	writeJSON(w, http.StatusOK, map[string]string{"message": "item removed"})
152 | }
153 | 
154 | func (h *Handler) ClearCart(w http.ResponseWriter, r *http.Request) {
155 | 	claims := claimsFromContext(r.Context())
156 | 	if claims == nil {
157 | 		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
158 | 		return
159 | 	}
160 | 	if err := h.repo.Clear(r.Context(), claims.UserID); err != nil {
161 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to clear cart")
162 | 		return
163 | 	}
164 | 	writeJSON(w, http.StatusOK, map[string]string{"message": "cart cleared"})
165 | }
166 | 
167 | // Internal endpoints (used by order-service inside the service network).
168 | func (h *Handler) GetCartInternal(w http.ResponseWriter, r *http.Request) {
169 | 	userID, err := strconv.ParseInt(r.URL.Query().Get("user_id"), 10, 64)
170 | 	if err != nil || userID <= 0 {
171 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "user_id is required")
172 | 		return
173 | 	}
174 | 	items, err := h.repo.GetByUser(r.Context(), userID)
175 | 	if err != nil {
176 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get cart")
177 | 		return
178 | 	}
179 | 	if items == nil {
180 | 		items = []model.CartItem{}
181 | 	}
182 | 	enriched, total := h.enrichItems(r.Context(), items)
183 | 	writeJSON(w, http.StatusOK, model.CartResponse{Items: enriched, Total: total})
184 | }
185 | 
186 | func (h *Handler) ClearCartInternal(w http.ResponseWriter, r *http.Request) {
187 | 	userID, err := strconv.ParseInt(r.URL.Query().Get("user_id"), 10, 64)
188 | 	if err != nil || userID <= 0 {
189 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "user_id is required")
190 | 		return
191 | 	}
192 | 	if err := h.repo.Clear(r.Context(), userID); err != nil {
193 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to clear cart")
194 | 		return
195 | 	}
196 | 	writeJSON(w, http.StatusOK, map[string]string{"message": "cart cleared"})
197 | }
198 | 
199 | func (h *Handler) fetchProduct(ctx context.Context, productID int64) (model.ProductInfo, error) {
200 | 	url := fmt.Sprintf("%s/api/products/%d", h.catalogServiceURL, productID)
201 | 	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
202 | 	if err != nil {
203 | 		return model.ProductInfo{}, err
204 | 	}
205 | 	resp, err := h.httpClient.Do(req)
206 | 	if err != nil {
207 | 		return model.ProductInfo{}, fmt.Errorf("catalog service unavailable")
208 | 	}
209 | 	defer resp.Body.Close()
210 | 	if resp.StatusCode == http.StatusNotFound {
211 | 		return model.ProductInfo{}, fmt.Errorf("product not found")
212 | 	}
213 | 	if resp.StatusCode != http.StatusOK {
214 | 		return model.ProductInfo{}, fmt.Errorf("failed to validate product")
215 | 	}
216 | 	var p model.ProductInfo
217 | 	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&p); err != nil {
218 | 		return model.ProductInfo{}, fmt.Errorf("failed to validate product")
219 | 	}
220 | 	return p, nil
221 | }
222 | 
223 | func (h *Handler) enrichItems(ctx context.Context, items []model.CartItem) ([]model.CartItem, float64) {
224 | 	var total float64
225 | 	for i := range items {
226 | 		p, err := h.fetchProduct(ctx, items[i].ProductID)
227 | 		if err != nil {
228 | 			continue
229 | 		}
230 | 		items[i].ProductName = p.Name
231 | 		items[i].Price = p.Price
232 | 		items[i].LineTotal = p.Price * float64(items[i].Quantity)
233 | 		total += items[i].LineTotal
234 | 	}
235 | 	return items, total
236 | }
237 | 
238 | // --- middleware & helpers ---
239 | 
240 | func (h *Handler) AuthMiddleware(next http.Handler) http.Handler {
241 | 	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
242 | 		auth := r.Header.Get("Authorization")
243 | 		if !strings.HasPrefix(auth, "Bearer ") {
244 | 			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing bearer token")
245 | 			return
246 | 		}
247 | 		tokenStr := strings.TrimPrefix(auth, "Bearer ")
248 | 		claims := &Claims{}
249 | 		token, err := jwt.ParseWithClaims(tokenStr, claims, func(token *jwt.Token) (interface{}, error) {
250 | 			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
251 | 				return nil, jwt.ErrSignatureInvalid
252 | 			}
253 | 			return h.jwtSecret, nil
254 | 		})
255 | 		if err != nil || !token.Valid || claims.Type != "access" {
256 | 			writeError(w, http.StatusUnauthorized, "INVALID_TOKEN", "invalid or expired token")
257 | 			return
258 | 		}
259 | 		ctx := context.WithValue(r.Context(), userCtxKey, claims)
260 | 		next.ServeHTTP(w, r.WithContext(ctx))
261 | 	})
262 | }
263 | 
264 | func claimsFromContext(ctx context.Context) *Claims {
265 | 	v := ctx.Value(userCtxKey)
266 | 	if v == nil {
267 | 		return nil
268 | 	}
269 | 	claims, _ := v.(*Claims)
270 | 	return claims
271 | }
272 | 
273 | func parseID(r *http.Request) (int64, error) {
274 | 	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
275 | 	if err != nil || id <= 0 {
276 | 		return 0, errors.New("invalid id")
277 | 	}
278 | 	return id, nil
279 | }
280 | 
281 | func decodeJSON(r *http.Request, dst any) error {
282 | 	body := http.MaxBytesReader(nil, r.Body, 1<<20)
283 | 	dec := json.NewDecoder(body)
284 | 	dec.DisallowUnknownFields()
285 | 	return dec.Decode(dst)
286 | }
287 | 
288 | func writeJSON(w http.ResponseWriter, status int, v any) {
289 | 	w.Header().Set("Content-Type", "application/json")
290 | 	w.WriteHeader(status)
291 | 	_ = json.NewEncoder(w).Encode(v)
292 | }
293 | 
294 | func writeError(w http.ResponseWriter, status int, code, message string) {
295 | 	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
296 | }
```

Structure and key lines:

- **Lines 21–35** the `Handler` struct holds the repository, the JWT secret (as `[]byte`, because the JWT library wants bytes), the catalog URL and an `*http.Client` with a 5-second timeout (so a slow catalog-service cannot hang cart-service forever). `New` builds it. `strings.TrimRight(url, "/")` avoids double slashes when building URLs.
- **Lines 37–47** `ctxKey` + `userCtxKey` + `Claims`. Using a private type for the context key avoids collisions. `Claims` mirrors the JWT issued by user-service: `user_id`, `role`, `email`, `type`, plus `jwt.RegisteredClaims` (which provides `exp`, `iat`, etc.).
- **`GetCart` (49–65)** reads the claims from the context; if nil → 401. Reads items from the repo, ensures an empty slice (so JSON is `[]` not `null`), then `enrichItems` adds names/prices/totals from catalog-service, and returns `CartResponse`.
- **`AddItem` (67–98)** the "add to cart" endpoint. It: (1) gets claims (else 401); (2) `decodeJSON` the body; (3) validates `product_id`/`quantity` are positive; (4) **calls catalog-service** via `fetchProduct` to confirm the product exists and `IsActive`; (5) `repo.AddItem` writes the row; (6) returns 201 with the created item. Each error path returns a specific status code and an error `code`/`message`.
- **`UpdateItem` / `DeleteItem` / `ClearCart` (100–165)** the other cart operations. They all start with the same claims check (defence in depth: the middleware already checked, but the handler re-checks) and then delegate to the repository, translating `ErrNotFound` into 404.
- **`GetCartInternal` / `ClearCartInternal` (167–197)** the endpoints used by **order-service**. They do **not** read claims; instead they take `user_id` from the query string. That is fine because these endpoints are never exposed publicly (the gateway blocks `/internal`). They reuse the same repository and enrichment logic.
- **`fetchProduct` (199–221)** builds `GET {catalog}/api/products/{id}`, sends it with the request context (so cancellation propagates), and maps the response: 404 → "product not found", other non-200 → "failed to validate product", otherwise decode a `ProductInfo` (limited to 1 MiB via `io.LimitReader` for safety).
- **`enrichItems` (223–236)** loops over items, fetches each product, and fills `ProductName`, `Price`, `LineTotal`, summing into `total`. If a product cannot be fetched it `continue`s, so the cart still renders (with that line missing its price) instead of failing completely.
- **`AuthMiddleware` (240–262)** the JWT gate. It: reads the `Authorization` header; requires the `Bearer ` prefix (else 401 `missing bearer token`); strips the prefix; `jwt.ParseWithClaims` parses **and verifies the signature** using `h.jwtSecret`, accepting only HMAC algorithms (the keyfunc rejects non-HMAC `alg` values, which blocks the `alg:none` attack); and finally checks `token.Valid` **and** `claims.Type == "access"` (so a refresh token cannot be used on the cart). On success it stores the claims in the request context and continues; on any failure it returns 401 `invalid or expired token`.
- **`claimsFromContext` (264–271)** safely retrieves the claims (returns nil if absent).
- **`parseID` / `decodeJSON` / `writeJSON` / `writeError` (273–296)** small helpers: parse a numeric `{id}` URL param; decode JSON with a 1 MiB body cap and `DisallowUnknownFields` (reject unexpected fields — stricter and safer); write a JSON response; and write the standard error envelope `{"error":{"code","message"}}`.

---

### 3.7 `migrations/001_init.sql` — the database schema

```sql
 1 | -- =============================================
 2 | -- cart_db: a separate database for cart-service
 3 | -- Table: cart_items
 4 | -- user_id, product_id are logical references (REF) to other databases
 5 | -- SQL Server (SSMS 21)
 6 | -- =============================================
 7 | 
 8 | IF DB_ID(N'cart_db') IS NULL
 9 | BEGIN
10 |     CREATE DATABASE [cart_db];
11 | END;
12 | GO
13 | 
14 | USE [cart_db];
15 | GO
16 | 
17 | IF OBJECT_ID(N'dbo.cart_items', N'U') IS NULL
18 | BEGIN
19 |     CREATE TABLE dbo.cart_items (
20 |         id         BIGINT IDENTITY(1,1) NOT NULL CONSTRAINT PK_cart_items PRIMARY KEY,
21 |         user_id    BIGINT NOT NULL, -- REF -> user_db.dbo.users.id
22 |         product_id BIGINT NOT NULL, -- REF -> catalog_db.dbo.products.id
23 |         quantity   INT NOT NULL,
24 |         added_at   DATETIME2(0) NOT NULL CONSTRAINT DF_cart_items_added_at DEFAULT SYSUTCDATETIME(),
25 |         CONSTRAINT CK_cart_items_quantity CHECK (quantity > 0),
26 |         CONSTRAINT UQ_cart_items_user_product UNIQUE (user_id, product_id)
27 |     );
28 | 
29 |     CREATE INDEX IX_cart_items_user_id ON dbo.cart_items(user_id);
30 | END;
31 | GO
```

- **Lines 8–12** create `cart_db` if it does not exist (idempotent).
- **Lines 17–30** create `dbo.cart_items` with: `id` (auto-increment primary key), `user_id` and `product_id` (logical references to `user_db.users` and `catalog_db.products` — **no** cross-database FK, because they are different databases), `quantity` with a `CHECK (quantity > 0)`, `added_at` defaulting to the current UTC time, and a **unique constraint** on `(user_id, product_id)` so a user has at most one row per product (which is why `MERGE` works). The index on `user_id` speeds up `GetByUser`.

---

## 4. How cart-service talks to the other services and storage

- **cart → catalog (outgoing):** `GET /api/products/{id}` in `fetchProduct`, used both when adding an item (validate) and when reading the cart (enrich with name/price).
- **order → cart (incoming):** order-service calls `GET /api/internal/cart/items?user_id=` to read the cart at checkout and `DELETE /api/internal/cart/clear?user_id=` to empty it after a successful order. These are the two "internal" endpoints in `main.go`.
- **Storage:** only `cart_db.dbo.cart_items`. There are no foreign keys across databases; integrity of `user_id`/`product_id` is enforced in service logic (auth for the user id, the catalog call for the product id).

---

## 5. Authentication — the JWT secret must match everywhere

Because both the gateway and cart-service verify the token, they must verify it with the **same
`JWT_SECRET`**. A token is signed by user-service with that secret; if the gateway (or the service)
loads a **different** secret, the signature check fails and the request is rejected with
`invalid or expired token` even though the token is perfectly valid. That is why the configuration
code in every module:

1. reads `JWT_SECRET` from the environment or `.env`;
2. searches **both** the working directory and the executable directory (and their parents) for `.env`;
3. falls back to the same default constant (`super-secret-change-me`) everywhere.

With this in place, a valid access token is accepted consistently at the gateway and in cart-service,
and invalid, expired, `alg:none`, or foreign-signed tokens are all rejected with 401. The unit tests
`TestAddItemAuthValidToken` and `TestAddItemAuthRejectsBadTokens` (in `internal/handler/handler_test.go`)
pin exactly that behaviour.

---

## 6. One-paragraph summary for the presentation

cart-service is the smallest but a very representative microservice of TeaShop: it is a standalone
Go program on port 8083 that owns a single table in its own SQL Server database. It follows a clean
layering — `main` wires a `config`, a `database` pool, a `repository` (all SQL) and a `handler` (all HTTP
and JWT logic) — and it demonstrates the core microservice ideas: database-per-service, authentication
with a shared JWT secret, and synchronous service-to-service calls (to catalog-service) that are kept
private through `/internal` endpoints. Reading it top to bottom shows the whole lifecycle of a request:
routing → middleware → handler → repository → database → JSON response.