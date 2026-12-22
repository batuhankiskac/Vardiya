-- The watchlist and company notes are keyed by the employer's name, so that its
-- postings on its own board, on platforms, from links and from e-mails count as one.
UPDATE OR REPLACE watched_companies SET company_slug = vardiya_employer(company_name)
WHERE vardiya_employer(company_name) <> '';

-- Notes of one employer under several slugs are joined, the newest first. A
-- note of a platform stays where it is (1231 made the copies).
CREATE TEMP TABLE new_notes AS
SELECT company_slug AS slug, notes, updated_at, CASE
	WHEN vardiya_feed(COALESCE(ats, company_slug)) = '1' THEN ''
	WHEN name <> '' THEN vardiya_employer(name)
	ELSE replace(company_slug, '-', '') END AS key
FROM (SELECT n.*, (SELECT c.ats FROM companies c WHERE c.slug = n.company_slug) AS ats, COALESCE(
		(SELECT j.company FROM jobs j WHERE j.company_slug = n.company_slug AND j.company <> '' ORDER BY j.last_seen_at DESC LIMIT 1),
		(SELECT c.name FROM companies c WHERE c.slug = n.company_slug), '') AS name
	FROM company_notes n);
DELETE FROM company_notes WHERE company_slug IN (SELECT slug FROM new_notes WHERE key <> '');
INSERT OR REPLACE INTO company_notes(company_slug, notes, updated_at)
SELECT key, group_concat(notes, char(10) || char(10) ORDER BY at DESC), max(at)
FROM (SELECT key, notes, max(updated_at) AS at FROM new_notes WHERE key <> '' GROUP BY key, notes)
GROUP BY key;
DROP TABLE new_notes;

-- An İŞKUR posting is its own job (the employer is hidden): the row stays with
-- the posting it shows, the others become jobs of their own.
UPDATE OR IGNORE jobs SET canonical_key = canonical_key || '|' || source_id
WHERE source = 'iskur' AND source_id <> '' AND length(canonical_key) - length(replace(canonical_key, '|', '')) = 2;
