-- Last-use (DML read/write) and structural change (DDL) timestamps/counters per database and table.
-- Derived strictly from engine system catalogs/DMVs (0 user data rows read).
CREATE TABLE IF NOT EXISTS object_usage_stats (
    id              TEXT PRIMARY KEY,
    server_id       TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    scope           TEXT NOT NULL,
    database_name   TEXT NOT NULL DEFAULT '',
    schema_name     TEXT NOT NULL DEFAULT '',
    object_name     TEXT NOT NULL DEFAULT '',
    last_read_at    TEXT NOT NULL DEFAULT '',
    last_write_at   TEXT NOT NULL DEFAULT '',
    ddl_modified_at TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL DEFAULT '',
    read_ops        INTEGER NOT NULL DEFAULT 0,
    write_ops       INTEGER NOT NULL DEFAULT 0,
    stats_since     TEXT NOT NULL DEFAULT '',
    captured_at     TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_object_usage_stats_server_id ON object_usage_stats(server_id);
CREATE INDEX IF NOT EXISTS idx_object_usage_stats_server_scope ON object_usage_stats(server_id, scope);
CREATE INDEX IF NOT EXISTS idx_object_usage_stats_server_db ON object_usage_stats(server_id, database_name);
