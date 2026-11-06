package store

import (
	"context"
)

// WindowStats aggregates the user's stats over a window and the immediately
// preceding window (for deltas).
type WindowStats struct {
	Games           int      `json:"games"`
	GamesPrev       int      `json:"games_prev"`
	WinRate         float64  `json:"win_rate"`
	WinRatePrev     float64  `json:"win_rate_prev"`
	AvgAccuracy     *float64 `json:"avg_accuracy"`
	AvgAccuracyPrev *float64 `json:"avg_accuracy_prev"`
	EloChange       *int     `json:"elo_change"`
	AccOpening      *float64 `json:"acc_opening"`
	AccMiddlegame   *float64 `json:"acc_middlegame"`
	AccEndgame      *float64 `json:"acc_endgame"`
}

type AccuracyTrendPoint struct {
	Date     string  `json:"date"`
	Accuracy float64 `json:"accuracy"`
}

func (s *Store) AccuracyTrend(ctx context.Context, userID string, days int) ([]AccuracyTrendPoint, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT to_char(date_trunc('day', COALESCE(played_at, created_at)), 'YYYY-MM-DD'),
		       AVG(user_accuracy::float8)
		FROM games
		WHERE user_id=$1 AND analysis_status='done' AND user_accuracy IS NOT NULL
		  AND ($2 <= 0 OR COALESCE(played_at, created_at) > now() - make_interval(days => $2))
		GROUP BY 1 ORDER BY 1`, userID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	points := make([]AccuracyTrendPoint, 0)
	for rows.Next() {
		var point AccuracyTrendPoint
		if err := rows.Scan(&point.Date, &point.Accuracy); err != nil {
			return nil, err
		}
		points = append(points, point)
	}
	return points, rows.Err()
}

func (s *Store) windowStats(ctx context.Context, userID string, days int, offsetWindows int) (games int, winRate float64, avgAcc *float64, err error) {
	// offsetWindows=0 → current window; =1 → previous window of the same size.
	if days <= 0 && offsetWindows > 0 {
		return 0, 0, nil, nil
	}
	err = s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE analysis_status='done')::int,
			COALESCE(AVG(CASE WHEN result='win' THEN 1.0 ELSE 0.0 END)
				FILTER (WHERE analysis_status='done' AND result IS NOT NULL), 0),
			AVG(user_accuracy::float8) FILTER (WHERE analysis_status='done' AND user_accuracy IS NOT NULL)
		FROM games
		WHERE user_id = $1
		  AND ($2 <= 0 OR COALESCE(played_at, created_at) > now() - make_interval(days => $2))
		  AND COALESCE(played_at, created_at) <= now() - make_interval(days => $3)`,
		userID, (offsetWindows+1)*days, offsetWindows*days).Scan(&games, &winRate, &avgAcc)
	return
}

func (s *Store) DashboardStats(ctx context.Context, userID string, days int) (*WindowStats, error) {
	out := &WindowStats{}

	games, wr, acc, err := s.windowStats(ctx, userID, days, 0)
	if err != nil {
		return nil, err
	}
	out.Games, out.WinRate, out.AvgAccuracy = games, wr, acc

	gamesPrev, wrPrev, accPrev, err := s.windowStats(ctx, userID, days, 1)
	if err != nil {
		return nil, err
	}
	out.GamesPrev, out.WinRatePrev, out.AvgAccuracyPrev = gamesPrev, wrPrev, accPrev

	// ELO change across the current window (first → last recorded rating).
	var elo *int
	if err := s.pool.QueryRow(ctx, `
		SELECT (array_agg(user_rating ORDER BY COALESCE(played_at, created_at) DESC)
		          FILTER (WHERE user_rating IS NOT NULL))[1]
		     - (array_agg(user_rating ORDER BY COALESCE(played_at, created_at) ASC)
		          FILTER (WHERE user_rating IS NOT NULL))[1]
		FROM games
		WHERE user_id=$1 AND user_rating IS NOT NULL
		  AND ($2 <= 0 OR COALESCE(played_at, created_at) > now() - make_interval(days => $2))`,
		userID, days).Scan(&elo); err != nil {
		return nil, err
	}
	out.EloChange = elo

	// Phase accuracy averages (lifetime of the window, not just recent games).
	err = s.pool.QueryRow(ctx, `
		SELECT AVG(acc_opening::float8), AVG(acc_middlegame::float8), AVG(acc_endgame::float8)
		FROM games
		WHERE user_id=$1 AND analysis_status='done'
		  AND ($2 <= 0 OR COALESCE(played_at, created_at) > now() - make_interval(days => $2))`,
		userID, days).Scan(&out.AccOpening, &out.AccMiddlegame, &out.AccEndgame)
	if err != nil {
		return nil, err
	}
	return out, nil
}

type SplitStat struct {
	Games int `json:"games"`
	Wins  int `json:"wins"`
}

func (st SplitStat) WinRate() float64 {
	if st.Games == 0 {
		return 0
	}
	return float64(st.Wins) / float64(st.Games) * 100
}

func (s *Store) ColorWinRates(ctx context.Context, userID string, days int) (white, black SplitStat, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE player_color='white')::int,
			COUNT(*) FILTER (WHERE player_color='white' AND result='win')::int,
			COUNT(*) FILTER (WHERE player_color='black')::int,
			COUNT(*) FILTER (WHERE player_color='black' AND result='win')::int
		FROM games
		WHERE user_id=$1 AND analysis_status='done' AND result IS NOT NULL
		  AND ($2 <= 0 OR COALESCE(played_at, created_at) > now() - make_interval(days => $2))`,
		userID, days).Scan(&white.Games, &white.Wins, &black.Games, &black.Wins)
	return
}

type OpeningStat struct {
	Name  string `json:"name"`
	Games int    `json:"games"`
	Wins  int    `json:"wins"`
}

func (s *Store) OpeningWinRates(ctx context.Context, userID string, days int) ([]OpeningStat, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT opening_name, COUNT(*)::int, COUNT(*) FILTER (WHERE result='win')::int
		FROM games
		WHERE user_id=$1 AND analysis_status='done' AND result IS NOT NULL AND opening_name IS NOT NULL
		  AND ($2 <= 0 OR COALESCE(played_at, created_at) > now() - make_interval(days => $2))
		GROUP BY opening_name
		HAVING COUNT(*) >= 5
		ORDER BY COUNT(*) DESC
		LIMIT 20`, userID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OpeningStat
	for rows.Next() {
		var o OpeningStat
		if err := rows.Scan(&o.Name, &o.Games, &o.Wins); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// FlagSplit returns win/loss splits for a nullable boolean game column
// (bishop_pair_user, ocb).
func (s *Store) FlagSplit(ctx context.Context, userID string, days int, column string) (yes, no SplitStat, err error) {
	if column != "bishop_pair_user" && column != "ocb" {
		return yes, no, nil
	}
	err = s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE `+column+` AND result IS NOT NULL)::int,
			COUNT(*) FILTER (WHERE `+column+` AND result='win')::int,
			COUNT(*) FILTER (WHERE NOT `+column+` AND result IS NOT NULL)::int,
			COUNT(*) FILTER (WHERE NOT `+column+` AND result='win')::int
		FROM games
		WHERE user_id=$1 AND analysis_status='done' AND `+column+` IS NOT NULL
		  AND ($2 <= 0 OR COALESCE(played_at, created_at) > now() - make_interval(days => $2))`,
		userID, days).Scan(&yes.Games, &yes.Wins, &no.Games, &no.Wins)
	return
}

type TimePressureStats struct {
	MovesWithClock int      `json:"moves_with_clock"`
	MovesUnder     int      `json:"moves_under"`
	AccUnder       *float64 `json:"acc_under"`
	AccOverall     *float64 `json:"acc_overall"`
}

func (s *Store) TimePressureAccuracies(ctx context.Context, userID string, days, thresholdSeconds int) (*TimePressureStats, error) {
	var t TimePressureStats
	err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(me.accuracy) FILTER (WHERE me.clock_seconds IS NOT NULL)::int,
			COUNT(me.accuracy) FILTER (WHERE me.clock_seconds IS NOT NULL AND me.clock_seconds < $3)::int,
			AVG(me.accuracy::float8) FILTER (WHERE me.clock_seconds IS NOT NULL AND me.clock_seconds < $3),
			AVG(me.accuracy::float8) FILTER (WHERE me.clock_seconds IS NOT NULL)
		FROM move_evals me
		JOIN games g ON g.id = me.game_id
		WHERE g.user_id=$1 AND me.side = g.player_color
		  AND ($2 <= 0 OR COALESCE(g.played_at, g.created_at) > now() - make_interval(days => $2))`,
		userID, days, thresholdSeconds).Scan(&t.MovesWithClock, &t.MovesUnder, &t.AccUnder, &t.AccOverall)
	return &t, err
}

// GamesAnalyzed counts the user's done games in the window (used to scale the
// weakness profile's estimated ELO cost).
func (s *Store) GamesAnalyzed(ctx context.Context, userID string, days int) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM games
		WHERE user_id=$1 AND analysis_status='done'
		  AND ($2 <= 0 OR COALESCE(played_at, created_at) > now() - make_interval(days => $2))`,
		userID, days).Scan(&n)
	return n, err
}

// ---- pattern-deck inputs ----

// MomentBands counts the user's moments per move band (measured in moves).
type MomentBands struct {
	Total                                      int `json:"total"`
	M1to10, M11to20, M21to30, M31to40, M41plus int `json:"-"`
}

func (s *Store) MomentBands(ctx context.Context, userID string, windowDays int) (*MomentBands, error) {
	var b MomentBands
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int,
		       COUNT(*) FILTER (WHERE cm.move_number <= 10)::int,
		       COUNT(*) FILTER (WHERE cm.move_number BETWEEN 11 AND 20)::int,
		       COUNT(*) FILTER (WHERE cm.move_number BETWEEN 21 AND 30)::int,
		       COUNT(*) FILTER (WHERE cm.move_number BETWEEN 31 AND 40)::int,
		       COUNT(*) FILTER (WHERE cm.move_number > 40)::int
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		WHERE g.user_id = $1 AND cm.event_type <> 'success'
		  AND ($2 <= 0 OR COALESCE(g.played_at, g.created_at) > now() - make_interval(days => $2))`,
		userID, windowDays).
		Scan(&b.Total, &b.M1to10, &b.M11to20, &b.M21to30, &b.M31to40, &b.M41plus)
	return &b, err
}

// CaptureStats compares the cost of the user's capture decisions with their
// quieter moves.
type CaptureStats struct {
	Total       int
	Captures    int
	BigCaptures int // captures with cp_loss >= 200
	AvgCapture  *float64
	AvgQuiet    *float64
}

func (s *Store) CaptureStats(ctx context.Context, userID string, windowDays int) (*CaptureStats, error) {
	var c CaptureStats
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int,
		       COUNT(*) FILTER (WHERE cm.played_move_san LIKE '%x%')::int,
		       COUNT(*) FILTER (WHERE cm.played_move_san LIKE '%x%' AND cm.cp_loss >= 200)::int,
		       AVG(cm.cp_loss) FILTER (WHERE cm.played_move_san LIKE '%x%')::float8,
		       AVG(cm.cp_loss) FILTER (WHERE cm.played_move_san NOT LIKE '%x%')::float8
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		WHERE g.user_id = $1 AND cm.event_type <> 'success'
		  AND ($2 <= 0 OR COALESCE(g.played_at, g.created_at) > now() - make_interval(days => $2))`,
		userID, windowDays).
		Scan(&c.Total, &c.Captures, &c.BigCaptures, &c.AvgCapture, &c.AvgQuiet)
	return &c, err
}

// PieceTypeStats counts which piece the user moved in their costliest moments.
type PieceTypeStats struct {
	Total                             int
	Knight, Bishop, Rook, Queen, King int
}

func (p PieceTypeStats) Count(letter string) int {
	switch letter {
	case "N":
		return p.Knight
	case "B":
		return p.Bishop
	case "R":
		return p.Rook
	case "Q":
		return p.Queen
	case "K":
		return p.King
	}
	return 0
}

// BigMomentPieceTypes groups the user's moments over the given cp-loss
// threshold by the piece type that moved (SAN's first letter).
func (s *Store) BigMomentPieceTypes(ctx context.Context, userID string, windowDays, minCpLoss int) (*PieceTypeStats, error) {
	var p PieceTypeStats
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int,
		       COUNT(*) FILTER (WHERE upper(left(cm.played_move_san, 1)) = 'N')::int,
		       COUNT(*) FILTER (WHERE upper(left(cm.played_move_san, 1)) = 'B')::int,
		       COUNT(*) FILTER (WHERE upper(left(cm.played_move_san, 1)) = 'R')::int,
		       COUNT(*) FILTER (WHERE upper(left(cm.played_move_san, 1)) = 'Q')::int,
		       COUNT(*) FILTER (WHERE upper(left(cm.played_move_san, 1)) = 'K')::int
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		WHERE g.user_id = $1 AND cm.event_type <> 'success' AND cm.cp_loss >= $3
		  AND ($2 <= 0 OR COALESCE(g.played_at, g.created_at) > now() - make_interval(days => $2))`,
		userID, windowDays, minCpLoss).
		Scan(&p.Total, &p.Knight, &p.Bishop, &p.Rook, &p.Queen, &p.King)
	return &p, err
}

// EvalContrast is the user's average evaluation (user's point of view) at a
// fixed ply, split by the game's result.
type EvalContrast struct {
	LossAvg, WinAvg *float64
	LossGames       int
	WinGames        int
}

// EvalAtPlyByResult averages the user-perspective evaluation at one ply for
// lost and won games separately (early-deficit detector).
func (s *Store) EvalAtPlyByResult(ctx context.Context, userID string, windowDays, ply int) (*EvalContrast, error) {
	var c EvalContrast
	err := s.pool.QueryRow(ctx, `
		SELECT AVG(CASE WHEN g.player_color = 'white' THEN me.eval_white_after
		                ELSE -me.eval_white_after END)
		         FILTER (WHERE g.result = 'loss')::float8,
		       COUNT(*) FILTER (WHERE g.result = 'loss')::int,
		       AVG(CASE WHEN g.player_color = 'white' THEN me.eval_white_after
		                ELSE -me.eval_white_after END)
		         FILTER (WHERE g.result = 'win')::float8,
		       COUNT(*) FILTER (WHERE g.result = 'win')::int
		FROM move_evals me
		JOIN games g ON g.id = me.game_id
		WHERE g.user_id = $1 AND me.side = g.player_color AND me.ply = $3
		  AND ($2 <= 0 OR COALESCE(g.played_at, g.created_at) > now() - make_interval(days => $2))`,
		userID, windowDays, ply).
		Scan(&c.LossAvg, &c.LossGames, &c.WinAvg, &c.WinGames)
	return &c, err
}
