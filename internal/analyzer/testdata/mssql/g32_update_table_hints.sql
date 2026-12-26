-- @engine mssql
-- @current_db ERP
-- @objects dbo.A
-- @expect_reads
-- @expect_writes dbo.A
-- @trace_column dbo.A.Status -> WRITE
UPDATE dbo.A WITH (ROWLOCK, UPDLOCK) SET Status = 1 WHERE Id = 1
