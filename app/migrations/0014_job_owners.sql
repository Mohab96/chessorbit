ALTER TABLE jobs
  ADD COLUMN owner_user_id UUID REFERENCES users(id) ON DELETE CASCADE;

UPDATE jobs j
SET owner_user_id = g.user_id
FROM games g
WHERE g.id::text = j.payload->>'game_id'
  AND j.owner_user_id IS NULL;

UPDATE jobs j
SET owner_user_id = u.id
FROM users u
WHERE j.owner_user_id IS NULL
  AND j.payload->>'user_id' = u.id::text;

CREATE INDEX idx_jobs_owner_user ON jobs (owner_user_id) WHERE owner_user_id IS NOT NULL;
