-- The version of the profile that kept a job out of the funnel; another one looks at the
-- job again. Empty: skipped for another reason.
ALTER TABLE autopilot_jobs ADD COLUMN profile_version TEXT NOT NULL DEFAULT '';
