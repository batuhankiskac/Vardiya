-- "Acme A.Ş." and "Acme" are one employer: the key no longer has the legal form. The notes
-- (joined), the watchlist and the saved views follow.
CREATE TEMP TABLE legal_names AS
SELECT replace(vardiya_key(company), ' ', '') AS old, max(vardiya_employer(company)) AS key
FROM (SELECT company FROM jobs UNION SELECT company_name FROM watched_companies) GROUP BY 1;
DELETE FROM legal_names WHERE old = key OR old = '' OR key = '';

CREATE TEMP TABLE legal_notes AS
SELECT n.company_slug AS slug, n.notes, n.updated_at, COALESCE(p.key, n.company_slug) AS key
FROM company_notes n LEFT JOIN legal_names p ON p.old = n.company_slug
WHERE p.old IS NOT NULL OR n.company_slug IN (SELECT key FROM legal_names);
DELETE FROM company_notes WHERE company_slug IN (SELECT slug FROM legal_notes);
INSERT OR REPLACE INTO company_notes(company_slug, notes, updated_at)
SELECT key, group_concat(notes, char(10) || char(10) ORDER BY at DESC), max(at)
FROM (SELECT key, notes, max(updated_at) AS at FROM legal_notes GROUP BY key, notes) GROUP BY key;
DROP TABLE legal_notes;

UPDATE OR IGNORE watched_companies SET company_slug = (SELECT key FROM legal_names WHERE old = company_slug)
WHERE company_slug IN (SELECT old FROM legal_names);
DELETE FROM watched_companies WHERE company_slug IN (SELECT old FROM legal_names);

UPDATE saved_searches SET filter = json_set(filter, '$.companies', json((
	SELECT json_group_array(DISTINCT COALESCE((SELECT key FROM legal_names WHERE old = c.value), c.value)) FROM json_each(saved_searches.filter, '$.companies') c)))
WHERE CASE WHEN json_valid(filter) THEN EXISTS (SELECT 1 FROM json_each(saved_searches.filter, '$.companies') c JOIN legal_names p ON p.old = c.value) END;
DROP TABLE legal_names;
