-- Target-company watchlist: employers whose new open postings should trigger a
-- native notification after a fetch run.
CREATE TABLE watched_companies (
    company_slug TEXT PRIMARY KEY,
    company_name TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
