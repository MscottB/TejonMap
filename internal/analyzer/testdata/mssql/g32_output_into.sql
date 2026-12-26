-- @engine mssql
-- @current_db ERP
-- @objects dbo.Orders, dbo.Hist
-- @expect_reads
-- @expect_writes dbo.Orders, dbo.Hist
-- @trace_column dbo.Hist.Status -> WRITE
DELETE FROM dbo.Orders OUTPUT deleted.Id, deleted.Status INTO dbo.Hist (OrderId, Status) WHERE Id < 10
