package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"postmortem/internal/model"
)

const jobCols = `id, type, payload, status, attempts, max_attempts, error, run_after, created_at, started_at, finished_at`

func scanJob(row pgx.Row) (*model.Job, error) {
	var j model.Job
	err := row.Scan(&j.ID, &j.Type, &j.Payload, &j.Status, &j.Attempts, &j.MaxAttempts, &j.Error,
		&j.RunAfter, &j.CreatedAt, &j.StartedAt, &j.FinishedAt)
	if err != nil {
		return nil, err
	}
	return &j, nil
}

func (s *Store) EnqueueJob(ctx context.Context, jobType string, payload any, runAfter time.Time) error {
	_, err := s.EnqueueJobID(ctx, jobType, payload, runAfter)
	return err
}

// EnqueueJobID returns the inserted job id (load tests track it directly).
func (s *Store) EnqueueJobID(ctx context.Context, jobType string, payload any, runAfter time.Time) (int64, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.pool.QueryRow(ctx,
		`INSERT INTO jobs (type, payload, run_after) VALUES ($1,$2,$3) RETURNING id`,
		jobType, body, runAfter).Scan(&id)
	return id, err
}

// ClaimJob atomically claims the next pending job. Returns nil, nil when the
// queue is empty. SKIP LOCKED makes multiple workers safe.
func (s *Store) ClaimJob(ctx context.Context) (*model.Job, error) {
	row := s.pool.QueryRow(ctx, `
		UPDATE jobs SET status='running', started_at=now(), attempts=attempts+1
		WHERE id = (
			SELECT id FROM jobs
			WHERE status='pending' AND run_after <= now()
			ORDER BY run_after ASC, id ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING `+jobCols)
	j, err := scanJob(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return j, err
}

func (s *Store) CompleteJob(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE jobs SET status='done', finished_at=now(), error=NULL WHERE id=$1`, id)
	return err
}

// FailJob records a failure; retries with backoff (1m, 5m, then 15m) until
// max_attempts is exhausted, then marks failed permanently.
func (s *Store) FailJob(ctx context.Context, id int64, errMsg string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE jobs SET
			status = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'pending' END,
			error = $2,
			started_at = CASE WHEN attempts >= max_attempts THEN started_at ELSE NULL END,
			finished_at = CASE WHEN attempts >= max_attempts THEN now() ELSE NULL END,
			run_after = CASE WHEN attempts >= max_attempts THEN run_after
				ELSE now() + make_interval(mins => CASE
					WHEN attempts <= 1 THEN 1
					WHEN attempts = 2 THEN 5
					ELSE 15 END)
			END
		WHERE id=$1`, id, errMsg)
	return err
}

// RequeueStale returns running jobs whose worker died back to pending.
func (s *Store) RequeueStale(ctx context.Context, staleAfter time.Duration) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE jobs SET status='pending', started_at=NULL
		WHERE status='running' AND started_at < now() - make_interval(secs => $1)`,
		staleAfter.Seconds())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *Store) JobStats(ctx context.Context) (map[string]int, error) {
	rows, err := s.pool.Query(ctx, `SELECT status, COUNT(*)::int FROM jobs GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}
