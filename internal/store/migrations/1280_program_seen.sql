-- When the page of a tracked programme last offered to apply. changed_at stays that of
-- the season before when a page only drops its button and shows it again.
ALTER TABLE program_tracking ADD COLUMN seen_at TEXT NOT NULL DEFAULT '';
