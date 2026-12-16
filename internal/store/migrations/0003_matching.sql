-- v0.3: matching results on jobs and the embedding cache.
-- jobs.match_score / match_reasons already exist (0001, nullable).

-- '' (never matched) | filtered_out | prefiltered | ranked
ALTER TABLE jobs ADD COLUMN match_status TEXT NOT NULL DEFAULT '';
-- Local prefilter score (0..1), comparable only within one prefilter method.
ALTER TABLE jobs ADD COLUMN match_pre REAL NOT NULL DEFAULT 0;
-- Profile match-version the result was computed against; differs from the
-- settings key 'profile.version' => the result is stale.
ALTER TABLE jobs ADD COLUMN match_profile TEXT NOT NULL DEFAULT '';
-- sha256(profile version | job input | prompt version): lets a re-run skip fresh rows.
ALTER TABLE jobs ADD COLUMN match_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN matched_at TEXT NOT NULL DEFAULT '';
CREATE INDEX jobs_match ON jobs(match_status, match_score DESC);

-- Embedding cache: key = sha256(text), per model. vec is little-endian float32.
CREATE TABLE embeddings (
    key        TEXT NOT NULL,
    model      TEXT NOT NULL,
    dim        INTEGER NOT NULL,
    vec        BLOB NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (key, model)
);
