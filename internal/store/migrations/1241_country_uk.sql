-- The AI reading and the edit form stored "UK"; both store the ISO code "GB"
-- since then. The old jobs were missing in the "remote" filter of a user living
-- there, and a saved view for "UK" found no new job.
UPDATE jobs SET country = 'GB' WHERE country = 'UK';
UPDATE saved_searches SET filter = json_set(filter, '$.countries', json((
	SELECT json_group_array(DISTINCT CASE c.value WHEN 'UK' THEN 'GB' ELSE c.value END) FROM json_each(saved_searches.filter, '$.countries') c)))
WHERE CASE WHEN json_valid(filter) THEN EXISTS (SELECT 1 FROM json_each(saved_searches.filter, '$.countries') c WHERE c.value = 'UK') END;
