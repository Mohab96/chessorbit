package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// MomentItem is one critical moment with the game context needed to list it
// (weakness drill-down, "see those 152 moments").
type MomentItem struct {
	GameID            string     `json:"game_id"`
	Opponent          *string    `json:"opponent"`
	Result            *string    `json:"result"`
	PlayerColor       *string    `json:"player_color"`
	PlayedAt          *time.Time `json:"played_at"`
	Ply               int        `json:"ply"`
	MoveNumber        int        `json:"move_number"`
	Side              string     `json:"side"`
	PlayedMoveSAN     string     `json:"played_move_san"`
	BestMoveSAN       *string    `json:"best_move_san"`
	CpLoss            int        `json:"cp_loss"`
	Phase             string     `json:"phase"`
	Title             string     `json:"title"`
	Explanation       string     `json:"explanation"`
	Tag               string     `json:"tag"`
	EventType         string     `json:"event_type"`
	ResponsiblePlayer string     `json:"responsible_player"`
	Severity          string     `json:"severity"`
	EvalImpact        int        `json:"eval_impact"`
}

// MomentPuzzle is a training puzzle built from one of the user's own moments:
// the position before their move, the engine's best move as the solution.
type MomentPuzzle struct {
	GameID        string   `json:"game_id"`
	Opponent      *string  `json:"opponent"`
	Result        *string  `json:"result"`
	Ply           int      `json:"ply"`
	MoveNumber    int      `json:"move_number"`
	FEN           string   `json:"fen"`
	SolutionUCI   string   `json:"solution_uci"`
	PlayedMoveSAN string   `json:"played_move_san"`
	BestMoveSAN   *string  `json:"best_move_san"`
	CpLoss        int      `json:"cp_loss"`
	Title         string   `json:"title"`
	Explanation   string   `json:"explanation"`
	Commentary    string   `json:"commentary"`
	Themes        []string `json:"themes"`
}

const momentListCols = `cm.game_id, g.opponent_username, g.result, g.player_color, g.played_at,
	cm.ply, cm.move_number, cm.side, cm.played_move_san, cm.best_move_san,
	cm.cp_loss, cm.phase, cm.title, cm.explanation,
	cm.tag, cm.event_type, cm.responsible_player, cm.severity, cm.eval_impact`

func scanMomentItem(row interface{ Scan(...any) error }) (*MomentItem, error) {
	var m MomentItem
	err := row.Scan(&m.GameID, &m.Opponent, &m.Result, &m.PlayerColor, &m.PlayedAt,
		&m.Ply, &m.MoveNumber, &m.Side, &m.PlayedMoveSAN, &m.BestMoveSAN,
		&m.CpLoss, &m.Phase, &m.Title, &m.Explanation,
		&m.Tag, &m.EventType, &m.ResponsiblePlayer, &m.Severity, &m.EvalImpact)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// momentFilter builds the shared WHERE clause for tag + window. tag == ""
// means "every tagged moment".
func momentFilter(args *[]any, userID, tag string, windowDays int) string {
	*args = append(*args, userID, windowDays)
	where := `g.user_id = $1 AND cm.event_type <> 'success' AND ($2 <= 0 OR COALESCE(g.played_at, g.created_at) > now() - make_interval(days => $2))`
	if tag != "" {
		*args = append(*args, tag)
		where += fmt.Sprintf(" AND cm.tag = $%d", len(*args))
	}
	return where
}

// WeaknessMoments lists the user's moments carrying a concept tag in the
// window, worst cp loss first, plus the total count for pagination.
func (s *Store) WeaknessMoments(ctx context.Context, userID, tag string, windowDays, limit, offset int) ([]MomentItem, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	args := []any{}
	where := momentFilter(&args, userID, tag, windowDays)

	var total int
	if err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*)::int FROM critical_moments cm JOIN games g ON g.id = cm.game_id WHERE `+where,
		args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT %s
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		WHERE %s
		ORDER BY cm.cp_loss DESC, COALESCE(g.played_at, g.created_at) DESC
		LIMIT $%d OFFSET $%d`, momentListCols, where, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []MomentItem
	for rows.Next() {
		m, err := scanMomentItem(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *m)
	}
	return out, total, rows.Err()
}

// WeaknessMomentsByPrimaryTags lists only moments primarily attributed to any
// of the supplied stored tags. It is used by the profile's public slug links.
func (s *Store) WeaknessMomentsByPrimaryTags(ctx context.Context, userID string, tags []string, windowDays, limit, offset int) ([]MomentItem, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	where := `g.user_id = $1 AND cm.event_type <> 'success' AND ($2 <= 0 OR COALESCE(g.played_at, g.created_at) > now() - make_interval(days => $2)) AND cm.tag = ANY($3::text[])`
	args := []any{userID, windowDays, tags}
	var total int
	if err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*)::int FROM critical_moments cm JOIN games g ON g.id = cm.game_id WHERE `+where,
		args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT %s
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		WHERE %s
		ORDER BY cm.cp_loss DESC, COALESCE(g.played_at, g.created_at) DESC
		LIMIT $%d OFFSET $%d`, momentListCols, where, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []MomentItem
	for rows.Next() {
		m, err := scanMomentItem(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *m)
	}
	return out, total, rows.Err()
}

// WeaknessMomentCount is the number of moments for a tag in the window; it
// powers the "your moments (N)" training toggle without loading the list.
func (s *Store) WeaknessMomentCount(ctx context.Context, userID, tag string, windowDays int) (int, error) {
	args := []any{}
	where := momentFilter(&args, userID, tag, windowDays)
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*)::int FROM critical_moments cm JOIN games g ON g.id = cm.game_id WHERE `+where,
		args...).Scan(&n)
	return n, err
}

// MomentPuzzles turns the user's own moments into training puzzles. The
// position comes from the stored move eval so the board is exactly what the
// user saw; the solution is the engine's best move. tag == "" mixes every
// tagged moment.
func (s *Store) MomentPuzzles(ctx context.Context, userID, tag string, windowDays, limit int) ([]MomentPuzzle, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	args := []any{}
	where := momentFilter(&args, userID, tag, windowDays)
	where += " AND cm.best_move_uci IS NOT NULL"
	args = append(args, limit)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT cm.game_id, g.opponent_username, g.result, cm.ply, cm.move_number,
		       me.fen_before, cm.best_move_uci, cm.played_move_san, cm.best_move_san,
		       cm.cp_loss, cm.title, cm.explanation, COALESCE(cm.commentary, ''), ARRAY[cm.tag] AS themes
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		JOIN move_evals me ON me.game_id = cm.game_id AND me.ply = cm.ply
		WHERE %s
		ORDER BY cm.cp_loss DESC
		LIMIT $%d`, where, len(args)), args...)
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

// ---- pattern-spotlight inputs ----

// ConversionStats describes positions the user got and failed to convert.
type ConversionStats struct {
	WinningGames int
	Converted    int
	SlipTag      *string
	SlipTagGames int
	SampleGameID string
	SampleOpp    *string
}

// ConversionStats finds games where the user reached a clearly winning
// position (>= +250cp after move 10) and counts how many were won. It also
// names the concept that appears most often in the games that slipped away.
func (s *Store) ConversionStats(ctx context.Context, userID string, windowDays int) (*ConversionStats, error) {
	var out ConversionStats

	// One CTE shared by both queries, repeated for clarity.
	const peaksCTE = `
		WITH peaks AS (
			SELECT g.id, g.result, g.opponent_username,
			       MAX(CASE WHEN g.player_color = 'white' THEN me.eval_white_after
			                ELSE -me.eval_white_after END) AS peak
			FROM games g
			JOIN move_evals me ON me.game_id = g.id AND me.ply >= 19
			WHERE g.user_id = $1 AND g.analysis_status = 'done'
			  AND ($2 <= 0 OR COALESCE(g.played_at, g.created_at) > now() - make_interval(days => $2))
			GROUP BY g.id, g.result, g.opponent_username
		)`

	err := s.pool.QueryRow(ctx, peaksCTE+`
		SELECT COUNT(*) FILTER (WHERE peak >= 250)::int,
		       COUNT(*) FILTER (WHERE peak >= 250 AND result = 'win')::int
		FROM peaks`, userID, windowDays).
		Scan(&out.WinningGames, &out.Converted)
	if err != nil {
		return nil, err
	}
	if out.WinningGames == 0 {
		return &out, nil
	}

	// Which concept shows up most in the games that slipped away.
	err = s.pool.QueryRow(ctx, peaksCTE+`,
		lost AS (SELECT id, opponent_username FROM peaks WHERE peak >= 250 AND result <> 'win'),
		slip AS (
			SELECT cm.tag, COUNT(DISTINCT cm.game_id)::int AS games
			FROM critical_moments cm
			JOIN lost ON lost.id = cm.game_id
			WHERE cm.event_type <> 'success'
			GROUP BY cm.tag
			ORDER BY games DESC
			LIMIT 1
		)
		SELECT slip.tag, slip.games,
		       (SELECT id FROM lost ORDER BY id LIMIT 1),
		       (SELECT opponent_username FROM lost ORDER BY id LIMIT 1)
		FROM slip`, userID, windowDays).
		Scan(&out.SlipTag, &out.SlipTagGames, &out.SampleGameID, &out.SampleOpp)
	if errors.Is(err, pgx.ErrNoRows) {
		// No tagged moments in the slipped games: still find a sample game.
		err = nil
	}
	if err != nil {
		return nil, err
	}
	if out.SampleGameID == "" {
		_ = s.pool.QueryRow(ctx, peaksCTE+`
			SELECT id, opponent_username FROM peaks
			WHERE peak >= 250 AND result <> 'win'
			ORDER BY peak DESC LIMIT 1`, userID, windowDays).
			Scan(&out.SampleGameID, &out.SampleOpp)
	}
	return &out, nil
}

// AccuracySplitByPly compares the user's move accuracy before and after a ply
// boundary (second half of games / late-move drop detector).
func (s *Store) AccuracySplitByPly(ctx context.Context, userID string, windowDays, splitPly int) (before, after *float64, nBefore, nAfter int, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT AVG(me.accuracy) FILTER (WHERE me.ply < $3)::float8,
		       AVG(me.accuracy) FILTER (WHERE me.ply >= $3)::float8,
		       COUNT(*) FILTER (WHERE me.ply < $3)::int,
		       COUNT(*) FILTER (WHERE me.ply >= $3)::int
		FROM move_evals me
		JOIN games g ON g.id = me.game_id
		WHERE g.user_id = $1 AND me.side = g.player_color
		  AND ($2 <= 0 OR COALESCE(g.played_at, g.created_at) > now() - make_interval(days => $2))`,
		userID, windowDays, splitPly).Scan(&before, &after, &nBefore, &nAfter)
	return
}
