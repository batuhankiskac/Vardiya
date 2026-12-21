-- Date-only deadlines were stored as 23:59:59 UTC, which is the next day in
-- Turkey. The end of the day is 23:59:59 Turkish time (model.EndOfDay).
UPDATE jobs SET deadline_at = replace(deadline_at, 'T23:59:59Z', 'T20:59:59Z') WHERE deadline_at LIKE '%T23:59:59Z';
