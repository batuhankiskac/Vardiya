-- 1239 cleaned titles, employers and places but not their search index: "R&D"
-- and "H&M" no longer found the jobs that a board had sent as "R&amp;D".
UPDATE jobs_fts SET title = vardiya_fold(j.title), company = vardiya_fold(j.company), location_text = vardiya_fold(j.location_text)
FROM jobs j WHERE j.id = jobs_fts.rowid AND j.id IN (
	SELECT j.id FROM jobs j JOIN jobs_fts f ON f.rowid = j.id WHERE instr(f.title || f.company || f.location_text, '&') > 0
	AND (f.title <> vardiya_fold(j.title) OR f.company <> vardiya_fold(j.company) OR f.location_text <> vardiya_fold(j.location_text)));
