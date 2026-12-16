-- Tracker: per-job tracking data, state history and notification de-dup.
-- Free-text notes reuse jobs.notes (never touched by collectors).

CREATE TABLE job_tracking (
    job_id         INTEGER PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
    next_action    TEXT NOT NULL DEFAULT '',
    next_action_at TEXT NOT NULL DEFAULT '',
    contact        TEXT NOT NULL DEFAULT '',
    -- User-set deadline (TimeFormat); '' = fall back to jobs.deadline_at.
    deadline_at    TEXT NOT NULL DEFAULT '',
    updated_at     TEXT NOT NULL DEFAULT ''
);

CREATE TABLE job_state_history (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id     INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    from_state TEXT NOT NULL,
    to_state   TEXT NOT NULL,
    at         TEXT NOT NULL
);
CREATE INDEX job_state_history_job ON job_state_history(job_id, id);
CREATE INDEX job_state_history_at ON job_state_history(at);

-- One row per notification already shown; the key embeds the due time, so a
-- rescheduled deadline notifies again.
CREATE TABLE notified (
    key TEXT PRIMARY KEY,
    at  TEXT NOT NULL
);
