package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"chessorbit/internal/model"
)

// ---- move evaluations ----

func (s *Store) InsertMoveEvals(ctx context.Context, gameID string, evals []model.MoveEval) error {
	if len(evals) == 0 {
		return nil
	}
	var sb strings.Builder
	sb.WriteString(`INSERT INTO move_evals
		(game_id, ply, move_number, side, fen_before, move_uci, move_san, best_move_uci, best_move_san,
		 eval_white_before, eval_white_after, cp_loss, phase, clock_seconds, accuracy) VALUES `)
	args := make([]any, 0, len(evals)*15)
	for i, e := range evals {
		if i > 0 {
			sb.WriteString(",")
		}
		n := i * 15
		fmt.Fprintf(&sb, "($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
			n+1, n+2, n+3, n+4, n+5, n+6, n+7, n+8, n+9, n+10, n+11, n+12, n+13, n+14, n+15)
		args = append(args, gameID, e.Ply, e.MoveNumber, e.Side, e.FenBefore, e.MoveUCI, e.MoveSAN,
			e.BestMoveUCI, e.BestMoveSAN, e.EvalWhiteBefore, e.EvalWhiteAfter, e.CpLoss,
			e.Phase, e.ClockSeconds, e.Accuracy)
	}
	_, err := s.pool.Exec(ctx, sb.String(), args...)
	return err
}

func (s *Store) GetMoveEvals(ctx context.Context, gameID string) ([]model.MoveEval, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT ply, move_number, side, move_san, best_move_san, eval_white_before, eval_white_after,
		       cp_loss, phase, clock_seconds, accuracy::float8
		FROM move_evals WHERE game_id=$1 ORDER BY ply`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.MoveEval
	for rows.Next() {
		var e model.MoveEval
		if err := rows.Scan(&e.Ply, &e.MoveNumber, &e.Side, &e.MoveSAN, &e.BestMoveSAN,
			&e.EvalWhiteBefore, &e.EvalWhiteAfter, &e.CpLoss, &e.Phase, &e.ClockSeconds, &e.Accuracy); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// MoveEvalForExplanation returns the stored position and engine verdict for
// one move. Callers must first scope the game to the authenticated user.
func (s *Store) MoveEvalForExplanation(ctx context.Context, gameID string, ply int) (*model.MoveEval, error) {
	var e model.MoveEval
	err := s.pool.QueryRow(ctx, `
		SELECT me.ply, me.move_number, me.side, me.fen_before, me.move_uci, me.move_san,
		       me.best_move_uci, me.best_move_san, me.eval_white_before, me.eval_white_after,
		       me.cp_loss, me.phase, cm.coach_explanation, cm.game_id IS NOT NULL,
		       COALESCE(cm.moment_type, ''), COALESCE(cm.event_type, '')
		FROM move_evals me
		LEFT JOIN critical_moments cm ON cm.game_id=me.game_id AND cm.ply=me.ply
		WHERE me.game_id=$1 AND me.ply=$2`, gameID, ply).Scan(
		&e.Ply, &e.MoveNumber, &e.Side, &e.FenBefore, &e.MoveUCI, &e.MoveSAN,
		&e.BestMoveUCI, &e.BestMoveSAN, &e.EvalWhiteBefore, &e.EvalWhiteAfter,
		&e.CpLoss, &e.Phase, &e.CoachExplanation, &e.IsCritical, &e.MomentType, &e.MomentEventType)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (s *Store) SaveCriticalMoveExplanation(ctx context.Context, gameID string, ply int, text, model string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE critical_moments
		SET coach_explanation=$3, coach_explanation_model=NULLIF($4, ''), coach_explanation_generated_at=now()
		WHERE game_id=$1 AND ply=$2`, gameID, ply, text, model)
	return err
}

// ---- critical moments ----

func (s *Store) InsertMoments(ctx context.Context, gameID string, moments []model.Moment) error {
	if len(moments) == 0 {
		return nil
	}
	var sb strings.Builder
	sb.WriteString(`INSERT INTO critical_moments
		(game_id, ply, move_number, side, played_move_uci, played_move_san, best_move_uci, best_move_san,
		 cp_loss, moment_type, tag, event_type, responsible_player, eval_impact, severity,
		 under_time_pressure, clock_seconds, phase, title, explanation)
		VALUES `)
	args := make([]any, 0, len(moments)*20)
	for i, m := range moments {
		if m.Tag == "" {
			return fmt.Errorf("moment at ply %d has no tag", m.Ply)
		}
		if m.EventType == "" {
			return fmt.Errorf("moment at ply %d has no event type", m.Ply)
		}
		if m.ResponsiblePlayer == "" {
			m.ResponsiblePlayer = "user"
		}
		if m.Severity == "" {
			m.Severity = "mistake"
		}
		if m.EvalImpact < 0 {
			m.EvalImpact = 0
		}
		if i > 0 {
			sb.WriteString(",")
		}
		n := i * 20
		fmt.Fprintf(&sb, "($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
			n+1, n+2, n+3, n+4, n+5, n+6, n+7, n+8, n+9, n+10, n+11, n+12, n+13, n+14, n+15,
			n+16, n+17, n+18, n+19, n+20)
		args = append(args, gameID, m.Ply, m.MoveNumber, m.Side, m.PlayedMoveUCI, m.PlayedMoveSAN,
			m.BestMoveUCI, m.BestMoveSAN, m.CpLoss, m.MomentType, m.Tag, m.EventType,
			m.ResponsiblePlayer, m.EvalImpact, m.Severity,
			m.UnderTimePressure, m.ClockSeconds, m.Phase, m.Title, m.Explanation)
	}
	_, err := s.pool.Exec(ctx, sb.String(), args...)
	return err
}

func (s *Store) GetMoments(ctx context.Context, gameID string) ([]model.Moment, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT ply, move_number, side, played_move_uci, played_move_san, best_move_uci, best_move_san,
		       cp_loss, moment_type, tag, event_type, responsible_player, eval_impact, severity,
		       under_time_pressure, clock_seconds, phase, title, explanation, COALESCE(commentary, '')
		FROM critical_moments WHERE game_id=$1 ORDER BY ply`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Moment
	for rows.Next() {
		var m model.Moment
		if err := rows.Scan(&m.Ply, &m.MoveNumber, &m.Side, &m.PlayedMoveUCI, &m.PlayedMoveSAN,
			&m.BestMoveUCI, &m.BestMoveSAN, &m.CpLoss, &m.MomentType,
			&m.Tag, &m.EventType, &m.ResponsiblePlayer, &m.EvalImpact, &m.Severity,
			&m.UnderTimePressure, &m.ClockSeconds, &m.Phase, &m.Title, &m.Explanation, &m.Commentary); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// UpdateMomentCommentaries stores the documentary commentary for specific
// moments, keyed by ply. Moments absent from the map are left untouched, so a
// partially verified LLM batch never loses the deterministic stories.
func (s *Store) UpdateMomentCommentaries(ctx context.Context, gameID string, byPly map[int]string) error {
	for ply, text := range byPly {
		if text == "" {
			continue
		}
		if _, err := s.pool.Exec(ctx,
			`UPDATE critical_moments SET commentary=$1 WHERE game_id=$2 AND ply=$3`,
			text, gameID, ply); err != nil {
			return err
		}
	}
	return nil
}

// WeaknessAggregate ranks concept tags by centipawn loss across the user's
// games in the window. Successful events are excluded: an executed fork is a
// strength, not a weakness.
func (s *Store) WeaknessAggregate(ctx context.Context, userID string, windowDays int) ([]model.WeaknessRow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT cm.tag,
		       COUNT(*)::int AS occurrences,
		       SUM(cm.eval_impact)::int AS weighted_loss
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		WHERE g.user_id = $1 AND cm.event_type <> 'success'
		  AND ($2 <= 0 OR COALESCE(g.played_at, g.created_at) > now() - make_interval(days => $2))
		GROUP BY cm.tag
		HAVING COUNT(*) >= 3
		ORDER BY weighted_loss DESC
		LIMIT 20`, userID, windowDays)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.WeaknessRow
	for rows.Next() {
		var w model.WeaknessRow
		if err := rows.Scan(&w.Tag, &w.Occurrences, &w.WeightedLoss); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// TopEndgameLossTag returns the most common primary tag among endgame phase
// losses in the window (nil if fewer than 3 games hit it).
func (s *Store) TopEndgameLossTag(ctx context.Context, userID string, windowDays int) (*string, int, error) {
	var tag *string
	var losses int
	err := s.pool.QueryRow(ctx, `
		SELECT cm.tag, COUNT(DISTINCT cm.game_id)::int
		FROM critical_moments cm
		JOIN games g ON g.id = cm.game_id
		WHERE g.user_id = $1 AND g.result = 'loss' AND cm.phase = 'endgame'
		  AND cm.event_type <> 'success'
		  AND ($2 <= 0 OR COALESCE(g.played_at, g.created_at) > now() - make_interval(days => $2))
		GROUP BY cm.tag
		HAVING COUNT(DISTINCT cm.game_id) >= 3
		ORDER BY COUNT(DISTINCT cm.game_id) DESC
		LIMIT 1`, userID, windowDays).Scan(&tag, &losses)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, nil
	}
	return tag, losses, err
}

// ---- narratives ----

func (s *Store) UpsertNarrative(ctx context.Context, gameID string, n *model.Narrative) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO game_narratives (game_id, narrative, model, prompt_version, input_tokens, output_tokens, generated_at)
		VALUES ($1,$2,$3,$4,$5,$6,now())
		ON CONFLICT (game_id) DO UPDATE SET
			narrative=$2, model=$3, prompt_version=$4, input_tokens=$5, output_tokens=$6, generated_at=now()`,
		gameID, n.Narrative, n.Model, n.PromptVersion, n.InputTokens, n.OutputTokens)
	return err
}

func (s *Store) GetNarrative(ctx context.Context, gameID string) (*model.Narrative, error) {
	var n model.Narrative
	err := s.pool.QueryRow(ctx, `
		SELECT narrative, model, prompt_version, input_tokens, output_tokens, generated_at
		FROM game_narratives WHERE game_id=$1`, gameID).Scan(
		&n.Narrative, &n.Model, &n.PromptVersion, &n.InputTokens, &n.OutputTokens, &n.GeneratedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n.GameID = gameID
	return &n, nil
}

func (s *Store) DeleteNarrative(ctx context.Context, gameID string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM game_narratives WHERE game_id=$1`, gameID)
	return err
}

// DeleteDerivedData clears the derived analysis rows for a game (used to make
// analyze jobs idempotent before re-inserting).
func (s *Store) DeleteDerivedData(ctx context.Context, gameID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, q := range []string{
		`DELETE FROM move_evals WHERE game_id=$1`,
		`DELETE FROM critical_moments WHERE game_id=$1`,
	} {
		if _, err := tx.Exec(ctx, q, gameID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
