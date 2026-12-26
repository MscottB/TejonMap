-- @engine postgres
-- @current_db erp
-- @objects public.orders, public.clients, public.products, public.categories, public.ghost
-- @expect_reads public.clients, public.products, public.categories
-- @expect_writes public.orders
-- @expect_joins orders.client_id=clients.id, products.cat_id=categories.id
-- @forbid_joins orders=categories, products=clients
CREATE OR REPLACE FUNCTION public.fn_sync() RETURNS void LANGUAGE plpgsql AS $function$
BEGIN
	-- UPDATE public.ghost SET x = 1;
	PERFORM 1 FROM public.orders t JOIN public.clients c ON t.client_id = c.id;
	UPDATE public.orders SET status = 'done';
	PERFORM 1 FROM public.products t JOIN public.categories k ON t.cat_id = k.id;
END;
$function$
