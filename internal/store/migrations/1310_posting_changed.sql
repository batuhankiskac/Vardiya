-- The employer rewrote the posting after these were made. For a package the parts that
-- were written from the old text: 1 CV, 2 letter, 4 answers.
ALTER TABLE applications ADD COLUMN posting_changed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE interview_prep ADD COLUMN posting_changed INTEGER NOT NULL DEFAULT 0;
