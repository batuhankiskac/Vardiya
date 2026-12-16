-- Per-source configuration for aggregators/platforms and user-added companies.
--   keywords   newline-separated title filter (empty = keep everything)
--   queries    newline-separated sub-requests (search phrases, categories, feed paths)
--   user_added 1 for companies created on the Sources screen (not in companies.yaml)
--   disabled   user switch: skipped by "fetch all" and scheduled runs
ALTER TABLE companies ADD COLUMN keywords TEXT NOT NULL DEFAULT '';
ALTER TABLE companies ADD COLUMN queries TEXT NOT NULL DEFAULT '';
ALTER TABLE companies ADD COLUMN user_added INTEGER NOT NULL DEFAULT 0;
ALTER TABLE companies ADD COLUMN disabled INTEGER NOT NULL DEFAULT 0;
