-- Programlar: seasonal talent programs (yaz stajı, MT, ...) with yearly
-- application windows. Rows with source 'seed' are re-synced from the embedded
-- seed file at startup; user tracking and windows survive a re-sync.

CREATE TABLE programs (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    key          TEXT NOT NULL UNIQUE,      -- stable slug (seed key, or generated for user/youthall rows)
    company      TEXT NOT NULL,
    name         TEXT NOT NULL,
    type         TEXT NOT NULL,             -- summer_internship | term_internship | long_internship | management_trainee | new_grad
    classes      TEXT NOT NULL DEFAULT '',  -- allowed class years, comma separated ('' = unknown)
    new_grad_ok  INTEGER NOT NULL DEFAULT 0,
    min_gpa      REAL NOT NULL DEFAULT 0,   -- 4.0 scale, 0 = unknown
    departments  TEXT NOT NULL DEFAULT '',  -- '|' separated, '' = any / unknown
    location     TEXT NOT NULL DEFAULT '',
    start_month  INTEGER NOT NULL DEFAULT 0, -- typical window, 1-12, 0 = unknown
    end_month    INTEGER NOT NULL DEFAULT 0,
    url          TEXT NOT NULL DEFAULT '',
    source       TEXT NOT NULL,             -- seed | youthall | user
    notes        TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL
);

-- Known application windows per year (dates YYYY-MM-DD, '' = unknown end).
CREATE TABLE program_windows (
    program_id INTEGER NOT NULL REFERENCES programs(id) ON DELETE CASCADE,
    year       INTEGER NOT NULL,
    open_date  TEXT NOT NULL DEFAULT '',
    close_date TEXT NOT NULL DEFAULT '',
    confidence TEXT NOT NULL,               -- verified | estimated
    source     TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (program_id, year)
);

CREATE TABLE program_tracking (
    program_id  INTEGER PRIMARY KEY REFERENCES programs(id) ON DELETE CASCADE,
    lead_days   INTEGER NOT NULL DEFAULT 14,
    status      TEXT NOT NULL DEFAULT '',   -- '' unknown | closed | open
    apply_url   TEXT NOT NULL DEFAULT '',
    checked_at  TEXT NOT NULL DEFAULT '',
    changed_at  TEXT NOT NULL DEFAULT '',
    tracked_at  TEXT NOT NULL
);
