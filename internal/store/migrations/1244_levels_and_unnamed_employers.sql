-- Titles whose level or type was read from the wrong word ("Genel Müdürlük
-- Güvenlik Görevlisi", "Junior Product Manager", "Avukat (Stajını Tamamlamış)",
-- "Full Time / Part Time"): they were excluded for the people they are for. The
-- next refresh reads them again and must not be answered with "not modified".
UPDATE companies SET etag = '', last_modified = '';
CREATE TEMP TABLE reread AS
SELECT id, seniority IN ('manager', 'director', 'lead') AND (k LIKE '% mudurlu%' OR k LIKE '% asistan%' OR k LIKE '% sekreter%' OR k LIKE '% sofor%'
		OR k LIKE '% assistant%' OR k LIKE '% secretary%' OR k LIKE '% driver%' OR k LIKE ' junior %' OR k LIKE ' jr %' OR k LIKE ' entry level %' OR k LIKE ' associate %') AS level,
	employment_type IN ('internship', 'new_grad') AND (k LIKE '% stajini %' OR k LIKE '% co op %' OR k LIKE '% koordinator%' OR k LIKE '% sorumlu%'
		OR k LIKE '% coordinator%' OR k LIKE '% manager%' OR k LIKE '% recruiter%' OR k LIKE '% specialist%')
	OR employment_type = 'part_time' AND (k LIKE '% full time %' OR k LIKE '% fulltime %' OR k LIKE '% tam %') AS kind
FROM (SELECT id, seniority, employment_type, ' ' || vardiya_key(title) || ' ' AS k FROM jobs
	WHERE COALESCE(json_extract(CASE WHEN json_valid(field_src) THEN field_src END, '$.seniority'), '') = ''
	AND COALESCE(json_extract(CASE WHEN json_valid(field_src) THEN field_src END, '$.employment_type'), '') = '');
UPDATE jobs SET match_status = '', match_score = NULL, match_reasons = NULL, match_pre = 0, match_profile = '', match_hash = '', matched_at = ''
WHERE match_status = 'filtered_out' AND id IN (SELECT id FROM reread WHERE level OR kind);
UPDATE jobs SET seniority = '' WHERE id IN (SELECT id FROM reread WHERE level OR kind);
UPDATE jobs SET employment_type = 'unknown' WHERE id IN (SELECT id FROM reread WHERE kind);
DROP TABLE reread;
-- Postings of a feed that does not name the employer are jobs of their own, as
-- 1237 did for public calls: the row stays with the posting it shows.
UPDATE OR IGNORE jobs SET canonical_key = canonical_key || '|' || source_id
WHERE source_id <> '' AND length(canonical_key) - length(replace(canonical_key, '|', '')) = 2
	AND (source LIKE 'x-%' OR source IN ('remotive', 'remoteok', 'arbeitnow', 'himalayas', 'weworkremotely', 'hackernews', 'kariyer', 'secretcv'))
	AND EXISTS (SELECT 1 FROM companies c WHERE c.slug = jobs.company_slug AND vardiya_key(c.name) = vardiya_key(jobs.company));
DELETE FROM job_sources WHERE EXISTS (SELECT 1 FROM jobs j JOIN companies c ON c.slug = j.company_slug AND vardiya_key(c.name) = vardiya_key(j.company)
	WHERE j.id = job_sources.job_id AND j.source = job_sources.source AND j.source_id <> job_sources.source_id
	AND (j.source LIKE 'x-%' OR j.source IN ('remotive', 'remoteok', 'arbeitnow', 'himalayas', 'weworkremotely', 'hackernews', 'kariyer', 'secretcv')));
