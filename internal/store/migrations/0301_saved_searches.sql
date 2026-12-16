-- Saved searches ("smart views"): a named inbox filter set. The filter is the
-- JSON of model.JobFilter. last_viewed_at (UTC, model.TimeFormat) is when the
-- user last opened the view; jobs with first_seen_at after it count as new.
CREATE TABLE saved_searches (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    name           TEXT NOT NULL,
    filter         TEXT NOT NULL,
    created_at     TEXT NOT NULL,
    last_viewed_at TEXT NOT NULL,
    sort           INTEGER NOT NULL DEFAULT 0
);
