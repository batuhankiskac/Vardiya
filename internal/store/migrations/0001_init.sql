-- Companies mirror data/companies.yaml (synced at startup) plus fetch health.
CREATE TABLE companies (
    slug            TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    ats             TEXT NOT NULL,
    board           TEXT NOT NULL,
    region          TEXT NOT NULL DEFAULT '',
    country         TEXT NOT NULL DEFAULT '',
    note            TEXT NOT NULL DEFAULT '',
    website         TEXT NOT NULL DEFAULT '',
    countries       TEXT NOT NULL DEFAULT '', -- comma-separated ISO-2 filter
    enabled         INTEGER NOT NULL DEFAULT 1,
    last_fetch_at   TEXT NOT NULL DEFAULT '',
    last_success_at TEXT NOT NULL DEFAULT '',
    last_error      TEXT NOT NULL DEFAULT '',
    last_duration_ms INTEGER NOT NULL DEFAULT 0,
    -- HTTP validators of the last successful board response (conditional GET).
    etag            TEXT NOT NULL DEFAULT '',
    last_modified   TEXT NOT NULL DEFAULT ''
);

CREATE TABLE jobs (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    canonical_key    TEXT NOT NULL UNIQUE,
    source           TEXT NOT NULL,
    source_id        TEXT NOT NULL,
    url              TEXT NOT NULL,
    apply_url        TEXT NOT NULL DEFAULT '',
    title            TEXT NOT NULL,
    company          TEXT NOT NULL,
    company_slug     TEXT NOT NULL,
    department       TEXT NOT NULL DEFAULT '',
    location_text    TEXT NOT NULL DEFAULT '',
    city             TEXT NOT NULL DEFAULT '',
    country          TEXT NOT NULL DEFAULT '',
    remote           TEXT NOT NULL DEFAULT 'unknown',
    employment_type  TEXT NOT NULL DEFAULT 'unknown',
    seniority        TEXT NOT NULL DEFAULT '',
    description_html TEXT NOT NULL DEFAULT '',
    description_text TEXT NOT NULL DEFAULT '',
    posted_at        TEXT NOT NULL DEFAULT '',
    deadline_at      TEXT NOT NULL DEFAULT '',
    salary_text      TEXT NOT NULL DEFAULT '',
    language         TEXT NOT NULL DEFAULT '',
    first_seen_at    TEXT NOT NULL,
    last_seen_at     TEXT NOT NULL,
    closed           INTEGER NOT NULL DEFAULT 0,
    user_state       TEXT NOT NULL DEFAULT 'new',
    notes            TEXT NOT NULL DEFAULT '',
    -- Reserved for later versions (extraction / matching); kept nullable.
    skills_required  TEXT,
    skills_nice      TEXT,
    requirements     TEXT,
    extracted_at     TEXT,
    match_score      REAL,
    match_reasons    TEXT
);

CREATE INDEX jobs_company ON jobs(company_slug);
CREATE INDEX jobs_sort ON jobs(posted_at DESC, first_seen_at DESC);
CREATE INDEX jobs_type ON jobs(employment_type);
CREATE INDEX jobs_city ON jobs(city);

-- Every board posting that was merged into a job. A job stays open while at
-- least one of its postings is active; dedup keeps all URLs here.
CREATE TABLE job_sources (
    source        TEXT NOT NULL,
    company_slug  TEXT NOT NULL,
    source_id     TEXT NOT NULL,
    job_id        INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    url           TEXT NOT NULL,
    apply_url     TEXT NOT NULL DEFAULT '',
    first_seen_at TEXT NOT NULL,
    last_seen_at  TEXT NOT NULL,
    active        INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (source, company_slug, source_id)
);
CREATE INDEX job_sources_job ON job_sources(job_id);

-- Full-text index. Maintained from Go (store.upsert), not by triggers, because
-- the indexed text is pre-folded with text.Fold (ı/İ/I -> i, ş -> s, ...):
-- unicode61 alone does not fold the Turkish dotless i, so "muhendis" would
-- miss "Mühendis"/"MÜHENDİS". Queries are folded the same way. rowid = jobs.id.
CREATE VIRTUAL TABLE jobs_fts USING fts5(
    title, company, location_text, description_text,
    tokenize="unicode61 remove_diacritics 2"
);
