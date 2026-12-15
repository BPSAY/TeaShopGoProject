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