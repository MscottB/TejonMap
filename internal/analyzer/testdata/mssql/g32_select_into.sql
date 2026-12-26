-- @engine mssql
-- @current_db ERP
-- @objects dbo.Orders, dbo.Hist
-- @expect_reads dbo.Orders
-- @expect_writes dbo.Hist
-- @trace_column dbo.Hist.Status -> WRITE
-- @trace_column dbo.Orders.Status -> READ
SELECT Id, Status INTO dbo.Hist FROM dbo.Orders WHERE Active = 1
