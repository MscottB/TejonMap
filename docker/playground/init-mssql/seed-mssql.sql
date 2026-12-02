-- TejonMap SQL Server Playground Seed (Idempotent)
-- Realistic multi-database environment: CoreERP, BillingDB, ReportingDWH
-- Accounts:
--   1. sa / erp_admin      (Full sysadmin / AMBER)
--   2. tejonmap_ro_all     (Read-Only all DBs / GREEN)
--   3. tejonmap_ro_erp     (Read-Only CoreERP & BillingDB only, excluded from ReportingDWH / GREEN on scoped DBs)
--   4. tejonmap_limited    (Restricted minimal access in CoreERP only / RED)

SET NOCOUNT ON;
GO

-- ============================================================================
-- 1. Server Logins
-- ============================================================================
IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'erp_admin')
BEGIN
    CREATE LOGIN [erp_admin] WITH PASSWORD = N'TejonLab_Admin!2026', CHECK_POLICY = OFF;
    ALTER SERVER ROLE [sysadmin] ADD MEMBER [erp_admin];
END
GO

IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'tejonmap_ro_all')
BEGIN
    CREATE LOGIN [tejonmap_ro_all] WITH PASSWORD = N'TejonLab_RoAll!2026', CHECK_POLICY = OFF;
END
GRANT VIEW SERVER STATE TO [tejonmap_ro_all];
GRANT VIEW ANY DEFINITION TO [tejonmap_ro_all];
GRANT CONNECT ANY DATABASE TO [tejonmap_ro_all];
GO

IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'tejonmap_ro_erp')
BEGIN
    CREATE LOGIN [tejonmap_ro_erp] WITH PASSWORD = N'TejonLab_RoErp!2026', CHECK_POLICY = OFF;
END
GRANT VIEW SERVER STATE TO [tejonmap_ro_erp];
GRANT VIEW ANY DEFINITION TO [tejonmap_ro_erp];
GO

IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'tejonmap_limited')
BEGIN
    CREATE LOGIN [tejonmap_limited] WITH PASSWORD = N'TejonLab_Limited!2026', CHECK_POLICY = OFF;
END
GO

-- ============================================================================
-- 2. Linked Servers (mapped/unmapped topology testing)
-- ============================================================================
IF NOT EXISTS (SELECT 1 FROM sys.servers WHERE name = N'LEGACY_PG_ANALYTICS')
BEGIN
    EXEC master.dbo.sp_addlinkedserver
        @server = N'LEGACY_PG_ANALYTICS',
        @srvproduct = N'SQL Server';
    EXEC master.dbo.sp_serveroption @server = N'LEGACY_PG_ANALYTICS', @optname = N'data access', @optvalue = N'true';
END
GO

IF NOT EXISTS (SELECT 1 FROM sys.servers WHERE name = N'LEGACY_ERP_SRV')
BEGIN
    EXEC master.dbo.sp_addlinkedserver
        @server = N'LEGACY_ERP_SRV',
        @srvproduct = N'',
        @provider = N'MSOLEDBSQL',
        @datasrc = N'10.99.50.10\OLDERP';
END
GO

-- ============================================================================
-- 3. Create Databases
-- ============================================================================
IF DB_ID(N'CoreERP') IS NULL CREATE DATABASE [CoreERP];
IF DB_ID(N'BillingDB') IS NULL CREATE DATABASE [BillingDB];
IF DB_ID(N'ReportingDWH') IS NULL CREATE DATABASE [ReportingDWH];
GO

-- Ensure all read-only accounts can inspect CoreERP metadata properly
ALTER LOGIN [tejonmap_ro_all] WITH DEFAULT_DATABASE = [CoreERP];
ALTER LOGIN [tejonmap_ro_erp] WITH DEFAULT_DATABASE = [CoreERP];
ALTER LOGIN [tejonmap_limited] WITH DEFAULT_DATABASE = [CoreERP];
GO

-- ============================================================================
-- 4. Populate CoreERP Tables, Views & Permissions
-- ============================================================================
USE [CoreERP];
GO

IF NOT EXISTS (SELECT 1 FROM sys.schemas WHERE name = N'sales') EXEC(N'CREATE SCHEMA [sales]');
IF NOT EXISTS (SELECT 1 FROM sys.schemas WHERE name = N'inventory') EXEC(N'CREATE SCHEMA [inventory]');
GO

IF OBJECT_ID(N'dbo.Customers', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.Customers (
        CustomerId INT IDENTITY(1,1) NOT NULL PRIMARY KEY,
        CustomerCode NVARCHAR(32) NOT NULL UNIQUE,
        LegalName NVARCHAR(160) NOT NULL,
        Segment VARCHAR(20) NOT NULL CONSTRAINT DF_Customers_Segment DEFAULT ('STANDARD')
            CONSTRAINT CK_Customers_Segment CHECK (Segment IN ('STANDARD', 'GOLD', 'VIP')),
        CreditLimit DECIMAL(14,2) NOT NULL CONSTRAINT DF_Customers_Credit DEFAULT (10000.00),
        IsBlocked BIT NOT NULL CONSTRAINT DF_Customers_Blocked DEFAULT (0),
        CreatedAt DATETIME2(0) NOT NULL CONSTRAINT DF_Customers_CreatedAt DEFAULT (SYSUTCDATETIME())
    );
    EXEC sys.sp_addextendedproperty
        @name = N'MS_Description', @value = N'Catalogo central de clientes del ERP',
        @level0type = N'SCHEMA', @level0name = N'dbo',
        @level1type = N'TABLE', @level1name = N'Customers';
END
GO

IF OBJECT_ID(N'inventory.Products', N'U') IS NULL
BEGIN
    CREATE TABLE inventory.Products (
        ProductId INT IDENTITY(1,1) NOT NULL PRIMARY KEY,
        SKU NVARCHAR(40) NOT NULL UNIQUE,
        ProductName NVARCHAR(160) NOT NULL,
        StockQty INT NOT NULL CONSTRAINT DF_Products_Stock DEFAULT (0) CHECK (StockQty >= 0),
        UnitPrice DECIMAL(12,2) NOT NULL CHECK (UnitPrice >= 0)
    );
END
GO

IF OBJECT_ID(N'sales.Orders', N'U') IS NULL
BEGIN
    CREATE TABLE sales.Orders (
        OrderId INT IDENTITY(1,1) NOT NULL PRIMARY KEY,
        CustomerId INT NOT NULL CONSTRAINT FK_Orders_Customers FOREIGN KEY REFERENCES dbo.Customers(CustomerId),
        OrderNumber NVARCHAR(32) NOT NULL UNIQUE,
        OrderType VARCHAR(16) NOT NULL CONSTRAINT DF_Orders_Type DEFAULT ('NORMAL')
            CONSTRAINT CK_Orders_Type CHECK (OrderType IN ('NORMAL', 'EXPORT', 'INTERCOMPANY')),
        TotalAmount DECIMAL(14,2) NOT NULL CHECK (TotalAmount >= 0),
        Status VARCHAR(20) NOT NULL CONSTRAINT DF_Orders_Status DEFAULT ('OPEN')
            CONSTRAINT CK_Orders_Status CHECK (Status IN ('OPEN', 'APPROVED', 'INVOICED', 'CANCELLED')),
        BillingFlag CHAR(1) NOT NULL CONSTRAINT DF_Orders_BillingFlag DEFAULT ('N')
            CONSTRAINT CK_Orders_BillingFlag CHECK (BillingFlag IN ('N', 'Y', 'E')),
        ApprovalCode NVARCHAR(40) NULL,
        UpdatedAt DATETIME2(0) NOT NULL CONSTRAINT DF_Orders_UpdatedAt DEFAULT (SYSUTCDATETIME())
    );
    EXEC sys.sp_addextendedproperty
        @name = N'MS_Description', @value = N'Valor condicional: Y factura inmediata en BillingDB; E exento para intercompany (sp_CloseOrder)',
        @level0type = N'SCHEMA', @level0name = N'sales',
        @level1type = N'TABLE', @level1name = N'Orders',
        @level2type = N'COLUMN', @level2name = N'BillingFlag';
END
GO

IF OBJECT_ID(N'sales.OrderLines', N'U') IS NULL
BEGIN
    CREATE TABLE sales.OrderLines (
        OrderLineId INT IDENTITY(1,1) NOT NULL PRIMARY KEY,
        OrderId INT NOT NULL CONSTRAINT FK_OrderLines_Orders FOREIGN KEY REFERENCES sales.Orders(OrderId),
        ProductId INT NOT NULL CONSTRAINT FK_OrderLines_Products FOREIGN KEY REFERENCES inventory.Products(ProductId),
        Quantity INT NOT NULL CHECK (Quantity > 0),
        LineTotal DECIMAL(14,2) NOT NULL
    );
END
GO

IF OBJECT_ID(N'dbo.AuditLog', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.AuditLog (
        AuditId BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY,
        EntityName NVARCHAR(80) NOT NULL,
        EntityKey NVARCHAR(64) NOT NULL,
        ActionNote NVARCHAR(250) NOT NULL,
        LoggedAt DATETIME2(0) NOT NULL CONSTRAINT DF_AuditLog_LoggedAt DEFAULT (SYSUTCDATETIME())
    );
END
GO

CREATE OR ALTER VIEW sales.v_ActiveCustomerOrders
AS
SELECT
    o.OrderId,
    o.OrderNumber,
    c.CustomerCode,
    c.LegalName,
    o.OrderType,
    o.TotalAmount,
    o.Status,
    o.BillingFlag
FROM sales.Orders o
INNER JOIN dbo.Customers c ON c.CustomerId = o.CustomerId
WHERE o.Status <> 'CANCELLED';
GO

-- ============================================================================
-- 5. Populate BillingDB Tables & Views
-- ============================================================================
USE [BillingDB];
GO

IF OBJECT_ID(N'dbo.Invoices', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.Invoices (
        InvoiceId INT IDENTITY(1,1) NOT NULL PRIMARY KEY,
        SourceOrderId INT NOT NULL,
        CustomerCode NVARCHAR(32) NOT NULL,
        NetAmount DECIMAL(14,2) NOT NULL CHECK (NetAmount >= 0),
        TaxAmount DECIMAL(14,2) NOT NULL DEFAULT (0),
        PenaltyFee DECIMAL(14,2) NOT NULL DEFAULT (0),
        InvoiceStatus VARCHAR(20) NOT NULL DEFAULT ('ISSUED')
            CONSTRAINT CK_Invoices_Status CHECK (InvoiceStatus IN ('ISSUED', 'PAID', 'OVERDUE', 'VOID')),
        DueDate DATE NOT NULL DEFAULT (DATEADD(DAY, 30, CAST(SYSUTCDATETIME() AS DATE)))
    );
END
GO

IF OBJECT_ID(N'dbo.Payments', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.Payments (
        PaymentId INT IDENTITY(1,1) NOT NULL PRIMARY KEY,
        InvoiceId INT NOT NULL CONSTRAINT FK_Payments_Invoices FOREIGN KEY REFERENCES dbo.Invoices(InvoiceId),
        PaidAmount DECIMAL(14,2) NOT NULL CHECK (PaidAmount > 0),
        PaymentMethod VARCHAR(20) NOT NULL CHECK (PaymentMethod IN ('WIRE', 'CARD', 'ACH')),
        PaidAt DATETIME2(0) NOT NULL DEFAULT (SYSUTCDATETIME())
    );
END
GO

CREATE OR ALTER VIEW dbo.v_OverdueInvoices
AS
SELECT InvoiceId, CustomerCode, NetAmount, PenaltyFee, DueDate
FROM dbo.Invoices
WHERE InvoiceStatus = 'OVERDUE';
GO

-- ============================================================================
-- 6. Populate ReportingDWH Tables & Cross-DB Sync Procedure
-- ============================================================================
USE [ReportingDWH];
GO

IF OBJECT_ID(N'dbo.DailySalesKPI', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.DailySalesKPI (
        KpiDate DATE NOT NULL PRIMARY KEY,
        OrdersCount INT NOT NULL DEFAULT (0),
        TotalBilled DECIMAL(16,2) NOT NULL DEFAULT (0)
    );
END
GO

IF OBJECT_ID(N'dbo.SyncLog', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.SyncLog (
        SyncId BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY,
        SourceDatabase NVARCHAR(64) NOT NULL,
        ReferenceId NVARCHAR(64) NOT NULL,
        SyncStatus VARCHAR(20) NOT NULL,
        SyncedAt DATETIME2(0) NOT NULL DEFAULT (SYSUTCDATETIME())
    );
END
GO

IF OBJECT_ID(N'dbo.SalesArchive_2025', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.SalesArchive_2025 (ArchiveId INT IDENTITY(1,1) PRIMARY KEY, OrderNumber NVARCHAR(32), Amount DECIMAL(14,2));
END
IF OBJECT_ID(N'dbo.SalesArchive_2026', N'U') IS NULL
BEGIN
    CREATE TABLE dbo.SalesArchive_2026 (ArchiveId INT IDENTITY(1,1) PRIMARY KEY, OrderNumber NVARCHAR(32), Amount DECIMAL(14,2));
END
GO

CREATE OR ALTER PROCEDURE dbo.sp_LogOrderSync
    @SourceDb NVARCHAR(64),
    @RefId NVARCHAR(64),
    @Status VARCHAR(20)
AS
BEGIN
    SET NOCOUNT ON;
    INSERT INTO dbo.SyncLog (SourceDatabase, ReferenceId, SyncStatus)
    VALUES (@SourceDb, @RefId, @Status);
END
GO

-- ============================================================================
-- 7. Cross-DB Stored Procedures & Triggers in CoreERP & BillingDB
-- ============================================================================
USE [CoreERP];
GO

CREATE OR ALTER PROCEDURE sales.sp_CloseOrder
    @OrderId INT,
    @ApproverCode NVARCHAR(40) = NULL
AS
BEGIN
    SET NOCOUNT ON;

    DECLARE @OrderType VARCHAR(16), @Total DECIMAL(14,2), @CustomerCode NVARCHAR(32);

    SELECT
        @OrderType = o.OrderType,
        @Total = o.TotalAmount,
        @CustomerCode = c.CustomerCode
    FROM sales.Orders o
    INNER JOIN dbo.Customers c ON c.CustomerId = o.CustomerId
    WHERE o.OrderId = @OrderId;

    IF @OrderType = 'INTERCOMPANY'
    BEGIN
        UPDATE sales.Orders
        SET Status = 'APPROVED',
            BillingFlag = 'E',
            ApprovalCode = ISNULL(@ApproverCode, N'AUTO-INTERCO'),
            UpdatedAt = SYSUTCDATETIME()
        WHERE OrderId = @OrderId;
    END
    ELSE
    BEGIN
        UPDATE sales.Orders
        SET Status = 'INVOICED',
            BillingFlag = 'Y',
            ApprovalCode = CASE WHEN @Total >= 25000 THEN ISNULL(@ApproverCode, N'CFO-REQ') ELSE N'AUTO-STD' END,
            UpdatedAt = SYSUTCDATETIME()
        WHERE OrderId = @OrderId;

        INSERT INTO BillingDB.dbo.Invoices (SourceOrderId, CustomerCode, NetAmount, TaxAmount)
        VALUES (@OrderId, @CustomerCode, @Total, ROUND(@Total * 0.19, 2));
    END

    EXEC ReportingDWH.dbo.sp_LogOrderSync @SourceDb = N'CoreERP', @RefId = @CustomerCode, @Status = 'CLOSED';
END
GO

CREATE OR ALTER PROCEDURE sales.sp_RecalcCustomerRisk
    @CustomerId INT
AS
BEGIN
    SET NOCOUNT ON;
    DECLARE @Code NVARCHAR(32), @Paid DECIMAL(14,2);

    SELECT @Code = CustomerCode FROM dbo.Customers WHERE CustomerId = @CustomerId;

    SELECT @Paid = ISNULL(SUM(p.PaidAmount), 0)
    FROM BillingDB.dbo.Invoices i
    LEFT JOIN BillingDB.dbo.Payments p ON p.InvoiceId = i.InvoiceId
    WHERE i.CustomerCode = @Code;

    IF @Paid < 1000
        UPDATE dbo.Customers SET IsBlocked = 1 WHERE CustomerId = @CustomerId;
    ELSE
        UPDATE dbo.Customers SET IsBlocked = 0 WHERE CustomerId = @CustomerId;
END
GO

CREATE OR ALTER PROCEDURE dbo.sp_SyncExternalCatalog
AS
BEGIN
    SET NOCOUNT ON;
    -- Cross-engine linked server & 4-part legacy references for dependency mapping
    DECLARE @pgSql NVARCHAR(MAX) =
        N'SELECT TOP (10) account_id, account_name FROM OPENQUERY([LEGACY_PG_ANALYTICS], ''SELECT account_id, account_name FROM analytics.ext_crm_accounts'')';
    DECLARE @erpSql NVARCHAR(MAX) =
        N'SELECT TOP (10) CurrencyCode, RateValue FROM [LEGACY_ERP_SRV].[LegacyFinance].[dbo].[ExchangeRates]';

    EXEC sys.sp_executesql @pgSql;
    EXEC sys.sp_executesql @erpSql;
END
GO

CREATE OR ALTER PROCEDURE sales.sp_EncryptedPricingRule
WITH ENCRYPTION
AS
BEGIN
    SET NOCOUNT ON;
    SELECT ProductId, UnitPrice FROM inventory.Products;
END
GO

CREATE OR ALTER TRIGGER sales.trg_Orders_Audit
ON sales.Orders
AFTER INSERT, UPDATE
AS
BEGIN
    SET NOCOUNT ON;
    INSERT INTO dbo.AuditLog (EntityName, EntityKey, ActionNote)
    SELECT
        N'sales.Orders',
        i.OrderNumber,
        CASE WHEN i.BillingFlag = 'E' THEN N'Exento Intercompany' ELSE N'Orden actualizada: ' + i.Status END
    FROM inserted i;
END
GO

USE [BillingDB];
GO

CREATE OR ALTER PROCEDURE dbo.sp_ApplyPayment
    @InvoiceId INT,
    @Amount DECIMAL(14,2),
    @Method VARCHAR(20)
AS
BEGIN
    SET NOCOUNT ON;
    DECLARE @OrderId INT;

    INSERT INTO dbo.Payments (InvoiceId, PaidAmount, PaymentMethod)
    VALUES (@InvoiceId, @Amount, @Method);

    UPDATE dbo.Invoices
    SET InvoiceStatus = 'PAID'
    WHERE InvoiceId = @InvoiceId;

    SELECT @OrderId = SourceOrderId FROM dbo.Invoices WHERE InvoiceId = @InvoiceId;

    IF @OrderId IS NOT NULL
    BEGIN
        UPDATE CoreERP.sales.Orders
        SET UpdatedAt = SYSUTCDATETIME()
        WHERE OrderId = @OrderId;
    END
END
GO

-- ============================================================================
-- 8. Seed Sample Rows (Idempotent)
-- ============================================================================
USE [CoreERP];
GO
IF NOT EXISTS (SELECT 1 FROM dbo.Customers)
BEGIN
    INSERT INTO dbo.Customers (CustomerCode, LegalName, Segment, CreditLimit) VALUES
        (N'CUST-1001', N'Andes Logistics S.A.', 'VIP', 120000.00),
        (N'CUST-1002', N'Cordillera Retail Ltda.', 'GOLD', 45000.00);

    INSERT INTO inventory.Products (SKU, ProductName, StockQty, UnitPrice) VALUES
        (N'SKU-ERP-01', N'Licencia Modulo Contable', 50, 1490.00),
        (N'SKU-ERP-02', N'Conector BI Mensual', 120, 390.00);

    INSERT INTO sales.Orders (CustomerId, OrderNumber, OrderType, TotalAmount, Status, BillingFlag) VALUES
        (1, N'ORD-2026-0001', 'NORMAL', 14900.00, 'INVOICED', 'Y'),
        (2, N'ORD-2026-0002', 'INTERCOMPANY', 7800.00, 'APPROVED', 'E');

    INSERT INTO sales.OrderLines (OrderId, ProductId, Quantity, LineTotal) VALUES
        (1, 1, 10, 14900.00),
        (2, 2, 20, 7800.00);
END
GO

USE [BillingDB];
GO
IF NOT EXISTS (SELECT 1 FROM dbo.Invoices)
BEGIN
    INSERT INTO dbo.Invoices (SourceOrderId, CustomerCode, NetAmount, TaxAmount, InvoiceStatus) VALUES
        (1, N'CUST-1001', 14900.00, 2831.00, 'PAID');
    INSERT INTO dbo.Payments (InvoiceId, PaidAmount, PaymentMethod) VALUES
        (1, 17731.00, 'WIRE');
END
GO

USE [ReportingDWH];
GO
IF NOT EXISTS (SELECT 1 FROM dbo.DailySalesKPI)
BEGIN
    INSERT INTO dbo.DailySalesKPI (KpiDate, OrdersCount, TotalBilled) VALUES
        ('2026-12-01', 2, 17731.00);
END
GO

-- ============================================================================
-- 9. Database Users, App RBAC Roles & TejonMap Scoped Accounts
-- ============================================================================
USE [CoreERP];
GO
IF DATABASE_PRINCIPAL_ID(N'app_sales_reader') IS NULL CREATE ROLE [app_sales_reader];
IF DATABASE_PRINCIPAL_ID(N'app_auditor') IS NULL CREATE ROLE [app_auditor];
GRANT SELECT ON SCHEMA::[sales] TO [app_sales_reader];
GRANT SELECT ON OBJECT::[dbo].[Customers] TO [app_sales_reader];
GRANT SELECT ON OBJECT::[dbo].[AuditLog] TO [app_auditor];

IF DATABASE_PRINCIPAL_ID(N'tejonmap_ro_all') IS NULL CREATE USER [tejonmap_ro_all] FOR LOGIN [tejonmap_ro_all];
GRANT CONNECT TO [tejonmap_ro_all];
GRANT VIEW DEFINITION TO [tejonmap_ro_all];

IF DATABASE_PRINCIPAL_ID(N'tejonmap_ro_erp') IS NULL CREATE USER [tejonmap_ro_erp] FOR LOGIN [tejonmap_ro_erp];
GRANT CONNECT TO [tejonmap_ro_erp];
GRANT VIEW DEFINITION TO [tejonmap_ro_erp];

IF DATABASE_PRINCIPAL_ID(N'tejonmap_limited') IS NULL CREATE USER [tejonmap_limited] FOR LOGIN [tejonmap_limited];
GRANT CONNECT TO [tejonmap_limited];
GO

USE [BillingDB];
GO
IF DATABASE_PRINCIPAL_ID(N'app_billing_writer') IS NULL CREATE ROLE [app_billing_writer];
GRANT SELECT, INSERT, UPDATE ON OBJECT::[dbo].[Invoices] TO [app_billing_writer];
GRANT SELECT, INSERT ON OBJECT::[dbo].[Payments] TO [app_billing_writer];

IF DATABASE_PRINCIPAL_ID(N'tejonmap_ro_all') IS NULL CREATE USER [tejonmap_ro_all] FOR LOGIN [tejonmap_ro_all];
GRANT CONNECT TO [tejonmap_ro_all];
GRANT VIEW DEFINITION TO [tejonmap_ro_all];

IF DATABASE_PRINCIPAL_ID(N'tejonmap_ro_erp') IS NULL CREATE USER [tejonmap_ro_erp] FOR LOGIN [tejonmap_ro_erp];
GRANT CONNECT TO [tejonmap_ro_erp];
GRANT VIEW DEFINITION TO [tejonmap_ro_erp];
GO

USE [ReportingDWH];
GO
IF DATABASE_PRINCIPAL_ID(N'tejonmap_ro_all') IS NULL CREATE USER [tejonmap_ro_all] FOR LOGIN [tejonmap_ro_all];
GRANT CONNECT TO [tejonmap_ro_all];
GRANT VIEW DEFINITION TO [tejonmap_ro_all];
-- NOTE: tejonmap_ro_erp and tejonmap_limited intentionally have NO user/access in ReportingDWH.
GO
