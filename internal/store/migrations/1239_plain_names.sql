-- Titles and employers that a board sends as HTML ("R&amp;D", "Johnson &amp;
-- Johnson") are stored clean now. Without this a job would count as retitled at
-- the next fetch and lose its score, and the notes, the watchlist entry and the
-- saved views of the employer would point to a key no job has any more.
CREATE TEMP TABLE plain_names AS
SELECT vardiya_employer(company) AS old, max(vardiya_employer(vardiya_plain(company))) AS key
FROM (SELECT company FROM jobs UNION SELECT company_name FROM watched_companies)
WHERE instr(company, '&') > 0 AND instr(company, ';') > 0 GROUP BY 1;
DELETE FROM plain_names WHERE old = key OR old = '' OR key = '';

CREATE TEMP TABLE plain_notes AS
SELECT n.company_slug AS slug, n.notes, n.updated_at, COALESCE(p.key, n.company_slug) AS key
FROM company_notes n LEFT JOIN plain_names p ON p.old = n.company_slug
WHERE p.old IS NOT NULL OR n.company_slug IN (SELECT key FROM plain_names);
DELETE FROM company_notes WHERE company_slug IN (SELECT slug FROM plain_notes);
INSERT OR REPLACE INTO company_notes(company_slug, notes, updated_at)
SELECT key, group_concat(notes, char(10) || char(10) ORDER BY at DESC), max(at)
FROM (SELECT key, notes, max(updated_at) AS at FROM plain_notes GROUP BY key, notes) GROUP BY key;
DROP TABLE plain_notes;

UPDATE OR IGNORE watched_companies SET company_slug = (SELECT key FROM plain_names WHERE old = company_slug), company_name = vardiya_plain(company_name)
WHERE company_slug IN (SELECT old FROM plain_names);
DELETE FROM watched_companies WHERE company_slug IN (SELECT old FROM plain_names);

UPDATE saved_searches SET filter = json_set(filter, '$.companies', json((
	SELECT json_group_array(COALESCE((SELECT key FROM plain_names WHERE old = c.value), c.value)) FROM json_each(saved_searches.filter, '$.companies') c)))
WHERE CASE WHEN json_valid(filter) THEN EXISTS (SELECT 1 FROM json_each(saved_searches.filter, '$.companies') c JOIN plain_names p ON p.old = c.value) END;
DROP TABLE plain_names;

UPDATE jobs SET title = vardiya_plain(title), company = vardiya_plain(company), department = vardiya_plain(department), location_text = vardiya_plain(location_text)
WHERE instr(title || company || department || location_text, '&') > 0;
