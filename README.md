# TeaShop — интернет-магазин чая

Образовательный проект: онлайн-магазин чая и чайных аксессуаров на **Go** с микросервисной архитектурой и СУБД **Microsoft SQL Server** (SSMS 21).

- ✅ Приложение и серверная часть написаны на **Go**.
- ✅ **6 микросервисов** (user, catalog, cart, order, payment, review) + **API Gateway**.
- ✅ **1 микросервис = 1 отдельная база данных** (database-per-service): 6 баз SQL Server, без общих таблиц.
- ✅ ER-диаграмма на **8 таблиц** — `docs/tea_shop_project.md` / `docs/tea_shop_project.html`, `docs/er_diagram.svg`.
- ✅ Описание **каждого эндпоинта** и **сценарии для всех 4 ролей** — в `docs/`.

## Содержание

1. [Архитектура](#архитектура)
2. [Требования](#требования)
3. [Быстрый старт](#быстрый-старт)
4. [Конфигурация (.env)](#конфигурация-env)
5. [Ручной запуск без скриптов](#ручной-запуск-без-скриптов)
6. [Тесты](#тесты)
7. [Postman](#postman)
8. [Swagger](#swagger-openapi)
9. [Структура проекта](#структура-проекта)
10. [Ключевые эндпоинты](#ключевые-эндпоинты)
11. [Демо-интерфейс (веб-шелл)](#демо-интерфейс-веб-шелл)
12. [Особенности архитектуры](#особенности-архитектуры)
13. [Устранение неполадок (SQL Server)](#устранение-неполадок-sql-server)
14. [Docker (опционально)](#docker-опционально)

## Архитектура

| # | Микросервис | Порт | База данных (SQL Server) | Таблицы |
|---|---|---|---|---:|
| 1 | `user-service` | 8081 | `user_db` | `users` |
| 2 | `catalog-service` | 8082 | `catalog_db` | `categories`, `products` |
| 3 | `cart-service` | 8083 | `cart_db` | `cart_items` |
| 4 | `order-service` | 8084 | `order_db` | `orders`, `order_items` |
| 5 | `payment-service` | 8085 | `payment_db` | `payments` |
| 6 | `review-service` | 8086 | `review_db` | `reviews` |
| — | **API Gateway** | 8080 | — | единая точка входа, JWT, CORS |

Связи между таблицами из разных баз — **логические (REF по id)**: целостность обеспечивают сервисы. Внешние ключи используются только **внутри** одной базы.

## Требования

- Windows 10/11, **Go 1.22+**.
- **SQL Server** (Express / Developer) + **SSMS 21** (или `sqlcmd`).
- PowerShell 5.1+ (входит в состав Windows).

## Быстрый старт

Все команды выполняются из корня репозитория в **обычном терминале Windows** (PowerShell 5.1+).

### Вариант «одной командой»

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\Run-Teashop.ps1
```

Скрипт проходит все шаги: проверяет подключение к SQL Server → при необходимости создаёт базы и `.env` → собирает и запускает все сервисы → прогоняет демо-сценарий. Отдельная диагностика (без запуска сервисов):

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\Test-TeashopConnection.ps1
```

Те же шаги вручную — ниже.

### Шаг 1. Создать базы и таблицы

Проще всего — скрипт установки (создаёт 6 баз, таблицы, начальные данные **и** файл `.env`):

```powershell
# Windows-аутентификация, именованный экземпляр SQLEXPRESS (по умолчанию)
powershell -ExecutionPolicy Bypass -File .\scripts\Setup-Teashop.ps1

# или SQL-логин sa на экземпляре localhost:1433
powershell -ExecutionPolicy Bypass -File .\scripts\Setup-Teashop.ps1 -Server "localhost" -Auth sql -User sa -Password "YourPassword"
```

> **Вручную в SSMS 21:** откройте `database/init_all_databases.sql` и нажмите **Execute (F5)**.
> Скрипт идемпотентен — повторный запуск безопасен. Ожидаемый результат: 6 баз, 8 таблиц,
> начальные данные (4 категории, 4 товара, администратор `admin@teashop.local` / `admin123`).

### Шаг 2. Запустить сервисы

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\Start-Teashop.ps1
```

Скрипт собирает бинарники в `bin/`, запускает 6 сервисов и шлюз, дожидается готовности и пишет логи в `bin\*.log`. Проверка:

```powershell
curl http://localhost:8080/health     # {"status":"ok","service":"api-gateway"}
curl http://localhost:8080/api/products
```

### Шаг 3. Сквозной демо-сценарий

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\Demo-Teashop.ps1
```

Скрипт проходит весь сценарий (гость → регистрация → каталог → корзина → заказ → оплата → webhook → менеджер → отзыв → администратор) и печатает результат каждого шага. HMAC-секрет для webhook совпадает с `JWT_SECRET` из `.env`.

### Остановка

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\Stop-Teashop.ps1
```

## Конфигурация (.env)

При старте каждый сервис ищет `.env` в своей рабочей папке, затем поднимается по родительским папкам (вплоть до корня репозитория) и также проверяет папку рядом со своим исполняемым файлом. Уже заданные переменные окружения **не перезаписываются**. Приоритет: `<ПРЕФИКС>_DB_*` → `DB_*` → значение по умолчанию.

**Вариант A — Windows-аутентификация (локальный SQL Server / SQLEXPRESS):**

```env
DB_AUTH=windows
DB_HOST=localhost\SQLEXPRESS
```

> Скрипт `scripts/run-local.ps1` — старый вариант; используйте `Start-Teashop.ps1` / `Run-Teashop.ps1`.

**Вариант B — SQL-логин:**

```env
DB_AUTH=sql
DB_HOST=localhost
DB_PORT=1433
DB_USER=sa
DB_PASSWORD=YourPassword
```

**Вариант C — готовая строка подключения** (`DB_URL` или `<ПРЕФИКС>_DB_URL`):

```env
# экземпляр по умолчанию
DB_URL=sqlserver://sa:Password@localhost?database=user_db&encrypt=disable&TrustServerCertificate=true
# именованный экземпляр (пароль URL-кодируется, например ! -> %21)
DB_URL=sqlserver://sa:Password@localhost/SQLEXPRESS?database=user_db&encrypt=disable&TrustServerCertificate=true
```

Готовый шаблон — `.env.example`. Если переменные не заданы, используются значения по умолчанию (SQL-логин `sa` с паролем из примера; **на реальной машине задайте `DB_AUTH=windows` или `DB_URL`**).

> **JWT-секрет должен быть одинаковым везде.** Шлюз и все сервисы подписывают и проверяют JWT (HS256) ключом `JWT_SECRET`. Если какой-то процесс использует другой ключ, корректные токены будут отклоняться ошибкой `invalid or expired token`. Если `JWT_SECRET` не задан, каждый процесс использует одно и то же значение по умолчанию (`super-secret-change-me`); при этом поиск `.env` ведётся и от рабочей папки, и от папки исполняемого файла (включая родительские каталоги), поэтому общий ключ находится стабильно.

## Ручной запуск без скриптов

Каждый сервис можно запустить отдельно из терминала VS Code (`go run .`). Достаточно создать `.env` в корне — сервисы найдут его сами. Пример:

```powershell
cd services/user-service
$env:APP_PORT="8081"; go run .
```

Адреса сервисов по умолчанию — `http://localhost:808x`; при локальном запуске менять ничего не нужно.

## Тесты

```powershell
# модульные тесты (конфигурация/DSN, статусная машина заказа, авторизация корзины,
# валидация доставки, JWT-middleware шлюза)
cd gateway ; go test ./...
cd services/user-service ; go test ./...
cd services/cart-service ; go test ./...
cd services/order-service ; go test ./...

# сборка и статический анализ всех модулей
foreach ($d in "gateway","services/user-service","services/catalog-service","services/cart-service","services/order-service","services/payment-service","services/review-service") { Push-Location $d; go vet ./...; Pop-Location }
```

## Postman

- Коллекция: `docs/TeaShop.postman_collection.json`
- Окружение: `docs/TeaShop.postman_environment.json` (переменная `base_url = http://localhost:8080`)

Импортируйте оба файла в Postman. Запрос «Login» автоматически сохраняет `access_token`.

## Swagger (OpenAPI)

Спецификации OpenAPI 3.0 для всех 6 микросервисов лежат в `gateway/web/swagger/` и раздаются самим шлюзом. После запуска откройте:

```
http://localhost:8080/swagger/
```

На странице Swagger UI можно выбрать микросервис, нажать **Authorize**, вставить access-токен (из `POST /api/auth/login`) и вызывать эндпоинты прямо через API Gateway (`Try it out`). Отдельные спецификации доступны по `/swagger/user-service.yaml`, `/swagger/catalog-service.yaml`, `/swagger/cart-service.yaml`, `/swagger/order-service.yaml`, `/swagger/payment-service.yaml`, `/swagger/review-service.yaml` — их можно импортировать в Postman или открыть в VS Code.

> Swagger UI загружается с CDN (unpkg.com), поэтому нужен интернет; сами `.yaml`-файлы работают офлайн.

## Структура проекта

```text
teashop/
├── README.md
├── .env.example              # шаблон конфигурации
├── docker-compose.yml        # опционально: вариант с Docker
├── database/
│   └── init_all_databases.sql  # один скрипт для SSMS (6 баз + таблицы + данные)
├── docs/
│   ├── tea_shop_project.md / .html  # ER, архитектура, эндпоинты, сценарии ролей
│   ├── microservice-explanation.md  # разбор cart-service построчно
│   ├── er_diagram.svg, architecture.svg
│   └── TeaShop.postman_collection.json, TeaShop.postman_environment.json
├── scripts/
│   ├── Setup-Teashop.ps1     # создание баз + .env
│   ├── Start-Teashop.ps1     # сборка и запуск всего
│   ├── Stop-Teashop.ps1
│   └── Demo-Teashop.ps1      # сквозной демо-сценарий
├── gateway/                  # API Gateway (Go)
└── services/
    ├── user-service/
    │   ├── migrations/001_init.sql   # SQL для своей базы
    │   └── internal/{config,database,model,repository,handler}
    ├── catalog-service/ ...
    └── ...
```

## Ключевые эндпоинты

Полное описание — в `docs/tea_shop_project.md` (раздел 3). Кратко, через шлюз `http://localhost:8080`:

- `POST /api/auth/register`, `/api/auth/login`, `/api/auth/refresh`, `/api/auth/me`
- `GET /api/categories`, `GET /api/products` — каталог (публичный)
- `POST/PUT/DELETE /api/categories` | `/api/products` — менеджер/админ
- `GET/POST/PATCH/DELETE /api/cart...` — корзина покупателя
- `POST /api/orders`, `GET /api/orders`, `PATCH /api/orders/{id}/status`, `POST /api/orders/{id}/cancel`
- `POST /api/payments`, `GET /api/orders/{id}/payment`, `POST /api/payments/webhook`
- `GET/POST /api/products/{id}/reviews`, `DELETE /api/reviews/{id}`
- `GET /api/users`, `PATCH /api/users/{id}/role`, `DELETE /api/users/{id}` — админ

> Внутренние эндпоинты (`/api/internal/...`) используются только для связи между сервисами и **скрыты на шлюзе** (404).

## Демо-интерфейс (веб-шелл)

В шлюз встроен готовый веб-шелл — удобно показывать проект на презентации:

```powershell
cd gateway
$env:APP_PORT="8080"; go run .
# откройте http://localhost:8080
```

Что видно в браузере:

- **Каталог** — карточки товаров (из `catalog_db`) с ценой, весом и остатком
- **Корзина** — добавление/изменение/удаление позиций (из `cart_db`)
- **Оформление / доставка** — выбор курьера, самовывоза или экспресс-доставки, адрес (для самовывоза не нужен), оформление заказа из корзины в `order_db`. Кнопка активна только при непустой корзине, а пропущенные поля дают понятные сообщения
- **Оплата** — создание платежа и «подтверждение провайдером» через webhook: шелл сам вычисляет HMAC-подпись (как платёжный провайдер) и вызывает `POST /api/payments/webhook`; заказ становится `paid` (видно в заказах)
- **Панель управления** *(только менеджер/админ)* — категории, товары, остатки и заказы
- **Отзывы** — покупатель пишет отзыв, в списке появляется рейтинг
- **Журнал API** внизу экрана — каждый запрос браузера с методом, URL и статусом

Если сервисы не запущены, шелл показывает точную ошибку подключения. Если токен сессии истёк, шелл предлагает войти заново, а не молча ломается.

## Особенности архитектуры

- **Database-per-service:** 6 отдельных баз в одном экземпляре SQL Server; общих баз и общих таблиц нет.
- **Связь между сервисами:** HTTP-вызовы (`/api/internal/...`), не публикуются через шлюз.
  - cart → catalog (проверка и обогащение товара);
  - order → cart (чтение/очистка корзины), order → catalog (проверка цены, **резерв/возврат остатков**);
  - payment → order (проверка заказа, смена статуса на `paid` по webhook);
  - review → catalog (проверка существования товара).
- **JWT (HS256), роли** `customer` / `manager` / `admin`. Токен проверяется на шлюзе **и** в каждом сервисе.
- **Статусы заказа:** `new → paid → processing → shipped → delivered` (либо `cancelled` из `new`/`paid`); переходы валидируются.
- **Остатки:** при оформлении заказа товар резервируется (остаток уменьшается атомарно), при отмене — возвращается.
- **Webhook оплаты:** идемпотентен по `transaction_id`, проверяет HMAC-подпись; при ошибке синхронизации платёж откатывается в `pending`.
- **Доставка:** каждый заказ хранит `delivery_method` (`courier`, `pickup`, `express`) в `order_db`; для самовывоза почтовый адрес не обязателен.

## Устранение неполадок (SQL Server)

**`no instance matching 'SQLEXPRESS' returned from host`** — драйверу Go нужен либо TCP-порт, либо SQL Browser. Для именованного экземпляра включите:

1. **SQL Server Configuration Manager → SQL Server Network Configuration → Protocols for SQLEXPRESS → TCP/IP → Enabled = Yes**; в разделе **IPAll** очистите `TCP Dynamic Ports` и задайте `TCP Port = 1433` (или свой).
2. Запустите службу **SQL Server Browser** (нужна для разрешения имени экземпляра) либо укажите порт явно: `DB_HOST=localhost` + `DB_PORT=1433` (или `localhost,1433` в `DB_URL`).
3. Перезапустите службу `SQL Server (SQLEXPRESS)`.

Быстрый обход для **именованного экземпляра** без TCP — явный порт в `DB_URL`:

```env
DB_URL=sqlserver://sa:Password@localhost/SQLEXPRESS?database=user_db&encrypt=disable&TrustServerCertificate=true
```

**Windows-аутентификация** работает только при запуске сервисов под вашей учётной записью Windows (`DB_AUTH=windows`). Для запуска как служба / под другой учётной записью используйте SQL-логин.

**Не найден `sqlcmd`** — установите «SQL Server Command Line Utilities» либо выполните `init_all_databases.sql` вручную в SSMS.

**Порт занят** — сервисы используют порты 8080–8086; остановите конфликтующий процесс (`Stop-Teashop.ps1`) или задайте `APP_PORT`.

## Docker (опционально)

Если Docker доступен (контейнеры Linux / WSL2), всё поднимается одной командой:

```bash
docker compose up --build
```

Compose запускает SQL Server, выполняет `init_all_databases.sql`, затем поднимает 6 сервисов и шлюз. Основной, рекомендуемый путь — локальный **SQL Server + SSMS 21** (см. выше).
