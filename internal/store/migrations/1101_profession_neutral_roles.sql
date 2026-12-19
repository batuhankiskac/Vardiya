-- v0.8: profession-neutral role categories and the closed seniority set.
-- Jobs whose role_category is the legacy "business" (or any value no longer
-- in roles.All) are reset to unclassified; Store.BackfillRoleCategory (run at
-- startup) re-guesses them with roles.FromTitle. The LLM/user source mark is
-- dropped with the value so the new guess and later extractions may write it.
-- Keep this list equal to roles.All (store_test checks it).
UPDATE jobs SET role_category = '',
	field_src = CASE WHEN json_valid(field_src) THEN json_remove(field_src, '$.role_category') ELSE field_src END
WHERE role_category <> '' AND role_category NOT IN (
	'software','data','devops-cloud','security','hardware-embedded','product-design',
	'engineering','healthcare','education','finance-accounting','sales-marketing','hr-admin','customer-service',
	'legal','operations-logistics','manufacturing-trades','hospitality-retail','media-creative','public-social','other');

-- Seniority values outside intern|junior|mid|senior|lead|manager|director:
-- staff / principal individual contributors count as senior.
UPDATE jobs SET seniority = 'senior' WHERE seniority IN ('staff','principal');
