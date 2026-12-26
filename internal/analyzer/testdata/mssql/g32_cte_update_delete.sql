-- @engine mssql
-- @current_db ERP
-- @objects dbo.A, dbo.B, dbo.C
-- @expect_reads dbo.C
-- @expect_writes dbo.A, dbo.B
-- @trace_column dbo.A.Status -> WRITE
-- @trace_column dbo.A.OtherCol -> READ
WITH c AS (SELECT OtherCol FROM dbo.A) UPDATE c SET Status = 1;
WITH d AS (SELECT * FROM dbo.B) DELETE FROM d;
WITH r AS (SELECT * FROM dbo.C) SELECT * FROM r
