package store

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"postmortem/internal/model"
)

const jobCols = `id, type, payload, status, attempts, max_attempts, error, run_after, created_at, started_at, finished_at`

var retryInPattern = regexp.MustCompile(`(?i)retry in ([0-9hms.]+)`)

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
	var fields struct {
		UserID string `json:"user_id"`
		GameID string `json:"game_id"`
	}
	if err := json.Unmarshal(body, &fields); err != nil {
		return 0, err
	}
	ownerID := fields.UserID
	if ownerID == "" && fields.GameID != "" {
		if err := s.pool.QueryRow(ctx, `SELECT user_id FROM games WHERE id=$1`, fields.GameID).Scan(&ownerID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return 0, err
		}
	}
	var id int64
	err = s.pool.QueryRow(ctx,
		`INSERT INTO jobs (type, payload, run_after, owner_user_id) VALUES ($1,$2,$3,NULLIF($4,'')::uuid) RETURNING id`,
		jobType, body, runAfter, ownerID).Scan(&id)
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
	retrySeconds := retryDelaySeconds(errMsg)
	_, err := s.pool.Exec(ctx, `
		UPDATE jobs SET
			status = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'pending' END,
			error = $2,
			started_at = CASE WHEN attempts >= max_attempts THEN started_at ELSE NULL END,
			finished_at = CASE WHEN attempts >= max_attempts THEN now() ELSE NULL END,
			run_after = CASE WHEN attempts >= max_attempts THEN run_after
				WHEN $3 > 0 THEN now() + make_interval(secs => $3)
				ELSE now() + make_interval(mins => CASE
					WHEN attempts <= 1 THEN 1
					WHEN attempts = 2 THEN 5
					ELSE 15 END)
			END
		WHERE id=$1`, id, errMsg, retrySeconds)
	return err
}

func retryDelaySeconds(message string) float64 {
	match := retryInPattern.FindStringSubmatch(message)
	if len(match) == 0 {
		return 0
	}
	delay, err := time.ParseDuration(strings.TrimRight(match[1], "."))
	if err != nil || delay <= 0 {
		return 0
	}
	return delay.Seconds()
}

func (s *Store) RecordJobEvent(ctx context.Context, jobID int64, jobType, event, message string, attempts int) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO job_events (job_id, job_type, event, message, attempts)
		VALUES ($1,$2,$3,$4,$5)`, jobID, jobType, event, message, attempts)
	return err
}

func (s *Store) RecentJobEvents(ctx context.Context, limit int) ([]model.AdminJobEvent, error) {
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, job_id, job_type, event, message, attempts, created_at
		FROM job_events ORDER BY created_at DESC, id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]model.AdminJobEvent, 0, limit)
	for rows.Next() {
		var event model.AdminJobEvent
		if err := rows.Scan(&event.ID, &event.JobID, &event.JobType, &event.Event,
			&event.Message, &event.Attempts, &event.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *Store) LatestQuotaBlockedJob(ctx context.Context) (*model.AdminJob, error) {
	var job model.AdminJob
	err := s.pool.QueryRow(ctx, `
		SELECT id, type, status, attempts, max_attempts, error, run_after, created_at, started_at, false
		FROM jobs
		WHERE type='narrative_game' AND status IN ('pending','failed') AND
			(error ILIKE '%429%' OR error ILIKE '%quota%')
		ORDER BY COALESCE(started_at, run_after, created_at) DESC LIMIT 1`).
		Scan(&job.ID, &job.Type, &job.Status, &job.Attempts, &job.MaxAttempts,
			&job.Error, &job.RunAfter, &job.CreatedAt, &job.StartedAt, &job.Stalled)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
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

func (s *Store) AdminListJobs(ctx context.Context, limit int) ([]model.AdminJob, error) {
	if limit < 1 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, type, payload, status, attempts, max_attempts, error, run_after, created_at,
			started_at,
		COALESCE((status = 'pending' AND created_at < now() - interval '10 minutes') OR
			(status = 'running' AND started_at < now() - interval '10 minutes'), false)
		FROM jobs
		WHERE status IN ('pending', 'running', 'failed')
		ORDER BY CASE status WHEN 'failed' THEN 0 WHEN 'running' THEN 1 ELSE 2 END,
			created_at ASC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.AdminJob, 0, limit)
	for rows.Next() {
		var job model.AdminJob
		if err := rows.Scan(&job.ID, &job.Type, &job.Payload, &job.Status, &job.Attempts, &job.MaxAttempts,
			&job.Error, &job.RunAfter, &job.CreatedAt, &job.StartedAt, &job.Stalled); err != nil {
			return nil, err
		}
		items = append(items, job)
	}
	return items, rows.Err()
}

func (s *Store) AdminRestartJob(ctx context.Context, id int64) error {
	return s.pool.QueryRow(ctx, `
		UPDATE jobs SET status='pending', attempts=0, error=NULL, run_after=now(),
			started_at=NULL, finished_at=NULL
		WHERE id=$1 AND (
			status='failed' OR
			(status='pending' AND created_at < now() - interval '10 minutes') OR
			(status='running' AND started_at < now() - interval '10 minutes')
		)
		RETURNING id`, id).Scan(&id)
}
