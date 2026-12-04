ALTER TABLE servers ADD COLUMN ro_override_mode TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN ro_override_expires_at TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN ro_override_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN ro_override_ticket TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN ro_override_actor TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN ro_override_accepted_at TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN ro_override_audit_codes TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS security_audit_log (
    seq           INTEGER PRIMARY KEY,
    id            TEXT NOT NULL UNIQUE,
    occurred_at   TEXT NOT NULL,
    event_type    TEXT NOT NULL,
    severity      TEXT NOT NULL,
    workspace_id  TEXT NOT NULL DEFAULT 'default',
    actor_os      TEXT NOT NULL DEFAULT '',
    server_id     TEXT NOT NULL DEFAULT '',
    server_name   TEXT NOT NULL DEFAULT '',
    database_name TEXT NOT NULL DEFAULT '',
    summary       TEXT NOT NULL DEFAULT '',
    details_json  TEXT NOT NULL DEFAULT '',
    prev_hash     TEXT NOT NULL,
    entry_hash    TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_security_audit_occurred_at ON security_audit_log(occurred_at DESC, seq DESC);
CREATE INDEX IF NOT EXISTS idx_security_audit_server_id ON security_audit_log(server_id);
CREATE INDEX IF NOT EXISTS idx_security_audit_event_type ON security_audit_log(event_type);
