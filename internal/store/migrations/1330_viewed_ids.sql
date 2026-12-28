-- The jobs of a saved view with a lowest score at the last look (JSON), '' = not known.
ALTER TABLE saved_searches ADD COLUMN viewed_ids TEXT NOT NULL DEFAULT '';
