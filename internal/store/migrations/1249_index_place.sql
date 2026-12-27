-- 1248 took the posting's own text, and with it the country, out of the search
-- index of jobs with a corrected city (see indexedPlace).
UPDATE jobs_fts SET location_text = vardiya_fold(j.location_text || ' ' || j.city)
FROM jobs j WHERE j.id = jobs_fts.rowid AND j.field_src LIKE '%"city":"user"%';
