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