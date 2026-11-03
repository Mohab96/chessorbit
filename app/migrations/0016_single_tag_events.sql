-- 0016_single_tag_events.sql
-- A critical moment now carries exactly one concept and says whose error it
-- was: a tactical success by the user, a mistake by the user, or an
-- opportunity the user missed. The old multi-tag arrays let one move count as
-- a fork, a pin, and a mating miss at the same time, which inflated the
-- weakness profile and made the moment cards impossible to compare.

ALTER TABLE critical_moments ADD COLUMN IF NOT EXISTS tag TEXT;
ALTER TABLE critical_moments ADD COLUMN IF NOT EXISTS event_type TEXT;
ALTER TABLE critical_moments ADD COLUMN IF NOT EXISTS responsible_player TEXT;
ALTER TABLE critical_moments ADD COLUMN IF NOT EXISTS eval_impact INT;
ALTER TABLE critical_moments ADD COLUMN IF NOT EXISTS severity TEXT;

-- Collapse the old multi-tag rows onto the tag the product already ranked
-- first. Preserve even previously untagged moments with the calculation
-- fallback; migration must not silently discard analyzed events.
UPDATE critical_moments
SET tag = COALESCE(NULLIF(primary_tag, ''), NULLIF(concept_tags[1], ''), 'calculation')
WHERE tag IS NULL;
UPDATE critical_moments SET tag = 'calculation' WHERE tag = '';

UPDATE critical_moments
SET event_type = COALESCE(event_type, 'mistake'),
    responsible_player = COALESCE(responsible_player, 'user'),
    eval_impact = COALESCE(eval_impact, LEAST(GREATEST(cp_loss, 0), 1000)),
    severity = COALESCE(
      severity,
      CASE
        WHEN cp_loss >= 300 THEN 'blunder'
        WHEN cp_loss >= 150 THEN 'mistake'
        ELSE 'inaccuracy'
      END
    )
WHERE event_type IS NULL
   OR responsible_player IS NULL
   OR eval_impact IS NULL
   OR severity IS NULL;

ALTER TABLE critical_moments ALTER COLUMN tag SET NOT NULL;
ALTER TABLE critical_moments ALTER COLUMN event_type SET NOT NULL;
ALTER TABLE critical_moments ALTER COLUMN responsible_player SET NOT NULL;
ALTER TABLE critical_moments ALTER COLUMN eval_impact SET NOT NULL;
ALTER TABLE critical_moments ALTER COLUMN severity SET NOT NULL;

ALTER TABLE critical_moments
  ADD CONSTRAINT critical_moments_tag_nonempty CHECK (tag <> '') NOT VALID;
ALTER TABLE critical_moments
  ADD CONSTRAINT critical_moments_event_type_check
  CHECK (event_type IN ('success', 'mistake', 'missed_opportunity')) NOT VALID;
ALTER TABLE critical_moments
  ADD CONSTRAINT critical_moments_responsible_player_check
  CHECK (responsible_player IN ('user', 'opponent')) NOT VALID;
ALTER TABLE critical_moments
  ADD CONSTRAINT critical_moments_severity_check
  CHECK (severity IN ('success', 'inaccuracy', 'mistake', 'blunder')) NOT VALID;
ALTER TABLE critical_moments VALIDATE CONSTRAINT critical_moments_tag_nonempty;
ALTER TABLE critical_moments VALIDATE CONSTRAINT critical_moments_event_type_check;
ALTER TABLE critical_moments VALIDATE CONSTRAINT critical_moments_responsible_player_check;
ALTER TABLE critical_moments VALIDATE CONSTRAINT critical_moments_severity_check;

DROP INDEX IF EXISTS idx_moments_primary_tag;
ALTER TABLE critical_moments DROP COLUMN IF EXISTS primary_tag;
ALTER TABLE critical_moments DROP COLUMN IF EXISTS concept_tags;

CREATE INDEX IF NOT EXISTS idx_moments_tag ON critical_moments (tag, eval_impact DESC);
CREATE INDEX IF NOT EXISTS idx_moments_event ON critical_moments (event_type, eval_impact DESC);
