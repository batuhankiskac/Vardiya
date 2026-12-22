-- The note repeated the "added by you" badge in Turkish in every UI language.
UPDATE companies SET note = '' WHERE user_added = 1 AND note = 'Elle eklendi';

-- Capital letters with these accents are folded now, as the small ones were.
UPDATE OR IGNORE company_notes SET company_slug = replace(replace(replace(replace(replace(replace(replace(company_slug, 'é', 'e'), 'è', 'e'), 'á', 'a'), 'à', 'a'), 'ä', 'a'), 'ó', 'o'), 'ñ', 'n')
WHERE instr(company_slug, 'é') > 0 OR instr(company_slug, 'è') > 0 OR instr(company_slug, 'á') > 0 OR instr(company_slug, 'à') > 0 OR instr(company_slug, 'ä') > 0 OR instr(company_slug, 'ó') > 0 OR instr(company_slug, 'ñ') > 0;
UPDATE OR IGNORE watched_companies SET company_slug = replace(replace(replace(replace(replace(replace(replace(company_slug, 'é', 'e'), 'è', 'e'), 'á', 'a'), 'à', 'a'), 'ä', 'a'), 'ó', 'o'), 'ñ', 'n')
WHERE instr(company_slug, 'é') > 0 OR instr(company_slug, 'è') > 0 OR instr(company_slug, 'á') > 0 OR instr(company_slug, 'à') > 0 OR instr(company_slug, 'ä') > 0 OR instr(company_slug, 'ó') > 0 OR instr(company_slug, 'ñ') > 0;
