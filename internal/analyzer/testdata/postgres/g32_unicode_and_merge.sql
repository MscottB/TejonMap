-- @engine postgres
-- @current_db erp
-- @objects public.año, public.orders, public.staging
-- @expect_reads public.staging
-- @expect_writes public.año, public.orders
-- @trace_column public.orders.status -> WRITE
-- @trace_column public.año.descripción -> WRITE
UPDATE public.año SET descripción = 'ok';
MERGE INTO public.orders dst
USING public.staging src ON dst.id = src.id
WHEN MATCHED THEN UPDATE SET status = src.status;
