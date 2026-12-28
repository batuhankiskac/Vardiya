-- A mark of the notes, next step, contact and applications the kept job had when a merge
-- gave it the star; only other work since keeps the star at the undo. Empty: none.
ALTER TABLE job_merges ADD COLUMN star_work TEXT NOT NULL DEFAULT '';
