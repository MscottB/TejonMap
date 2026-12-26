-- @engine mssql
-- @current_db ERP
-- @objects dbo.A, dbo.B
-- @expect_reads dbo.B
-- @expect_writes dbo.A
-- @trace_column dbo.A.SecretCol -> NONE
-- @trace_column dbo.B.SecretCol -> READ
INSERT INTO dbo.A (Id) VALUES (1)
SELECT SecretCol FROM dbo.B
