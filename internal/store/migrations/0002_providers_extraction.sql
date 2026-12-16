-- v0.2: extraction columns, LLM providers/settings/usage/cache, job queue,
-- incremental URL state for sitemap-driven sources.

ALTER TABLE jobs ADD COLUMN role_category TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN summary TEXT NOT NULL DEFAULT '';
-- '' (never extracted) | queued | done | failed
ALTER TABLE jobs ADD COLUMN extraction_status TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN extraction_error TEXT NOT NULL DEFAULT '';
-- JSON [{"field":..., "quote":...}] verified against the posting text.
ALTER TABLE jobs ADD COLUMN evidence TEXT NOT NULL DEFAULT '';
-- JSON {"field": "jsonld"|"llm"|"user"}: who last decided a field's value.
-- Boards/heuristics are not listed (they are the lowest rank). Collectors
-- never overwrite a field decided by "llm" or "user".
ALTER TABLE jobs ADD COLUMN field_src TEXT NOT NULL DEFAULT '{}';
CREATE INDEX jobs_role ON jobs(role_category);

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- API keys are NOT stored here; they live in the OS keychain keyed by id.
CREATE TABLE providers (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    kind            TEXT NOT NULL,  -- openai | anthropic | cli_claude | cli_vibe | cli_opencode
    preset          TEXT NOT NULL DEFAULT '',
    base_url        TEXT NOT NULL DEFAULT '',
    model           TEXT NOT NULL DEFAULT '',
    cli_path        TEXT NOT NULL DEFAULT '',
    max_concurrency INTEGER NOT NULL DEFAULT 0,
    sort            INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE llm_usage (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    ts          TEXT NOT NULL,
    provider_id TEXT NOT NULL,
    model       TEXT NOT NULL,
    task        TEXT NOT NULL,
    tokens_in   INTEGER NOT NULL DEFAULT 0,
    tokens_out  INTEGER NOT NULL DEFAULT 0,
    cost_usd    REAL NOT NULL DEFAULT 0,
    cost_known  INTEGER NOT NULL DEFAULT 0,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    ok          INTEGER NOT NULL DEFAULT 1,
    cache_hit   INTEGER NOT NULL DEFAULT 0,
    error       TEXT NOT NULL DEFAULT ''
);
CREATE INDEX llm_usage_provider ON llm_usage(provider_id);

CREATE TABLE llm_cache (
    cache_key  TEXT PRIMARY KEY, -- sha256(task|prompt_version|provider|model|input)
    task       TEXT NOT NULL,
    response   TEXT NOT NULL,    -- JSON-encoded llm.Response
    created_at TEXT NOT NULL
);

CREATE TABLE job_queue (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    kind        TEXT NOT NULL,
    key         TEXT NOT NULL UNIQUE,  -- dedup: one live entry per logical job
    payload     TEXT NOT NULL DEFAULT '',
    state       TEXT NOT NULL DEFAULT 'pending', -- pending | running | done | failed
    attempts    INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 3,
    priority    INTEGER NOT NULL DEFAULT 0,
    next_run_at TEXT NOT NULL DEFAULT '',
    last_error  TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);
CREATE INDEX job_queue_state ON job_queue(state, priority DESC, id);

-- Per-URL state of sitemap-driven sources: only new or changed URLs are fetched.
CREATE TABLE url_state (
    url        TEXT PRIMARY KEY,
    source     TEXT NOT NULL,
    kind       TEXT NOT NULL DEFAULT '',   -- job | program
    lastmod    TEXT NOT NULL DEFAULT '',   -- from the sitemap
    fetched_at TEXT NOT NULL DEFAULT '',
    job_id     INTEGER NOT NULL DEFAULT 0,
    status     TEXT NOT NULL DEFAULT '',   -- ok | gone | error | skipped
    error      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX url_state_source ON url_state(source);

CREATE TABLE source_runs (
    source      TEXT PRIMARY KEY,
    last_run_at TEXT NOT NULL DEFAULT '',
    last_error  TEXT NOT NULL DEFAULT '',
    last_fetched INTEGER NOT NULL DEFAULT 0,
    last_new    INTEGER NOT NULL DEFAULT 0
);
