-- 0009_analytics_feedback.sql
-- First-party product analytics (no third-party trackers) and the feedback
-- inbox the landing page and app link to.

CREATE TABLE IF NOT EXISTS analytics_events (
  id         BIGSERIAL PRIMARY KEY,
  user_id    UUID REFERENCES users(id) ON DELETE SET NULL,
  name       TEXT NOT NULL,
  path       TEXT,
  props      JSONB NOT NULL DEFAULT '{}',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_analytics_events_time ON analytics_events (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_analytics_events_name_time ON analytics_events (name, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_analytics_events_user_time ON analytics_events (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS feedback (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    UUID REFERENCES users(id) ON DELETE SET NULL,
  email      TEXT,
  message    TEXT NOT NULL,
  page       TEXT,
  status     TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','read','closed')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_feedback_status ON feedback (status, created_at DESC);
