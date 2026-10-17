-- 0001_core.sql
-- Core tables: users, games, move evaluations, critical moments, narratives.

CREATE TABLE users (
  id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  email               TEXT UNIQUE NOT NULL,
  password_hash       TEXT NOT NULL,
  lichess_username    TEXT,
  chess_com_username  TEXT,
  time_classes        TEXT[] NOT NULL DEFAULT '{blitz,rapid,daily}',
  last_lichess_sync   TIMESTAMPTZ,
  last_chesscom_sync  TIMESTAMPTZ,
  created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE games (
  id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  source            TEXT NOT NULL CHECK (source IN ('lichess','chess_com','manual')),
  external_id       TEXT,
  pgn               TEXT NOT NULL,
  result            TEXT CHECK (result IN ('win','loss','draw')),
  player_color      TEXT CHECK (player_color IN ('white','black')),
  opponent_username TEXT,
  user_rating       INT,
  opponent_rating   INT,
  time_class        TEXT,
  time_control      TEXT,
  opening_name      TEXT,
  eco_code          TEXT,
  num_moves         INT,
  played_at         TIMESTAMPTZ,
  analysis_status   TEXT NOT NULL DEFAULT 'pending'
      CHECK (analysis_status IN ('pending','running','done','failed','skipped')),
  analysis_error    TEXT,
  user_accuracy     NUMERIC(5,2),
  acc_opening       NUMERIC(5,2),
  acc_middlegame    NUMERIC(5,2),
  acc_endgame       NUMERIC(5,2),
  bishop_pair_user  BOOLEAN,
  ocb               BOOLEAN,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (user_id, source, external_id)
);
CREATE INDEX idx_games_user_played ON games (user_id, played_at DESC);
CREATE INDEX idx_games_queue ON games (analysis_status)
  WHERE analysis_status IN ('pending','running');

CREATE TABLE move_evals (
  id                BIGSERIAL PRIMARY KEY,
  game_id           UUID NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  ply               INT NOT NULL,
  move_number       INT NOT NULL,
  side              TEXT NOT NULL CHECK (side IN ('white','black')),
  fen_before        TEXT NOT NULL,
  move_uci          TEXT NOT NULL,
  move_san          TEXT,
  best_move_uci     TEXT,
  best_move_san     TEXT,
  eval_white_before INT,
  eval_white_after  INT,
  cp_loss           INT,
  phase             TEXT CHECK (phase IN ('opening','middlegame','endgame')),
  clock_seconds     INT,
  accuracy          NUMERIC(5,2),
  UNIQUE (game_id, ply)
);

CREATE TABLE critical_moments (
  id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  game_id             UUID NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  ply                 INT NOT NULL,
  move_number         INT NOT NULL,
  side                TEXT NOT NULL CHECK (side IN ('white','black')),
  played_move_uci     TEXT NOT NULL,
  played_move_san     TEXT,
  best_move_uci       TEXT,
  best_move_san       TEXT,
  cp_loss             INT NOT NULL,
  moment_type         TEXT NOT NULL CHECK (moment_type IN ('tactical','strategic','opening','time_pressure')),
  primary_tag         TEXT,
  concept_tags        TEXT[] NOT NULL DEFAULT '{}',
  under_time_pressure BOOLEAN NOT NULL DEFAULT false,
  clock_seconds       INT,
  phase               TEXT,
  title               TEXT NOT NULL,
  explanation         TEXT NOT NULL,
  UNIQUE (game_id, ply)
);
CREATE INDEX idx_moments_game ON critical_moments (game_id, ply);

CREATE TABLE game_narratives (
  game_id        UUID PRIMARY KEY REFERENCES games(id) ON DELETE CASCADE,
  narrative      TEXT NOT NULL,
  model          TEXT,
  prompt_version INT NOT NULL DEFAULT 1,
  input_tokens   INT,
  output_tokens  INT,
  generated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
