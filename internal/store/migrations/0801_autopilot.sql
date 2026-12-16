-- Autopilot lane: per-day LLM budget counters, the funnel state of every job the
-- autopilot looked at (so a restart resumes where it stopped) and a short run log.

-- One row per (Europe/Istanbul calendar day, task class). "used" counts calls
-- that were reserved, not only finished ones: a crash never under-counts.
CREATE TABLE autopilot_usage (
    day   TEXT    NOT NULL,            -- YYYY-MM-DD in Europe/Istanbul
    class TEXT    NOT NULL,            -- extract | rerank
    used  INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (day, class)
);

-- Funnel state per job. stage: new | candidate | extracting | ready | ranked | skipped.
-- notified_at is set once the job was part of a notification (or notifications
-- are off), which is what keeps a job from being announced twice.
CREATE TABLE autopilot_jobs (
    job_id        INTEGER PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
    stage         TEXT    NOT NULL,
    reason        TEXT    NOT NULL DEFAULT '',
    pre           REAL    NOT NULL DEFAULT 0, -- keyword prefilter score 0-1
    attempts      INTEGER NOT NULL DEFAULT 0, -- failed rerank attempts
    discovered_at TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL,
    notified_at   TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX autopilot_jobs_stage ON autopilot_jobs(stage);

CREATE TABLE autopilot_runs (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    started_at    TEXT    NOT NULL,
    finished_at   TEXT    NOT NULL,
    trigger       TEXT    NOT NULL DEFAULT '',
    new_jobs      INTEGER NOT NULL DEFAULT 0,
    plausible     INTEGER NOT NULL DEFAULT 0,
    skipped       INTEGER NOT NULL DEFAULT 0,
    extract_calls INTEGER NOT NULL DEFAULT 0,
    rerank_calls  INTEGER NOT NULL DEFAULT 0,
    notified      INTEGER NOT NULL DEFAULT 0,
    summary       TEXT    NOT NULL DEFAULT '',
    error         TEXT    NOT NULL DEFAULT ''
);
