# TeaShop — user-service: разбор построчно

Этот документ разбирает один микросервис проекта TeaShop — **user-service** — с той же
степенью детализации, что и `microservice-explanation.md` (cart-service): каждый исходный
файл сервиса, блок за блоком, с объяснением синтаксиса Go, типов данных, логики работы,
обработки ошибок, взаимодействия с базой данных и с остальными сервисами.

> Листинги ниже — **реальный исходный код** сервиса (скопирован из репозитория).
> Если код меняется — перечитайте файлы и синхронизируйте этот документ.

---

## 0. Что это за сервис и где он находится

TeaShop — интернет-магазин чая, построенный как набор небольших Go-программ
(«микросервисов») за одной точкой входа (**API Gateway**). У каждого микросервиса своя
база данных — это паттерн **database-per-service**. **user-service** отвечает ровно за
одну вещь: **пользователей и аутентификацию**. Это «центр идентичности» магазина: он
регистрирует пользователей, проверяет пароли, выдаёт JWT-токены, хранит профили и роли.

- **Порт:** 8081
- **База:** `user_db` (Microsoft SQL Server), одна таблица `dbo.users`
- **Фреймворк:** `net/http` + `github.com/go-chi/chi/v5` (лёгкий HTTP-роутер)
- **Криптография:** `golang.org/x/crypto/bcrypt` (хеши паролей) + `golang-jwt/jwt/v5` (JWT HS256)
- **Соседи:** шлюз пересылает сюда `/api/auth/*` и `/api/users/*`; остальные сервисы могут
  проверить «существует ли пользователь» через внутренний эндпоинт
  `GET /api/internal/users/{id}` (напрямую к базе у них доступа нет).

Файлы сервиса (относительно `services/user-service/`):

```text
main.go                              // сборка частей и запуск HTTP-сервера
internal/config/config.go            // чтение env/.env, сборка строки подключения к БД
internal/database/database.go        // открытие соединения с SQL Server (с ретраями)
internal/model/model.go              // структуры данных (сущности + DTO запросов/ответов)
internal/repository/repository.go    // все SQL-запросы (слой «репозиторий»)
internal/handler/handler.go          // HTTP-хэндлеры, JWT-middleware, проверка ролей
migrations/001_init.sql              // создание user_db и таблицы users
```

---

## 1. Жизненный цикл запроса (как идёт запрос)

Пример: браузер входит в аккаунт.

```text
Браузер  --POST /api/auth/login {email,password}-->  API Gateway (8080)
   Шлюз: маршрут публичный, проверка JWT не требуется; запрос проксируется дальше
        --POST /api/auth/login-->  user-service (8081)
   user-service:
     1. chi-роутер находит маршрут и вызывает handler.Login
     2. Login декодирует JSON-тело {email, password} (лимит 1 МБ, строгий JSON)
     3. repository.GetByEmail ищет строку в dbo.users по email
     4. bcrypt.CompareHashAndPassword сравнивает присланный пароль с хешем из БД
     5. generateTokens подписывает access (24 часа) и refresh (7 дней) ключом JWT_SECRET
     6. Ответ 200: {access_token, refresh_token, user}  (без password_hash!)
```

Ключевая мысль: **открытый пароль не покидает сервис** — наружу уходит только bcrypt-хеш
(и то никогда не сериализуется в JSON). А токены подписаны **общим секретом**: шлюз и все
сервисы проверяют подпись одним и тем же `JWT_SECRET`.

---

## 2. Словарь для начинающих

- **Микросервис** — маленькая программа с одной зоной ответственности, общающаяся с другими по сети.
- **API Gateway** — единая «передняя дверь»: принимает все запросы и пересылает каждый нужному сервису.
- **Эндпоинт** — URL + HTTP-метод, который сервис предоставляет (например `POST /api/auth/login`).
- **Хэндлер** — Go-функция вида `func(w http.ResponseWriter, r *http.Request)`, обслуживающая эндпоинт.
- **Роутер** — код, сопоставляющий входящие метод/URL с хэндлером (здесь — chi).
- **Middleware** — функция-«обёртка» вокруг хэндлера, выполняемая до/после него (здесь — проверка JWT).
- **Context (`context.Context`)** — объект запроса, который несёт значения и отмену; здесь — расшифрованные claims токена.
- **JWT (JSON Web Token)** — подписанный токен: полезная нагрузка (claims) + подпись. Подпись создаётся секретным ключом по алгоритму **HS256** (HMAC-SHA256).
- **Claims** — данные внутри JWT: здесь `user_id`, `role`, `email`, `type` (access/refresh) и стандартные поля (`exp` — срок годности, `iat` — время выдачи, `sub` — субъект).
- **Access-токен** — «пропуск» на каждый запрос API; **refresh-токен** — «купон», по которому выдают новую пару токенов.
- **bcrypt** — медленный криптографический хеш паролей со «солью»; проверка — `CompareHashAndPassword`.
- **Хеш (hash)** — однонаправленное «отпечаток» пароля: из хеша пароль не восстановить, а сравнить — можно.
- **Репозиторий (repository layer)** — часть кода, где живёт SQL; хэндлеры вызывают его, а не пишут SQL сами.
- **Структура (struct)** — составной тип Go, группирующий поля (как строка таблицы или JSON-объект).
- **JSON-тег структуры** — `` `json:"..."` `` — как поле структуры отображается в JSON-ключ; тег `json:"-"` означает «поле не сериализуется».
- **Указатель (`*T`)** — значение, ссылающееся на другое значение; `nil` = «отсутствует» — на этом построено частичное обновление.
- **`sql.DB`** — пул соединений с базой из пакета `database/sql`.
- **`OUTPUT INSERTED.*`** — конструкция SQL Server: возвращает вставленную/обновлённую строку прямо в INSERT/UPDATE.
- **Идемпотентность** — повторное выполнение операции не меняет результат (важно для webhook).

---

## 3. Разбор по файлам

### 3.1 `main.go` — точка входа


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
  10 | 	"github.com/teashop/user-service/internal/config"
  11 | 	"github.com/teashop/user-service/internal/database"
  12 | 	"github.com/teashop/user-service/internal/handler"
  13 | 	"github.com/teashop/user-service/internal/repository"
  14 | )
  15 | 
  16 | func main() {
  17 | 	cfg := config.Load()
  18 | 
  19 | 	db, err := database.Connect(cfg.DatabaseURL())
  20 | 	if err != nil {
  21 | 		log.Fatalf("db connect: %v", err)
  22 | 	}
  23 | 	defer db.Close()
  24 | 
  25 | 	repo := repository.New(db)
  26 | 	h := handler.New(repo, cfg.JWTSecret)
  27 | 
  28 | 	r := chi.NewRouter()
  29 | 	r.Use(middleware.Logger)
  30 | 	r.Use(middleware.Recoverer)
  31 | 	r.Use(middleware.RequestID)
  32 | 
  33 | 	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
  34 | 		w.Header().Set("Content-Type", "application/json")
  35 | 		_, _ = w.Write([]byte(`{"status":"ok","service":"user-service"}`))
  36 | 	})
  37 | 
  38 | 	r.Route("/api", func(r chi.Router) {
  39 | 		r.Route("/auth", func(r chi.Router) {
  40 | 			r.Post("/register", h.Register)
  41 | 			r.Post("/login", h.Login)
  42 | 			r.Post("/refresh", h.Refresh)
  43 | 			r.Group(func(r chi.Router) {
  44 | 				r.Use(h.AuthMiddleware)
  45 | 				r.Post("/logout", h.Logout)
  46 | 				r.Get("/me", h.Me)
  47 | 			})
  48 | 		})
  49 | 
  50 | 		r.Route("/users", func(r chi.Router) {
  51 | 			r.Use(h.AuthMiddleware)
  52 | 			r.Get("/", h.ListUsers)
  53 | 			r.Get("/{id}", h.GetUser)
  54 | 			r.Patch("/{id}", h.UpdateUser)
  55 | 			r.Patch("/{id}/role", h.UpdateUserRole)
  56 | 			r.Delete("/{id}", h.DeleteUser)
  57 | 		})
  58 | 
  59 | 		// Internal endpoint for service-to-service calls (not published through the gateway).
  60 | 		r.Get("/internal/users/{id}", h.GetUserInternal)
  61 | 	})
  62 | 
  63 | 	addr := ":" + cfg.AppPort
  64 | 	log.Printf("user-service listening on %s", addr)
  65 | 	if err := http.ListenAndServe(addr, r); err != nil {
  66 | 		log.Fatal(err)
  67 | 	}
  68 | }
```

Построчно:

- **Строки 3–14 — imports:** стандартные `log` и `net/http`, роутер `chi/v5` и его middleware
  (`Logger` — журнал запросов, `Recoverer` — ловит панику в хэндлере, чтобы процесс не умер,
  `RequestID` — присваивает каждому запросу id для трассировки), затем собственные пакеты
  `config`, `database`, `handler`, `repository`.
- **Строка 17 `cfg := config.Load()`** — читает переменные окружения и `.env`.
- **Строки 19–24** — `database.Connect(cfg.DatabaseURL())`: сначала `Load()` собирает строку
  подключения (`DatabaseURL()`), затем `Connect` открывает пул соединений с ретраями.
  `log.Fatalf` при ошибке завершает процесс: без базы сервис не нужен. `defer db.Close()`
  закрывает соединение при выходе из `main`.
- **Строки 26–27** — сборка зависимостей «вручную»: `repository.New(db)` получает `*sql.DB`,
  `handler.New(repo, cfg.JWTSecret)` — репозиторий и секрет для JWT. Это простая замена
  контейнера зависимостей: видно, кто от кого зависит.
- **Строки 29–32** — chi-роутер + три middleware.
- **Строки 34–37** — `GET /health`: простейший эндпоинт готовности; его зовут скрипты запуска
  и шлюз, чтобы убедиться: сервис жив и отвечает JSON-ом.
- **Строки 39–58 — маршруты `/api`:**
  - `/auth/register`, `/auth/login`, `/auth/refresh` — **публичные**;
  - группа `r.Group(...)` с `h.AuthMiddleware`: `/auth/logout`, `/auth/me` — **нужен JWT**;
  - `/users/...` — целиком под `AuthMiddleware`, а проверка конкретных ролей (admin/manager)
    происходит внутри самих хэндлеров — см. 3.6;
  - `/api/internal/users/{id}` — служебный эндпоинт для других сервисов, **без** JWT:
    он не публикуется через шлюз (шлюз отдаёт 404 на всё, где есть `/internal`).
- **Строки 60–64** — запуск HTTP-сервера на `":" + cfg.AppPort` (порт 8081 по умолчанию).

---

### 3.2 `internal/config/config.go` — конфигурация и строка подключения

#### Комментарий, структура `Config`, константы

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
  10 | // Config is the configuration for user-service.
  11 | //
  12 | // The SQL Server connection can be configured in two ways:
  13 | //  1. As a full connection string: <PREFIX>_DB_URL or the shared DB_URL
  14 | //     (for example: sqlserver://sa:pass@localhost\\SQLEXPRESS?database=user_db&encrypt=disable&TrustServerCertificate=true).
  15 | //  2. With individual variables: DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME (+ DB_AUTH=windows to log in
  16 | //     with a Windows account, without a login/password).
  17 | //
  18 | // Service-prefixed variables (USER_DB_*) take precedence over the shared DB_* ones.
  19 | type Config struct {
  20 | 	AppPort    string
  21 | 	DBHost     string
  22 | 	DBPort     string
  23 | 	DBUser     string
  24 | 	DBPassword string
  25 | 	DBName     string
  26 | 	DBAuth     string
  27 | 	JWTSecret  string
  28 | }
  29 | 
  30 | // EnvPrefix is the environment-variable prefix for this service.
  31 | const EnvPrefix = "USER"
  32 | 
  33 | // DefaultJWTSecret is the fallback HMAC key used when JWT_SECRET is not set.
  34 | // It matches .env.example, docker-compose.yml and the setup scripts so that the
  35 | // gateway and every service always share one key even if .env cannot be found.
  36 | const DefaultJWTSecret = "super-secret-change-me"
```

- **Строки 10–18 — doc-комментарий** объясняет два способа задать подключение: полная строка
  `<ПРЕФИКС>_DB_URL` / `DB_URL` или отдельные переменные `DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME`
  (+ `DB_AUTH=windows` для Windows-аутентификации). Переменные с префиксом сервиса
  (`USER_DB_*`) имеют приоритет над общими `DB_*`.
- **Строки 19–28 — структура `Config`:** порт приложения, параметры БД и `JWTSecret`.
  В Go структура — это «форма» конфигурации; значения заполняет `Load()`.
- **Строка 31 `EnvPrefix = "USER"`** — префикс переменных этого сервиса (в cart-service — `CART` и т.д.).
- **Строка 36 `DefaultJWTSecret`** — запасной секрет; он **одинаков** во всех сервисах, шлюзе,
  `.env.example` и docker-compose, чтобы токены, подписанные одним процессом, принимались другими.

#### `Load()` — чтение окружения

```go
  38 | func Load() Config {
  39 | 	loadDotEnv()
  40 | 	return Config{
  41 | 		AppPort:    getEnv("APP_PORT", "8081"),
  42 | 		DBHost:     serviceEnv("DB_HOST", "localhost"),
  43 | 		DBPort:     serviceEnv("DB_PORT", "1433"),
  44 | 		DBUser:     serviceEnv("DB_USER", "sa"),
  45 | 		DBPassword: serviceEnv("DB_PASSWORD", "YourStrong!Passw0rd"),
  46 | 		DBName:     serviceEnv("DB_NAME", "user_db"),
  47 | 		DBAuth:     strings.ToLower(serviceEnv("DB_AUTH", "sql")),
  48 | 		JWTSecret:  getEnv("JWT_SECRET", DefaultJWTSecret),
  49 | 	}
  50 | }
  51 | 
```

- **Строка 39 `loadDotEnv()`** — до чтения переменных загружает `.env` (ищется рекурсивно — см. ниже).
  Уже заданные переменные окружения не перезаписываются: явное окружение важнее файла.
- **Строки 40–50** — заполнение структуры: `getEnv("APP_PORT", "8081")` = «возьми переменную или
  значение по умолчанию», `serviceEnv("DB_HOST", ...)` = «сначала `USER_DB_HOST`, потом `DB_HOST`».

#### `DatabaseURL()` — три способа подключения

```go
  53 | func (c Config) DatabaseURL() string {
  54 | 	// 1) Full connection string (highest priority).
  55 | 	if v := serviceEnv("DB_URL", ""); v != "" {
  56 | 		return v
  57 | 	}
  58 | 
  59 | 	host, instance := splitInstance(c.DBHost)
  60 | 	if host == "" {
  61 | 		host = "localhost"
  62 | 	}
  63 | 	port := c.DBPort
  64 | 	hasPort := port != "" && port != "0"
  65 | 
  66 | 	// 2) Windows Authentication (SSPI) - no login or password needed.
  67 | 	//    With a port set we connect over TCP (server=host;port=...), otherwise by instance name.
  68 | 	if c.DBAuth == "windows" || c.DBAuth == "sspi" || c.DBAuth == "integrated" {
  69 | 		srv := host
  70 | 		if instance != "" && !hasPort {
  71 | 			srv = host + "\\" + instance
  72 | 		}
  73 | 		dsn := "server=" + srv
  74 | 		if hasPort {
  75 | 			dsn += ";port=" + port
  76 | 		}
  77 | 		dsn += ";database=" + c.DBName + ";integrated security=SSPI;encrypt=disable;TrustServerCertificate=true"
  78 | 		return dsn
  79 | 	}
  80 | 
  81 | 	// 3) SQL Server authentication (login/password).
  82 | 	u := &url.URL{Scheme: "sqlserver", User: url.UserPassword(c.DBUser, c.DBPassword)}
  83 | 	if hasPort {
  84 | 		u.Host = host + ":" + port
  85 | 	} else if instance != "" {
  86 | 		u.Host = host
  87 | 		u.Path = "/" + instance
  88 | 	} else {
  89 | 		u.Host = host
  90 | 	}
  91 | 	q := url.Values{}
  92 | 	q.Set("database", c.DBName)
  93 | 	q.Set("encrypt", "disable")
  94 | 	q.Set("TrustServerCertificate", "true")
  95 | 	u.RawQuery = q.Encode()
  96 | 	return u.String()
  97 | }
  98 | 
```

- **Строки 55–57:** если задана полная строка `USER_DB_URL`/`DB_URL` — она главная, сразу возвращается.
- **Строки 59–62:** `splitInstance` разбивает `localhost\SQLEXPRESS` на хост и имя экземпляра.
- **Строки 66–79 — Windows-аутентификация (SSPI):** пароль не нужен, в DSN пишется
  `integrated security=SSPI`. С именем экземпляра — `server=host\INSTANCE`, с портом — `server=host;port=...`.
- **Строки 81–97 — SQL-логин:** собирается URL вида
  `sqlserver://user:pass@host:port?database=user_db&encrypt=disable&TrustServerCertificate=true`
  через пакет `net/url` (пароль кодируется автоматически).

#### Служебные функции и загрузка `.env`

```go
 100 | func splitInstance(h string) (string, string) {
 101 | 	h = strings.TrimSpace(h)
 102 | 	if i := strings.Index(h, "\\"); i >= 0 {
 103 | 		return h[:i], h[i+1:]
 104 | 	}
 105 | 	return h, ""
 106 | }
 107 | 
 108 | // serviceEnv reads <PREFIX>_<key>, then the shared <key>, then the fallback.
 109 | func serviceEnv(key, fallback string) string {
 110 | 	if v := os.Getenv(EnvPrefix + "_" + key); v != "" {
 111 | 		return v
 112 | 	}
 113 | 	return getEnv(key, fallback)
 114 | }
 115 | 
 116 | func getEnv(key, fallback string) string {
 117 | 	if v := os.Getenv(key); v != "" {
 118 | 		return v
```

- **`splitInstance`** (100–107) — ищет `\` в имени хоста и разделяет хост и экземпляр.
- **`serviceEnv`** (109–114) — приоритет: `<ПРЕФИКС>_<KEY>` → `<KEY>` → fallback.
- **`getEnv`** (116–120) — самая простая обёртка над `os.Getenv`.


```go
 120 | 	return fallback
 121 | }
 122 | 
 123 | // loadDotEnv loads .env from the working directory or any of its ancestors, and
 124 | // also from the executable directory or any of its ancestors, without overriding
 125 | // environment variables that are already set. Searching the executable directory
 126 | // matters: if the gateway (or a service) is started from an unrelated working
 127 | // directory it can still find the shared .env, so every process signs and
 128 | // verifies JWTs with the same secret (a mismatch here is a common cause of
 129 | // "invalid or expired token" errors on otherwise valid tokens).
 130 | func loadDotEnv() {
 131 | 	seen := make(map[string]bool)
 132 | 	for _, dir := range dotEnvSearchDirs() {
 133 | 		if dir == "" || seen[dir] {
 134 | 			continue
 135 | 		}
 136 | 		seen[dir] = true
 137 | 		p := filepath.Join(dir, ".env")
 138 | 		if b, err := os.ReadFile(p); err == nil {
 139 | 			parseDotEnv(string(b))
 140 | 			return
 141 | 		}
 142 | 	}
 143 | }
 144 | 
 145 | // dotEnvSearchDirs returns the working directory and the executable directory,
 146 | // each followed by all of their ancestors (from the leaf upwards).
 147 | func dotEnvSearchDirs() []string {
 148 | 	var dirs []string
 149 | 	appendChain := func(start string) {
 150 | 		for d := start; ; {
 151 | 			dirs = append(dirs, d)
 152 | 			parent := filepath.Dir(d)
 153 | 			if parent == d {
 154 | 				break
 155 | 			}
 156 | 			d = parent
 157 | 		}
 158 | 	}
 159 | 	if wd, err := os.Getwd(); err == nil {
 160 | 		appendChain(wd)
 161 | 	}
 162 | 	if exe, err := os.Executable(); err == nil {
 163 | 		appendChain(filepath.Dir(exe))
 164 | 	}
 165 | 	return dirs
 166 | }
 167 | 
```

- **`loadDotEnv`** (130–143) — обходит кандидатов (см. `dotEnvSearchDirs`) и парсит **первый**
  найденный `.env`.
- **`dotEnvSearchDirs`** (147–167) — строит список каталогов: рабочая папка и папка исполняемого
  файла, **плюс все их родители** вверх до корня. Зачем: какой бы каталог ни был текущим при
  запуске, общий `.env` в корне репозитория будет найден — и все процессы получат **один и тот же
  `JWT_SECRET`** (расхождение секрета — типичная причина ошибки `invalid or expired token`).


```go
 169 | func parseDotEnv(content string) {
 170 | 	content = strings.TrimPrefix(content, "\ufeff") // strip a UTF-8 BOM if present
 171 | 	for _, line := range strings.Split(content, "\n") {
 172 | 		line = strings.TrimSpace(line)
 173 | 		if line == "" || strings.HasPrefix(line, "#") {
 174 | 			continue
 175 | 		}
 176 | 		line = strings.TrimPrefix(line, "export ")
 177 | 		idx := strings.Index(line, "=")
 178 | 		if idx <= 0 {
 179 | 			continue
 180 | 		}
 181 | 		key := strings.TrimSpace(line[:idx])
 182 | 		val := strings.TrimSpace(line[idx+1:])
 183 | 		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
 184 | 			val = val[1 : len(val)-1]
 185 | 		} else if i := strings.Index(val, " #"); i >= 0 {
 186 | 			val = strings.TrimSpace(val[:i])
 187 | 		}
 188 | 		if key == "" {
 189 | 			continue
 190 | 		}
 191 | 		if os.Getenv(key) == "" {
 192 | 			_ = os.Setenv(key, val)
 193 | 		}
 194 | 	}
 195 | }
```

- **`parseDotEnv`** (169–195) — построчный разбор `KEY=VALUE`: снимает UTF-8 BOM (170), пропускает
  пустые строки и комментарии `#`, понимает `export `, убирает кавычки вокруг значения и обрезает
  комментарий после ` #`. Устанавливает переменную **только если её ещё нет** (191–193).

---

### 3.3 `internal/database/database.go` — подключение к БД с ретраями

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

- **Строка 8, import с `_`** — «пустой импорт» драйвера `github.com/microsoft/go-mssqldb`:
  драйвер регистрирует себя в `database/sql` под именем `"sqlserver"`; его код напрямую не вызывается.
- **Строки 14–26 — цикл ретраев:** до **30 попыток** с паузой **2 секунды**. `sql.Open` почти никогда
  не падает (он не соединяется по-настоящему), поэтому реальную проверку даёт `db.Ping()`.
  Так сервис переживает медленный старт SQL Server (часто при `docker compose up`).
- **Строки 20–22 — настройки пула:** `SetMaxOpenConns(10)` — максимум 10 одновременных соединений,
  `SetMaxIdleConns(5)` — 5 простаивающих, `SetConnMaxLifetime(30 * time.Minute)` — соединение
  переиспользуется не дольше 30 минут (защита от «протухших» соединений).
- **Строка 27:** если за 30 попыток не вышло — возвращается ошибка `database not ready: ...`.

---

### 3.4 `internal/model/model.go` — структуры данных

```go
   1 | package model
   2 | 
   3 | import "time"
   4 | 
   5 | type User struct {
   6 | 	ID           int64     `json:"id"`
   7 | 	Email        string    `json:"email"`
   8 | 	PasswordHash string    `json:"-"`
   9 | 	FullName     string    `json:"full_name"`
  10 | 	Phone        string    `json:"phone"`
  11 | 	Role         string    `json:"role"`
  12 | 	CreatedAt    time.Time `json:"created_at"`
  13 | }
  14 | 
  15 | type RegisterRequest struct {
  16 | 	Email    string `json:"email"`
  17 | 	Password string `json:"password"`
  18 | 	FullName string `json:"full_name"`
  19 | 	Phone    string `json:"phone"`
  20 | }
  21 | 
  22 | type LoginRequest struct {
  23 | 	Email    string `json:"email"`
  24 | 	Password string `json:"password"`
  25 | }
  26 | 
  27 | type AuthResponse struct {
  28 | 	AccessToken  string `json:"access_token"`
  29 | 	RefreshToken string `json:"refresh_token"`
  30 | 	User         User   `json:"user"`
  31 | }
  32 | 
  33 | type RefreshRequest struct {
  34 | 	RefreshToken string `json:"refresh_token"`
  35 | }
  36 | 
  37 | type UpdateUserRequest struct {
  38 | 	FullName *string `json:"full_name"`
  39 | 	Phone    *string `json:"phone"`
  40 | 	Password *string `json:"password"`
  41 | }
  42 | 
  43 | type UpdateRoleRequest struct {
  44 | 	Role string `json:"role"`
  45 | }
  46 | 
  47 | type ListUsersResponse struct {
  48 | 	Items []User `json:"items"`
  49 | 	Total int    `json:"total"`
  50 | 	Page  int    `json:"page"`
  51 | 	Limit int    `json:"limit"`
  52 | }
```

- **`User` (5–13)** — сущность пользователя. Обрати внимание на строку 8:
  `PasswordHash string` с тегом `json:"-"` — **хеш пароля никогда не попадёт в JSON-ответ**.
  Это не «на всякий случай»: тег запрещает кодировщику `encoding/json` выводить поле вообще.
- **`RegisterRequest` (15–20)** — тело запроса регистрации (пароль приходит открытым — только здесь).
- **`LoginRequest` (22–25)** — тело входа.
- **`AuthResponse` (27–31)** — ответ 200/201: `access_token`, `refresh_token`, `user`.
- **`RefreshRequest` (33–35)** — тело `/auth/refresh`.
- **`UpdateUserRequest` (37–41)** — поля-**указатели** `*string`: `nil` = «поле не прислали, не трогать»,
  непустой указатель = «обновить». Это и есть механизм частичного (PATCH) обновления.
- **`UpdateRoleRequest` (43–45)** — тело смены роли.
- **`ListUsersResponse` (47–52)** — конверт списка: `items` + `total` + `page` + `limit` для пагинации.

---

### 3.5 `internal/repository/repository.go` — все SQL-запросы

#### Общая часть: `ErrNotFound`, конструктор

```go
   1 | package repository
   2 | 
   3 | import (
   4 | 	"context"
   5 | 	"database/sql"
   6 | 	"errors"
   7 | 	"fmt"
   8 | 	"strings"
   9 | 
  10 | 	"github.com/teashop/user-service/internal/model"
  11 | )
  12 | 
  13 | var ErrNotFound = errors.New("not found")
  14 | 
  15 | type Repository struct {
  16 | 	db *sql.DB
  17 | }
  18 | 
  19 | func New(db *sql.DB) *Repository {
  20 | 	return &Repository{db: db}
  21 | }
```

- **Строка 13 `var ErrNotFound`** — «доменная» ошибка. Репозиторий переводит в неё `sql.ErrNoRows`,
  чтобы хэндлеры отличали «пользователя нет» (404) от «упала база» (500) одной проверкой
  `errors.Is(err, repository.ErrNotFound)`.
- **Строки 15–21:** `Repository` — тонкая обёртка над пулом `*sql.DB`; `New` просто сохраняет его.

#### `CreateUser` — вставка с возвратом строки

```go
  23 | func (r *Repository) CreateUser(ctx context.Context, u model.User) (model.User, error) {
  24 | 	query := `
  25 | 		INSERT INTO dbo.users (email, password_hash, full_name, phone, role)
  26 | 		OUTPUT INSERTED.id, INSERTED.email, INSERTED.password_hash, INSERTED.full_name, INSERTED.phone, INSERTED.role, INSERTED.created_at
  27 | 		VALUES (@p1, @p2, @p3, @p4, @p5)`
  28 | 	err := r.db.QueryRowContext(ctx, query, u.Email, u.PasswordHash, u.FullName, u.Phone, u.Role).
  29 | 		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt)
  30 | 	if err != nil {
  31 | 		return model.User{}, err
  32 | 	}
  33 | 	return u, nil
  34 | }
```

- **Конструкция `OUTPUT INSERTED.id, ..., INSERTED.created_at`** (26–28) — фишка SQL Server:
  INSERT возвращает вставленную строку, и `QueryRowContext(...).Scan(...)` сразу читает её в структуру
  `u` — второй SELECT не нужен. Аргументы передаются **параметрами** `@p1..@p5` (защита от SQL-инъекций).
- **`Scan`** «раскладывает» колонки результата по полям структуры; `r.db` — это пул, а `ctx` несёт
  отмену запроса (если клиент отвалился — запрос прервётся).

#### `GetByEmail`, `GetByID` — поиск одной строки

```go
  36 | func (r *Repository) GetByEmail(ctx context.Context, email string) (model.User, error) {
  37 | 	query := `SELECT id, email, password_hash, full_name, phone, role, created_at FROM dbo.users WHERE email=@p1`
  38 | 	var u model.User
  39 | 	err := r.db.QueryRowContext(ctx, query, email).Scan(
  40 | 		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt)
  41 | 	if errors.Is(err, sql.ErrNoRows) {
  42 | 		return model.User{}, ErrNotFound
  43 | 	}
  44 | 	return u, err
  45 | }
  46 | 
  47 | func (r *Repository) GetByID(ctx context.Context, id int64) (model.User, error) {
  48 | 	query := `SELECT id, email, password_hash, full_name, phone, role, created_at FROM dbo.users WHERE id=@p1`
  49 | 	var u model.User
  50 | 	err := r.db.QueryRowContext(ctx, query, id).Scan(
  51 | 		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt)
  52 | 	if errors.Is(err, sql.ErrNoRows) {
  53 | 		return model.User{}, ErrNotFound
  54 | 	}
  55 | 	return u, err
  56 | }
```

- Обе функции одинаковы по форме: `QueryRowContext` + `Scan`. Важная строка —
  `if errors.Is(err, sql.ErrNoRows) { return model.User{}, ErrNotFound }`:
  «строки нет» превращается в доменную ошибку `ErrNotFound`.

#### `List` — список с фильтром и пагинацией

```go
  58 | func (r *Repository) List(ctx context.Context, role string, limit, offset int) ([]model.User, int, error) {
  59 | 	args := []any{}
  60 | 	where := ""
  61 | 	if role != "" {
  62 | 		args = append(args, role)
  63 | 		where = "WHERE role = @p1"
  64 | 	}
  65 | 
  66 | 	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM dbo.users %s", where)
  67 | 	var total int
  68 | 	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
  69 | 		return nil, 0, err
  70 | 	}
  71 | 
  72 | 	args = append(args, offset, limit)
  73 | 	query := fmt.Sprintf(`
  74 | 		SELECT id, email, password_hash, full_name, phone, role, created_at
  75 | 		FROM dbo.users %s
  76 | 		ORDER BY id DESC
  77 | 		OFFSET @p%d ROWS FETCH NEXT @p%d ROWS ONLY`, where, len(args)-1, len(args))
  78 | 
  79 | 	rows, err := r.db.QueryContext(ctx, query, args...)
  80 | 	if err != nil {
  81 | 		return nil, 0, err
  82 | 	}
  83 | 	defer rows.Close()
  84 | 
  85 | 	var users []model.User
  86 | 	for rows.Next() {
  87 | 		var u model.User
  88 | 		if err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt); err != nil {
  89 | 			return nil, 0, err
  90 | 		}
  91 | 		users = append(users, u)
  92 | 	}
  93 | 	return users, total, rows.Err()
  94 | }
```

- **Строки 61–65:** если передана роль — добавляется `WHERE role = @p1`; аргументы собираются в срез `args`.
- **Строки 66–70:** отдельный `COUNT(*)` — для поля `total` в ответе (клиент узнаёт, сколько страниц).
- **Строки 72–77:** основной запрос с **пагинацией** `ORDER BY id DESC OFFSET @pN ROWS FETCH NEXT @pM ROWS ONLY`
  (стандартный способ «страничной» выборки в SQL Server); номера `@p%d` вычисляются по длине `args`.
- **Строки 85–92:** цикл `rows.Next()` + `Scan` — чтение всех строк результата; `defer rows.Close()` —
  обязательное освобождение соединения.

#### `UpdateUser` — динамический частичный UPDATE

```go
  96 | func (r *Repository) UpdateUser(ctx context.Context, id int64, fullName, phone, passwordHash *string) (model.User, error) {
  97 | 	sets := []string{}
  98 | 	args := []any{}
  99 | 	idx := 1
 100 | 	if fullName != nil {
 101 | 		sets = append(sets, fmt.Sprintf("full_name=@p%d", idx))
 102 | 		args = append(args, *fullName)
 103 | 		idx++
 104 | 	}
 105 | 	if phone != nil {
 106 | 		sets = append(sets, fmt.Sprintf("phone=@p%d", idx))
 107 | 		args = append(args, *phone)
 108 | 		idx++
 109 | 	}
 110 | 	if passwordHash != nil {
 111 | 		sets = append(sets, fmt.Sprintf("password_hash=@p%d", idx))
 112 | 		args = append(args, *passwordHash)
 113 | 		idx++
 114 | 	}
 115 | 	if len(sets) == 0 {
 116 | 		return r.GetByID(ctx, id)
 117 | 	}
 118 | 	args = append(args, id)
 119 | 	query := fmt.Sprintf(`
 120 | 		UPDATE dbo.users SET %s
 121 | 		OUTPUT INSERTED.id, INSERTED.email, INSERTED.password_hash, INSERTED.full_name, INSERTED.phone, INSERTED.role, INSERTED.created_at
 122 | 		WHERE id=@p%d`,
 123 | 		strings.Join(sets, ", "), idx)
 124 | 
 125 | 	var u model.User
 126 | 	err := r.db.QueryRowContext(ctx, query, args...).Scan(
 127 | 		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt)
 128 | 	if errors.Is(err, sql.ErrNoRows) {
 129 | 		return model.User{}, ErrNotFound
 130 | 	}
 131 | 	return u, err
 132 | }
```

- **Строки 97–114:** конструируется `SET` **только из непустых полей**: нулевой указатель пропускается,
  ненулевой превращается в `full_name=@p1, phone=@p2, ...`. Если не передано ничего — просто вернуть
  пользователя (`GetByID`, 115–117). Номера параметров пересчитываются счётчиком `idx`.
- **Строки 119–123:** снова `OUTPUT INSERTED.*` — UPDATE возвращает обновлённую строку.
- **Строки 128–130:** `sql.ErrNoRows` → `ErrNotFound` (пользователь с таким id не найден).

#### `UpdateRole`, `Delete`

```go
 134 | func (r *Repository) UpdateRole(ctx context.Context, id int64, role string) (model.User, error) {
 135 | 	query := `
 136 | 		UPDATE dbo.users SET role=@p1
 137 | 		OUTPUT INSERTED.id, INSERTED.email, INSERTED.password_hash, INSERTED.full_name, INSERTED.phone, INSERTED.role, INSERTED.created_at
 138 | 		WHERE id=@p2`
 139 | 	var u model.User
 140 | 	err := r.db.QueryRowContext(ctx, query, role, id).Scan(
 141 | 		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt)
 142 | 	if errors.Is(err, sql.ErrNoRows) {
 143 | 		return model.User{}, ErrNotFound
 144 | 	}
 145 | 	return u, err
 146 | }
 147 | 
 148 | func (r *Repository) Delete(ctx context.Context, id int64) error {
 149 | 	res, err := r.db.ExecContext(ctx, `DELETE FROM dbo.users WHERE id=@p1`, id)
 150 | 	if err != nil {
 151 | 		return err
 152 | 	}
 153 | 	n, _ := res.RowsAffected()
 154 | 	if n == 0 {
 155 | 		return ErrNotFound
 156 | 	}
 157 | 	return nil
 158 | }
```

- **`UpdateRole` (134–146)** — тот же приём с `OUTPUT INSERTED.*`.
- **`Delete` (148–158)** — `ExecContext` + проверка `RowsAffected()`: 0 удалённых строк = пользователя
  не существовало → `ErrNotFound`.

---

### 3.6 `internal/handler/handler.go` — HTTP-хэндлеры, JWT, права ролей

Это самый большой файл. Разберём его сверху вниз.

#### Общая часть: структура `Handler`, claims, ключ контекста

```go
   1 | package handler
   2 | 
   3 | import (
   4 | 	"context"
   5 | 	"encoding/json"
   6 | 	"errors"
   7 | 	"net/http"
   8 | 	"net/mail"
   9 | 	"strconv"
  10 | 	"strings"
  11 | 	"time"
  12 | 
  13 | 	"github.com/go-chi/chi/v5"
  14 | 	"github.com/golang-jwt/jwt/v5"
  15 | 	"golang.org/x/crypto/bcrypt"
  16 | 
  17 | 	"github.com/teashop/user-service/internal/model"
  18 | 	"github.com/teashop/user-service/internal/repository"
  19 | )
  20 | 
  21 | type Handler struct {
  22 | 	repo      *repository.Repository
  23 | 	jwtSecret []byte
  24 | }
  25 | 
  26 | func New(repo *repository.Repository, jwtSecret string) *Handler {
  27 | 	return &Handler{repo: repo, jwtSecret: []byte(jwtSecret)}
  28 | }
  29 | 
  30 | type ctxKey string
  31 | 
  32 | const userCtxKey ctxKey = "user"
  33 | 
  34 | type Claims struct {
  35 | 	UserID int64  `json:"user_id"`
  36 | 	Role   string `json:"role"`
  37 | 	Email  string `json:"email"`
  38 | 	Type   string `json:"type"` // "access" or "refresh"
  39 | 	jwt.RegisteredClaims
  40 | }
```

- **`Handler` (21–24)** — несёт два поля: репозиторий и `jwtSecret []byte` (секрет для подписи/проверки JWT).
- **`New` (26–28)** — конструктор: секрет превращается в байты.
- **`ctxKey` / `userCtxKey` (30–32)** — собственный тип ключа контекста: так исключаются случайные
  коллизии с чужими ключами внутри `context.Context`.
- **`Claims` (34–40)** — содержимое JWT: свои поля (`user_id`, `role`, `email`, `type`) плюс встроенные
  `jwt.RegisteredClaims` (`exp`, `iat`, `sub`). Поле `Type` различает **access** и **refresh** токены.

#### `Register` — регистрация

```go
  42 | func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
  43 | 	var req model.RegisterRequest
  44 | 	if err := decodeJSON(r, &req); err != nil {
  45 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
  46 | 		return
  47 | 	}
  48 | 	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
  49 | 	req.FullName = strings.TrimSpace(req.FullName)
  50 | 	req.Phone = strings.TrimSpace(req.Phone)
  51 | 	if req.Email == "" || req.Password == "" || req.FullName == "" {
  52 | 		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "email, password and full_name are required")
  53 | 		return
  54 | 	}
  55 | 	if !isValidEmail(req.Email) {
  56 | 		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid email format")
  57 | 		return
  58 | 	}
  59 | 	if len(req.Password) < 6 {
  60 | 		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "password must be at least 6 characters")
  61 | 		return
  62 | 	}
  63 | 
  64 | 	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
  65 | 	if err != nil {
  66 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to hash password")
  67 | 		return
  68 | 	}
  69 | 
  70 | 	user, err := h.repo.CreateUser(r.Context(), model.User{
  71 | 		Email:        req.Email,
  72 | 		PasswordHash: string(hash),
  73 | 		FullName:     req.FullName,
  74 | 		Phone:        req.Phone,
  75 | 		Role:         "customer",
  76 | 	})
  77 | 	if err != nil {
  78 | 		errMsg := strings.ToLower(err.Error())
  79 | 		if strings.Contains(errMsg, "duplicate") || strings.Contains(errMsg, "unique") || strings.Contains(errMsg, "2627") || strings.Contains(errMsg, "2601") {
  80 | 			writeError(w, http.StatusConflict, "EMAIL_EXISTS", "user with this email already exists")
  81 | 			return
  82 | 		}
  83 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create user")
  84 | 		return
  85 | 	}
  86 | 
  87 | 	access, refresh, err := h.generateTokens(user)
  88 | 	if err != nil {
  89 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to generate tokens")
  90 | 		return
  91 | 	}
  92 | 
  93 | 	writeJSON(w, http.StatusCreated, model.AuthResponse{AccessToken: access, RefreshToken: refresh, User: user})
  94 | }
```

- **44–47:** декодирование JSON (`decodeJSON` — см. хелперы: лимит 1 МБ, запрет неизвестных полей);
  при ошибке — 400 `BAD_REQUEST`.
- **48–54:** нормализация (email → нижний регистр, trim) и проверка обязательных полей.
- **55–62:** валидация формата email (`net/mail`) и длины пароля **≥ 6 символов**.
- **64–69:** `bcrypt.GenerateFromPassword(..., bcrypt.DefaultCost)` — хеширование; `DefaultCost = 10`
  — «стоимость» (2^10 итераций), баланс между скоростью и стойкостью к перебору.
- **71–77:** пользователь создаётся **всегда** с ролью `customer` — зарегистрироваться админом через API
  нельзя (админ появляется только seed-скриптом или сменой роли).
- **78–86:** дубликат email ловится по тексту ошибки драйвера и кодам SQL Server **2627/2601**
  (нарушение UNIQUE) → 409 `EMAIL_EXISTS`. Остальные ошибки → 500.
- **88–94:** генерация пары токенов; ответ **201 Created** с `AuthResponse`.

#### `Login` — вход

```go
  96 | func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
  97 | 	var req model.LoginRequest
  98 | 	if err := decodeJSON(r, &req); err != nil {
  99 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
 100 | 		return
 101 | 	}
 102 | 	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
 103 | 	if req.Email == "" || req.Password == "" {
 104 | 		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "email and password are required")
 105 | 		return
 106 | 	}
 107 | 
 108 | 	user, err := h.repo.GetByEmail(r.Context(), req.Email)
 109 | 	if err != nil {
 110 | 		if errors.Is(err, repository.ErrNotFound) {
 111 | 			writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid email or password")
 112 | 			return
 113 | 		}
 114 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get user")
 115 | 		return
 116 | 	}
 117 | 
 118 | 	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
 119 | 		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid email or password")
 120 | 		return
 121 | 	}
 122 | 
 123 | 	access, refresh, err := h.generateTokens(user)
 124 | 	if err != nil {
 125 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to generate tokens")
 126 | 		return
 127 | 	}
 128 | 
 129 | 	writeJSON(w, http.StatusOK, model.AuthResponse{AccessToken: access, RefreshToken: refresh, User: user})
 130 | }
```

- **108–116:** `GetByEmail`; если `ErrNotFound` — 401 `INVALID_CREDENTIALS`.
- **118–121:** `bcrypt.CompareHashAndPassword(user.PasswordHash, req.Password)` — единственная
  правильная проверка bcrypt (сравнивает пароль с хешом со встроенной солью).
- **Ключевой момент (111 и 119):** и «email не найден», и «пароль не подошёл» дают **один и тот же
  ответ 401 `INVALID_CREDENTIALS`** с одной и той же формулировкой — чтобы по разнице ответов нельзя
  было перебрать, какие email зарегистрированы (защита от user enumeration).
- **123–129:** успех → пара токенов → 200 с пользователем.

#### `Refresh` — обновление токенов

```go
 132 | func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
 133 | 	var req model.RefreshRequest
 134 | 	if err := decodeJSON(r, &req); err != nil {
 135 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
 136 | 		return
 137 | 	}
 138 | 	if req.RefreshToken == "" {
 139 | 		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "refresh_token is required")
 140 | 		return
 141 | 	}
 142 | 
 143 | 	claims, err := h.parseToken(req.RefreshToken)
 144 | 	if err != nil || claims.Type != "refresh" {
 145 | 		writeError(w, http.StatusUnauthorized, "INVALID_TOKEN", "invalid refresh token")
 146 | 		return
 147 | 	}
 148 | 
 149 | 	user, err := h.repo.GetByID(r.Context(), claims.UserID)
 150 | 	if err != nil {
 151 | 		writeError(w, http.StatusUnauthorized, "INVALID_TOKEN", "user not found")
 152 | 		return
 153 | 	}
 154 | 
 155 | 	access, refresh, err := h.generateTokens(user)
 156 | 	if err != nil {
 157 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to generate tokens")
 158 | 		return
 159 | 	}
 160 | 	writeJSON(w, http.StatusOK, map[string]string{"access_token": access, "refresh_token": refresh})
 161 | }
```

- **143–147:** `parseToken` проверяет подпись, а затем **обязательно** `claims.Type != "refresh"`:
  access-токеном получить новые токены **нельзя** (иначе долгоживущий refresh стал бы не нужен).
- **149–153:** пользователь перепроверяется в БД (его могли удалить/изменить).
- **155–160:** выдаётся новая пара токенов.

#### `Logout`, `Me`

```go
 163 | func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
 164 | 	// JWTs are stateless: the client must discard the tokens. In production, blacklist refresh tokens.
 165 | 	writeJSON(w, http.StatusOK, map[string]string{"message": "logged out"})
 166 | }
 167 | 
 168 | func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
 169 | 	claims := claimsFromContext(r.Context())
 170 | 	if claims == nil {
 171 | 		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
 172 | 		return
 173 | 	}
 174 | 	user, err := h.repo.GetByID(r.Context(), claims.UserID)
 175 | 	if err != nil {
 176 | 		writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
 177 | 		return
 178 | 	}
 179 | 	writeJSON(w, http.StatusOK, user)
 180 | }
```

- **`Logout` (163–166):** JWT **stateless** — сервер не хранит сессий, поэтому «выход» = клиент
  выбрасывает токены. Комментарий в коде честно говорит: в продакшене нужен blacklist refresh-токенов.
- **`Me` (168–180):** claims берутся **из контекста** (их положил туда middleware), затем `GetByID` —
  свежие данные профиля из БД.

#### `ListUsers`, `GetUser` — чтение (админ/менеджер)

```go
 182 | func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
 183 | 	claims := claimsFromContext(r.Context())
 184 | 	if claims == nil || claims.Role != "admin" {
 185 | 		writeError(w, http.StatusForbidden, "FORBIDDEN", "admin only")
 186 | 		return
 187 | 	}
 188 | 	page, limit := parsePagination(r)
 189 | 	offset := (page - 1) * limit
 190 | 	role := r.URL.Query().Get("role")
 191 | 	if role != "" && role != "customer" && role != "manager" && role != "admin" {
 192 | 		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "role filter must be customer, manager or admin")
 193 | 		return
 194 | 	}
 195 | 	users, total, err := h.repo.List(r.Context(), role, limit, offset)
 196 | 	if err != nil {
 197 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list users")
 198 | 		return
 199 | 	}
 200 | 	if users == nil {
 201 | 		users = []model.User{}
 202 | 	}
 203 | 	writeJSON(w, http.StatusOK, model.ListUsersResponse{Items: users, Total: total, Page: page, Limit: limit})
 204 | }
 205 | 
 206 | func (h *Handler) GetUser(w http.ResponseWriter, r *http.Request) {
 207 | 	claims := claimsFromContext(r.Context())
 208 | 	if claims == nil || (claims.Role != "admin" && claims.Role != "manager") {
 209 | 		writeError(w, http.StatusForbidden, "FORBIDDEN", "admin or manager only")
 210 | 		return
 211 | 	}
 212 | 	id, err := parseID(r)
 213 | 	if err != nil {
 214 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid user id")
 215 | 		return
 216 | 	}
 217 | 	user, err := h.repo.GetByID(r.Context(), id)
 218 | 	if err != nil {
 219 | 		if errors.Is(err, repository.ErrNotFound) {
 220 | 			writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
 221 | 			return
 222 | 		}
 223 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get user")
 224 | 		return
 225 | 	}
 226 | 	writeJSON(w, http.StatusOK, user)
 227 | }
 228 | 
 229 | // GetUserInternal is used by other services to check that a user exists.
```

- **`ListUsers` (182–204):** строго `claims.Role != "admin"` → 403 `FORBIDDEN`. Пагинация
  (`parsePagination`: page ≥ 1, limit 1..100, по умолчанию 20) и опциональный фильтр `?role=`
  со списком допустимых значений. Ответ всегда с `items` (даже пустой срез, а не `null`).
- **`GetUser` (206–229):** доступно ролям **admin и manager**; `parseID` вытаскивает id из URL
  (`/users/{id}`), `ErrNotFound` → 404.

#### `GetUserInternal` — служебный эндпоинт

```go
 231 | func (h *Handler) GetUserInternal(w http.ResponseWriter, r *http.Request) {
 232 | 	id, err := parseID(r)
 233 | 	if err != nil {
 234 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid user id")
 235 | 		return
 236 | 	}
 237 | 	user, err := h.repo.GetByID(r.Context(), id)
 238 | 	if err != nil {
 239 | 		if errors.Is(err, repository.ErrNotFound) {
 240 | 			writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
 241 | 			return
 242 | 		}
 243 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get user")
 244 | 		return
 245 | 	}
 246 | 	writeJSON(w, http.StatusOK, map[string]any{"id": user.ID, "email": user.Email, "full_name": user.FullName, "role": user.Role})
 247 | }
```

- Используется другими сервисами, чтобы проверить «существует ли пользователь». **Без JWT** —
  ведь это машинный вызов; защита здесь другая: шлюз **не публикует** пути с `/internal`
  (внешний запрос получит 404). Наружу уходит усечённый набор полей: id, email, full_name, role.

#### `UpdateUser` — частичное обновление профиля

```go
 249 | func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
 250 | 	claims := claimsFromContext(r.Context())
 251 | 	if claims == nil {
 252 | 		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
 253 | 		return
 254 | 	}
 255 | 	id, err := parseID(r)
 256 | 	if err != nil {
 257 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid user id")
 258 | 		return
 259 | 	}
 260 | 	if !canModifyUser(claims, id) {
 261 | 		writeError(w, http.StatusForbidden, "FORBIDDEN", "you cannot modify this user")
 262 | 		return
 263 | 	}
 264 | 
 265 | 	var req model.UpdateUserRequest
 266 | 	if err := decodeJSON(r, &req); err != nil {
 267 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
 268 | 		return
 269 | 	}
 270 | 	var passwordHash *string
 271 | 	if req.Password != nil {
 272 | 		if len(*req.Password) < 6 {
 273 | 			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "password must be at least 6 characters")
 274 | 			return
 275 | 		}
 276 | 		hash, err := bcrypt.GenerateFromPassword([]byte(*req.Password), bcrypt.DefaultCost)
 277 | 		if err != nil {
 278 | 			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to hash password")
 279 | 			return
 280 | 		}
 281 | 		s := string(hash)
 282 | 		passwordHash = &s
 283 | 	}
 284 | 
 285 | 	user, err := h.repo.UpdateUser(r.Context(), id, req.FullName, req.Phone, passwordHash)
 286 | 	if err != nil {
 287 | 		if errors.Is(err, repository.ErrNotFound) {
 288 | 			writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
 289 | 			return
 290 | 		}
 291 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update user")
 292 | 		return
 293 | 	}
 294 | 	writeJSON(w, http.StatusOK, user)
 295 | }
```

- **260–263:** право на изменение проверяет `canModifyUser` (см. ниже): **себя** может менять
  любой, **другого** — только admin. Нет прав → 403.
- **270–283:** если прислали пароль — проверка длины и **новый bcrypt-хеш**; в репозиторий уходит уже хеш.
- **285–293:** `UpdateUser` репозитория возвращает обновлённого пользователя; `ErrNotFound` → 404.

#### `UpdateUserRole` — смена роли (только админ)

```go
 297 | func (h *Handler) UpdateUserRole(w http.ResponseWriter, r *http.Request) {
 298 | 	claims := claimsFromContext(r.Context())
 299 | 	if claims == nil || claims.Role != "admin" {
 300 | 		writeError(w, http.StatusForbidden, "FORBIDDEN", "admin only")
 301 | 		return
 302 | 	}
 303 | 	id, err := parseID(r)
 304 | 	if err != nil {
 305 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid user id")
 306 | 		return
 307 | 	}
 308 | 	var req model.UpdateRoleRequest
 309 | 	if err := decodeJSON(r, &req); err != nil {
 310 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
 311 | 		return
 312 | 	}
 313 | 	switch req.Role {
 314 | 	case "customer", "manager", "admin":
 315 | 	default:
 316 | 		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "role must be customer, manager or admin")
 317 | 		return
 318 | 	}
 319 | 	if claims.UserID == id && req.Role != "admin" {
 320 | 		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "cannot demote yourself; ask another admin")
 321 | 		return
 322 | 	}
 323 | 	user, err := h.repo.UpdateRole(r.Context(), id, req.Role)
 324 | 	if err != nil {
 325 | 		if errors.Is(err, repository.ErrNotFound) {
 326 | 			writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
 327 | 			return
 328 | 		}
 329 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update role")
 330 | 		return
 331 | 	}
 332 | 	writeJSON(w, http.StatusOK, user)
 333 | }
```

- **299–302:** только `admin`; **313–318:** роль из белого списка (`customer/manager/admin`).
- **319–322 — бизнес-правило:** админ **не может понизить сам себя** (`claims.UserID == id && role != "admin"`):
  защита от ситуации «в магазине не осталось ни одного админа».

#### `DeleteUser` — удаление (только админ)

```go
 335 | func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
 336 | 	claims := claimsFromContext(r.Context())
 337 | 	if claims == nil || claims.Role != "admin" {
 338 | 		writeError(w, http.StatusForbidden, "FORBIDDEN", "admin only")
 339 | 		return
 340 | 	}
 341 | 	id, err := parseID(r)
 342 | 	if err != nil {
 343 | 		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid user id")
 344 | 		return
 345 | 	}
 346 | 	if claims.UserID == id {
 347 | 		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "you cannot delete your own account")
 348 | 		return
 349 | 	}
 350 | 	target, err := h.repo.GetByID(r.Context(), id)
 351 | 	if err != nil {
 352 | 		if errors.Is(err, repository.ErrNotFound) {
 353 | 			writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
 354 | 			return
 355 | 		}
 356 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get user")
 357 | 		return
 358 | 	}
 359 | 	if target.Role == "admin" {
 360 | 		writeError(w, http.StatusConflict, "ADMIN_PROTECTED", "cannot delete an admin; change the role first")
 361 | 		return
 362 | 	}
 363 | 	if err := h.repo.Delete(r.Context(), id); err != nil {
 364 | 		if errors.Is(err, repository.ErrNotFound) {
 365 | 			writeError(w, http.StatusNotFound, "NOT_FOUND", "user not found")
 366 | 			return
 367 | 		}
 368 | 		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete user")
 369 | 		return
 370 | 	}
 371 | 	writeJSON(w, http.StatusOK, map[string]string{"message": "user deleted"})
 372 | }
 373 | 
```

- **337–339:** только `admin`; **346–349 — нельзя удалить самого себя** (страховка от выстрела в ногу).
- **350–362:** целевой пользователь загружается; если это **admin** → 409 `ADMIN_PROTECTED`
  («сначала смените ему роль») — из системы нельзя удалить всех администраторов.
- **363–371:** удаление; `ErrNotFound` → 404.

#### `canModifyUser` — таблица прав на изменение

```go
 375 | func canModifyUser(claims *Claims, targetID int64) bool {
 376 | 	if claims.Role == "admin" {
 377 | 		return true
 378 | 	}
 379 | 	if claims.UserID == targetID {
 380 | 		return true
 381 | 	}
 382 | 	return false
 383 | }
 384 | 
 385 | // --- auth middleware ---
```

Правило в двух строках: **admin** может изменить кого угодно; остальные — **только себя**.

#### `AuthMiddleware` — проверка JWT на каждом защищённом запросе

```go
 387 | func (h *Handler) AuthMiddleware(next http.Handler) http.Handler {
 388 | 	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
 389 | 		auth := r.Header.Get("Authorization")
 390 | 		if !strings.HasPrefix(auth, "Bearer ") {
 391 | 			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing bearer token")
 392 | 			return
 393 | 		}
 394 | 		tokenStr := strings.TrimPrefix(auth, "Bearer ")
 395 | 		claims, err := h.parseToken(tokenStr)
 396 | 		if err != nil || claims.Type != "access" {
 397 | 			writeError(w, http.StatusUnauthorized, "INVALID_TOKEN", "invalid or expired token")
 398 | 			return
 399 | 		}
 400 | 		ctx := context.WithValue(r.Context(), userCtxKey, claims)
 401 | 		next.ServeHTTP(w, r.WithContext(ctx))
 402 | 	})
 403 | }
```

- **389–393:** обязателен заголовок `Authorization: Bearer <token>`, иначе 401.
- **394–398:** `parseToken` проверяет подпись, затем **`claims.Type != "access"`** — refresh-токеном
  пользоваться API нельзя; любая ошибка → 401 `INVALID_TOKEN`.
- **400–401:** claims кладутся в контекст (`context.WithValue`), запрос с новым контекстом уходит в
  хэндлер — там права читаются одной строкой `claimsFromContext(r.Context())`.

#### `generateTokens` — выпуск пары токенов

```go
 405 | func (h *Handler) generateTokens(user model.User) (string, string, error) {
 406 | 	access := Claims{
 407 | 		UserID: user.ID,
 408 | 		Role:   user.Role,
 409 | 		Email:  user.Email,
 410 | 		Type:   "access",
 411 | 		RegisteredClaims: jwt.RegisteredClaims{
 412 | 			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
 413 | 			IssuedAt:  jwt.NewNumericDate(time.Now()),
 414 | 			Subject:   strconv.FormatInt(user.ID, 10),
 415 | 		},
 416 | 	}
 417 | 	refresh := Claims{
 418 | 		UserID: user.ID,
 419 | 		Role:   user.Role,
 420 | 		Email:  user.Email,
 421 | 		Type:   "refresh",
 422 | 		RegisteredClaims: jwt.RegisteredClaims{
 423 | 			ExpiresAt: jwt.NewNumericDate(time.Now().Add(7 * 24 * time.Hour)),
 424 | 			IssuedAt:  jwt.NewNumericDate(time.Now()),
 425 | 			Subject:   strconv.FormatInt(user.ID, 10),
 426 | 		},
 427 | 	}
 428 | 	accessToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, access).SignedString(h.jwtSecret)
 429 | 	if err != nil {
 430 | 		return "", "", err
 431 | 	}
 432 | 	refreshToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, refresh).SignedString(h.jwtSecret)
 433 | 	if err != nil {
 434 | 		return "", "", err
 435 | 	}
 436 | 	return accessToken, refreshToken, nil
 437 | }
```

- **406–427 — два набора claims:** access — `ExpiresAt = now + 24h`, refresh — `now + 7 * 24h`;
  оба несут `Subject = id пользователя`, `IssuedAt = now`, и различаются полем `Type`.
- **428–435:** подпись `jwt.NewWithClaims(jwt.SigningMethodHS256, ...).SignedString(h.jwtSecret)` —
  HS256 = HMAC-SHA256 с общим секретом. На выходе две строки — «точка.точка.подпись».

#### `parseToken` — проверка и разбор токена

```go
 439 | func (h *Handler) parseToken(tokenStr string) (*Claims, error) {
 440 | 	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(token *jwt.Token) (interface{}, error) {
 441 | 		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
 442 | 			return nil, jwt.ErrSignatureInvalid
 443 | 		}
 444 | 		return h.jwtSecret, nil
 445 | 	})
 446 | 	if err != nil {
 447 | 		return nil, err
 448 | 	}
 449 | 	claims, ok := token.Claims.(*Claims)
 450 | 	if !ok || !token.Valid {
 451 | 		return nil, errors.New("invalid token")
 452 | 	}
 453 | 	return claims, nil
 454 | }
```

- **440–445:** `jwt.ParseWithClaims` с callback-ом, который **требует HMAC-метод подписи**
  (`token.Method.(*jwt.SigningMethodHMAC)`). Это защита от атаки подмены алгоритма
  (класс `alg: none` / подделка RS256→HS256): не-HMAC токен отклоняется до проверки секрета.
- **449–453:** claims приводятся к `*Claims` и проверяется `token.Valid`.

#### `claimsFromContext` и хелперы

```go
 456 | func claimsFromContext(ctx context.Context) *Claims {
 457 | 	v := ctx.Value(userCtxKey)
 458 | 	if v == nil {
 459 | 		return nil
 460 | 	}
 461 | 	claims, _ := v.(*Claims)
 462 | 	return claims
 463 | }
 464 | 
 465 | // --- helpers ---
 466 | 
 467 | func parseID(r *http.Request) (int64, error) {
 468 | 	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
 469 | 	if err != nil || id <= 0 {
 470 | 		return 0, errors.New("invalid id")
 471 | 	}
 472 | 	return id, nil
 473 | }
 474 | 
 475 | func parsePagination(r *http.Request) (int, int) {
 476 | 	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
 477 | 	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
 478 | 	if page < 1 {
 479 | 		page = 1
 480 | 	}
 481 | 	if limit < 1 || limit > 100 {
 482 | 		limit = 20
 483 | 	}
 484 | 	return page, limit
 485 | }
 486 | 
 487 | func isValidEmail(s string) bool {
 488 | 	addr, err := mail.ParseAddress(s)
 489 | 	return err == nil && addr.Address == s
 490 | }
 491 | 
 492 | func decodeJSON(r *http.Request, dst any) error {
 493 | 	body := http.MaxBytesReader(nil, r.Body, 1<<20)
 494 | 	dec := json.NewDecoder(body)
 495 | 	dec.DisallowUnknownFields()
 496 | 	return dec.Decode(dst)
 497 | }
 498 | 
 499 | func writeJSON(w http.ResponseWriter, status int, v any) {
 500 | 	w.Header().Set("Content-Type", "application/json")
 501 | 	w.WriteHeader(status)
 502 | 	_ = json.NewEncoder(w).Encode(v)
 503 | }
 504 | 
 505 | func writeError(w http.ResponseWriter, status int, code, message string) {
 506 | 	writeJSON(w, status, map[string]any{
 507 | 		"error": map[string]string{
 508 | 			"code":    code,
 509 | 			"message": message,
 510 | 		},
 511 | 	})
```

- **`claimsFromContext` (456–465):** достаёт `*Claims` из контекста запроса (безопасное приведение типа).
- **`parseID` (467–473):** `chi.URLParam(r, "id")` — параметр из пути `/users/{id}`; `id` должен быть
  положительным числом.
- **`parsePagination` (475–485):** `page` и `limit` из query-строки, с дефолтами и ограничением limit ≤ 100.
- **`isValidEmail` (487–490):** `net/mail.ParseAddress` + строгое совпадение (чтобы не пролезало
  что-то вроде `"Name" <a@b.c>`).
- **`decodeJSON` (492–497):** `http.MaxBytesReader` ограничивает тело **1 МБ** (защита от раздувания
  памяти), `DisallowUnknownFields` — строгий JSON: лишние поля = ошибка 400 (ловит опечатки клиента).
- **`writeJSON` (499–503):** универсальный ответ: заголовок `Content-Type: application/json` + кодировщик.
- **`writeError` (505–511):** единый формат ошибок проекта:
  `{"error": {"code": "VALIDATION_ERROR", "message": "..."}}` — клиент различает ошибки по `code`.

---

### 3.7 `migrations/001_init.sql` — схема базы данных

```sql
   1 | -- =============================================
   2 | -- user_db: a separate database for user-service
   3 | -- SQL Server (SSMS 21)
   4 | -- =============================================
   5 | 
   6 | IF DB_ID(N'user_db') IS NULL
   7 | BEGIN
   8 |     CREATE DATABASE [user_db];
   9 | END;
  10 | GO
  11 | 
  12 | USE [user_db];
  13 | GO
  14 | 
  15 | IF OBJECT_ID(N'dbo.users', N'U') IS NULL
  16 | BEGIN
  17 |     CREATE TABLE dbo.users (
  18 |         id            BIGINT IDENTITY(1,1) NOT NULL CONSTRAINT PK_users PRIMARY KEY,
  19 |         email         NVARCHAR(255) NOT NULL,
  20 |         password_hash NVARCHAR(255) NOT NULL,
  21 |         full_name     NVARCHAR(100) NOT NULL,
  22 |         phone         NVARCHAR(20) NULL,
  23 |         role          NVARCHAR(20) NOT NULL CONSTRAINT DF_users_role DEFAULT N'customer',
  24 |         created_at    DATETIME2(0)  NOT NULL CONSTRAINT DF_users_created_at DEFAULT SYSUTCDATETIME(),
  25 |         CONSTRAINT UQ_users_email UNIQUE (email),
  26 |         CONSTRAINT CK_users_role CHECK (role IN (N'customer', N'manager', N'admin'))
  27 |     );
  28 | 
  29 |     CREATE INDEX IX_users_role ON dbo.users(role);
  30 | END;
  31 | GO
  32 | 
  33 | -- Seed admin (password: admin123)
  34 | IF NOT EXISTS (SELECT 1 FROM dbo.users WHERE email = N'admin@teashop.local')
  35 | BEGIN
  36 |     INSERT INTO dbo.users (email, password_hash, full_name, phone, role)
  37 |     VALUES (
  38 |         N'admin@teashop.local',
  39 |         N'$2a$10$vMsBgEjyb49QCfTKwvlCOOqUSiXkJSY/NC.CcdHpNUiE.whXVJfqi',
  40 |         N'Administrator',
  41 |         N'+70000000000',
  42 |         N'admin'
  43 |     );
  44 | END;
  45 | GO
```

- **6–10:** `IF DB_ID(N'user_db') IS NULL CREATE DATABASE` — идемпотентность: повторный запуск безопасен.
- **15–29 — таблица `dbo.users`:**
  - `BIGINT IDENTITY(1,1)` — автонумерация, это первичный ключ (`PK_users`);
  - `UQ_users_email` — **UNIQUE** по email (логин не может повторяться);
  - `CK_users_role` — **CHECK**: роль строго из набора `customer / manager / admin`;
  - `DF_users_role`, `DF_users_created_at` — значения по умолчанию; время пишется через `SYSUTCDATETIME()` (UTC).
- **29 `CREATE INDEX IX_users_role`** — индекс **не про безопасность**, а про **производительность**:
  выборки и фильтры по роли (`WHERE role = ...`) не будут сканировать всю таблицу. Защиту от
  несанкционированной смены данных обеспечивают JWT и проверки ролей в коде, а не индекс.
- **34–44 — seed-администратор:** `admin@teashop.local` / `admin123` — в базу сразу пишется **bcrypt-хеш**
  пароля (открытый пароль нигде не хранится). Условие `IF NOT EXISTS` — тоже идемпотентность.

---

## 4. Как user-service общается с другими сервисами и хранилищем

```text
                 +-------------------+
  /api/auth/* -->|   API Gateway     |---- идентичная копия запроса ----> user-service (8081)
  /api/users/*   |   (8080)          |<--- JSON: токены / пользователи ---+
                 +-------------------+
                                                    ^
   другие сервисы (order, review, ...)              |
   GET /api/internal/users/{id}  --------------------+   (напрямую, мимо шлюза)

   user-service ---- SQL ----> user_db (dbo.users)       (больше никуда не ходит)
```

- **Входящие:** почти всё — через шлюз (он же проверяет JWT первым); служебный
  `GET /api/internal/users/{id}` — напрямую от других сервисов.
- **Исходящие:** только SQL в свою `user_db`. В отличие от cart-service, user-service **никого
  не вызывает** — он самодостаточен.
- **Почему `/internal` скрыты на шлюзе:** это служебный API **без пользовательской авторизации**
  (его зовут программы, а не люди). Если бы он был доступен извне, любой смог бы, например,
  выкачивать данные пользователей без токена. Это защита от **обхода авторизации**, а не от
  SQL-инъекций (от инъекций защищают параметризованные запросы в репозитории).

---

## 5. Аутентификация: JWT — единый секрет, два типа токенов

| | Access-токен | Refresh-токен |
|---|---|---|
| **Для чего** | «пропуск» на каждый защищённый запрос | обновление пары токенов |
| **Срок жизни** | 24 часа | 7 дней |
| **Поле `type`** | `"access"` | `"refresh"` |
| **Где принимается** | все `/api/users/*`, `/auth/me`, `/auth/logout` (+ аналогично все сервисы) | только `POST /api/auth/refresh` |
| **Подпись** | HS256 (HMAC-SHA256), общий `JWT_SECRET` | HS256 (HMAC-SHA256), общий `JWT_SECRET` |

Правила, которые стоит помнить на экзамене:

1. **Секрет один на все процессы.** Шлюз и каждый сервис подписывают/проверяют токены одним
   `JWT_SECRET`. Разные секреты = валидный токен вдруг отклоняется ошибкой `invalid or expired token`.
   Поэтому `.env` ищется рекурсивно и от рабочей папки, и от папки исполняемого файла.
2. **Двойная проверка (defense-in-depth).** Шлюз проверяет подпись, сервис проверяет **подпись и тип
   токена** заново: скомпрометированный шлюз не даст обмануть сервис.
3. **Пароль хранится только как bcrypt-хеш** (`$2a$10$...`, со встроенной солью), в JSON не выводится
   (`json:"-"`), сравнивается только через `bcrypt.CompareHashAndPassword`.
4. **Refresh нельзя использовать как access и наоборот** — проверяется поле `type` в claims.
5. **Проверка алгоритма подписи** (`SigningMethodHMAC`) закрывает атаку подмены алгоритма JWT.

---

## 6. Эндпоинты и правила доступа (шлюз: `http://localhost:8080/api`)

| Метод и путь | Кто может | Что делает | Коды ошибок |
|---|---|---|---|
| `POST /auth/register` | все (гость) | регистрация, всегда роль `customer` | 400 VALIDATION_ERROR, 409 EMAIL_EXISTS |
| `POST /auth/login` | все | вход, выдача пары токенов | 401 INVALID_CREDENTIALS |
| `POST /auth/refresh` | обладатель refresh | новая пара токенов | 401 INVALID_TOKEN |
| `POST /auth/logout` | с access-токеном | «выход» (клиент выбрасывает токены) | 401 |
| `GET /auth/me` | с access-токеном | текущий профиль | 401, 404 |
| `GET /users` | admin | список + пагинация + фильтр `?role=` | 403 FORBIDDEN |
| `GET /users/{id}` | admin, manager | карточка пользователя | 403, 404 |
| `PATCH /users/{id}` | сам пользователь или admin | частичное обновление (имя/телефон/пароль) | 403, 404 |
| `PATCH /users/{id}/role` | admin | смена роли; нельзя понизить себя | 400, 403, 404 |
| `DELETE /users/{id}` | admin | удаление; нельзя удалить себя и админа | 400, 403, 404, 409 ADMIN_PROTECTED |
| `GET /internal/users/{id}` | сервисы (мимо шлюза) | проверка существования пользователя | 404 |

Формат любой ошибки — `{"error": {"code": "...", "message": "..."}}`.

---

## 7. Одностраничное резюме для выступления

«**user-service** — микросервис идентификации нашего магазина на порту 8081 со своей базой
`user_db` и одной таблицей `users`. Он построен по слоям: `config` собирает конфигурацию и
строку подключения (с рекурсивным поиском `.env`, чтобы у всех процессов был один `JWT_SECRET`),
`database` открывает пул соединений с SQL Server с ретраями, `repository` выполняет
параметризованные SQL-запросы (вставки и обновления возвращают строку через `OUTPUT INSERTED`),
а `handler` содержит HTTP-логику: регистрацию и вход с bcrypt-хешированием паролей, выдачу
пары JWT-токенов (access на 24 часа и refresh на 7 дней, подпись HS256), middleware-проверку
токена на каждом защищённом запросе и ролевые ограничения — customer, manager и admin.
Отдельно заложены бизнес-правила безопасности: нельзя удалить самого себя, нельзя удалить
администратора, нельзя понизить самого себя, регистрация всегда создаёт покупателя, а
одинаковый ответ на неверный пароль и неизвестный email не даёт перебирать учётные записи.
Внутренний эндпоинт `/api/internal/users/{id}` позволяет остальным сервисам проверять
существование пользователя, не имея доступа к нашей базе.»
