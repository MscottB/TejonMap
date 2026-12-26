-- @engine mssql
-- @current_db ERP
-- @objects dbo.Orders, dbo.Audit
-- @expect_reads
-- @expect_writes dbo.Orders, dbo.Audit
-- @trace_column dbo.Orders.Status -> WRITE
-- @trace_column dbo.Audit.OrderId -> WRITE
CREATE PROCEDURE dbo.sp_upd AS
BEGIN
	SET NOCOUNT ON
	UPDATE dbo.Orders SET Status = 1 WHERE Id = 1

	SET XACT_ABORT ON
	INSERT INTO dbo.Audit (OrderId) VALUES (1)
END
