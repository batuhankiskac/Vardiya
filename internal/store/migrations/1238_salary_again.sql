-- Pay by the hour or the day in more words, pay per piece and "47 bin 500" are
-- read now: BackfillSalary parses every pay text again at the next start.
UPDATE jobs SET salary_min = NULL, salary_max = NULL, salary_currency = '', salary_period = '', salary_net = NULL WHERE salary_min IS NOT NULL;
