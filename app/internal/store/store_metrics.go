package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"postmortem/internal/model"
)

// SystemCounts is the cheap aggregate used by the one-minute collector.
type SystemCounts struct {
	UsersTotal        int   `json:"users_total"`
	ActiveUsers24h    int   `json:"active_users_24h"`
	Signups24h        int   `json:"signups_24h"`
	Games24h          int   `json:"games_24h"`
	GamesTotal        int   `json:"games_total"`
	PuzzlesTotal      int   `json:"puzzles_total"`
	AnalysesDone24h   int   `json:"analyses_done_24h"`
	TrainAttempts24h  int   `json:"train_attempts_24h"`
	DocViews24h       int   `json:"doc_views_24h"`
	QueuePending      int   `json:"queue_pending"`
	QueueRunning      int   `json:"queue_running"`
	QueueFailed       int   `json:"queue_failed"`
	OldestPendingSecs int   `json:"oldest_pending_seconds"`
	LLMTokens24h      int64 `json:"llm_tokens_24h"`
	DBBytes           int64 `json:"db_bytes"`
}

func (s *Store) SystemCounts(ctx context.Context) (*SystemCounts, error) {
	var c SystemCounts
	err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM users WHERE NOT is_system),
			(SELECT COUNT(*) FROM users WHERE NOT is_system AND last_seen_at > now() - interval '24 hours'),
			(SELECT COUNT(*) FROM users WHERE NOT is_system AND created_at > now() - interval '24 hours'),
			(SELECT COUNT(*) FROM games WHERE created_at > now() - interval '24 hours'),
			(SELECT COUNT(*) FROM games),
			(SELECT COUNT(*) FROM puzzles),
			(SELECT COUNT(*) FROM jobs WHERE type='analyze_game' AND status='done'
				AND finished_at > now() - interval '24 hours'),
			(SELECT COUNT(*) FROM puzzle_attempts WHERE attempted_at > now() - interval '24 hours'),
			(SELECT COUNT(*) FROM analytics_events WHERE name='documentary_open'
				AND created_at > now() - interval '24 hours'),
			(SELECT COUNT(*) FROM jobs WHERE status='pending'),
			(SELECT COUNT(*) FROM jobs WHERE status='running'),
			(SELECT COUNT(*) FROM jobs WHERE status='failed'),
			(SELECT COALESCE(EXTRACT(EPOCH FROM now() - MIN(created_at)), 0)::int
				FROM jobs WHERE status='pending'),
			(SELECT COALESCE(SUM(input_tokens + output_tokens), 0)::bigint FROM game_narratives
				WHERE generated_at > now() - interval '24 hours'),
			pg_database_size(current_database())::bigint`).
		Scan(&c.UsersTotal, &c.ActiveUsers24h, &c.Signups24h, &c.Games24h, &c.GamesTotal,
			&c.PuzzlesTotal, &c.AnalysesDone24h, &c.TrainAttempts24h, &c.DocViews24h,
			&c.QueuePending, &c.QueueRunning, &c.QueueFailed, &c.OldestPendingSecs,
			&c.LLMTokens24h, &c.DBBytes)
	return &c, err
}

func (s *Store) RecordMetricSample(ctx context.Context, m model.MetricSample) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO metric_samples (
			sampled_at, active_users_24h, signups_24h, games_24h, analyses_done_24h,
			train_attempts_24h, doc_views_24h, queue_pending, queue_running, queue_failed,
			oldest_pending_seconds, users_total, games_total, puzzles_total, db_bytes,
			heap_bytes, disk_free_bytes, goroutines, http_requests, http_5xx, http_avg_ms,
			llm_tokens_24h)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)`,
		m.SampledAt, m.ActiveUsers24h, m.Signups24h, m.Games24h, m.AnalysesDone24h,
		m.TrainAttempts24h, m.DocViews24h, m.QueuePending, m.QueueRunning, m.QueueFailed,
		m.OldestPendingSeconds, m.UsersTotal, m.GamesTotal, m.PuzzlesTotal, m.DBBytes,
		m.HeapBytes, m.DiskFreeBytes, m.Goroutines, m.HTTPRequests, m.HTTP5xx, m.HTTPAvgMS,
		m.LLMTokens24h)
	return err
}

func scanMetric(row interface{ Scan(...any) error }) (*model.MetricSample, error) {
	var m model.MetricSample
	err := row.Scan(&m.SampledAt, &m.ActiveUsers24h, &m.Signups24h, &m.Games24h,
		&m.AnalysesDone24h, &m.TrainAttempts24h, &m.DocViews24h, &m.QueuePending,
		&m.QueueRunning, &m.QueueFailed, &m.OldestPendingSeconds, &m.UsersTotal,
		&m.GamesTotal, &m.PuzzlesTotal, &m.DBBytes, &m.HeapBytes, &m.DiskFreeBytes,
		&m.Goroutines, &m.HTTPRequests, &m.HTTP5xx, &m.HTTPAvgMS, &m.LLMTokens24h)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

const metricCols = `sampled_at, active_users_24h, signups_24h, games_24h, analyses_done_24h,
	train_attempts_24h, doc_views_24h, queue_pending, queue_running, queue_failed,
	oldest_pending_seconds, users_total, games_total, puzzles_total, db_bytes,
	heap_bytes, disk_free_bytes, goroutines, http_requests, http_5xx, http_avg_ms,
	llm_tokens_24h`

func (s *Store) MetricSeries(ctx context.Context, since time.Time, limit int) ([]model.MetricSample, error) {
	if limit < 1 || limit > 5000 {
		limit = 2000
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+metricCols+` FROM (
			SELECT `+metricCols+` FROM metric_samples
			WHERE sampled_at >= $1 ORDER BY sampled_at DESC LIMIT $2
		) recent ORDER BY sampled_at ASC`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.MetricSample, 0, 128)
	for rows.Next() {
		m, err := scanMetric(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (s *Store) LatestMetric(ctx context.Context) (*model.MetricSample, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+metricCols+` FROM metric_samples ORDER BY sampled_at DESC LIMIT 1`)
	m, err := scanMetric(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (s *Store) FlushHTTPMetrics(ctx context.Context, samples []model.HTTPMetricSample) error {
	for _, m := range samples {
		if _, err := s.pool.Exec(ctx, `
			INSERT INTO http_metric_samples (bucket, route, method, status_class, count, sum_latency_ms, max_latency_ms)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (bucket, route, method, status_class) DO UPDATE SET
				count = http_metric_samples.count + EXCLUDED.count,
				sum_latency_ms = http_metric_samples.sum_latency_ms + EXCLUDED.sum_latency_ms,
				max_latency_ms = GREATEST(http_metric_samples.max_latency_ms, EXCLUDED.max_latency_ms)`,
			m.Bucket, m.Route, m.Method, m.StatusClass, m.Count, m.SumLatencyMS, m.MaxLatencyMS); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) HTTPMetrics(ctx context.Context, since time.Time, limit int) ([]model.HTTPMetricSample, error) {
	if limit < 1 || limit > 20000 {
		limit = 5000
	}
	rows, err := s.pool.Query(ctx, `
		SELECT bucket, route, method, status_class, count, sum_latency_ms, max_latency_ms
		FROM http_metric_samples WHERE bucket >= $1
		ORDER BY bucket DESC LIMIT $2`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.HTTPMetricSample, 0, 128)
	for rows.Next() {
		var m model.HTTPMetricSample
		if err := rows.Scan(&m.Bucket, &m.Route, &m.Method, &m.StatusClass, &m.Count,
			&m.SumLatencyMS, &m.MaxLatencyMS); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) DeleteOldMetrics(ctx context.Context, before time.Time) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM metric_samples WHERE sampled_at < $1`, before); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM http_metric_samples WHERE bucket < $1`, before)
	return err
}

// RecordHeartbeat upserts worker liveness. Done/failed are cumulative counts.
func (s *Store) RecordHeartbeat(ctx context.Context, worker string, done, failed int64) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO worker_heartbeats (worker, last_seen_at, jobs_done, jobs_failed)
		VALUES ($1, now(), $2, $3)
		ON CONFLICT (worker) DO UPDATE SET
			last_seen_at=now(), jobs_done=EXCLUDED.jobs_done, jobs_failed=EXCLUDED.jobs_failed`,
		worker, done, failed)
	return err
}

func (s *Store) WorkerHeartbeat(ctx context.Context, worker string) (*model.WorkerHeartbeat, error) {
	var h model.WorkerHeartbeat
	err := s.pool.QueryRow(ctx, `
		SELECT worker, last_seen_at, jobs_done, jobs_failed
		FROM worker_heartbeats WHERE worker=$1`, worker).
		Scan(&h.Worker, &h.LastSeenAt, &h.JobsDone, &h.JobsFailed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &h, nil
}

func (s *Store) FailedJobsSince(ctx context.Context, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM jobs WHERE status='failed' AND finished_at >= $1`, since).Scan(&n)
	return n, err
}

func (s *Store) JobCounts(ctx context.Context) (done, failed int64, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE status='done')::bigint,
		       COUNT(*) FILTER (WHERE status='failed')::bigint
		FROM jobs`).Scan(&done, &failed)
	return
}

// HTTPErrorTotals sums stored request samples for a window.
func (s *Store) HTTPErrorTotals(ctx context.Context, since time.Time) (requests, errors int64, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(count),0)::bigint,
		       COALESCE(SUM(count) FILTER (WHERE status_class LIKE '5%'),0)::bigint
		FROM http_metric_samples WHERE bucket >= $1`, since).Scan(&requests, &errors)
	return
}
