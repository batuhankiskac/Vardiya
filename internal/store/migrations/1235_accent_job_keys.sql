-- 1234 for the keys of jobs: a job stored with "l oréal" is found as "l oreal" now.
CREATE TEMP TABLE accent_keys AS
SELECT id, canonical_key AS old, user_state, replace(replace(replace(replace(replace(replace(replace(canonical_key, 'é', 'e'), 'è', 'e'), 'á', 'a'), 'à', 'a'), 'ä', 'a'), 'ó', 'o'), 'ñ', 'n') AS key FROM jobs;
DELETE FROM accent_keys WHERE key = old;

-- The same job under both spellings: the one the user works with takes the
-- place, and the postings, of the one never touched.
CREATE TEMP TABLE accent_pairs AS
SELECT min(a.id) AS keep, n.id AS gone, a.key FROM accent_keys a JOIN jobs n ON n.canonical_key = a.key
WHERE a.user_state NOT IN ('new','hidden') AND n.user_state IN ('new','hidden') GROUP BY n.id;
UPDATE jobs SET canonical_key = canonical_key || '|' || id, closed = 1 WHERE id IN (SELECT gone FROM accent_pairs);
UPDATE job_sources SET job_id = (SELECT keep FROM accent_pairs WHERE gone = job_id) WHERE job_id IN (SELECT gone FROM accent_pairs);
UPDATE jobs SET closed = 0 WHERE id IN (SELECT keep FROM accent_pairs)
	AND EXISTS (SELECT 1 FROM job_sources s WHERE s.job_id = jobs.id AND s.active = 1);

UPDATE OR IGNORE jobs SET canonical_key = (SELECT key FROM accent_keys k WHERE k.id = jobs.id)
WHERE id IN (SELECT id FROM accent_keys)
	AND (id IN (SELECT keep FROM accent_pairs) OR canonical_key NOT IN (SELECT key FROM accent_pairs));
DROP TABLE accent_pairs;
DROP TABLE accent_keys;

-- Notes and watched companies 1234 left behind because the plain key existed.
CREATE TEMP TABLE accent_notes AS
SELECT company_slug AS old, notes, updated_at, replace(replace(replace(replace(replace(replace(replace(company_slug, 'é', 'e'), 'è', 'e'), 'á', 'a'), 'à', 'a'), 'ä', 'a'), 'ó', 'o'), 'ñ', 'n') AS key FROM company_notes;
DELETE FROM accent_notes WHERE key NOT IN (SELECT key FROM accent_notes WHERE key <> old);
DELETE FROM company_notes WHERE company_slug IN (SELECT old FROM accent_notes);
INSERT OR REPLACE INTO company_notes(company_slug, notes, updated_at)
SELECT key, group_concat(notes, char(10) || char(10) ORDER BY at DESC), max(at)
FROM (SELECT key, notes, max(updated_at) AS at FROM accent_notes GROUP BY key, notes) GROUP BY key;
DROP TABLE accent_notes;
DELETE FROM watched_companies WHERE company_slug <> replace(replace(replace(replace(replace(replace(replace(company_slug, 'é', 'e'), 'è', 'e'), 'á', 'a'), 'à', 'a'), 'ä', 'a'), 'ó', 'o'), 'ñ', 'n');
