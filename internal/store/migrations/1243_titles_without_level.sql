-- "Staff Nurse", "Kitchen Staff", "Yönetici Adayı" and "Lead Generation ..." were
-- stored as senior, manager or lead and excluded for beginners. The next refresh
-- reads the level of the other titles ("Staff Engineer") again: it must not be
-- answered with "not modified".
UPDATE companies SET etag = '', last_modified = '';
UPDATE jobs SET match_status = '', match_score = NULL, match_reasons = NULL, match_pre = 0, match_profile = '', match_hash = '', matched_at = ''
WHERE match_status = 'filtered_out' AND seniority IN ('senior', 'manager', 'lead') AND COALESCE(json_extract(CASE WHEN json_valid(field_src) THEN field_src END, '$.seniority'), '') = ''
	AND (' ' || vardiya_key(title) || ' ' LIKE '% staff %' OR vardiya_key(title) LIKE '% aday%' OR vardiya_key(title) LIKE '%lead generation%');
UPDATE jobs SET seniority = ''
WHERE seniority IN ('senior', 'manager', 'lead') AND COALESCE(json_extract(CASE WHEN json_valid(field_src) THEN field_src END, '$.seniority'), '') = ''
	AND (' ' || vardiya_key(title) || ' ' LIKE '% staff %' OR vardiya_key(title) LIKE '% aday%' OR vardiya_key(title) LIKE '%lead generation%');
