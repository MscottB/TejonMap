-- @engine mysql
-- @current_db ventas
-- @objects notas, orders
-- @expect_reads notas
-- @expect_writes orders
-- @trace_column orders.status -> WRITE
SELECT 'it\'s ok' FROM ventas.notas;
UPDATE ventas.orders SET status = 1 WHERE path <> 'C:\\';
