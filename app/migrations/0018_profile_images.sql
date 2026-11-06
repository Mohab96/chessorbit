ALTER TABLE users
  ADD COLUMN profile_image_url TEXT,
  ADD COLUMN profile_image_source TEXT CHECK (profile_image_source IN ('lichess', 'chess_com'));
