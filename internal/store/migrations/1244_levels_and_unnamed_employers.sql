-- Titles whose level or type was read from the wrong word ("Genel Müdürlük
-- Güvenlik Görevlisi", "Junior Product Manager", "Avukat (Stajını Tamamlamış)",
-- "Full Time / Part Time"): they were excluded for the people they are for. The
-- rules need Go, so this only arms collect.ReadTitlesAgainOnce for the startup.
INSERT OR IGNORE INTO settings(key, value) VALUES ('cleanup.titles.1244', 'pending');
UPDATE companies SET etag = '', last_modified = '';
-- Postings of a feed that does not name the employer are jobs of their own, as
-- 1237 did for public calls: the row stays with the posting it shows.
UPDATE OR IGNORE jobs SET canonical_key = canonical_key || '|' || source_id
WHERE source_id <> '' AND length(canonical_key) - length(replace(canonical_key, '|', '')) = 2
	AND (source LIKE 'x-%' OR source IN ('remotive', 'remoteok', 'arbeitnow', 'himalayas', 'weworkremotely', 'hackernews', 'kariyer', 'secretcv'))
	AND EXISTS (SELECT 1 FROM companies c WHERE c.slug = jobs.company_slug AND vardiya_key(c.name) = vardiya_key(jobs.company));
DELETE FROM job_sources WHERE EXISTS (SELECT 1 FROM jobs j JOIN companies c ON c.slug = j.company_slug AND vardiya_key(c.name) = vardiya_key(j.company)
	WHERE j.id = job_sources.job_id AND j.source = job_sources.source AND j.source_id <> job_sources.source_id
	AND (j.source LIKE 'x-%' OR j.source IN ('remotive', 'remoteok', 'arbeitnow', 'himalayas', 'weworkremotely', 'hackernews', 'kariyer', 'secretcv')));
