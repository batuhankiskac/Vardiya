-- v0.9: structured salary. Filled from salary_text by internal/salary (at
-- upsert, from LLM extraction, and by Store.BackfillSalary at startup).
-- NULL min/max = no parsed amount. salary_net: 1 net, 0 gross, NULL unknown.
ALTER TABLE jobs ADD COLUMN salary_min REAL;
ALTER TABLE jobs ADD COLUMN salary_max REAL;
ALTER TABLE jobs ADD COLUMN salary_currency TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN salary_period TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN salary_net INTEGER;
