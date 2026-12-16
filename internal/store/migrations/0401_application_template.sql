-- v0.5: CV template per application ("classic" | "modern"). Existing rows keep the classic template.
ALTER TABLE applications ADD COLUMN template TEXT NOT NULL DEFAULT 'classic';
