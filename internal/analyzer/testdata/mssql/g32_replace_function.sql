-- @engine mssql
-- @current_db ERP
-- @objects dbo.Orders, dbo.Clients
-- @expect_reads dbo.Clients
-- @expect_writes dbo.Orders
-- @trace_column dbo.Orders.Name -> WRITE
-- @trace_column dbo.Clients.Status -> READ
UPDATE o SET o.Name = LTRIM(o.Name) + REPLACE(o.Code, 'a', 'b') FROM dbo.Orders o
SELECT REPLACE(Name, 'a', 'b'), Status FROM dbo.Clients
