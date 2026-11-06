ALTER TABLE users
  ADD COLUMN custom_profile_image BYTEA,
  ADD COLUMN custom_profile_image_mime TEXT,
  ADD COLUMN has_custom_profile_image BOOLEAN NOT NULL DEFAULT false,
  ALTER COLUMN time_classes SET DEFAULT '{blitz,rapid}';

UPDATE users
SET time_classes = array_remove(time_classes, 'daily')
WHERE 'daily' = ANY(time_classes);
