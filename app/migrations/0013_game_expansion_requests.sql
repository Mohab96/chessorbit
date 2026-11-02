CREATE TABLE game_expansion_requests (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  source TEXT NOT NULL CHECK (source IN ('lichess','chess_com')),
  game_limit INT NOT NULL DEFAULT 200 CHECK (game_limit = 200),
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
  reviewed_by UUID REFERENCES users(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  reviewed_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX idx_game_expansion_one_pending
  ON game_expansion_requests (user_id, source) WHERE status = 'pending';
CREATE INDEX idx_game_expansion_created ON game_expansion_requests (status, created_at DESC);
