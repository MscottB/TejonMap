-- @engine mssql
-- @current_db ERP
-- @objects dbo.Orders, dbo.Staging
-- @expect_reads dbo.Staging
-- @expect_writes dbo.Orders
-- @trace_column dbo.Orders.Status -> WRITE
MERGE INTO dbo.Orders AS dst
USING dbo.Staging AS src ON dst.Id = src.Id
WHEN MATCHED THEN UPDATE SET dst.Status = src.Status
WHEN NOT MATCHED THEN INSERT (Id, Status) VALUES (src.Id, src.Status);
