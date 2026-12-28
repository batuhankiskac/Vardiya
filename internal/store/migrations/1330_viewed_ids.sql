-- The jobs with the lowest score of a saved view at the last look (JSON), '' = not known.
ALTER TABLE saved_searches ADD COLUMN viewed_ids TEXT NOT NULL DEFAULT '';
