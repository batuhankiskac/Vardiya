-- The text a merge gave the kept job: a refresh may change that of the copy before
-- the undo. Empty for older merges, which compare with the copy.
ALTER TABLE job_merges ADD COLUMN given_text TEXT NOT NULL DEFAULT '';
