-- @engine mysql
-- @current_db ventas
-- @objects países, año
-- @expect_reads países
-- @expect_writes año
-- @trace_column año.descripción -> WRITE
SELECT REPLACE(descripción, 'a', 'b') FROM ventas.países;
UPDATE ventas.año SET descripción = 'ok';
