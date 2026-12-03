CREATE TABLE IF NOT EXISTS catalog_bookmarks_v3 (
    id                  TEXT PRIMARY KEY,
    target_kind         TEXT NOT NULL,
    target_id           TEXT NOT NULL,
    server_id           TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    database_id         TEXT NULL REFERENCES databases(id) ON DELETE SET NULL,
    label               TEXT NOT NULL DEFAULT '',
    group_name          TEXT NOT NULL DEFAULT '',
    tags_json           TEXT NOT NULL DEFAULT '[]',
    is_favorite         INTEGER NOT NULL DEFAULT 0,
    recommended_account TEXT NOT NULL DEFAULT '',
    notes               TEXT NOT NULL DEFAULT '',
    created_at          TEXT NOT NULL DEFAULT '',
    updated_at          TEXT NOT NULL DEFAULT ''
);

INSERT INTO catalog_bookmarks_v3 (
    id, target_kind, target_id, server_id, database_id, label, group_name,
    tags_json, is_favorite, recommended_account, notes, created_at, updated_at
)
SELECT
    id, target_kind, target_id, server_id, database_id, label, group_name,
    tags_json, is_favorite, recommended_account, notes, created_at, updated_at
FROM catalog_bookmarks;

DROP TABLE catalog_bookmarks;
ALTER TABLE catalog_bookmarks_v3 RENAME TO catalog_bookmarks;

CREATE UNIQUE INDEX IF NOT EXISTS idx_catalog_bookmarks_target ON catalog_bookmarks(target_kind, target_id);
CREATE INDEX IF NOT EXISTS idx_catalog_bookmarks_server_id ON catalog_bookmarks(server_id);
CREATE INDEX IF NOT EXISTS idx_catalog_bookmarks_database_id ON catalog_bookmarks(database_id);

CREATE INDEX IF NOT EXISTS idx_foreign_keys_src_object_id ON foreign_keys(src_object_id);
CREATE INDEX IF NOT EXISTS idx_foreign_keys_dst_object_id ON foreign_keys(dst_object_id);
CREATE INDEX IF NOT EXISTS idx_saved_queries_database_id ON saved_queries(database_id);
CREATE INDEX IF NOT EXISTS idx_external_links_resolved ON external_links(resolved_server_id, resolved_database_id);

CREATE TABLE IF NOT EXISTS catalog_dependencies (
    id          TEXT PRIMARY KEY,
    source_kind TEXT NOT NULL,
    source_key  TEXT NOT NULL,
    target_kind TEXT NOT NULL,
    target_key  TEXT NOT NULL,
    notes       TEXT NOT NULL DEFAULT '',
    source      TEXT NOT NULL DEFAULT 'human',
    updated_at  TEXT NOT NULL DEFAULT ''
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_catalog_dependencies_pair
    ON catalog_dependencies(source_kind, source_key, target_kind, target_key);
CREATE INDEX IF NOT EXISTS idx_catalog_dependencies_target
    ON catalog_dependencies(target_kind, target_key);
