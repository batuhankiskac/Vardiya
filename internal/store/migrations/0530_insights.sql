-- Insights lane: saved learning plans, per-job interview prep and company notes.
-- The JSON shapes belong to internal/insights and internal/interview; the store
-- treats them as opaque text.

-- One plan per normalized skill key. saved = 0 rows are generated suggestions
-- the user has not kept yet (they also serve as the "already generated" cache).
CREATE TABLE learning_plans (
    skill_key       TEXT PRIMARY KEY,
    skill           TEXT NOT NULL,
    plan            TEXT NOT NULL,
    progress        TEXT NOT NULL DEFAULT '[]', -- JSON array of finished task IDs
    saved           INTEGER NOT NULL DEFAULT 0,
    profile_version TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);

-- One interview prep per job: questions, grounded answer outlines, the user's
-- practice answers and feedback, all inside one JSON document.
CREATE TABLE interview_prep (
    job_id          INTEGER PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
    data            TEXT NOT NULL,
    profile_version TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);

-- Free-form user notes about a company (keyed by jobs.company_slug).
CREATE TABLE company_notes (
    company_slug TEXT PRIMARY KEY,
    notes        TEXT NOT NULL DEFAULT '',
    updated_at   TEXT NOT NULL
);
