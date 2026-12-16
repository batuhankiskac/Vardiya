-- v0.4: one application package per job. The generated parts are JSON
-- (internal/apply owns their shape); user edits live in the same columns and
-- always win over regeneration.
CREATE TABLE applications (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id          INTEGER NOT NULL UNIQUE REFERENCES jobs(id) ON DELETE CASCADE,
    status          TEXT NOT NULL DEFAULT 'draft',   -- draft | ready | applied
    lang            TEXT NOT NULL DEFAULT 'en',      -- en | tr
    selection       TEXT NOT NULL DEFAULT '{}',      -- chosen fact IDs, emphasised skills
    bullets         TEXT NOT NULL DEFAULT '[]',      -- CV bullets with fact IDs and edits
    letter          TEXT NOT NULL DEFAULT '{}',
    answers         TEXT NOT NULL DEFAULT '[]',
    profile_version TEXT NOT NULL DEFAULT '',        -- profile.MatchVersion at generation
    pdf_path        TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);
CREATE INDEX applications_updated ON applications(updated_at DESC);
