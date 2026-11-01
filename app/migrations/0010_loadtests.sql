-- 0010_loadtests.sql
-- Admin-triggered analysis load tests: real fixture games through the real
-- worker, with queue-wait and analysis-duration reports.

CREATE TABLE IF NOT EXISTS load_tests (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  created_by      UUID REFERENCES users(id) ON DELETE SET NULL,
  status          TEXT NOT NULL DEFAULT 'running' CHECK (status IN ('running','done','failed')),
  requested_games INT NOT NULL,
  fixture_count   INT NOT NULL DEFAULT 0,
  started_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at     TIMESTAMPTZ,
  summary         JSONB
);
CREATE INDEX IF NOT EXISTS idx_load_tests_started ON load_tests (started_at DESC);

CREATE TABLE IF NOT EXISTS load_test_games (
  test_id UUID NOT NULL REFERENCES load_tests(id) ON DELETE CASCADE,
  game_id UUID NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  job_id  BIGINT REFERENCES jobs(id) ON DELETE SET NULL,
  PRIMARY KEY (test_id, game_id)
);
