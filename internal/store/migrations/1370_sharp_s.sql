-- "ß" is folded to "ss" now, as it is written in capitals and in Switzerland. The search
-- index and the keys made with the old rule follow; without that a stored "Großküche" would
-- not be found, and come in as a new job.
UPDATE jobs_fts SET title = replace(title, 'ß', 'ss'), company = replace(company, 'ß', 'ss'),
	location_text = replace(location_text, 'ß', 'ss'), description_text = replace(description_text, 'ß', 'ss')
WHERE instr(title || company || location_text || description_text, 'ß') > 0;

CREATE TEMP TABLE sharp_keys AS
SELECT id, canonical_key AS old, user_state, replace(canonical_key, 'ß', 'ss') AS key FROM jobs;
DELETE FROM sharp_keys WHERE key = old;
CREATE UNIQUE INDEX temp.sharp_ids ON sharp_keys(id);
CREATE INDEX temp.sharp_new ON sharp_keys(key);

-- The same job under both spellings: the one the user works with takes the
-- place, and the postings, of the one never touched.
CREATE TEMP TABLE sharp_pairs AS
SELECT keep, gone, key FROM (
	SELECT a.id AS keep, n.id AS gone, a.key, row_number() OVER (PARTITION BY n.id ORDER BY a.user_state = 'saved', a.id) AS nr
	FROM sharp_keys a JOIN jobs n ON n.canonical_key = a.key
	WHERE a.user_state NOT IN ('new','hidden') AND (n.user_state IN ('new','hidden') OR n.user_state = 'saved' AND a.user_state <> 'saved')
	AND a.id NOT IN (SELECT job_id FROM job_merges) AND n.id NOT IN (SELECT job_id FROM job_merges)
	AND trim(n.notes) = '' AND n.id NOT IN (SELECT job_id FROM applications)
	AND n.id NOT IN (SELECT job_id FROM job_tracking WHERE next_action || next_action_at || contact || deadline_at <> ''))
WHERE nr = 1;
UPDATE job_merges SET into_id = (SELECT keep FROM sharp_pairs WHERE gone = into_id) WHERE into_id IN (SELECT gone FROM sharp_pairs);
UPDATE jobs SET canonical_key = canonical_key || '|' || id, closed = 1 WHERE id IN (SELECT gone FROM sharp_pairs);
UPDATE job_sources SET job_id = (SELECT keep FROM sharp_pairs WHERE gone = job_id) WHERE job_id IN (SELECT gone FROM sharp_pairs);
UPDATE jobs SET closed = 0 WHERE id IN (SELECT keep FROM sharp_pairs)
	AND EXISTS (SELECT 1 FROM job_sources s WHERE s.job_id = jobs.id AND s.active = 1);

UPDATE OR IGNORE jobs SET canonical_key = (SELECT key FROM sharp_keys k WHERE k.id = jobs.id)
WHERE id IN (SELECT id FROM sharp_keys)
	AND user_state NOT IN ('new','hidden','saved') AND (id IN (SELECT keep FROM sharp_pairs) OR id NOT IN (SELECT id FROM sharp_keys WHERE key IN (SELECT key FROM sharp_pairs)));
UPDATE OR IGNORE jobs SET canonical_key = (SELECT key FROM sharp_keys k WHERE k.id = jobs.id)
WHERE id IN (SELECT id FROM sharp_keys)
	AND user_state = 'saved' AND (id IN (SELECT keep FROM sharp_pairs) OR id NOT IN (SELECT id FROM sharp_keys WHERE key IN (SELECT key FROM sharp_pairs)));
UPDATE OR IGNORE jobs SET canonical_key = (SELECT key FROM sharp_keys k WHERE k.id = jobs.id)
WHERE id IN (SELECT id FROM sharp_keys)
	AND (id IN (SELECT keep FROM sharp_pairs) OR id NOT IN (SELECT id FROM sharp_keys WHERE key IN (SELECT key FROM sharp_pairs)));
DROP TABLE sharp_pairs;
DROP TABLE sharp_keys;

-- The notes of an employer under both spellings are joined.
CREATE TEMP TABLE sharp_notes AS
SELECT company_slug AS old, notes, updated_at, replace(company_slug, 'ß', 'ss') AS key FROM company_notes;
DELETE FROM sharp_notes WHERE key NOT IN (SELECT key FROM sharp_notes WHERE key <> old);
DELETE FROM company_notes WHERE company_slug IN (SELECT old FROM sharp_notes);
INSERT OR REPLACE INTO company_notes(company_slug, notes, updated_at)
SELECT key, group_concat(notes, char(10) || char(10) ORDER BY at DESC), max(at)
FROM (SELECT key, notes, max(updated_at) AS at FROM sharp_notes GROUP BY key, notes) GROUP BY key;
DROP TABLE sharp_notes;
UPDATE OR IGNORE watched_companies SET company_slug = replace(company_slug, 'ß', 'ss') WHERE instr(company_slug, 'ß') > 0;
DELETE FROM watched_companies WHERE instr(company_slug, 'ß') > 0;
UPDATE saved_searches SET filter = json_set(filter, '$.companies', json(replace(json_extract(filter, '$.companies'), 'ß', 'ss')))
WHERE CASE WHEN json_valid(filter) THEN instr(json_extract(filter, '$.companies'), 'ß') > 0 END;
UPDATE OR IGNORE learning_plans SET skill_key = replace(skill_key, 'ß', 'ss') WHERE instr(skill_key, 'ß') > 0;
