-- Application & service portfolio mapping across multiple servers, databases, objects, routines, accounts, and external systems.
-- Asset references use stable canonical keys (same convention as annotations) so mappings survive rescans and bundle remapping.
CREATE TABLE IF NOT EXISTS applications (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    slug        TEXT NOT NULL UNIQUE,
    kind        TEXT NOT NULL DEFAULT 'application',
    environment TEXT NOT NULL DEFAULT '',
    criticality TEXT NOT NULL DEFAULT 'medium',
    lifecycle   TEXT NOT NULL DEFAULT 'active',
    owner       TEXT NOT NULL DEFAULT '',
    repo_url    TEXT NOT NULL DEFAULT '',
    tags_json   TEXT NOT NULL DEFAULT '[]',
    notes       TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_applications_name ON applications(name);
CREATE INDEX IF NOT EXISTS idx_applications_kind_env ON applications(kind, environment);

CREATE TABLE IF NOT EXISTS application_assets (
    id             TEXT PRIMARY KEY,
    application_id TEXT NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    asset_kind     TEXT NOT NULL,
    asset_key      TEXT NOT NULL,
    display_name   TEXT NOT NULL DEFAULT '',
    usage_role     TEXT NOT NULL DEFAULT 'uses',
    notes          TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_application_assets_unique
    ON application_assets(application_id, asset_kind, asset_key);
CREATE INDEX IF NOT EXISTS idx_application_assets_app
    ON application_assets(application_id);
CREATE INDEX IF NOT EXISTS idx_application_assets_lookup
    ON application_assets(asset_kind, asset_key);
