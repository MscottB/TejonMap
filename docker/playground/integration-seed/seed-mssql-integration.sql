-- Live SQL Server Docker integration test seed for internal/scanner/mssql/integration_test.go
-- Note: TestLiveMSSQLDocker asserts EngineMajorVersion >= 16 (SQL Server 2022+).

IF SUSER_ID(N'tejon_ro') IS NULL
BEGIN
    CREATE LOGIN [tejon_ro] WITH PASSWORD = N'TejonRoPass123!', CHECK_POLICY = ON;
END
GO
GRANT VIEW SERVER STATE TO [tejon_ro];
GRANT VIEW ANY DEFINITION TO [tejon_ro];
GRANT CONNECT ANY DATABASE TO [tejon_ro];
GO

IF DB_ID(N'TejonTestDB') IS NULL
BEGIN
    CREATE DATABASE [TejonTestDB];
END
GO

USE [TejonTestDB];
GO

IF USER_ID(N'tejon_ro') IS NULL
BEGIN
    CREATE USER [tejon_ro] FOR LOGIN [tejon_ro];
END
GO
GRANT CONNECT TO [tejon_ro];
GRANT VIEW DEFINITION TO [tejon_ro];
GO

IF OBJECT_ID(N'dbo.Customers', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.Customers (
        Id INT IDENTITY(1,1) PRIMARY KEY,
        Email NVARCHAR(120) NOT NULL
    );
    EXEC sys.sp_addextendedproperty
        @name = N'MS_Description',
        @value = N'Clientes maestros de prueba',
        @level0type = N'SCHEMA', @level0name = N'dbo',
        @level1type = N'TABLE', @level1name = N'Customers';
END
GO

IF OBJECT_ID(N'dbo.Orders', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.Orders (
        Id INT IDENTITY(1,1) PRIMARY KEY,
        CustomerId INT NOT NULL CONSTRAINT FK_Orders_Customers FOREIGN KEY REFERENCES dbo.Customers(Id),
        Total DECIMAL(12,2) NOT NULL CONSTRAINT CK_Orders_Total CHECK (Total >= 0),
        Status NVARCHAR(20) NOT NULL DEFAULT N'pending'
    );
END
GO

CREATE OR ALTER PROCEDURE dbo.usp_ReviewOrder
    @OrderId INT
AS
BEGIN
    SET NOCOUNT ON;
    IF @OrderId > 0
    BEGIN
        UPDATE dbo.Orders
        SET Status = N'review'
        WHERE Id = @OrderId;
    END
END
GO
