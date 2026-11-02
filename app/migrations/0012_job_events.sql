CREATE TABLE job_events (
  id         BIGSERIAL PRIMARY KEY,
  job_id     BIGINT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
  job_type   TEXT NOT NULL,
  event      TEXT NOT NULL CHECK (event IN ('started','failed','completed')),
  message    TEXT NOT NULL,
  attempts   INT NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_job_events_created ON job_events (created_at DESC, id DESC);
