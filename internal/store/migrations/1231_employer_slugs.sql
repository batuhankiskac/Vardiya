-- Following an employer and company notes used the slug of the job's source. For
-- a job from a platform or feed ("kariyer") that covered every employer on it.
UPDATE OR REPLACE watched_companies SET company_slug = vardiya_employer(company_name)
WHERE company_name <> '' AND vardiya_feed(COALESCE((SELECT c.ats FROM companies c WHERE c.slug = watched_companies.company_slug), company_slug));

-- Nothing says which employer such notes are about: the ones the user has worked
-- with get a copy, and the old row stays.
INSERT OR IGNORE INTO company_notes(company_slug, notes, updated_at)
SELECT DISTINCT vardiya_employer(j.company), n.notes, n.updated_at
FROM company_notes n JOIN jobs j ON j.company_slug = n.company_slug
WHERE j.user_state NOT IN ('new', 'hidden') AND j.company <> ''
AND vardiya_feed(COALESCE((SELECT c.ats FROM companies c WHERE c.slug = n.company_slug), n.company_slug));
