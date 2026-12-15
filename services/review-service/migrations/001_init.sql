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