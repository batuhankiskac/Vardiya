-- "Sistem Yöneticisi" or "Phase II Research Nurse" name no level: the stored titles
-- are read again at the next start (collect.ReadTitlesAgainOnce).
INSERT INTO settings(key, value) VALUES ('cleanup.titles.1244', 'pending') ON CONFLICT(key) DO UPDATE SET value = 'pending';
-- An excluded job stayed excluded when its reason was gone (a deadline moved, a
-- city corrected), and so did every job of a wanted country: judge them again.
UPDATE jobs SET match_status = '', match_score = NULL, match_reasons = NULL, match_pre = 0,
	match_profile = '', match_hash = '', matched_at = '' WHERE match_status = 'filtered_out';
