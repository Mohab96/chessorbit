-- Per-moment documentary commentary: the short, verified story told when
-- playback pauses on a critical moment. NULL means "not generated here" —
-- the API fills the deterministic story on read, and the narrative job
-- replaces it with a fact-checked LLM version when a provider is configured.
ALTER TABLE critical_moments ADD COLUMN IF NOT EXISTS commentary TEXT;
