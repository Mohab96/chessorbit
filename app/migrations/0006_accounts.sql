-- 0006_accounts.sql
-- Account lifecycle: email verification, password reset, bans, roles, demo,
-- plus the audit trail the admin panel needs.

ALTER TABLE users
  ADD COLUMN IF NOT EXISTS is_admin          BOOLEAN NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS is_demo           BOOLEAN NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS is_system         BOOLEAN NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS email_verified_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS banned_at         TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS ban_reason        TEXT,
  ADD COLUMN IF NOT EXISTS signup_ip         TEXT,
  ADD COLUMN IF NOT EXISTS signup_user_agent TEXT,
  ADD COLUMN IF NOT EXISTS last_login_ip     TEXT,
  ADD COLUMN IF NOT EXISTS last_seen_at      TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS session_version   INT NOT NULL DEFAULT 0;

-- Existing accounts predate verification. Grandfather them so a deploy never
-- locks current users out; the demo account is marked as demo.
UPDATE users SET email_verified_at = COALESCE(email_verified_at, created_at);
UPDATE users SET is_demo = true WHERE email = 'demo@chessorbit.local';

CREATE TABLE IF NOT EXISTS email_tokens (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind       TEXT NOT NULL CHECK (kind IN ('verify','reset')),
  token_hash TEXT NOT NULL UNIQUE,
  expires_at TIMESTAMPTZ NOT NULL,
  used_at    TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_email_tokens_user_kind
  ON email_tokens (user_id, kind, created_at DESC);

CREATE TABLE IF NOT EXISTS auth_events (
  id         BIGSERIAL PRIMARY KEY,
  user_id    UUID REFERENCES users(id) ON DELETE SET NULL,
  kind       TEXT NOT NULL,
  ip         TEXT,
  user_agent TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_auth_events_ip_time ON auth_events (ip, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_auth_events_user_time ON auth_events (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS email_log (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     UUID REFERENCES users(id) ON DELETE SET NULL,
  to_email    TEXT NOT NULL,
  kind        TEXT NOT NULL,
  provider    TEXT NOT NULL,
  provider_id TEXT,
  status      TEXT NOT NULL DEFAULT 'sent',
  error       TEXT,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_email_log_created ON email_log (created_at DESC);
