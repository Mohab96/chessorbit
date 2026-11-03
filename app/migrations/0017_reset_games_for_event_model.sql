-- 0017_reset_games_for_event_model.sql
-- Intentionally destructive, per the product reset request: discard all
-- imported/manual games and derived analysis so every account rebuilds its
-- history with the single-tag event model on its next sync.
DELETE FROM jobs WHERE type IN ('analyze_game', 'narrative_game');
DELETE FROM games;

-- Force connected accounts back through a full recent-game sync. Keep account
-- credentials and platform usernames intact.
UPDATE users
SET last_lichess_sync = NULL,
    last_chesscom_sync = NULL;
