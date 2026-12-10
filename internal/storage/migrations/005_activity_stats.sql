-- How often routines and scheduled jobs ran, as reported by the scanned server itself.
CREATE TABLE IF NOT EXISTS activity_stats (
    id             TEXT PRIMARY KEY,
    server_id      TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    kind           TEXT NOT NULL,
    database_name  TEXT NOT NULL DEFAULT '',
    schema_name    TEXT NOT NULL DEFAULT '',
    name           TEXT NOT NULL DEFAULT '',
    enabled        INTEGER NOT NULL DEFAULT 1,
    run_count      INTEGER NOT NULL DEFAULT 0,
    fail_count     INTEGER NOT NULL DEFAULT 0,
    window_seconds INTEGER NOT NULL DEFAULT 0,
    last_run_at    TEXT NOT NULL DEFAULT '',
    last_status    TEXT NOT NULL DEFAULT '',
    last_failed_at TEXT NOT NULL DEFAULT '',
    last_error     TEXT NOT NULL DEFAULT '',
    captured_at    TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_activity_stats_server_id ON activity_stats(server_id);

-- When each kind was last read successfully: tells "nothing ran" apart from "could not read".
CREATE TABLE IF NOT EXISTS activity_captures (
    server_id   TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL,
    captured_at TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (server_id, kind)
);
