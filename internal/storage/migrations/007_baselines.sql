CREATE TABLE IF NOT EXISTS db_baselines (
    id             TEXT PRIMARY KEY,
    server_id      TEXT NULL REFERENCES servers(id) ON DELETE SET NULL,
    database_id    TEXT NULL REFERENCES databases(id) ON DELETE SET NULL,
    server_name    TEXT NOT NULL,
    engine         TEXT NOT NULL,
    database_name  TEXT NOT NULL,
    label          TEXT NOT NULL,
    category       TEXT NOT NULL DEFAULT 'manual',
    notes          TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    schema_hash    TEXT NOT NULL,
    content_hash   TEXT NOT NULL,
    payload_bytes  INTEGER NOT NULL DEFAULT 0,
    summary_json   TEXT NOT NULL DEFAULT '{}',
    payload_enc    TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_db_baselines_database ON db_baselines(database_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_db_baselines_server ON db_baselines(server_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_db_baselines_names ON db_baselines(server_name, database_name, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_db_baselines_content_hash ON db_baselines(content_hash);
