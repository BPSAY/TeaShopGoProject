-- =============================================
-- user_db: a separate database for user-service
-- SQL Server (SSMS 21)
-- =============================================

IF DB_ID(N'user_db') IS NULL
BEGIN
    CREATE DATABASE [user_db];
END;
GO

USE [user_db];
GO

IF OBJECT_ID(N'dbo.users', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.users (
        id            BIGINT IDENTITY(1,1) NOT NULL CONSTRAINT PK_users PRIMARY KEY,
        email         NVARCHAR(255) NOT NULL,
        password_hash NVARCHAR(255) NOT NULL,
        full_name     NVARCHAR(100) NOT NULL,
        phone         NVARCHAR(20) NULL,
        role          NVARCHAR(20) NOT NULL CONSTRAINT DF_users_role DEFAULT N'customer',
        created_at    DATETIME2(0)  NOT NULL CONSTRAINT DF_users_created_at DEFAULT SYSUTCDATETIME(),
        CONSTRAINT UQ_users_email UNIQUE (email),
        CONSTRAINT CK_users_role CHECK (role IN (N'customer', N'manager', N'admin'))
    );

    CREATE INDEX IX_users_role ON dbo.users(role);
END;
GO

-- Seed admin (password: admin123)
IF NOT EXISTS (SELECT 1 FROM dbo.users WHERE email = N'admin@teashop.local')
BEGIN
    INSERT INTO dbo.users (email, password_hash, full_name, phone, role)
    VALUES (
        N'admin@teashop.local',
        N'$2a$10$vMsBgEjyb49QCfTKwvlCOOqUSiXkJSY/NC.CcdHpNUiE.whXVJfqi',
        N'Administrator',
        N'+70000000000',
        N'admin'
    );
END;
GO
-- =============================================
-- catalog_db: a separate database for catalog-service
-- Tables: categories, products (FKs only inside this database)
-- SQL Server (SSMS 21)
-- =============================================

IF DB_ID(N'catalog_db') IS NULL
BEGIN
    CREATE DATABASE [catalog_db];
END;
GO

USE [catalog_db];
GO

IF OBJECT_ID(N'dbo.categories', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.categories (
        id          BIGINT IDENTITY(1,1) NOT NULL CONSTRAINT PK_categories PRIMARY KEY,
        name        NVARCHAR(100) NOT NULL,
        slug        NVARCHAR(100) NOT NULL,
        description NVARCHAR(MAX) NOT NULL CONSTRAINT DF_categories_description DEFAULT N'',
        parent_id   BIGINT NULL,
        CONSTRAINT UQ_categories_slug UNIQUE (slug),
        CONSTRAINT FK_categories_parent FOREIGN KEY (parent_id) REFERENCES dbo.categories(id)
    );
END;
GO

IF OBJECT_ID(N'dbo.products', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.products (
        id          BIGINT IDENTITY(1,1) NOT NULL CONSTRAINT PK_products PRIMARY KEY,
        category_id BIGINT NOT NULL,
        name        NVARCHAR(150) NOT NULL,
        slug        NVARCHAR(150) NOT NULL,
        description NVARCHAR(MAX) NOT NULL CONSTRAINT DF_products_description DEFAULT N'',
        price       DECIMAL(10,2) NOT NULL,
        stock_qty   INT NOT NULL CONSTRAINT DF_products_stock_qty DEFAULT 0,
        weight_g    INT NOT NULL CONSTRAINT DF_products_weight_g DEFAULT 0,
        image_url   NVARCHAR(500) NOT NULL CONSTRAINT DF_products_image_url DEFAULT N'',
        is_active   BIT NOT NULL CONSTRAINT DF_products_is_active DEFAULT 1,
        created_at  DATETIME2(0) NOT NULL CONSTRAINT DF_products_created_at DEFAULT SYSUTCDATETIME(),
        CONSTRAINT UQ_products_slug UNIQUE (slug),
        CONSTRAINT FK_products_category FOREIGN KEY (category_id) REFERENCES dbo.categories(id),
        CONSTRAINT CK_products_price CHECK (price >= 0),
        CONSTRAINT CK_products_stock_qty CHECK (stock_qty >= 0),
        CONSTRAINT CK_products_weight_g CHECK (weight_g >= 0)
    );

    CREATE INDEX IX_products_category_id ON dbo.products(category_id);
    CREATE INDEX IX_products_is_active ON dbo.products(is_active);
    CREATE INDEX IX_products_name ON dbo.products(name);
END;
GO

-- Seed data (idempotent: safe to re-run)
IF NOT EXISTS (SELECT 1 FROM dbo.categories WHERE slug = N'green-tea')
    INSERT INTO dbo.categories (name, slug, description, parent_id) VALUES (N'Green tea', N'green-tea', N'Chinese and Japanese green teas', NULL);
IF NOT EXISTS (SELECT 1 FROM dbo.categories WHERE slug = N'black-tea')
    INSERT INTO dbo.categories (name, slug, description, parent_id) VALUES (N'Black tea', N'black-tea', N'Classic black teas', NULL);
IF NOT EXISTS (SELECT 1 FROM dbo.categories WHERE slug = N'oolong')
    INSERT INTO dbo.categories (name, slug, description, parent_id) VALUES (N'Oolong', N'oolong', N'Semi-oxidized teas', NULL);
IF NOT EXISTS (SELECT 1 FROM dbo.categories WHERE slug = N'herbal')
    INSERT INTO dbo.categories (name, slug, description, parent_id) VALUES (N'Herbal blends', N'herbal', N'Herbal and fruit blends', NULL);
GO

IF NOT EXISTS (SELECT 1 FROM dbo.products WHERE slug = N'sencha')
    INSERT INTO dbo.products (category_id, name, slug, description, price, stock_qty, weight_g, image_url, is_active)
    SELECT id, N'Sencha', N'sencha', N'Classic Japanese green tea with a grassy flavor.', 450.00, 50, 100, N'', 1
    FROM dbo.categories WHERE slug = N'green-tea';
IF NOT EXISTS (SELECT 1 FROM dbo.products WHERE slug = N'longjing')
    INSERT INTO dbo.products (category_id, name, slug, description, price, stock_qty, weight_g, image_url, is_active)
    SELECT id, N'Longjing', N'longjing', N'Famous Chinese green tea from Hangzhou.', 690.00, 30, 100, N'', 1
    FROM dbo.categories WHERE slug = N'green-tea';
IF NOT EXISTS (SELECT 1 FROM dbo.products WHERE slug = N'assam')
    INSERT INTO dbo.products (category_id, name, slug, description, price, stock_qty, weight_g, image_url, is_active)
    SELECT id, N'Assam', N'assam', N'Strong Indian black tea with a malty flavor.', 390.00, 60, 100, N'', 1
    FROM dbo.categories WHERE slug = N'black-tea';
IF NOT EXISTS (SELECT 1 FROM dbo.products WHERE slug = N'tie-guan-yin')
    INSERT INTO dbo.products (category_id, name, slug, description, price, stock_qty, weight_g, image_url, is_active)
    SELECT id, N'Tie Guan Yin', N'tie-guan-yin', N'Light oolong with a floral aroma.', 790.00, 25, 100, N'', 1
    FROM dbo.categories WHERE slug = N'oolong';
GO
-- =============================================
-- cart_db: a separate database for cart-service
-- Table: cart_items
-- user_id, product_id are logical references (REF) to other databases
-- SQL Server (SSMS 21)
-- =============================================

IF DB_ID(N'cart_db') IS NULL
BEGIN
    CREATE DATABASE [cart_db];
END;
GO

USE [cart_db];
GO

IF OBJECT_ID(N'dbo.cart_items', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.cart_items (
        id         BIGINT IDENTITY(1,1) NOT NULL CONSTRAINT PK_cart_items PRIMARY KEY,
        user_id    BIGINT NOT NULL, -- REF -> user_db.dbo.users.id
        product_id BIGINT NOT NULL, -- REF -> catalog_db.dbo.products.id
        quantity   INT NOT NULL,
        added_at   DATETIME2(0) NOT NULL CONSTRAINT DF_cart_items_added_at DEFAULT SYSUTCDATETIME(),
        CONSTRAINT CK_cart_items_quantity CHECK (quantity > 0),
        CONSTRAINT UQ_cart_items_user_product UNIQUE (user_id, product_id)
    );

    CREATE INDEX IX_cart_items_user_id ON dbo.cart_items(user_id);
END;
GO
-- =============================================
-- order_db: a separate database for order-service
-- Tables: orders, order_items (FKs only inside this database)
-- user_id, product_id are logical references (REF) to other databases
-- SQL Server (SSMS 21)
-- =============================================

IF DB_ID(N'order_db') IS NULL
BEGIN
    CREATE DATABASE [order_db];
END;
GO

USE [order_db];
GO

IF OBJECT_ID(N'dbo.orders', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.orders (
        id               BIGINT IDENTITY(1,1) NOT NULL CONSTRAINT PK_orders PRIMARY KEY,
        user_id          BIGINT NOT NULL, -- REF -> user_db.dbo.users.id
        status           NVARCHAR(20) NOT NULL CONSTRAINT DF_orders_status DEFAULT N'new',
        total_price      DECIMAL(10,2) NOT NULL CONSTRAINT DF_orders_total_price DEFAULT 0,
        delivery_address NVARCHAR(MAX) NOT NULL,
        comment          NVARCHAR(MAX) NOT NULL CONSTRAINT DF_orders_comment DEFAULT N'',
        created_at       DATETIME2(0) NOT NULL CONSTRAINT DF_orders_created_at DEFAULT SYSUTCDATETIME(),
        updated_at       DATETIME2(0) NOT NULL CONSTRAINT DF_orders_updated_at DEFAULT SYSUTCDATETIME(),
        CONSTRAINT CK_orders_status CHECK (status IN (N'new',N'paid',N'processing',N'shipped',N'delivered',N'cancelled')),
        CONSTRAINT CK_orders_total_price CHECK (total_price >= 0)
    );

    CREATE INDEX IX_orders_user_id ON dbo.orders(user_id);
    CREATE INDEX IX_orders_status ON dbo.orders(status);
END;
GO

IF OBJECT_ID(N'dbo.order_items', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.order_items (
        id         BIGINT IDENTITY(1,1) NOT NULL CONSTRAINT PK_order_items PRIMARY KEY,
        order_id   BIGINT NOT NULL,
        product_id BIGINT NOT NULL, -- REF -> catalog_db.dbo.products.id
        quantity   INT NOT NULL,
        unit_price DECIMAL(10,2) NOT NULL,
        CONSTRAINT FK_order_items_order FOREIGN KEY (order_id) REFERENCES dbo.orders(id) ON DELETE CASCADE,
        CONSTRAINT CK_order_items_quantity CHECK (quantity > 0),
        CONSTRAINT CK_order_items_unit_price CHECK (unit_price >= 0)
    );

    CREATE INDEX IX_order_items_order_id ON dbo.order_items(order_id);
END;
GO
-- Migration 002: delivery method (delivery_method) in order_db
IF COL_LENGTH(N'dbo.orders', N'delivery_method') IS NULL
BEGIN
    ALTER TABLE dbo.orders
        ADD delivery_method NVARCHAR(20) NOT NULL CONSTRAINT DF_orders_delivery_method DEFAULT N'courier';
END;
GO

-- The check constraint is added in its own statement (it cannot share the batch
-- with the ALTER TABLE that adds the column).
IF NOT EXISTS (SELECT 1 FROM sys.check_constraints WHERE name = N'CK_orders_delivery_method')
BEGIN
    ALTER TABLE dbo.orders
        ADD CONSTRAINT CK_orders_delivery_method CHECK (delivery_method IN (N'courier',N'pickup',N'express'));
END;
GO

UPDATE dbo.orders SET delivery_method = N'courier' WHERE delivery_method IS NULL;
GO

-- =============================================
-- payment_db: a separate database for payment-service
-- Table: payments
-- order_id is a logical reference (REF) to order_db
-- SQL Server (SSMS 21)
-- =============================================

IF DB_ID(N'payment_db') IS NULL
BEGIN
    CREATE DATABASE [payment_db];
END;
GO

USE [payment_db];
GO

IF OBJECT_ID(N'dbo.payments', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.payments (
        id             BIGINT IDENTITY(1,1) NOT NULL CONSTRAINT PK_payments PRIMARY KEY,
        order_id       BIGINT NOT NULL, -- REF -> order_db.dbo.orders.id
        amount         DECIMAL(10,2) NOT NULL,
        method         NVARCHAR(30) NOT NULL,
        status         NVARCHAR(20) NOT NULL CONSTRAINT DF_payments_status DEFAULT N'pending',
        transaction_id NVARCHAR(100) NOT NULL,
        paid_at        DATETIME2(0) NULL,
        CONSTRAINT UQ_payments_transaction_id UNIQUE (transaction_id),
        CONSTRAINT CK_payments_amount CHECK (amount >= 0),
        CONSTRAINT CK_payments_method CHECK (method IN (N'card', N'sbp', N'cash_on_delivery')),
        CONSTRAINT CK_payments_status CHECK (status IN (N'pending', N'paid', N'failed', N'refunded'))
    );

    CREATE INDEX IX_payments_order_id ON dbo.payments(order_id);
    CREATE INDEX IX_payments_status ON dbo.payments(status);
END;
GO
-- =============================================
-- review_db: a separate database for review-service
-- Table: reviews
-- user_id, product_id are logical references (REF) to other databases
-- SQL Server (SSMS 21)
-- =============================================

IF DB_ID(N'review_db') IS NULL
BEGIN
    CREATE DATABASE [review_db];
END;
GO

USE [review_db];
GO

IF OBJECT_ID(N'dbo.reviews', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.reviews (
        id         BIGINT IDENTITY(1,1) NOT NULL CONSTRAINT PK_reviews PRIMARY KEY,
        user_id    BIGINT NOT NULL, -- REF -> user_db.dbo.users.id
        product_id BIGINT NOT NULL, -- REF -> catalog_db.dbo.products.id
        rating     INT NOT NULL,
        comment    NVARCHAR(MAX) NOT NULL CONSTRAINT DF_reviews_comment DEFAULT N'',
        created_at DATETIME2(0) NOT NULL CONSTRAINT DF_reviews_created_at DEFAULT SYSUTCDATETIME(),
        CONSTRAINT CK_reviews_rating CHECK (rating >= 1 AND rating <= 5),
        CONSTRAINT UQ_reviews_user_product UNIQUE (user_id, product_id)
    );

    CREATE INDEX IX_reviews_product_id ON dbo.reviews(product_id);
    CREATE INDEX IX_reviews_user_id ON dbo.reviews(user_id);
END;
GO