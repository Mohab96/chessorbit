package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// WeaknessConceptSource connects an API concept slug to the stored tag values
// that belong to that concept. Composite concepts (for example pawn
// structure) may contain several stored tags.
type WeaknessConceptSource struct {
	Slug string
	Tags []string
}

type WeaknessProfileAggregate struct {
	Concept             string
	MomentCount         int
	GamesAffected       int
	WeightedLoss        int
	PreviousMomentCount int
	MistakeCount        int
	MissedCount         int
	PreviousMistakes    int
	PreviousMissed      int
}

type WeaknessProfileMoment struct {
	Tag               string
	EventType         string
	ResponsiblePlayer string
	Severity          string
	EvalImpact        int
	ID                string
	GameID            string
	Ply               int
	MoveNumber        int
	UserColor         string
	OpponentName      *string
	OpponentRating    *int
	Result            string
	PlayedAt          time.Time
	Phase             string
	FENBefore         string
	PlayedSAN         string
	PlayedUCI         string
	BestSAN           string
	BestUCI           string
	Explanation       string
	CpLoss            int
	EvalWhiteBefore   int
	EvalWhiteAfter    int
}

type WeaknessWindowGames struct {
	Current  int
	Previous int
}

type WeaknessSolveAggregate struct {
	Concept  string
	Attempts int
	Solved   int
}

type WeaknessConceptSummary struct {
	MomentCount   int
	GamesAffected int
	WeightedLoss  int
	MistakeCount  int
	MissedCount   int
	Opening       int
	Middlegame    int
	Endgame       int
	White         int
	Black         int
}

// StrengthProfileAggregate counts executed tactics in the current and
// previous windows. Success events never enter the weakness queries.
type StrengthProfileAggregate struct {
	Tag           string
	Count         int
	GamesAffected int
	Impact        int
	PreviousCount int
}

// weaknessConceptCTE creates a tiny parameterized mapping table for a list of
// public slugs and their stored aliases.
func weaknessConceptCTE(args *[]any, concepts []WeaknessConceptSource) string {
	var b strings.Builder
	b.WriteString("concept_aliases AS (")
	for i, concept := range concepts {
		if i > 0 {
			b.WriteString(" UNION ALL ")
		}
		*args = append(*args, concept.Slug, concept.Tags)
		p := len(*args) - 1
		fmt.Fprintf(&b, "SELECT $%d::text AS concept, unnest($%d::text[]) AS alias", p, p+1)
	}
	b.WriteString(")")
	return b.String()
}

// WeaknessProfileAggregates attributes each moment only to its primary tag,
// and groups raw tags into the supplied public concepts.
func (s *Store) WeaknessProfileAggregates(ctx context.Context, userID string, from, previousFrom *time.Time, to time.Time, concepts []WeaknessConceptSource) ([]WeaknessProfileAggregate, error) {
	args := []any{userID, from, previousFrom, to}
	conceptsCTE := weaknessConceptCTE(&args, concepts)
	rows, err := s.pool.Query(ctx, `
		WITH `+conceptsCTE+`, scoped AS (
			SELECT ca.concept, cm.cp_loss, cm.eval_impact, cm.event_type,
			       g.id AS game_id, g.played_at
			FROM critical_moments cm
			JOIN games g ON g.id = cm.game_id
			JOIN concept_aliases ca ON ca.alias = cm.tag
			WHERE g.user_id = $1 AND g.analysis_status = 'done'
			  AND cm.event_type <> 'success'
			  AND g.played_at < $4
			  AND ($2::timestamptz IS NULL OR g.played_at >= $3)
		)
		SELECT concept,
		       COUNT(*) FILTER (WHERE $2::timestamptz IS NULL OR played_at >= $2)::int,
		       COUNT(DISTINCT game_id) FILTER (WHERE $2::timestamptz IS NULL OR played_at >= $2)::int,
		       COALESCE(SUM(LEAST(GREATEST(eval_impact, 0), 1000)) FILTER (WHERE $2::timestamptz IS NULL OR played_at >= $2), 0)::int,
		       COUNT(*) FILTER (WHERE $2::timestamptz IS NOT NULL AND played_at >= $3 AND played_at < $2)::int,
		       COUNT(*) FILTER (WHERE ($2::timestamptz IS NULL OR played_at >= $2) AND event_type = 'mistake')::int,
		       COUNT(*) FILTER (WHERE ($2::timestamptz IS NULL OR played_at >= $2) AND event_type = 'missed_opportunity')::int,
		       COUNT(*) FILTER (WHERE $2::timestamptz IS NOT NULL AND played_at >= $3 AND played_at < $2 AND event_type = 'mistake')::int,
		       COUNT(*) FILTER (WHERE $2::timestamptz IS NOT NULL AND played_at >= $3 AND played_at < $2 AND event_type = 'missed_opportunity')::int
		FROM scoped
		GROUP BY concept
		HAVING COUNT(*) FILTER (WHERE $2::timestamptz IS NULL OR played_at >= $2) > 0`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WeaknessProfileAggregate
	for rows.Next() {
		var row WeaknessProfileAggregate
		if err := rows.Scan(&row.Concept, &row.MomentCount, &row.GamesAffected, &row.WeightedLoss,
			&row.PreviousMomentCount, &row.MistakeCount, &row.MissedCount,
			&row.PreviousMistakes, &row.PreviousMissed); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) WeaknessProfileGames(ctx context.Context, userID string, from, previousFrom *time.Time, to time.Time) (WeaknessWindowGames, error) {
	var out WeaknessWindowGames
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE $2::timestamptz IS NULL OR played_at >= $2)::int,
		       COUNT(*) FILTER (WHERE $2::timestamptz IS NOT NULL AND played_at >= $3 AND played_at < $2)::int
		FROM games
		WHERE user_id = $1 AND analysis_status = 'done' AND played_at < $4
		  AND ($2::timestamptz IS NULL OR played_at >= $3)`, userID, from, previousFrom, to).
		Scan(&out.Current, &out.Previous)
	return out, err
}

// WeaknessProfileMoments returns the worst primary-tag moment per stored tag.
// Composite public concepts are combined by the API after this query.
func (s *Store) WeaknessProfileMoments(ctx context.Context, userID string, from *time.Time, to time.Time, concepts []WeaknessConceptSource) ([]WeaknessProfileMoment, error) {
	args := []any{userID, from, to}
	conceptsCTE := weaknessConceptCTE(&args, concepts)
	rows, err := s.pool.Query(ctx, `
		WITH `+conceptsCTE+`
		SELECT DISTINCT ON (cm.tag)
		       cm.tag, cm.event_type, cm.responsible_player, cm.severity, cm.eval_impact,
		       cm.id::text, cm.game_id::text, cm.ply, cm.move_number,
		       g.player_color, g.opponent_username, g.opponent_rating,
		       COALESCE(g.result, 'draw'), g.played_at, cm.phase, me.fen_before,
		       cm.played_move_san, cm.played_move_uci, cm.best_move_san,
		       cm.best_move_uci, COALESCE(cm.explanation, ''), cm.cp_loss,
		       me.eval_white_before, me.eval_white_after
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		JOIN move_evals me ON me.game_id = cm.game_id AND me.ply = cm.ply
		JOIN concept_aliases ca ON ca.alias = cm.tag
		WHERE g.user_id = $1 AND g.analysis_status = 'done' AND g.played_at < $3
		  AND cm.event_type <> 'success'
		  AND ($2::timestamptz IS NULL OR g.played_at >= $2)
		ORDER BY cm.tag, cm.eval_impact DESC, cm.cp_loss DESC, g.played_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WeaknessProfileMoment
	for rows.Next() {
		var m WeaknessProfileMoment
		if err := rows.Scan(&m.Tag, &m.EventType, &m.ResponsiblePlayer, &m.Severity, &m.EvalImpact,
			&m.ID, &m.GameID, &m.Ply, &m.MoveNumber,
			&m.UserColor, &m.OpponentName, &m.OpponentRating, &m.Result,
			&m.PlayedAt, &m.Phase, &m.FENBefore, &m.PlayedSAN, &m.PlayedUCI,
			&m.BestSAN, &m.BestUCI, &m.Explanation, &m.CpLoss, &m.EvalWhiteBefore,
			&m.EvalWhiteAfter); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// WeaknessConceptSummary returns window-wide primary-tag stats and breakdowns.
// Result and phase filters intentionally do not apply to this query.
func (s *Store) WeaknessConceptSummary(ctx context.Context, userID string, from *time.Time, to time.Time, tags []string) (WeaknessConceptSummary, error) {
	var out WeaknessConceptSummary
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int,
		       COUNT(DISTINCT g.id)::int,
		       COALESCE(SUM(LEAST(GREATEST(cm.eval_impact, 0), 1000)), 0)::int,
		       COUNT(*) FILTER (WHERE cm.event_type = 'mistake')::int,
		       COUNT(*) FILTER (WHERE cm.event_type = 'missed_opportunity')::int,
		       COUNT(*) FILTER (WHERE COALESCE(cm.phase, me.phase) = 'opening')::int,
		       COUNT(*) FILTER (WHERE COALESCE(cm.phase, me.phase) = 'middlegame')::int,
		       COUNT(*) FILTER (WHERE COALESCE(cm.phase, me.phase) = 'endgame')::int,
		       COUNT(*) FILTER (WHERE cm.side = 'white')::int,
		       COUNT(*) FILTER (WHERE cm.side = 'black')::int
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		LEFT JOIN move_evals me ON me.game_id = cm.game_id AND me.ply = cm.ply
		WHERE g.user_id = $1 AND g.analysis_status = 'done' AND g.played_at < $3
		  AND cm.event_type <> 'success'
		  AND ($2::timestamptz IS NULL OR g.played_at >= $2)
		  AND cm.tag = ANY($4::text[])`, userID, from, to, tags).Scan(
		&out.MomentCount, &out.GamesAffected, &out.WeightedLoss,
		&out.MistakeCount, &out.MissedCount,
		&out.Opening, &out.Middlegame, &out.Endgame, &out.White, &out.Black,
	)
	return out, err
}

// WeaknessConceptMoments pages moments whose primary stored tag belongs to the
// selected public concept. Filters apply only to this list, not its summary.
func (s *Store) WeaknessConceptMoments(ctx context.Context, userID string, from *time.Time, to time.Time, tags []string, result, phase string, limit, offset int) ([]WeaknessProfileMoment, int, error) {
	if limit < 1 || limit > 100 {
		limit = 12
	}
	if offset < 0 {
		offset = 0
	}
	args := []any{userID, from, to, tags, result, phase}
	where := `g.user_id = $1 AND g.analysis_status = 'done' AND g.played_at < $3
		AND ($2::timestamptz IS NULL OR g.played_at >= $2)
		AND cm.event_type <> 'success'
		AND cm.tag = ANY($4::text[])
		AND ($5 = 'all' OR g.result = $5)
		AND ($6 = 'all' OR COALESCE(cm.phase, me.phase, 'middlegame') = $6)`
	var total int
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		JOIN move_evals me ON me.game_id = cm.game_id AND me.ply = cm.ply
		WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT cm.tag, cm.event_type, cm.responsible_player, cm.severity, cm.eval_impact,
		       cm.id::text, cm.game_id::text, cm.ply, cm.move_number,
		       cm.side, g.opponent_username, g.opponent_rating,
		       COALESCE(g.result, 'draw'), g.played_at,
		       COALESCE(cm.phase, me.phase, 'middlegame'), me.fen_before,
		       COALESCE(cm.played_move_san, ''), COALESCE(cm.played_move_uci, ''),
		       COALESCE(cm.best_move_san, ''), COALESCE(cm.best_move_uci, ''),
		       cm.cp_loss, COALESCE(me.eval_white_before, 0),
		       COALESCE(me.eval_white_after, 0)
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		JOIN move_evals me ON me.game_id = cm.game_id AND me.ply = cm.ply
		WHERE %s
		ORDER BY cm.eval_impact DESC, cm.cp_loss DESC, g.played_at DESC, cm.id
		LIMIT $%d OFFSET $%d`, where, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []WeaknessProfileMoment
	for rows.Next() {
		var m WeaknessProfileMoment
		if err := rows.Scan(&m.Tag, &m.EventType, &m.ResponsiblePlayer, &m.Severity, &m.EvalImpact,
			&m.ID, &m.GameID, &m.Ply, &m.MoveNumber,
			&m.UserColor, &m.OpponentName, &m.OpponentRating, &m.Result,
			&m.PlayedAt, &m.Phase, &m.FENBefore, &m.PlayedSAN, &m.PlayedUCI,
			&m.BestSAN, &m.BestUCI, &m.CpLoss, &m.EvalWhiteBefore,
			&m.EvalWhiteAfter); err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, rows.Err()
}

// WeaknessPuzzleSolves counts only a user's latest 50 attempts per public
// concept. Thresholding is applied by the API, where the contract is shaped.
func (s *Store) WeaknessPuzzleSolves(ctx context.Context, userID string, concepts []WeaknessConceptSource) ([]WeaknessSolveAggregate, error) {
	args := []any{userID}
	conceptsCTE := weaknessConceptCTE(&args, concepts)
	rows, err := s.pool.Query(ctx, `
		WITH `+conceptsCTE+`, attempts AS (
			SELECT ca.concept, pa.solved, pa.attempted_at
			FROM puzzle_attempts pa
			JOIN concept_aliases ca ON ca.alias = pa.concept
			WHERE pa.user_id = $1
		), ranked AS (
			SELECT concept, solved,
			       row_number() OVER (PARTITION BY concept ORDER BY attempted_at DESC) AS rn
			FROM attempts
		)
		SELECT concept, COUNT(*)::int,
		       COUNT(*) FILTER (WHERE solved)::int
		FROM ranked WHERE rn <= 50 GROUP BY concept`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WeaknessSolveAggregate
	for rows.Next() {
		var row WeaknessSolveAggregate
		if err := rows.Scan(&row.Concept, &row.Attempts, &row.Solved); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) WeaknessPrimaryMomentCount(ctx context.Context, userID string, tags []string, days int) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM critical_moments cm JOIN games g ON g.id = cm.game_id
		WHERE g.user_id=$1 AND g.analysis_status='done'
		  AND g.played_at > now() - make_interval(days => $2)
		  AND cm.event_type <> 'success'
		  AND cm.tag = ANY($3::text[])`, userID, days, tags).Scan(&count)
	return count, err
}

func (s *Store) MomentPuzzlesByPrimaryTags(ctx context.Context, userID string, tags []string, days, limit int) ([]MomentPuzzle, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := s.pool.Query(ctx, `
		SELECT cm.game_id, g.opponent_username, g.result, cm.ply, cm.move_number,
		       me.fen_before, cm.best_move_uci, cm.played_move_san, cm.best_move_san,
		       cm.cp_loss, cm.title, cm.explanation, COALESCE(cm.commentary, ''), ARRAY[cm.tag] AS themes
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		JOIN move_evals me ON me.game_id = cm.game_id AND me.ply = cm.ply
		WHERE g.user_id=$1 AND g.analysis_status='done'
		  AND g.played_at > now() - make_interval(days => $2)
		  AND cm.event_type <> 'success'
		  AND cm.tag = ANY($3::text[]) AND cm.best_move_uci IS NOT NULL
		ORDER BY cm.cp_loss DESC, g.played_at DESC
		LIMIT $4`, userID, days, tags, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MomentPuzzle
	for rows.Next() {
		var p MomentPuzzle
		if err := rows.Scan(&p.GameID, &p.Opponent, &p.Result, &p.Ply, &p.MoveNumber,
			&p.FEN, &p.SolutionUCI, &p.PlayedMoveSAN, &p.BestMoveSAN,
			&p.CpLoss, &p.Title, &p.Explanation, &p.Commentary, &p.Themes); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// MomentPuzzleByID builds one training puzzle from a moment owned by userID.
func (s *Store) MomentPuzzleByID(ctx context.Context, userID, momentID string) (*MomentPuzzle, error) {
	var p MomentPuzzle
	err := s.pool.QueryRow(ctx, `
		SELECT cm.game_id, g.opponent_username, g.result, cm.ply, cm.move_number,
		       me.fen_before, cm.best_move_uci, cm.played_move_san, cm.best_move_san,
		       cm.cp_loss, cm.title, cm.explanation, COALESCE(cm.commentary, ''), ARRAY[cm.tag] AS themes
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		JOIN move_evals me ON me.game_id = cm.game_id AND me.ply = cm.ply
		WHERE cm.id = $1 AND g.user_id = $2 AND g.analysis_status = 'done'
		  AND cm.event_type <> 'success'
		  AND cm.best_move_uci IS NOT NULL`, momentID, userID).Scan(
		&p.GameID, &p.Opponent, &p.Result, &p.Ply, &p.MoveNumber, &p.FEN,
		&p.SolutionUCI, &p.PlayedMoveSAN, &p.BestMoveSAN, &p.CpLoss,
		&p.Title, &p.Explanation, &p.Commentary, &p.Themes,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// MomentPuzzleByGamePly returns an owned moment by its stable game/ply pair.
func (s *Store) MomentPuzzleByGamePly(ctx context.Context, userID, gameID string, ply int) (*MomentPuzzle, error) {
	var p MomentPuzzle
	err := s.pool.QueryRow(ctx, `
		SELECT cm.game_id, g.opponent_username, g.result, cm.ply, cm.move_number,
		       me.fen_before, cm.best_move_uci, cm.played_move_san, cm.best_move_san,
		       cm.cp_loss, cm.title, cm.explanation, COALESCE(cm.commentary, ''), ARRAY[cm.tag] AS themes
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		JOIN move_evals me ON me.game_id = cm.game_id AND me.ply = cm.ply
		WHERE cm.game_id = $1 AND cm.ply = $2 AND g.user_id = $3
		  AND cm.event_type <> 'success' AND cm.best_move_uci IS NOT NULL`, gameID, ply, userID).Scan(
		&p.GameID, &p.Opponent, &p.Result, &p.Ply, &p.MoveNumber, &p.FEN,
		&p.SolutionUCI, &p.PlayedMoveSAN, &p.BestMoveSAN, &p.CpLoss,
		&p.Title, &p.Explanation, &p.Commentary, &p.Themes,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) MomentPrimaryTag(ctx context.Context, gameID string, ply int) (string, error) {
	var tag string
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(tag, '') FROM critical_moments WHERE game_id=$1 AND ply=$2`, gameID, ply).
		Scan(&tag)
	return tag, err
}

// StrengthProfileAggregates counts executed tactics in the current and
// previous windows. Only success events are considered, so a fork the user
// found never appears as a weakness.
func (s *Store) StrengthProfileAggregates(ctx context.Context, userID string, from, previousFrom *time.Time, to time.Time) ([]StrengthProfileAggregate, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT cm.tag,
		       COUNT(*) FILTER (WHERE $2::timestamptz IS NULL OR g.played_at >= $2)::int,
		       COUNT(DISTINCT g.id) FILTER (WHERE $2::timestamptz IS NULL OR g.played_at >= $2)::int,
		       COALESCE(SUM(LEAST(GREATEST(cm.eval_impact, 0), 1000)) FILTER (WHERE $2::timestamptz IS NULL OR g.played_at >= $2), 0)::int,
		       COUNT(*) FILTER (WHERE $2::timestamptz IS NOT NULL AND g.played_at >= $3 AND g.played_at < $2)::int
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		WHERE g.user_id = $1 AND g.analysis_status = 'done'
		  AND cm.event_type = 'success'
		  AND g.played_at < $4
		  AND ($2::timestamptz IS NULL OR g.played_at >= $3)
		GROUP BY cm.tag
		HAVING COUNT(*) FILTER (WHERE $2::timestamptz IS NULL OR g.played_at >= $2) > 0
		ORDER BY COUNT(*) FILTER (WHERE $2::timestamptz IS NULL OR g.played_at >= $2) DESC,
		         SUM(LEAST(GREATEST(cm.eval_impact, 0), 1000)) FILTER (WHERE $2::timestamptz IS NULL OR g.played_at >= $2) DESC
		LIMIT 12`, userID, from, previousFrom, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StrengthProfileAggregate
	for rows.Next() {
		var row StrengthProfileAggregate
		if err := rows.Scan(&row.Tag, &row.Count, &row.GamesAffected, &row.Impact, &row.PreviousCount); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
