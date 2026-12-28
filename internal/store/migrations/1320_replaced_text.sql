-- The text of the kept job that a merge replaced (that of an alert mail), for the undo.
ALTER TABLE job_merges ADD COLUMN old_text TEXT NOT NULL DEFAULT '';
ALTER TABLE job_merges ADD COLUMN old_html TEXT NOT NULL DEFAULT '';
