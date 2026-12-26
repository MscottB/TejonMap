-- @engine mysql
-- @current_db ventas
-- @objects t, other
-- @expect_reads other
-- @expect_writes t
-- @trace_column t.x -> WRITE
-- @trace_column other.x -> NONE
UPDATE ventas.t JOIN ventas.other o ON ventas.t.id = o.id SET ventas.t.x = 1
