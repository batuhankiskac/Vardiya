-- The reminder marks of a merged copy that the kept job did not have (a JSON list of what
-- follows the job in their keys), for the undo.
ALTER TABLE job_merges ADD COLUMN reminded TEXT NOT NULL DEFAULT '[]';
