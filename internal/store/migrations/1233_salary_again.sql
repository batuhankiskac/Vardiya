-- Job pages without an amount were stored with an empty pay text ("TRY - MONTH").
UPDATE jobs SET salary_text = '' WHERE salary_text GLOB '[A-Z][A-Z][A-Z] - [A-Z]*' AND substr(salary_text, 7) IN ('HOUR', 'DAY', 'WEEK', 'MONTH', 'YEAR');
-- Weekly pay and spaces between thousands are read now: BackfillSalary parses
-- every pay text again at the next start.
UPDATE jobs SET salary_min = NULL, salary_max = NULL, salary_currency = '', salary_period = '', salary_net = NULL WHERE salary_min IS NOT NULL;
