-- What a merge changed on the kept job, for undoing it.
-- star_row: the history row of the moved star, or, for a job that the merge took
-- out of hiding (star_to = the state it has again), the last row at that time.
ALTER TABLE job_merges ADD COLUMN star_row INTEGER NOT NULL DEFAULT 0;
ALTER TABLE job_merges ADD COLUMN star_to TEXT NOT NULL DEFAULT '';
-- The deadline before the user's own one of the copy moved here (NULL = none moved).
ALTER TABLE job_merges ADD COLUMN old_deadline TEXT;
ALTER TABLE job_merges ADD COLUMN old_deadline_src TEXT NOT NULL DEFAULT '';
UPDATE job_merges SET star_row = COALESCE((SELECT MAX(h.id) FROM job_state_history h
    WHERE h.job_id = job_merges.into_id AND h.to_state = 'saved' AND h.at = job_merges.merged_at), 0) WHERE star_from <> '';
