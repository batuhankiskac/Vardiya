-- When a job closed (kept by the statements with closeJob): "saved jobs that have
-- closed" names it also after the app was off for weeks.
ALTER TABLE jobs ADD COLUMN closed_at TEXT NOT NULL DEFAULT '';
UPDATE jobs SET closed_at = last_seen_at WHERE closed = 1;
-- The state the kept job had before the star of the merged copy moved to it ('' =
-- no star moved): undoing the merge gives it back.
ALTER TABLE job_merges ADD COLUMN star_from TEXT NOT NULL DEFAULT '';
