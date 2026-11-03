-- The column was introduced with the original schema. Backfill old rows using
-- the same specific-first priority as analysis.PrimaryTag.
UPDATE critical_moments cm
SET primary_tag = COALESCE(
  (
    SELECT p.tag
    FROM unnest(ARRAY[
      'missed mate', 'hanging piece', 'fork', 'pin', 'skewer',
      'discovered attack', 'back rank weakness', 'king safety',
      'pawns: isolated', 'pawns: doubled', 'pawns: backward',
      'trapped piece', 'rook activation', 'outpost', 'tempo loss',
      'development lag', 'time pressure'
    ]) WITH ORDINALITY AS p(tag, ord)
    WHERE p.tag = ANY(cm.concept_tags)
    ORDER BY p.ord
    LIMIT 1
  ),
  cm.concept_tags[1]
)
WHERE cardinality(cm.concept_tags) > 0;

CREATE INDEX IF NOT EXISTS idx_moments_primary_tag ON critical_moments (primary_tag, cp_loss DESC);
