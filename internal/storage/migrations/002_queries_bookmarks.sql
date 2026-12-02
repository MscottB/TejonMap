CREATE TABLE IF NOT EXISTS saved_queries (
    id                  TEXT PRIMARY KEY,
    server_id           TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    database_id         TEXT NULL REFERENCES databases(id) ON DELETE SET NULL,
    database_name       TEXT NOT NULL DEFAULT '',
    title               TEXT NOT NULL,
    description         TEXT NOT NULL DEFAULT '',
    sql_text            TEXT NOT NULL,
    group_name          TEXT NOT NULL DEFAULT '',
    tags_json           TEXT NOT NULL DEFAULT '[]',
    is_favorite         INTEGER NOT NULL DEFAULT 0,
    related_routine_id  TEXT NOT NULL DEFAULT '',
    recommended_account TEXT NOT NULL DEFAULT '',
    created_at          TEXT NOT NULL DEFAULT '',
    updated_at          TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_saved_queries_server_id ON saved_queries(server_id);
CREATE INDEX IF NOT EXISTS idx_saved_queries_group_name ON saved_queries(group_name);
CREATE INDEX IF NOT EXISTS idx_saved_queries_favorite ON saved_queries(is_favorite);

CREATE TABLE IF NOT EXISTS catalog_bookmarks (
    id                  TEXT PRIMARY KEY,
    target_kind         TEXT NOT NULL,
    target_id           TEXT NOT NULL,
    server_id           TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    database_id         TEXT NULL REFERENCES databases(id) ON DELETE CASCADE,
    label               TEXT NOT NULL DEFAULT '',
    group_name          TEXT NOT NULL DEFAULT '',
    tags_json           TEXT NOT NULL DEFAULT '[]',
    is_favorite         INTEGER NOT NULL DEFAULT 0,
    recommended_account TEXT NOT NULL DEFAULT '',
    notes               TEXT NOT NULL DEFAULT '',
    created_at          TEXT NOT NULL DEFAULT '',
    updated_at          TEXT NOT NULL DEFAULT ''
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_catalog_bookmarks_target ON catalog_bookmarks(target_kind, target_id);
CREATE INDEX IF NOT EXISTS idx_catalog_bookmarks_server_id ON catalog_bookmarks(server_id);
