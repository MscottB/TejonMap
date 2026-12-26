-- @engine postgres
-- @current_db erp
-- @objects public.a, public.b
-- @expect_reads public.b
-- @expect_writes
SELECT 'DELETE FROM a' FROM b;
SELECT $$DELETE FROM a$$ FROM b;
