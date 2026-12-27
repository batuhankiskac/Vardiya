-- The search box did not know the city that the user corrected or that was read
-- from the text of a posting (see indexedPlace).
UPDATE jobs_fts SET location_text = vardiya_fold(CASE WHEN j.field_src LIKE '%"city":"user"%' THEN j.city ELSE j.location_text || ' ' || j.city END)
FROM jobs j WHERE j.id = jobs_fts.rowid AND j.city <> ''
	AND (j.field_src LIKE '%"city":"user"%' OR instr(vardiya_fold(j.location_text), vardiya_fold(j.city)) = 0);
