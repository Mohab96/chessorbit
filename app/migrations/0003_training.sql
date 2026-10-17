-- 0003_training.sql
-- Lichess puzzle database + user attempts.

CREATE TABLE puzzles (
  id               TEXT PRIMARY KEY,
  fen              TEXT NOT NULL,
  moves            TEXT NOT NULL,
  rating           INT NOT NULL,
  rating_deviation INT,
  popularity       INT,
  nb_plays         INT,
  themes           TEXT[] NOT NULL DEFAULT '{}'
);
CREATE INDEX idx_puzzles_themes ON puzzles USING GIN (themes);
CREATE INDEX idx_puzzles_rating ON puzzles (rating);

CREATE TABLE puzzle_attempts (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  puzzle_id    TEXT NOT NULL REFERENCES puzzles(id) ON DELETE CASCADE,
  concept      TEXT NOT NULL,
  solved       BOOLEAN NOT NULL,
  attempted_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_attempts_user_concept ON puzzle_attempts (user_id, concept, attempted_at DESC);

-- 0004_openings.sql (optional opening book data)
CREATE TABLE openings (
  id         SERIAL PRIMARY KEY,
  eco        TEXT NOT NULL,
  name       TEXT NOT NULL,
  pgn_prefix TEXT NOT NULL
);
CREATE INDEX idx_openings_prefix ON openings (pgn_prefix);
