-- The watchlist and company notes are keyed by the employer's name, so that its
-- postings on its own board, on platforms, from links and from e-mails count as one.
UPDATE OR REPLACE watched_companies SET company_slug = vardiya_employer(company_name)
WHERE vardiya_employer(company_name) <> '';

INSERT OR IGNORE INTO company_notes(company_slug, notes, updated_at)
SELECT vardiya_employer(name), notes, updated_at FROM (
	SELECT n.notes, n.updated_at, COALESCE(
		(SELECT j.company FROM jobs j WHERE j.company_slug = n.company_slug AND j.company <> '' ORDER BY j.last_seen_at DESC LIMIT 1),
		(SELECT c.name FROM companies c WHERE c.slug = n.company_slug), '') AS name
	FROM company_notes n
	WHERE NOT vardiya_feed(COALESCE((SELECT c.ats FROM companies c WHERE c.slug = n.company_slug), n.company_slug)))
WHERE vardiya_employer(name) <> '';

-- An İŞKUR posting is its own job (the employer is hidden): the row stays with
-- the posting it shows, the others become jobs of their own.
UPDATE OR IGNORE jobs SET canonical_key = canonical_key || '|' || source_id
WHERE source = 'iskur' AND source_id <> '' AND length(canonical_key) - length(replace(canonical_key, '|', '')) = 2;
