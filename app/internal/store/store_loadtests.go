package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"postmortem/internal/model"
)

func (s *Store) CreateSystemUser(ctx context.Context, email, passwordHash string) (*model.User, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, is_system, email_verified_at)
		VALUES ($1,$2,true,now())
		RETURNING `+userCols, email, passwordHash)
	return scanUser(row)
}

func (s *Store) CreateLoadTest(ctx context.Context, adminID string, requested, fixtures int) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO load_tests (created_by, requested_games, fixture_count)
		VALUES ($1,$2,$3) RETURNING id`, adminID, requested, fixtures).Scan(&id)
	return id, err
}

func (s *Store) AddLoadTestGame(ctx context.Context, testID, gameID string, jobID int64) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO load_test_games (test_id, game_id, job_id) VALUES ($1,$2,$3)`,
		testID, gameID, jobID)
	return err
}

const loadTestCols = `id, created_by, status, requested_games, fixture_count, started_at, finished_at, summary`

func scanLoadTest(row pgx.Row) (*model.LoadTest, error) {
	var t model.LoadTest
	if err := row.Scan(&t.ID, &t.CreatedBy, &t.Status, &t.RequestedGames, &t.FixtureCount,
		&t.StartedAt, &t.FinishedAt, &t.Summary); err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) ListLoadTests(ctx context.Context, limit int) ([]model.LoadTest, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+loadTestCols+` FROM load_tests ORDER BY started_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.LoadTest, 0, limit)
	for rows.Next() {
		t, err := scanLoadTest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (s *Store) GetLoadTest(ctx context.Context, id string) (*model.LoadTestDetail, error) {
	t, err := scanLoadTest(s.pool.QueryRow(ctx,
		`SELECT `+loadTestCols+` FROM load_tests WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT g.id, j.id, COALESCE(j.status,'missing'), COALESCE(j.created_at, g.created_at),
		       j.started_at, j.finished_at, j.error, g.opening_name,
		       CASE WHEN j.started_at IS NOT NULL
		            THEN (EXTRACT(EPOCH FROM (j.started_at - j.created_at)) * 1000)::bigint END,
		       CASE WHEN j.finished_at IS NOT NULL AND j.started_at IS NOT NULL
		            THEN (EXTRACT(EPOCH FROM (j.finished_at - j.started_at)) * 1000)::bigint END
		FROM load_test_games ltg
		JOIN games g ON g.id = ltg.game_id
		LEFT JOIN jobs j ON j.id = ltg.job_id
		WHERE ltg.test_id=$1
		ORDER BY g.created_at, g.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	detail := &model.LoadTestDetail{LoadTest: *t, Games: []model.LoadTestGame{}}
	for rows.Next() {
		var g model.LoadTestGame
		if err := rows.Scan(&g.GameID, &g.JobID, &g.JobStatus, &g.QueuedAt, &g.StartedAt,
			&g.FinishedAt, &g.Error, &g.OpeningName, &g.QueueMS, &g.RunMS); err != nil {
			return nil, err
		}
		detail.Games = append(detail.Games, g)
	}
	return detail, rows.Err()
}

func (s *Store) FinalizeLoadTest(ctx context.Context, id, status string, summary any) error {
	body, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE load_tests SET status=$2, finished_at=now(), summary=$3 WHERE id=$1`,
		id, status, body)
	return err
}

// DeleteLoadTest removes the synthetic games (cascading evals/moments) and the
// test itself. Jobs are kept as an audit trail and finish harmlessly.
func (s *Store) DeleteLoadTest(ctx context.Context, id string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		DELETE FROM games WHERE id IN (SELECT game_id FROM load_test_games WHERE test_id=$1)`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM load_tests WHERE id=$1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// LoadTestUserID finds or creates the hidden account that owns synthetic load
// test games. The account cannot log in (random password) and is excluded from
// user counts and analytics.
func (s *Store) LoadTestUserID(ctx context.Context, email, passwordHash string) (string, error) {
	u, err := s.GetUserByEmail(ctx, email)
	if err != nil {
		return "", err
	}
	if u != nil {
		return u.ID, nil
	}
	u, err = s.CreateSystemUser(ctx, email, passwordHash)
	if err != nil {
		return "", err
	}
	return u.ID, nil
}

// LoadTestGameIDs lists synthetic games for cleanup/verification.
func (s *Store) LoadTestGameIDs(ctx context.Context, testID string) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT game_id FROM load_test_games WHERE test_id=$1`, testID)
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
