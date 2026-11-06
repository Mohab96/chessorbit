package store

import (
	"context"

	"chessorbit/internal/model"
)

// ---- engine-free recompute support ----
//
// These back the `admin recompute` command: phases, per-move accuracy and
// the accuracy aggregates can all be rebuilt from the stored evals and PGNs,
// so analysis fixes reach old games without re-running Stockfish.

// RecomputableGames returns every analyzed game with a stored PGN, oldest
// first. userID == "" covers all users.
func (s *Store) RecomputableGames(ctx context.Context, userID string) ([]model.Game, error) {
	query := `SELECT ` + gameCols + ` FROM games WHERE analysis_status = 'done' AND pgn <> ''`
	args := []any{}
	if userID != "" {
		query += ` AND user_id = $1`
		args = append(args, userID)
	}
	query += ` ORDER BY COALESCE(played_at, created_at)`
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var games []model.Game
	for rows.Next() {
		var g model.Game
		if err := rows.Scan(gameScanDests(&g)...); err != nil {
			return nil, err
		}
		games = append(games, g)
	}
	return games, rows.Err()
}

// UpdateGameMeta writes the move count and resolved opening name/code.
func (s *Store) UpdateGameMeta(ctx context.Context, gameID string, numMoves int, openingName, ecoCode *string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE games SET num_moves=$2, opening_name=COALESCE($3, opening_name), eco_code=COALESCE($4, eco_code)
		WHERE id=$1`, gameID, numMoves, openingName, ecoCode)
	return err
}

// UpdateGameAccuracies writes the recomputed accuracy aggregates.
func (s *Store) UpdateGameAccuracies(ctx context.Context, gameID string, acc, accOpening, accMiddlegame, accEndgame *float64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE games SET user_accuracy=$2, acc_opening=$3, acc_middlegame=$4, acc_endgame=$5
		WHERE id=$1`, gameID, acc, accOpening, accMiddlegame, accEndgame)
	return err
}

// UpdateMoveEvalDerived rewrites per-ply phase and accuracy in one statement.
func (s *Store) UpdateMoveEvalDerived(ctx context.Context, gameID string, plies []int, phases []string, accuracies []float64) error {
	if len(plies) == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE move_evals me
		SET phase = d.phase, accuracy = d.accuracy
		FROM unnest($2::int[], $3::text[], $4::float8[]) AS d(ply, phase, accuracy)
		WHERE me.game_id = $1 AND me.ply = d.ply`, gameID, plies, phases, accuracies)
	return err
}

// UpdateMomentPhases rewrites the phase label of moments by ply.
func (s *Store) UpdateMomentPhases(ctx context.Context, gameID string, plies []int, phases []string) error {
	if len(plies) == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE critical_moments cm
		SET phase = d.phase
		FROM unnest($2::int[], $3::text[]) AS d(ply, phase)
		WHERE cm.game_id = $1 AND cm.ply = d.ply`, gameID, plies, phases)
	return err
}
