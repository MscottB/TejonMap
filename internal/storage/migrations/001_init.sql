CREATE TABLE IF NOT EXISTS servers (
    id                   TEXT PRIMARY KEY,
    name                 TEXT NOT NULL,
    engine               TEXT NOT NULL,
    engine_version       TEXT NOT NULL DEFAULT '',
    engine_major_version INTEGER NOT NULL DEFAULT 0,
    engine_edition       TEXT NOT NULL DEFAULT '',
    host                 TEXT NOT NULL,
    port                 INTEGER NOT NULL DEFAULT 0,
    instance_name        TEXT NOT NULL DEFAULT '',
    default_db           TEXT NOT NULL DEFAULT '',
    auth_mode            TEXT NOT NULL,
    username             TEXT NOT NULL DEFAULT '',
    tls_mode             TEXT NOT NULL DEFAULT 'disable',
    trust_server_cert    INTEGER NOT NULL DEFAULT 0,
    save_password        INTEGER NOT NULL DEFAULT 0,
    ro_override_allowed  INTEGER NOT NULL DEFAULT 0,
    last_audit_status    TEXT NOT NULL DEFAULT '',
    last_audit_json      TEXT NOT NULL DEFAULT '',
    last_scanned_at      TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS scan_runs (
    id            TEXT PRIMARY KEY,
    server_id     TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    started_at    TEXT NOT NULL,
    finished_at   TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL,
    stats_json    TEXT NOT NULL DEFAULT '',
    warnings_json TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_scan_runs_server_id ON scan_runs(server_id);

CREATE TABLE IF NOT EXISTS databases (
    id            TEXT PRIMARY KEY,
    server_id     TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    state         TEXT NOT NULL DEFAULT '',
    accessible    INTEGER NOT NULL DEFAULT 0,
    owner         TEXT NOT NULL DEFAULT '',
    collation     TEXT NOT NULL DEFAULT '',
    size_mb       REAL NOT NULL DEFAULT 0,
    metadata_json TEXT NOT NULL DEFAULT '',
    last_seen_at  TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_databases_server_id ON databases(server_id);

CREATE TABLE IF NOT EXISTS db_objects (
    id               TEXT PRIMARY KEY,
    database_id      TEXT NOT NULL REFERENCES databases(id) ON DELETE CASCADE,
    schema_name      TEXT NOT NULL DEFAULT '',
    name             TEXT NOT NULL,
    object_type      TEXT NOT NULL,
    parent_object_id TEXT NULL REFERENCES db_objects(id) ON DELETE SET NULL,
    row_estimate     INTEGER NOT NULL DEFAULT 0,
    description      TEXT NOT NULL DEFAULT '',
    is_encrypted     INTEGER NOT NULL DEFAULT 0,
    metadata_json    TEXT NOT NULL DEFAULT '',
    content_hash     TEXT NOT NULL DEFAULT '',
    last_seen_at     TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_db_objects_database_id ON db_objects(database_id);
CREATE INDEX IF NOT EXISTS idx_db_objects_parent_object_id ON db_objects(parent_object_id);

CREATE TABLE IF NOT EXISTS columns (
    id                   TEXT PRIMARY KEY,
    object_id            TEXT NOT NULL REFERENCES db_objects(id) ON DELETE CASCADE,
    ordinal_pos          INTEGER NOT NULL DEFAULT 0,
    name                 TEXT NOT NULL,
    data_type            TEXT NOT NULL DEFAULT '',
    is_nullable          INTEGER NOT NULL DEFAULT 0,
    is_pk                INTEGER NOT NULL DEFAULT 0,
    default_expr         TEXT NOT NULL DEFAULT '',
    description          TEXT NOT NULL DEFAULT '',
    check_or_enum_values TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_columns_object_id ON columns(object_id);

CREATE TABLE IF NOT EXISTS foreign_keys (
    id              TEXT PRIMARY KEY,
    database_id     TEXT NOT NULL REFERENCES databases(id) ON DELETE CASCADE,
    constraint_name TEXT NOT NULL DEFAULT '',
    src_object_id   TEXT NOT NULL REFERENCES db_objects(id) ON DELETE CASCADE,
    src_column      TEXT NOT NULL DEFAULT '',
    dst_object_id   TEXT NOT NULL REFERENCES db_objects(id) ON DELETE CASCADE,
    dst_column      TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_foreign_keys_database_id ON foreign_keys(database_id);

CREATE TABLE IF NOT EXISTS routines (
    id           TEXT PRIMARY KEY,
    database_id  TEXT NOT NULL REFERENCES databases(id) ON DELETE CASCADE,
    schema_name  TEXT NOT NULL DEFAULT '',
    name         TEXT NOT NULL,
    routine_type TEXT NOT NULL,
    signature    TEXT NOT NULL DEFAULT '',
    description  TEXT NOT NULL DEFAULT '',
    definition   TEXT NOT NULL DEFAULT '',
    is_encrypted INTEGER NOT NULL DEFAULT 0,
    content_hash TEXT NOT NULL DEFAULT '',
    last_seen_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_routines_database_id ON routines(database_id);

CREATE TABLE IF NOT EXISTS principals (
    id                      TEXT PRIMARY KEY,
    server_id               TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    database_id             TEXT NULL REFERENCES databases(id) ON DELETE CASCADE,
    name                    TEXT NOT NULL,
    principal_type          TEXT NOT NULL,
    is_superuser_or_sysadmin INTEGER NOT NULL DEFAULT 0,
    is_disabled             INTEGER NOT NULL DEFAULT 0,
    metadata_json           TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_principals_server_id ON principals(server_id);
CREATE INDEX IF NOT EXISTS idx_principals_database_id ON principals(database_id);

CREATE TABLE IF NOT EXISTS principal_memberships (
    id                  TEXT PRIMARY KEY,
    server_id           TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    database_id         TEXT NULL REFERENCES databases(id) ON DELETE CASCADE,
    member_principal_id TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
    role_principal_id   TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_principal_memberships_server_id ON principal_memberships(server_id);
CREATE INDEX IF NOT EXISTS idx_principal_memberships_database_id ON principal_memberships(database_id);

CREATE TABLE IF NOT EXISTS permissions (
    id              TEXT PRIMARY KEY,
    server_id       TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    database_id     TEXT NULL REFERENCES databases(id) ON DELETE CASCADE,
    principal_id    TEXT NOT NULL REFERENCES principals(id) ON DELETE CASCADE,
    scope_type      TEXT NOT NULL DEFAULT '',
    object_name     TEXT NOT NULL DEFAULT '',
    permission_name TEXT NOT NULL DEFAULT '',
    state           TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_permissions_server_id ON permissions(server_id);
CREATE INDEX IF NOT EXISTS idx_permissions_database_id ON permissions(database_id);

CREATE TABLE IF NOT EXISTS external_links (
    id                   TEXT PRIMARY KEY,
    source_server_id     TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    source_database_id   TEXT NULL REFERENCES databases(id) ON DELETE CASCADE,
    link_type            TEXT NOT NULL,
    name                 TEXT NOT NULL DEFAULT '',
    provider             TEXT NOT NULL DEFAULT '',
    target_raw           TEXT NOT NULL DEFAULT '',
    target_host          TEXT NOT NULL DEFAULT '',
    target_db            TEXT NOT NULL DEFAULT '',
    resolved_server_id   TEXT NULL REFERENCES servers(id) ON DELETE SET NULL,
    resolved_database_id TEXT NULL REFERENCES databases(id) ON DELETE SET NULL,
    metadata_json        TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_external_links_server_id ON external_links(source_server_id);
CREATE INDEX IF NOT EXISTS idx_external_links_database_id ON external_links(source_database_id);

CREATE TABLE IF NOT EXISTS code_references (
    id                           TEXT PRIMARY KEY,
    source_database_id           TEXT NOT NULL REFERENCES databases(id) ON DELETE CASCADE,
    source_routine_or_object_name TEXT NOT NULL DEFAULT '',
    source_type                  TEXT NOT NULL DEFAULT '',
    target_server_raw            TEXT NOT NULL DEFAULT '',
    target_db_raw                TEXT NOT NULL DEFAULT '',
    target_schema_raw            TEXT NOT NULL DEFAULT '',
    target_object_raw            TEXT NOT NULL DEFAULT '',
    ref_kind                     TEXT NOT NULL,
    resolved_server_id           TEXT NULL REFERENCES servers(id) ON DELETE SET NULL,
    resolved_database_id         TEXT NULL REFERENCES databases(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_code_references_database_id ON code_references(source_database_id);

CREATE TABLE IF NOT EXISTS session_snapshots (
    id            TEXT PRIMARY KEY,
    scan_run_id   TEXT NOT NULL REFERENCES scan_runs(id) ON DELETE CASCADE,
    server_id     TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    captured_at   TEXT NOT NULL DEFAULT '',
    database_name TEXT NOT NULL DEFAULT '',
    login_name    TEXT NOT NULL DEFAULT '',
    client_host   TEXT NOT NULL DEFAULT '',
    client_ip     TEXT NOT NULL DEFAULT '',
    app_name      TEXT NOT NULL DEFAULT '',
    session_count INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_session_snapshots_server_id ON session_snapshots(server_id);
CREATE INDEX IF NOT EXISTS idx_session_snapshots_scan_run_id ON session_snapshots(scan_run_id);

CREATE TABLE IF NOT EXISTS manual_links (
    id                 TEXT PRIMARY KEY,
    external_link_id   TEXT NULL,
    source_server_id   TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    target_server_id   TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    target_database_id TEXT NULL REFERENCES databases(id) ON DELETE SET NULL,
    label              TEXT NOT NULL DEFAULT '',
    notes              TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_manual_links_source_server_id ON manual_links(source_server_id);

CREATE TABLE IF NOT EXISTS context_presets (
    id             TEXT PRIMARY KEY,
    name           TEXT NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    selection_json TEXT NOT NULL DEFAULT '',
    format         TEXT NOT NULL DEFAULT 'markdown',
    redact_hosts   INTEGER NOT NULL DEFAULT 0,
    created_at     TEXT NOT NULL DEFAULT '',
    updated_at     TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS annotations (
    id          TEXT PRIMARY KEY,
    target_kind TEXT NOT NULL,
    target_key  TEXT NOT NULL,
    notes       TEXT NOT NULL DEFAULT '',
    source      TEXT NOT NULL,
    revision    INTEGER NOT NULL DEFAULT 1,
    updated_at  TEXT NOT NULL DEFAULT ''
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_annotations_target ON annotations(target_kind, target_key);

CREATE TABLE IF NOT EXISTS bundle_imports (
    id             TEXT PRIMARY KEY,
    bundle_id      TEXT NOT NULL,
    content_sha256 TEXT NOT NULL,
    exported_at    TEXT NOT NULL DEFAULT '',
    exported_by    TEXT NOT NULL DEFAULT '',
    imported_at    TEXT NOT NULL DEFAULT '',
    summary_json   TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_bundle_imports_sha256 ON bundle_imports(content_sha256);

CREATE TABLE IF NOT EXISTS app_settings (
    key        TEXT PRIMARY KEY,
    value_json TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL DEFAULT ''
);
