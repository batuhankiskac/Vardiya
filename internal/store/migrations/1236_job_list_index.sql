-- The list, its counts and the saved views read these columns of every job. In
-- the table they lie behind the description, so each count read the whole file.
CREATE INDEX jobs_list ON jobs(posted_at, first_seen_at, closed, user_state, employment_type, remote, city, country, source,
	role_category, company, company_slug, seniority, match_status, match_score, match_pre);
