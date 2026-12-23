-- A call on Kariyer Kapısı is its own job (one public body uses the same title
-- for many calls): the row stays with the call it shows, as 1232 did for İŞKUR.
UPDATE OR IGNORE jobs SET canonical_key = canonical_key || '|' || source_id
WHERE source = 'kariyerkapisi' AND source_id <> '' AND length(canonical_key) - length(replace(canonical_key, '|', '')) = 2;
-- The other calls become jobs of their own at the next fetch. As known postings
-- they would come without their text, so they are forgotten here.
DELETE FROM job_sources WHERE source = 'kariyerkapisi'
	AND NOT EXISTS (SELECT 1 FROM jobs j WHERE j.id = job_sources.job_id AND j.source = 'kariyerkapisi' AND j.source_id = job_sources.source_id);
