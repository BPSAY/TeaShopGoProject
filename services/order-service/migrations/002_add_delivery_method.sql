-- =============================================
-- order_db: add the delivery_method column (deliveries)
-- SQL Server (SSMS 21)
-- =============================================

USE [order_db];
GO

IF COL_LENGTH(N'dbo.orders', N'delivery_method') IS NULL
BEGIN
    ALTER TABLE dbo.orders
        ADD delivery_method NVARCHAR(20) NOT NULL CONSTRAINT DF_orders_delivery_method DEFAULT N'courier';
END;
GO

-- The check constraint is added in a separate statement: it cannot be part of
-- the same batch as the ALTER TABLE that adds the column.
IF NOT EXISTS (SELECT 1 FROM sys.check_constraints WHERE name = N'CK_orders_delivery_method')
BEGIN
    ALTER TABLE dbo.orders
        ADD CONSTRAINT CK_orders_delivery_method CHECK (delivery_method IN (N'courier',N'pickup',N'express'));
END;
GO

-- Backfill for orders created before this migration
UPDATE dbo.orders SET delivery_method = N'courier' WHERE delivery_method IS NULL;
GO
