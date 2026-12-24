-- Amounts with the currency written without a space ("35.000USD", "40binTL")
-- are read now: BackfillSalary parses every pay text again at the next start.
UPDATE jobs SET salary_min = NULL, salary_max = NULL, salary_currency = '', salary_period = '', salary_net = NULL WHERE salary_min IS NOT NULL;
