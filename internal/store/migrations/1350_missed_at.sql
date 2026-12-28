-- When an answer of a feed first came without the posting, '' while it is listed. Time
-- without any answer (the source failed, the app was closed) says nothing about it.
ALTER TABLE job_sources ADD COLUMN missed_at TEXT NOT NULL DEFAULT '';
