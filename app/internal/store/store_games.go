package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"chessorbit/internal/model"
)

const gameCols = `id, user_id, source, external_id, pgn, result, player_color, opponent_username,
	user_rating, opponent_rating, time_class, time_control, opening_name, eco_code, num_moves,
	played_at, analysis_status, analysis_error,
	user_accuracy::float8, acc_opening::float8, acc_middlegame::float8, acc_endgame::float8,
	bishop_pair_user, ocb, created_at`

func scanGame(row pgx.Row) (*model.Game, error) {
	g := &model.Game{}
	if err := row.Scan(gameScanDests(g)...); err != nil {
		return nil, err
	}
	return g, nil
}

// gameScanDests returns the scan destinations matching gameCols.
func gameScanDests(g *model.Game) []any {
	return []any{&g.ID, &g.UserID, &g.Source, &g.ExternalID, &g.PGN, &g.Result, &g.PlayerColor,
		&g.OpponentUsername, &g.UserRating, &g.OpponentRating, &g.TimeClass, &g.TimeControl,
		&g.OpeningName, &g.ECOCode, &g.NumMoves, &g.PlayedAt, &g.AnalysisStatus, &g.AnalysisError,
		&g.UserAccuracy, &g.AccOpening, &g.AccMiddlegame, &g.AccEndgame,
		&g.BishopPairUser, &g.OCB, &g.CreatedAt}
}

// InsertGameIfNew inserts unless (user_id, source, external_id) already exists.
// Returns the game id and whether it was inserted.
func (s *Store) InsertGameIfNew(ctx context.Context, g *model.Game) (string, bool, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO games (user_id, source, external_id, pgn, result, player_color,
			opponent_username, user_rating, opponent_rating, time_class, time_control,
			opening_name, eco_code, num_moves, played_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT DO NOTHING
		RETURNING id`,
		g.UserID, g.Source, g.ExternalID, g.PGN, g.Result, g.PlayerColor,
		g.OpponentUsername, g.UserRating, g.OpponentRating, g.TimeClass, g.TimeControl,
		g.OpeningName, g.ECOCode, g.NumMoves, g.PlayedAt).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}
	// conflict: look up the existing row
	err = s.pool.QueryRow(ctx, `
		SELECT id FROM games
		WHERE user_id=$1 AND source=$2 AND external_id IS NOT DISTINCT FROM $3`,
		g.UserID, g.Source, g.ExternalID).Scan(&id)
	if err != nil {
		return "", false, err
	}
	return id, false, nil
}

type ListGamesParams struct {
	UserID     string
	Page       int
	PerPage    int
	Result     string // "" | win | loss | draw
	Status     string // "" | pending | running | done | failed | skipped
	TimeClass  string
	Opponent   string
	Color      string
	Opening    string
	WindowDays int
	Sort       string // date_desc | date_asc | accuracy_desc
}

func (s *Store) ListGameOpenings(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT opening
		FROM (
			SELECT btrim(opening_name) AS opening
			FROM games
			WHERE user_id = $1 AND NULLIF(btrim(opening_name), '') IS NOT NULL
			GROUP BY btrim(opening_name)
		) AS distinct_openings
		ORDER BY lower(opening)`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var openings []string
	for rows.Next() {
		var opening string
		if err := rows.Scan(&opening); err != nil {
			return nil, err
		}
		openings = append(openings, opening)
	}
	return openings, rows.Err()
}

func (s *Store) ListGames(ctx context.Context, p ListGamesParams) ([]model.Game, int, error) {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PerPage < 1 || p.PerPage > 100 {
		p.PerPage = 20
	}
	where := []string{"user_id = $1"}
	args := []any{p.UserID}
	add := func(cond string, val any) {
		args = append(args, val)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if p.Result != "" {
		add("result = $%d", p.Result)
	}
	if p.Status != "" {
		add("analysis_status = $%d", p.Status)
	}
	if p.TimeClass != "" {
		add("time_class = $%d", p.TimeClass)
	}
	if p.Opponent != "" {
		add("COALESCE(opponent_username, '') ILIKE $%d", "%"+p.Opponent+"%")
	}
	if p.Color != "" {
		add("player_color = $%d", p.Color)
	}
	if p.Opening != "" {
		args = append(args, "%"+p.Opening+"%")
		placeholder := len(args)
		where = append(where, fmt.Sprintf("(COALESCE(opening_name, '') ILIKE $%d OR COALESCE(eco_code, '') ILIKE $%d)", placeholder, placeholder))
	}
	if p.WindowDays > 0 {
		add("COALESCE(played_at, created_at) > now() - make_interval(days => $%d)", p.WindowDays)
	}
	sort := "COALESCE(played_at, created_at) DESC"
	switch p.Sort {
	case "date_asc":
		sort = "COALESCE(played_at, created_at) ASC"
	case "accuracy_desc":
		sort = "user_accuracy DESC NULLS LAST"
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM games WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, p.PerPage, (p.Page-1)*p.PerPage)
	// The game list shows the game's most significant event so the insight
	// column reflects both tactical successes and mistakes. A costly mistake
	// outranks a smaller success; ties prefer the weakness.
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT %s, pe.tag AS primary_tag, pe.event_type AS primary_event_type
		FROM games
		LEFT JOIN LATERAL (
			SELECT cm.tag, cm.event_type
			FROM critical_moments cm
			WHERE cm.game_id = games.id
			ORDER BY cm.eval_impact DESC,
			         CASE WHEN cm.event_type = 'success' THEN 1 ELSE 0 END,
			         cm.ply
			LIMIT 1
		) pe ON true
		WHERE %s
		ORDER BY %s
		LIMIT $%d OFFSET $%d`,
		gameCols, whereSQL, sort, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var games []model.Game
	for rows.Next() {
		var g model.Game
		if err := rows.Scan(append(gameScanDests(&g), &g.PrimaryTag, &g.PrimaryEventType)...); err != nil {
			return nil, 0, err
		}
		games = append(games, g)
	}
	return games, total, rows.Err()
}

func (s *Store) GetGame(ctx context.Context, userID, gameID string) (*model.Game, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+gameCols+` FROM games WHERE id=$1 AND user_id=$2`, gameID, userID)
	g, err := scanGame(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return g, err
}

// GetGameAnyUser is used by background jobs which do not have a session user.
func (s *Store) GetGameAnyUser(ctx context.Context, gameID string) (*model.Game, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+gameCols+` FROM games WHERE id=$1`, gameID)
	g, err := scanGame(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return g, err
}

func (s *Store) SetGameStatus(ctx context.Context, gameID, status string, errMsg *string) error {
	_, err := s.pool.Exec(ctx, `UPDATE games SET analysis_status=$2, analysis_error=$3 WHERE id=$1`,
		gameID, status, errMsg)
	return err
}

type AnalysisColumns struct {
	Accuracy      *float64
	AccOpening    *float64
	AccMiddlegame *float64
	AccEndgame    *float64
	BishopPair    *bool
	OCB           *bool
	OpeningName   *string
	ECOCode       *string
	NumMoves      *int
}

func (s *Store) FinishAnalysis(ctx context.Context, gameID string, c AnalysisColumns) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE games SET
			user_accuracy = $2, acc_opening = $3, acc_middlegame = $4, acc_endgame = $5,
			bishop_pair_user = $6, ocb = $7,
			opening_name = COALESCE($8, opening_name), eco_code = COALESCE($9, eco_code),
			num_moves = COALESCE($10, num_moves),
			analysis_status = 'done', analysis_error = NULL
		WHERE id = $1`,
		gameID, c.Accuracy, c.AccOpening, c.AccMiddlegame, c.AccEndgame,
		c.BishopPair, c.OCB, c.OpeningName, c.ECOCode, c.NumMoves)
	return err
}

// RequeueGameForAnalysis clears derived data and sets the game back to pending.
func (s *Store) RequeueGameForAnalysis(ctx context.Context, userID, gameID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM games WHERE id=$1 AND user_id=$2)`,
		gameID, userID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return pgx.ErrNoRows
	}
	for _, q := range []string{
		`DELETE FROM move_evals WHERE game_id=$1`,
		`DELETE FROM critical_moments WHERE game_id=$1`,
		`DELETE FROM game_narratives WHERE game_id=$1`,
	} {
		if _, err := tx.Exec(ctx, q, gameID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE games SET analysis_status='pending', analysis_error=NULL WHERE id=$1`, gameID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// OldestGameTime returns the earliest played_at for a user's games from a
// source, used to fetch older pages of history.
func (s *Store) OldestGameTime(ctx context.Context, userID, source string) (*time.Time, error) {
	var t *time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT MIN(played_at) FROM games WHERE user_id=$1 AND source=$2`,
		userID, source).Scan(&t)
	return t, err
}

func (s *Store) CountUserGames(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM games WHERE user_id=$1`, userID).Scan(&n)
	return n, err
}

// PendingGameIDs is a small helper for the scheduler/admin tooling.
func (s *Store) PendingGameIDs(ctx context.Context, limit int) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id FROM games WHERE analysis_status='pending' LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// GamesMissingNarrative returns the ids of analyzed games without a narrative
// for a user (or every user when userID is empty). Used to backfill LLM
// narratives once a provider key is configured — earlier games were analyzed
// while narratives were disabled, and their narrative jobs were skipped.
func (s *Store) GamesMissingNarrative(ctx context.Context, userID string) ([]string, error) {
	query := `SELECT g.id FROM games g
		LEFT JOIN game_narratives n ON n.game_id = g.id
		WHERE g.analysis_status='done' AND n.game_id IS NULL`
	args := []any{}
	if userID != "" {
		query += ` AND g.user_id=$1`
		args = append(args, userID)
	}
	query += ` ORDER BY g.played_at`
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ResetGamesForReanalysis clears derived rows and re-pends every game for a
// user (or every game when userID is empty). Returns the affected game ids.
func (s *Store) ResetGamesForReanalysis(ctx context.Context, userID string) ([]string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	query := `SELECT id FROM games`
	args := []any{}
	if userID != "" {
		query += ` WHERE user_id=$1`
		args = append(args, userID)
	}
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for _, id := range ids {
		for _, q := range []string{
			`DELETE FROM move_evals WHERE game_id=$1`,
			`DELETE FROM critical_moments WHERE game_id=$1`,
			`DELETE FROM game_narratives WHERE game_id=$1`,
		} {
			if _, err := tx.Exec(ctx, q, id); err != nil {
				return nil, err
			}
		}
		if _, err := tx.Exec(ctx,
			`UPDATE games SET analysis_status='pending', analysis_error=NULL WHERE id=$1`, id); err != nil {
			return nil, err
		}
	}
	return ids, tx.Commit(ctx)
}

// CountGamesCreatedSince is used by the optional import quota and abuse flags.
func (s *Store) CountGamesCreatedSince(ctx context.Context, userID string, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM games WHERE user_id=$1 AND created_at >= $2`, userID, since).Scan(&n)
	return n, err
}
