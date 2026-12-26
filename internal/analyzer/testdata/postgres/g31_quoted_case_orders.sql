-- @engine postgres
-- @current_db erp
-- @objects public.Orders, public.orders
-- @expect_reads
-- @expect_writes public.Orders
-- @trace_column public.orders.status -> NONE
-- @trace_column public.Orders.status -> WRITE
SELECT * FROM "Orders";
UPDATE "Orders" SET status = 1;
