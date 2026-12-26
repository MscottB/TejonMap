-- @engine mssql
-- @current_db ERP
-- @objects dbo.Año, dbo.Facturación
-- @expect_reads dbo.Facturación
-- @expect_writes dbo.Año
-- @trace_column dbo.Año.Descripción -> WRITE
UPDATE dbo.Año SET Descripción = 'ok' WHERE Código = 1
SELECT Monto FROM dbo.Facturación
