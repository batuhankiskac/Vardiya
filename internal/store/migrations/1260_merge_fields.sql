-- What a merge gave the kept job besides the star and the deadline, for its undo:
-- the fields the user had corrected on the copy ({"remote":["unknown",""]}: the
-- value and its source before), and whether the text of the copy was taken.
ALTER TABLE job_merges ADD COLUMN old_fields TEXT NOT NULL DEFAULT '';
ALTER TABLE job_merges ADD COLUMN text_given INTEGER NOT NULL DEFAULT 0;
