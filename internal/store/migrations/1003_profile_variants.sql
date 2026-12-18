-- v0.7: record which profile variant generated each application package.
ALTER TABLE applications ADD COLUMN profile_variant TEXT NOT NULL DEFAULT '';
