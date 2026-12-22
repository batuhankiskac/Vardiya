-- extraction_provider_failed: the last extraction failed because of the
-- provider, not the posting (0 no, 1 rejected or missing key, 2 other).
ALTER TABLE jobs ADD COLUMN extraction_provider_failed INTEGER NOT NULL DEFAULT 0;
-- last_viewed_id: the highest job id when the view was last opened. A job's
-- first_seen_at is the start of its fetch, which can be before that. -1: unknown.
ALTER TABLE saved_searches ADD COLUMN last_viewed_id INTEGER NOT NULL DEFAULT -1;
