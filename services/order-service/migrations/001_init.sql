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