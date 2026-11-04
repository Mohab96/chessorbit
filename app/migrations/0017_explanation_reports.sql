-- Persist coach feedback for critical moves and attach structured context to
-- chess-analysis reports in the existing admin feedback inbox.
ALTER TABLE critical_moments
  ADD COLUMN IF NOT EXISTS coach_explanation TEXT,
  ADD COLUMN IF NOT EXISTS coach_explanation_model TEXT,
  ADD COLUMN IF NOT EXISTS coach_explanation_generated_at TIMESTAMPTZ;

ALTER TABLE feedback
  ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'feedback',
  ADD COLUMN IF NOT EXISTS context JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE feedback
  ADD CONSTRAINT feedback_kind_check
  CHECK (kind IN ('feedback', 'analysis_report')) NOT VALID;
ALTER TABLE feedback VALIDATE CONSTRAINT feedback_kind_check;
