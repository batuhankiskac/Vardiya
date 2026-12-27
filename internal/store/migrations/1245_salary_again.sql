-- "35-40.000 TL", "Band 6 - £37,338", "asgari ücret + 5.000 TL", "nöbet başı
-- 3.000 TL" and pay stated both net and gross were read wrongly: BackfillSalary
-- parses every pay text again at the next start.
UPDATE jobs SET salary_min = NULL, salary_max = NULL, salary_currency = '', salary_period = '', salary_net = NULL WHERE salary_min IS NOT NULL;
