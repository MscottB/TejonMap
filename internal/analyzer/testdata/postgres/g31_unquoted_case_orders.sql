-- @engine postgres
-- @current_db erp
-- @objects public.Orders, public.orders
-- @expect_reads
-- @expect_writes public.orders
-- @trace_column public.Orders.status -> NONE
-- @trace_column public.orders.status -> WRITE
SELECT * FROM Orders;
UPDATE orders SET status = 1;
