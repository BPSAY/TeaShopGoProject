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