-- 0008_monitoring.sql
-- Time-series the admin panel charts, plus a worker liveness heartbeat.

CREATE TABLE IF NOT EXISTS worker_heartbeats (
  worker       TEXT PRIMARY KEY,
  last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  jobs_done    BIGINT NOT NULL DEFAULT 0,
  jobs_failed  BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS metric_samples (
  id                     BIGSERIAL PRIMARY KEY,
  sampled_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
  active_users_24h       INT NOT NULL DEFAULT 0,
  signups_24h            INT NOT NULL DEFAULT 0,
  games_24h              INT NOT NULL DEFAULT 0,
  analyses_done_24h      INT NOT NULL DEFAULT 0,
  train_attempts_24h     INT NOT NULL DEFAULT 0,
  doc_views_24h          INT NOT NULL DEFAULT 0,
  queue_pending          INT NOT NULL DEFAULT 0,
  queue_running          INT NOT NULL DEFAULT 0,
  queue_failed           INT NOT NULL DEFAULT 0,
  oldest_pending_seconds INT NOT NULL DEFAULT 0,
  users_total            INT NOT NULL DEFAULT 0,
  games_total            INT NOT NULL DEFAULT 0,
  puzzles_total          INT NOT NULL DEFAULT 0,
  db_bytes               BIGINT NOT NULL DEFAULT 0,
  heap_bytes             BIGINT NOT NULL DEFAULT 0,
  disk_free_bytes        BIGINT NOT NULL DEFAULT 0,
  goroutines             INT NOT NULL DEFAULT 0,
  http_requests           BIGINT NOT NULL DEFAULT 0,
  http_5xx               BIGINT NOT NULL DEFAULT 0,
  http_avg_ms            INT NOT NULL DEFAULT 0,
  llm_tokens_24h         BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_metric_samples_time ON metric_samples (sampled_at DESC);

CREATE TABLE IF NOT EXISTS http_metric_samples (
  id            BIGSERIAL PRIMARY KEY,
  bucket        TIMESTAMPTZ NOT NULL,
  route         TEXT NOT NULL,
  method        TEXT NOT NULL,
  status_class  TEXT NOT NULL,
  count         INT NOT NULL,
  sum_latency_ms BIGINT NOT NULL,
  max_latency_ms INT NOT NULL,
  UNIQUE (bucket, route, method, status_class)
);
CREATE INDEX IF NOT EXISTS idx_http_metric_time ON http_metric_samples (bucket DESC);
