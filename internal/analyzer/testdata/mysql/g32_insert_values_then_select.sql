-- @engine mysql
-- @current_db ventas
-- @objects a, b
-- @expect_reads b
-- @expect_writes a
-- @trace_column a.secret_col -> NONE
-- @trace_column b.secret_col -> READ
INSERT INTO ventas.a (id) VALUES (1)
SELECT secret_col FROM ventas.b
