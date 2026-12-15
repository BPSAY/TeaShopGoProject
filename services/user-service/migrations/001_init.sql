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