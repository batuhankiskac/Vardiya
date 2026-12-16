-- Quality flags (stale / duplicate / suspicious / no apply link) are derived
-- data: internal/quality computes them, the store keeps the last result so
-- the inbox can filter and badge without recomputing. Safe to truncate; the
-- next scan rebuilds it.
CREATE TABLE job_flags (
    job_id INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    code   TEXT NOT NULL,
    detail TEXT NOT NULL DEFAULT '',
    ref    INTEGER NOT NULL DEFAULT 0, -- duplicate group id (lowest job id), else 0
    PRIMARY KEY (job_id, code)
);
CREATE INDEX job_flags_code ON job_flags(code, job_id);

-- User decision "these two rows are the same job": the duplicate (job_id) is
-- hidden from every list and its postings are shown on the kept job (into_id).
-- The duplicate row stays, so collectors keep matching it by canonical_key.
CREATE TABLE job_merges (
    job_id    INTEGER PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
    into_id   INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    merged_at TEXT NOT NULL
);
CREATE INDEX job_merges_into ON job_merges(into_id);
