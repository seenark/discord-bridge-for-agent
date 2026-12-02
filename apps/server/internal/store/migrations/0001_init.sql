-- Relay schema v1. All *_at columns are unix milliseconds (UTC).
-- Migration number ranges (never reuse across agents):
--   0001-0099 foundation, 0100-0199 core (jobs + MCP),
--   0200-0299 owner API, 0300-0399 discord side.

-- Single-row runtime settings (ADR 0004). Defaults match the spec table.
CREATE TABLE settings (
    id                        INTEGER PRIMARY KEY CHECK (id = 1),
    debounce_seconds          INTEGER NOT NULL DEFAULT 60,
    typing_extension_seconds  INTEGER NOT NULL DEFAULT 10,
    debounce_hard_cap_seconds INTEGER NOT NULL DEFAULT 300,
    follow_up_window_seconds  INTEGER NOT NULL DEFAULT 600,
    lease_seconds             INTEGER NOT NULL DEFAULT 1800,
    timeline_size             INTEGER NOT NULL DEFAULT 50,
    retention_days            INTEGER NOT NULL DEFAULT 30,
    paused                    INTEGER NOT NULL DEFAULT 0
) STRICT;
INSERT INTO settings (id) VALUES (1);

CREATE TABLE channel_mappings (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    guild_id     TEXT    NOT NULL DEFAULT '',
    channel_id   TEXT    NOT NULL UNIQUE,
    channel_name TEXT    NOT NULL DEFAULT '',
    repo         TEXT    NOT NULL,
    created_at   INTEGER NOT NULL
) STRICT;

CREATE TABLE categories (
    name        TEXT PRIMARY KEY,
    description TEXT    NOT NULL,
    playbook    TEXT    NOT NULL,
    sort_order  INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TABLE jobs (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    state              TEXT    NOT NULL CHECK (state IN (
        'awaiting_project','pending','claimed','needs_decision',
        'awaiting_approval','done','discarded','skipped','stalled')),
    source_kind        TEXT    NOT NULL CHECK (source_kind IN ('mention','send_to_agent')),
    guild_id           TEXT    NOT NULL DEFAULT '',
    channel_id         TEXT    NOT NULL,
    channel_name       TEXT    NOT NULL DEFAULT '',
    channel_kind       TEXT    NOT NULL CHECK (channel_kind IN ('guild','dm')),
    message_id         TEXT    NOT NULL,
    source_url         TEXT    NOT NULL DEFAULT '',
    can_post           INTEGER NOT NULL DEFAULT 1,
    mentioner_id       TEXT    NOT NULL,
    mentioner_name     TEXT    NOT NULL,
    project_repo       TEXT    NOT NULL DEFAULT '',
    previous_job_id    INTEGER REFERENCES jobs(id),
    timeline_markdown  TEXT    NOT NULL DEFAULT '',
    links_json         TEXT    NOT NULL DEFAULT '[]',
    category           TEXT    NOT NULL DEFAULT '',
    skip_reason        TEXT    NOT NULL DEFAULT '',
    progress_note      TEXT    NOT NULL DEFAULT '',
    lease_id           TEXT,
    lease_expires_at   INTEGER,
    lease_expiry_count INTEGER NOT NULL DEFAULT 0,
    post_error         TEXT    NOT NULL DEFAULT '',
    posted_reply       TEXT    NOT NULL DEFAULT '',
    posted_message_id  TEXT    NOT NULL DEFAULT '',
    posted_at          INTEGER,
    created_at         INTEGER NOT NULL,
    updated_at         INTEGER NOT NULL,
    finished_at        INTEGER,
    purged_at          INTEGER
) STRICT;
CREATE INDEX jobs_state_id ON jobs (state, id);
CREATE UNIQUE INDEX jobs_lease_id ON jobs (lease_id) WHERE lease_id IS NOT NULL;
CREATE INDEX jobs_followup ON jobs (channel_id, mentioner_id, created_at);
CREATE INDEX jobs_finished ON jobs (finished_at) WHERE finished_at IS NOT NULL AND purged_at IS NULL;

-- Follow-up messages appended to an open job.
CREATE TABLE job_updates (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id      INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    message_id  TEXT    NOT NULL,
    author_id   TEXT    NOT NULL,
    author_name TEXT    NOT NULL,
    at          INTEGER NOT NULL,
    markdown    TEXT    NOT NULL
) STRICT;
CREATE INDEX job_updates_job ON job_updates (job_id, at);

-- Files live under DATA_DIR; path is relative to it.
CREATE TABLE attachments (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id       INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    update_id    INTEGER REFERENCES job_updates(id) ON DELETE CASCADE,
    filename     TEXT    NOT NULL,
    content_type TEXT    NOT NULL,
    size         INTEGER NOT NULL,
    path         TEXT    NOT NULL,
    created_at   INTEGER NOT NULL
) STRICT;
CREATE INDEX attachments_job ON attachments (job_id);

CREATE TABLE decision_requests (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id      INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    question    TEXT    NOT NULL,
    options_json TEXT   NOT NULL DEFAULT '[]',
    answer      TEXT,
    answered_at INTEGER,
    created_at  INTEGER NOT NULL
) STRICT;
CREATE INDEX decision_requests_job ON decision_requests (job_id, id);

-- At most one result per job (submit_result moves the job out of claimed).
CREATE TABLE results (
    job_id         INTEGER PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
    category       TEXT    NOT NULL,
    confidence     REAL    NOT NULL,
    summary        TEXT    NOT NULL,
    artifacts_json TEXT    NOT NULL DEFAULT '[]',
    draft_reply    TEXT    NOT NULL,
    approved_reply TEXT    NOT NULL DEFAULT '',
    created_at     INTEGER NOT NULL
) STRICT;

-- Discord message ids that created or were appended to a job (dedupe).
CREATE TABLE seen_messages (
    message_id TEXT PRIMARY KEY,
    job_id     INTEGER REFERENCES jobs(id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL
) STRICT;

-- id_hash is the hex SHA-256 of the cookie value; the cookie itself is never stored.
CREATE TABLE sessions (
    id_hash      TEXT PRIMARY KEY,
    csrf_token   TEXT    NOT NULL,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL
) STRICT;
CREATE INDEX sessions_expires ON sessions (expires_at);

CREATE TABLE api_keys (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT    NOT NULL,
    key_hash     TEXT    NOT NULL UNIQUE,
    prefix       TEXT    NOT NULL,
    scopes       TEXT    NOT NULL, -- comma separated: jobs:read,jobs:work
    expires_at   INTEGER NOT NULL,
    revoked_at   INTEGER,
    last_used_at INTEGER,
    last_used_ip TEXT    NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL
) STRICT;

CREATE TABLE api_key_ips (
    api_key_id    INTEGER NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    ip            TEXT    NOT NULL,
    first_seen_at INTEGER NOT NULL,
    last_seen_at  INTEGER NOT NULL,
    PRIMARY KEY (api_key_id, ip)
) STRICT;

CREATE TABLE audit_log (
    id     INTEGER PRIMARY KEY AUTOINCREMENT,
    at     INTEGER NOT NULL,
    actor  TEXT    NOT NULL,
    action TEXT    NOT NULL,
    target TEXT    NOT NULL DEFAULT '',
    detail TEXT    NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX audit_log_at ON audit_log (at DESC, id DESC);
