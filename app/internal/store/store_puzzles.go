package store

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"chessorbit/internal/analysis"
	"chessorbit/internal/model"
)

// ImportPuzzlesCSV streams a Lichess puzzle CSV file into the puzzles table.
// limit <= 0 imports everything. The CSV has no reliable header, so rows whose
// rating field does not parse are skipped.
func (s *Store) ImportPuzzlesCSV(ctx context.Context, path string, limit int) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	r.ReuseRecord = true

	const batchSize = 5000
	cols := []string{"id", "fen", "moves", "rating", "rating_deviation", "popularity", "nb_plays", "themes"}
	total := 0
	batch := make([][]any, 0, batchSize)

	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		_, err := s.pool.CopyFrom(ctx, pgx.Identifier{"puzzles"}, cols, pgx.CopyFromRows(batch))
		batch = batch[:0]
		return err
	}

	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return total, fmt.Errorf("csv read: %w", err)
		}
		if len(rec) < 8 {
			continue
		}
		rating, err := strconv.Atoi(strings.TrimSpace(rec[3]))
		if err != nil {
			continue // header or malformed row
		}
		id := strings.TrimSpace(rec[0])
		fen := strings.TrimSpace(rec[1])
		moves := strings.TrimSpace(rec[2])
		if id == "" || fen == "" || moves == "" {
			continue
		}
		themes := strings.Fields(rec[7])
		batch = append(batch, []any{
			id, fen, moves, rating,
			atoiOrNil(rec[4]), atoiOrNil(rec[5]), atoiOrNil(rec[6]),
			themes,
		})
		total++
		if len(batch) >= batchSize {
			if err := flush(); err != nil {
				return total, err
			}
		}
		if limit > 0 && total >= limit {
			break
		}
	}
	if err := flush(); err != nil {
		return total, err
	}
	return total, nil
}

func atoiOrNil(s string) *int {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return nil
	}
	return &n
}

func (s *Store) CountPuzzles(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM puzzles`).Scan(&n)
	return n, err
}

// SelectPuzzles picks random puzzles matching a theme and rating window.
func (s *Store) SelectPuzzles(ctx context.Context, theme string, minRating, maxRating, limit int) ([]model.Puzzle, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, fen, moves, rating, themes
		FROM puzzles
		WHERE themes @> ARRAY[$1]::text[] AND rating BETWEEN $2 AND $3
		ORDER BY random()
		LIMIT $4`, theme, minRating, maxRating, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPuzzles(rows)
}

func (s *Store) GetPuzzle(ctx context.Context, id string) (*model.Puzzle, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, fen, moves, rating, themes FROM puzzles WHERE id=$1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list, err := scanPuzzles(rows)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

func scanPuzzles(rows pgx.Rows) ([]model.Puzzle, error) {
	var out []model.Puzzle
	for rows.Next() {
		var p model.Puzzle
		if err := rows.Scan(&p.ID, &p.FEN, &p.Moves, &p.Rating, &p.Themes); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) InsertAttempt(ctx context.Context, userID, puzzleID, concept string, solved bool) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO puzzle_attempts (user_id, puzzle_id, concept, solved)
		VALUES ($1,$2,$3,$4)`, userID, puzzleID, concept, solved)
	return err
}

// PuzzleProgress returns per-concept attempts and solve rates overall and for
// the last 7 days.
func (s *Store) PuzzleProgress(ctx context.Context, userID string) ([]model.ProgressRow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT concept,
		       COUNT(*)::int,
		       COUNT(*) FILTER (WHERE solved)::int,
		       COUNT(*) FILTER (WHERE attempted_at > now() - interval '7 days')::int,
		       COUNT(*) FILTER (WHERE attempted_at > now() - interval '7 days' AND solved)::int
		FROM puzzle_attempts
		WHERE user_id = $1
		GROUP BY concept
		ORDER BY COUNT(*) DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ProgressRow
	for rows.Next() {
		var p model.ProgressRow
		if err := rows.Scan(&p.Concept, &p.Attempts, &p.Solved, &p.RecentAttempts, &p.RecentSolved); err != nil {
			return nil, err
		}
		// solve_rate prefers the last 7 days; trend compares against the
		// older attempts, mirroring the mock/UI copy ("68% · improving ↑").
		p.Label = analysis.TagLabel(p.Concept)
		olderAttempts := p.Attempts - p.RecentAttempts
		olderSolved := p.Solved - p.RecentSolved
		if p.RecentAttempts > 0 {
			p.SolveRate = solveRatePct(p.RecentSolved, p.RecentAttempts)
		} else {
			p.SolveRate = solveRatePct(p.Solved, p.Attempts)
		}
		if olderAttempts > 0 {
			prev := solveRatePct(olderSolved, olderAttempts)
			p.Trend = p.SolveRate - prev
			p.PreviousRate = &prev
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// solveRatePct returns the rounded solve rate in percent (0 for no attempts).
func solveRatePct(solved, attempts int) int {
	if attempts == 0 {
		return 0
	}
	return int(math.Round(100 * float64(solved) / float64(attempts)))
}

// UserSkillRating approximates the user's puzzle rating band from their most
// recent game rating, defaulting to 1500.
func (s *Store) UserSkillRating(ctx context.Context, userID string) (int, error) {
	var rating *int
	err := s.pool.QueryRow(ctx, `
		SELECT user_rating FROM games
		WHERE user_id=$1 AND user_rating IS NOT NULL
		ORDER BY COALESCE(played_at, created_at) DESC
		LIMIT 1`, userID).Scan(&rating)
	if err != nil && err != pgx.ErrNoRows {
		return 1500, err
	}
	if rating == nil {
		return 1500, nil
	}
	return *rating, nil
}

// SelectPuzzlesAny picks random puzzles in a rating window, ignoring themes
// (fallback when a concept has no tagged puzzles imported).
func (s *Store) SelectPuzzlesAny(ctx context.Context, minRating, maxRating, limit int) ([]model.Puzzle, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, fen, moves, rating, themes
		FROM puzzles
		WHERE rating BETWEEN $1 AND $2
		ORDER BY random()
		LIMIT $3`, minRating, maxRating, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPuzzles(rows)
}
