# TeaShop — Online Tea Store
## Project documentation (Go, microservices)

**Project:** TeaShop (an online store for tea and tea accessories)  
**Stack:** Go (backend / microservices)  
**Architecture:** 6 microservices, 1 service = 1 separate database  
**Databases:** 6 separate SQL Server databases (database-per-service, **no shared database and no shared tables**)  
**Tables in the ER diagram:** 8  
**Roles:** Guest, Customer, Manager, Administrator

---

## 1. ER diagram (8 tables)

### Distribution across microservices and databases

| Microservice (Go) | Database | Table(s) |
|---|---|---|
| 1. user-service | `user_db` (SQL Server) | `users` |
| 2. catalog-service | `catalog_db` (SQL Server) | `categories`, `products` |
| 3. cart-service | `cart_db` (SQL Server) | `cart_items` |
| 4. order-service | `order_db` (SQL Server) | `orders`, `order_items` |
| 5. payment-service | `payment_db` (SQL Server) | `payments` |
| 6. review-service | `review_db` (SQL Server) | `reviews` |

> **Important:** the split is done into **separate databases**, not into tables of one database. References between tables in different databases are logical (REF): the id is stored as a field and integrity is enforced at the service level. Foreign keys are used only inside a single database.

### Tables

#### 1) users — Users (`user_db`, user-service)
| Field | Type | Key | Description |
|---|---|---|---|
| id | BIGINT IDENTITY(1,1) | PK | Unique identifier |
| email | NVARCHAR(255) | UQ | Email (login) |
| password_hash | NVARCHAR(255) |  | Password hash (bcrypt) |
| full_name | NVARCHAR(100) |  | User's display name |
| phone | NVARCHAR(20) |  | Phone number |
| role | NVARCHAR(20) |  | customer / manager / admin |
| created_at | DATETIME2 |  | Registration date |

#### 2) categories — Categories (`catalog_db`, catalog-service)
| Field | Type | Key | Description |
|---|---|---|---|
| id | BIGINT IDENTITY(1,1) | PK | Unique identifier |
| name | NVARCHAR(100) |  | Category name |
| slug | NVARCHAR(100) | UQ | URL identifier |
| description | NVARCHAR(MAX) |  | Description |
| parent_id | BIGINT | FK -> categories.id | Parent category (inside catalog_db) |

#### 3) products — Products (`catalog_db`, catalog-service)
| Field | Type | Key | Description |
|---|---|---|---|
| id | BIGINT IDENTITY(1,1) | PK | Unique identifier |
| category_id | BIGINT | FK -> categories.id | Category (inside catalog_db) |
| name | NVARCHAR(150) |  | Name |
| slug | NVARCHAR(150) | UQ | URL identifier |
| description | NVARCHAR(MAX) |  | Description |
| price | DECIMAL(10,2) |  | Price |
| stock_qty | INT |  | Stock quantity |
| weight_g | INT |  | Weight (g) |
| image_url | NVARCHAR(500) |  | Image link |
| is_active | BIT |  | Active / hidden |

#### 4) cart_items — Cart items (`cart_db`, cart-service)
| Field | Type | Key | Description |
|---|---|---|---|
| id | BIGINT IDENTITY(1,1) | PK | Unique identifier |
| user_id | BIGINT | REF -> users.id | User id (user_db, logical reference) |
| product_id | BIGINT | REF -> products.id | Product id (catalog_db, logical reference) |
| quantity | INT |  | Quantity |
| added_at | DATETIME2 |  | Date added |

#### 5) orders — Orders (`order_db`, order-service)
| Field | Type | Key | Description |
|---|---|---|---|
| id | BIGINT IDENTITY(1,1) | PK | Unique identifier |
| user_id | BIGINT | REF -> users.id | Customer id (user_db, logical reference) |
| status | NVARCHAR(20) |  | new/paid/processing/shipped/delivered/cancelled |
| total_price | DECIMAL(10,2) |  | Order total |
| delivery_address | NVARCHAR(MAX) |  | Delivery address |
| delivery_method | NVARCHAR(20) |  | courier / pickup / express |
| comment | NVARCHAR(MAX) |  | Comment |
| created_at | DATETIME2 |  | Creation date |
| updated_at | DATETIME2 |  | Update date |

#### 6) order_items — Order items (`order_db`, order-service)
| Field | Type | Key | Description |
|---|---|---|---|
| id | BIGINT IDENTITY(1,1) | PK | Unique identifier |
| order_id | BIGINT | FK -> orders.id | Order (inside order_db) |
| product_id | BIGINT | REF -> products.id | Product id (catalog_db, logical reference) |
| quantity | INT |  | Quantity |
| unit_price | DECIMAL(10,2) |  | Price at the moment of purchase |

#### 7) payments — Payments (`payment_db`, payment-service)
| Field | Type | Key | Description |
|---|---|---|---|
| id | BIGINT IDENTITY(1,1) | PK | Unique identifier |
| order_id | BIGINT | REF -> orders.id | Order id (order_db, logical reference) |
| amount | DECIMAL(10,2) |  | Amount |
| method | NVARCHAR(30) |  | card / sbp / cash_on_delivery |
| status | NVARCHAR(20) |  | pending / paid / failed / refunded |
| transaction_id | NVARCHAR(100) |  | Transaction id at the provider |
| paid_at | DATETIME2 |  | Payment date |

#### 8) reviews — Reviews (`review_db`, review-service)
| Field | Type | Key | Description |
|---|---|---|---|
| id | BIGINT IDENTITY(1,1) | PK | Unique identifier |
| user_id | BIGINT | REF -> users.id | Author id (user_db, logical reference) |
| product_id | BIGINT | REF -> products.id | Product id (catalog_db, logical reference) |
| rating | INT |  | Rating (1-5) |
| comment | NVARCHAR(MAX) |  | Review text |
| created_at | DATETIME2 |  | Creation date |

### Relationships (cardinality)

- `categories` 1 — N `products` (FK, inside `catalog_db`)
- `categories` 1 — N `categories` (self-FK `parent_id`, inside `catalog_db`)
- `orders` 1 — N `order_items` (FK, inside `order_db`)
- `users` 1 — N `orders` (logical reference between `user_db` and `order_db`)
- `users` 1 — N `cart_items` (logical reference between `user_db` and `cart_db`)
- `users` 1 — N `reviews` (logical reference between `user_db` and `review_db`)
- `products` 1 — N `cart_items` (logical reference between `catalog_db` and `cart_db`)
- `products` 1 — N `order_items` (logical reference between `catalog_db` and `order_db`)
- `products` 1 — N `reviews` (logical reference between `catalog_db` and `review_db`)
- `orders` 1 — 1 `payments` (logical reference between `order_db` and `payment_db`)

### ER diagram (Mermaid)

```mermaid
erDiagram
    USERS ||--o{ ORDERS : "REF (user_id)"
    USERS ||--o{ CART_ITEMS : "REF (user_id)"
    USERS ||--o{ REVIEWS : "REF (user_id)"
    CATEGORIES ||--o{ PRODUCTS : "FK (category_id)"
    CATEGORIES ||--o{ CATEGORIES : "FK (parent_id)"
    PRODUCTS ||--o{ CART_ITEMS : "REF (product_id)"
    PRODUCTS ||--o{ ORDER_ITEMS : "REF (product_id)"
    PRODUCTS ||--o{ REVIEWS : "REF (product_id)"
    ORDERS ||--o{ ORDER_ITEMS : "FK (order_id)"
    ORDERS ||--|| PAYMENTS : "REF (order_id)"

    USERS {
        bigint id PK
        nvarchar email UK
        nvarchar password_hash
        nvarchar full_name
        nvarchar phone
        nvarchar role
        datetime2 created_at
    }
    CATEGORIES {
        bigint id PK
        nvarchar name
        nvarchar slug UK
        nvarchar description
        bigint parent_id FK
    }
    PRODUCTS {
        bigint id PK
        bigint category_id FK
        nvarchar name
        nvarchar slug UK
        nvarchar description
        decimal price
        int stock_qty
        int weight_g
        nvarchar image_url
        bit is_active
    }
    CART_ITEMS {
        bigint id PK
        bigint user_id REF
        bigint product_id REF
        int quantity
        datetime2 added_at
    }
    ORDERS {
        bigint id PK
        bigint user_id REF
        nvarchar status
        decimal total_price
        nvarchar delivery_address
        nvarchar delivery_method
        nvarchar comment
        datetime2 created_at
        datetime2 updated_at
    }
    ORDER_ITEMS {
        bigint id PK
        bigint order_id FK
        bigint product_id REF
        int quantity
        decimal unit_price
    }
    PAYMENTS {
        bigint id PK
        bigint order_id REF
        decimal amount
        nvarchar method
        nvarchar status
        nvarchar transaction_id
        datetime2 paid_at
    }
    REVIEWS {
        bigint id PK
        bigint user_id REF
        bigint product_id REF
        int rating
        nvarchar comment
        datetime2 created_at
    }
```

---

## 2. Architecture implementation

### Technical requirements (from the brief)
- The application and server are written in **Go**.
- **6 microservices** to implement (mandatory).
- **1 microservice = 1 database**.
- Necessarily **separate databases, not tables** (no shared database).

### Diagram

```
[Customer web]  [Mobile app]  [Manager panel]  [Admin panel]
        \              |               |                 /
         +-------------+---------------+-----------------+
                                 |
                         [ API Gateway (Go) ]
                                 |
     +-----------+-----------+-----------+-----------+-----------+
     |           |           |           |           |           |
[1.user-svc] [2.catalog] [3.cart-svc] [4.order] [5.payment] [6.review]
   (Go)      -svc (Go)     (Go)       -svc (Go)  -svc (Go)   -svc (Go)
     |           |           |           |           |           |
 [user_db]  [catalog_db]  [cart_db]  [order_db] [payment_db] [review_db]
 (SQL Server) (SQL Server)   (SQL Server) (SQL Server) (SQL Server)   (SQL Server)
```

> External integrations (possible extensions): payment-service → YooKassa/Stripe; catalog-service → S3 (images); order-service → a delivery provider (CDEK API); user/order-service → email/SMS notifications.

### Microservices (6)

| # | Microservice | Responsibility | DB | Tables |
|---|---|---|---|---|
| 1 | **user-service** (Go) | Registration, login, JWT, profiles, roles | `user_db` (SQL Server) | `users` |
| 2 | **catalog-service** (Go) | Categories and products, search, filters, stock | `catalog_db` (SQL Server) | `categories`, `products` |
| 3 | **cart-service** (Go) | The user's cart | `cart_db` (SQL Server) | `cart_items` |
| 4 | **order-service** (Go) | Order creation, statuses, history | `order_db` (SQL Server) | `orders`, `order_items` |
| 5 | **payment-service** (Go) | Payments, payment-provider webhook | `payment_db` (SQL Server) | `payments` |
| 6 | **review-service** (Go) | Reviews and ratings | `review_db` (SQL Server) | `reviews` |

### Key principles

- **Go**: each microservice is a separate Go application (REST API, `net/http`/chi, migrations).
- **Database-per-service**: every service has its own database. There is no shared database and no shared tables.
- **API Gateway**: a single entry point for clients; routes requests to the right microservice; verifies the JWT.
- **JWT + RBAC**: user-service issues the tokens; the `customer/manager/admin` roles restrict access.
- **Logical references between databases**: `user_id`, `product_id`, `order_id` are stored as ids; validation happens through service calls.
- **Transactions inside the service's own database**: order creation + order_items, and payment processing, run in a transaction of their own database.
- **Deployment**: every service and every database is a separate container/process; for local runs — SQL Server + SSMS.

---

## 3. Description of every ENDPOINT

Base URL: `http://localhost:8080` (through the gateway)  
Format: JSON. Protected endpoints: `Authorization: Bearer <access_token>`.

### 3.1 User Service (Go) — authentication and users
DB: `user_db` (table `users`)

| Method | Endpoint | Description | Access |
|---|---|---|---|
| POST | `/api/auth/register` | Register a new user (creates an account with the `customer` role). | Guest |
| POST | `/api/auth/login` | Log in. Returns a token pair (access/refresh). | Guest |
| POST | `/api/auth/logout` | Log out (stateless JWT; the client discards the tokens). | Authenticated |
| POST | `/api/auth/refresh` | Refresh the access token using the refresh token. | Authenticated |
| GET | `/api/auth/me` | Get the profile of the current authenticated user. | Authenticated |
| GET | `/api/users` | List users (pagination, role filter). | Admin |
| GET | `/api/users/{id}` | Get a user by id. | Admin, Manager |
| PATCH | `/api/users/{id}` | Update a user profile (name, phone, password). | Customer (own), Manager, Admin |
| PATCH | `/api/users/{id}/role` | Change a user's role (customer/manager/admin). | Admin |
| DELETE | `/api/users/{id}` | Delete a user. | Admin |

### 3.2 Catalog Service (Go) — catalog
DB: `catalog_db` (tables `categories`, `products`)

| Method | Endpoint | Description | Access |
|---|---|---|---|
| GET | `/api/categories` | List categories (tree/flat list). | All |
| GET | `/api/categories/{id}` | Get a category by id. | All |
| POST | `/api/categories` | Create a new category. | Manager, Admin |
| PUT | `/api/categories/{id}` | Update a category (name, description, parent_id). | Manager, Admin |
| DELETE | `/api/categories/{id}` | Delete a category. | Admin |
| GET | `/api/products` | List products (filters: `category_id`, `price_min/max`, `search`, `page/limit`; `all=true` shows inactive ones, manager/admin only). | All |
| GET | `/api/products/{id}` | Get a product card by id. | All |
| POST | `/api/products` | Create a new product. | Manager, Admin |
| PUT | `/api/products/{id}` | Fully update a product. | Manager, Admin |
| PATCH | `/api/products/{id}/stock` | Update the product's stock quantity. | Manager, Admin |
| DELETE | `/api/products/{id}` | Delete a product. | Admin |

### 3.3 Cart Service (Go) — cart
DB: `cart_db` (table `cart_items`)

| Method | Endpoint | Description | Access |
|---|---|---|---|
| GET | `/api/cart` | Get the user's current cart (items + total). | Customer |
| POST | `/api/cart/items` | Add a product to the cart (increases the quantity if it is already there). | Customer |
| PATCH | `/api/cart/items/{id}` | Change the quantity of a cart item. | Customer |
| DELETE | `/api/cart/items/{id}` | Remove an item from the cart. | Customer |
| DELETE | `/api/cart` | Clear the whole cart. | Customer |

### 3.4 Order Service (Go) — orders
DB: `order_db` (tables `orders`, `order_items`)

| Method | Endpoint | Description | Access |
|---|---|---|---|
| POST | `/api/orders` | Create an order from the current cart. Locks in prices, creates the items and clears the cart. Body: `delivery_address` (required for courier/express; a default label is stored for pickup), `delivery_method` (`courier`/`pickup`/`express`, default `courier`), `comment`. | Customer |
| GET | `/api/orders` | List orders: a customer sees their own, manager/admin see all (filter by status). | Customer, Manager, Admin |
| GET | `/api/orders/{id}` | Get order details (items, total, status, delivery). | Customer (own), Manager, Admin |
| PATCH | `/api/orders/{id}/status` | Change the status with transition checks: `new→paid→processing→shipped→delivered`; cancellation only from `new`/`paid`. On cancellation the stock is returned to the catalog. | Manager, Admin |
| POST | `/api/orders/{id}/cancel` | Cancel an order as a customer (allowed for `new`/`paid`). | Customer |

### 3.5 Payment Service (Go) — payments
DB: `payment_db` (table `payments`)

| Method | Endpoint | Description | Access |
|---|---|---|---|
| POST | `/api/payments` | Create a payment for an order. Returns the payment data / checkout link. | Customer |
| GET | `/api/payments/{id}` | Get a payment status by id. | Customer, Manager, Admin |
| GET | `/api/orders/{id}/payment` | Get payment information for an order. | Customer, Manager, Admin |
| POST | `/api/payments/webhook` | Provider webhook: `paid`/`failed`. Verifies the HMAC-SHA256 `signature` over `transaction_id|order_id|amount|status`; idempotent by `transaction_id`; on `paid` moves the order to `paid`. | Payment provider |

### 3.6 Review Service (Go) — reviews
DB: `review_db` (table `reviews`)

| Method | Endpoint | Description | Access |
|---|---|---|---|
| GET | `/api/products/{id}/reviews` | List reviews of a product (pagination, average rating). | All |
| POST | `/api/products/{id}/reviews` | Create a review of a product (rating 1-5, text). | Customer |
| DELETE | `/api/reviews/{id}` | Delete a review (the author - their own, admin - any). | Customer (own), Admin |

### 3.7 Internal (service-to-service) endpoints

These endpoints are used **only between services** and are **not published through the API Gateway** (a request with `/internal` at the gateway → `404`). They do not require a user JWT because they are called inside the trusted service network.

| Service | Method | Endpoint | Purpose |
|---|---|---|---|
| cart-service | GET | `/api/internal/cart/items?user_id=` | Read a user's cart (order-service). |
| cart-service | DELETE | `/api/internal/cart/clear?user_id=` | Clear the cart after checkout. |
| catalog-service | POST | `/api/internal/products/{id}/reserve` | Atomically decrease stock (`{quantity}`); `409` if there is not enough. |
| catalog-service | POST | `/api/internal/products/{id}/return` | Return stock (order cancellation). |
| order-service | GET | `/api/internal/orders/{id}` | Order data for payment-service (including `user_id` for ownership checks). |
| order-service | PATCH | `/api/internal/orders/{id}/status` | Change the status from the payment webhook. |
| user-service | GET | `/api/internal/users/{id}` | Check that a user exists. |

> Stock: when an order is placed, order-service reserves the products in catalog-service (an atomic `UPDATE ... WHERE stock_qty >= @qty`); on failure it returns what it reserved; when an order is cancelled the stock is returned.

### 3.8 Access model at the gateway

- **Public (no token):** `GET /api/categories`, `GET /api/products`, `GET /api/products/{id}/reviews`, `POST /api/auth/*`, `POST /api/payments/webhook`.
- **JWT required (the gateway checks `Authorization: Bearer`):** `/api/users/*`, `/api/cart/*`, `/api/orders/*`, `/api/payments` (except the webhook), writing reviews.
- **Roles are checked in the services:** manager/admin — catalog and order statuses; admin — users and roles; customer — their own cart/orders/payments/reviews.
- The gateway rejects any path containing `/internal` (`404`) and adds CORS headers.

### Common API conventions

- Format: `application/json`.
- Authentication: `Authorization: Bearer <access_token>` (a JWT from user-service).
- Pagination: `page`, `limit` → `{ items, total, page, limit }`.
- Errors: `{ "error": { "code": "...", "message": "..." } }`.
- Codes: 200/201/400/401/403/404/409/500.
- The payment webhook is idempotent by `transaction_id` and verifies the HMAC signature.
- Reference ids between services are validated by querying the owning service.
- Internal endpoints (`/api/internal/...`) are hidden at the gateway.
- Input validation: required fields, email format, rating range, non-negative prices/stock, finite status transitions.

---

## 4. Usage scenarios, one per role

### 4.1 Guest (unauthenticated visitor)

**Goal:** explore the assortment and register.

1. **Enter the site.** The guest opens the TeaShop web site or mobile app.
2. **Browse the catalog.** The request goes through the API Gateway to `catalog-service`: the guest gets the categories (`GET /api/categories`) and picks one (for example, "Green tea").
3. **Search and filtering.** They search products by name and price (`GET /api/products?category_id=...&price_max=...`).
4. **View a product card.** They open a product (`GET /api/products/{id}`) and study the description, price, photo and availability.
5. **Read reviews.** `review-service` returns the reviews and the rating (`GET /api/products/{id}/reviews`).
6. **Register.** They register (`POST /api/auth/register`, `user-service`) and become a customer.

---

### 4.2 Customer (authenticated client)

**Goal:** choose tea, place and pay for an order.

1. **Sign in.** They log in (`POST /api/auth/login`, `user-service`) and receive a JWT.
2. **Choose products.** They browse the catalog (`catalog-service`).
3. **Add to cart.** They add a product (`POST /api/cart/items`, `cart-service`) and change quantities (`PATCH /api/cart/items/{id}`).
4. **Review the cart.** They open the cart (`GET /api/cart`).
5. **Checkout with delivery.** They pick a delivery method (courier / pickup / express) and enter an address, then place the order (`POST /api/orders`, `order-service`). Order-service validates the products/stock in catalog-service, locks the prices in `order_items`, creates the order in `order_db` and clears the cart through cart-service.
6. **Pay.** They create a payment (`POST /api/payments`, `payment-service`) and pay through the provider. The webhook updates the payment status and tells order-service to change the order status.
7. **Track.** They check the order status (`GET /api/orders/{id}`): `new → paid → processing → shipped → delivered`.
8. **Review.** After delivery they leave a review (`POST /api/products/{id}/reviews`, `review-service`).
9. **Cancel.** If needed they cancel the order (`POST /api/orders/{id}/cancel`).

---

### 4.3 Store manager

**Goal:** maintain the catalog and process orders.

1. **Sign in.** They log into the manager panel (`POST /api/auth/login`, role `manager`).
2. **Manage categories.** Create/edit categories (`POST/PUT /api/categories`, `catalog-service`).
3. **Manage products.** Add and update products (`POST/PUT /api/products`).
4. **Control stock.** Update stock (`PATCH /api/products/{id}/stock`) and deactivate unavailable products.
5. **Process orders.** Look at paid orders (`GET /api/orders?status=paid`, `order-service`).
6. **Change statuses.** Move orders through the stages (`PATCH /api/orders/{id}/status`).
7. **Check payments.** Verify a payment (`GET /api/orders/{id}/payment`, `payment-service`).
8. **Work with reviews.** Read reviews (`review-service`) and escalate problems to the administrator.

---

### 4.4 Administrator

**Goal:** manage the system, roles and security.

1. **Sign in.** They log into the administrator panel (`POST /api/auth/login`, role `admin`).
2. **Manage users.** View users (`GET /api/users`, `user-service`) and delete offenders (`DELETE /api/users/{id}`).
3. **Assign roles.** Change roles (`PATCH /api/users/{id}/role`).
4. **Full catalog control.** Manage categories and products in `catalog-service` (including deletion).
5. **Control orders and payments.** View all orders and payments (`order-service`, `payment-service`) and resolve disputes.
6. **Moderate reviews.** Delete inappropriate reviews (`DELETE /api/reviews/{id}`, `review-service`).
7. **Control integrations and the system.** Configure the payment gateway, delivery, notifications and monitoring.
8. **Audit.** Analyze activity, orders and payments for management decisions.

---

## Summary (compliance with the brief)

- **ER diagram:** 8 tables (`users`, `categories`, `products`, `cart_items`, `orders`, `order_items`, `payments`, `reviews`).
- **Architecture:** Go, 6 microservices, 6 separate SQL Server databases (database-per-service).
- **Separation:** into separate databases, not into tables of one database (1 service = 1 database).
- **Endpoints:** described for all 6 microservices.
- **Scenarios:** for 4 roles (Guest, Customer, Manager, Administrator).
