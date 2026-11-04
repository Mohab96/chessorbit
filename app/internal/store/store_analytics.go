package store

import (
	"context"
	"encoding/json"
	"time"

	"postmortem/internal/model"
)

func (s *Store) RecordEvent(ctx context.Context, userID *string, name, path string, props any) error {
	if props == nil {
		props = map[string]any{}
	}
	body, err := json.Marshal(props)
	if err != nil {
		return err
	}
	var uid any
	if userID != nil && *userID != "" {
		uid = *userID
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO analytics_events (user_id, name, path, props)
		VALUES ($1,$2,$3,$4)`, uid, name, nilIfEmpty(path), body)
	return err
}

// AnalyticsSeries returns one row per day, including days with no activity.
func (s *Store) AnalyticsSeries(ctx context.Context, days int) ([]model.AnalyticsPoint, error) {
	if days < 1 || days > 90 {
		days = 30
	}
	rows, err := s.pool.Query(ctx, `
		WITH d AS (
			SELECT generate_series((current_date - ($1 - 1))::date, current_date, '1 day')::date AS day
		)
		SELECT to_char(d.day, 'YYYY-MM-DD'),
			(SELECT COUNT(*) FROM users u WHERE u.created_at::date=d.day AND NOT u.is_system)::int,
			(SELECT COUNT(DISTINCT e.user_id) FROM analytics_events e
				WHERE e.created_at::date=d.day AND e.user_id IS NOT NULL)::int,
			(SELECT COUNT(*) FROM games g WHERE g.created_at::date=d.day)::int,
			(SELECT COUNT(*) FROM jobs j WHERE j.type='analyze_game' AND j.status='done'
				AND j.finished_at::date=d.day)::int,
			(SELECT COUNT(*) FROM puzzle_attempts p WHERE p.attempted_at::date=d.day)::int,
			(SELECT COUNT(*) FROM analytics_events e
				WHERE e.name='documentary_open' AND e.created_at::date=d.day)::int,
			(SELECT COUNT(*) FROM analytics_events e
				WHERE e.name='page_view' AND e.created_at::date=d.day)::int
		FROM d ORDER BY d.day`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AnalyticsPoint, 0, days)
	for rows.Next() {
		var p model.AnalyticsPoint
		if err := rows.Scan(&p.Date, &p.Signups, &p.ActiveUsers, &p.Games, &p.Analyses,
			&p.Train, &p.DocViews, &p.PageViews); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type EventCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func (s *Store) TopEvents(ctx context.Context, since time.Time, limit int) ([]EventCount, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT name, COUNT(*)::int FROM analytics_events
		WHERE created_at >= $1 GROUP BY name ORDER BY COUNT(*) DESC LIMIT $2`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]EventCount, 0, limit)
	for rows.Next() {
		var e EventCount
		if err := rows.Scan(&e.Name, &e.Count); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) TopPages(ctx context.Context, since time.Time, limit int) ([]EventCount, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT COALESCE(NULLIF(path, ''), '(unknown)'), COUNT(*)::int FROM analytics_events
		WHERE name='page_view' AND created_at >= $1
		GROUP BY 1 ORDER BY COUNT(*) DESC LIMIT $2`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]EventCount, 0, limit)
	for rows.Next() {
		var e EventCount
		if err := rows.Scan(&e.Name, &e.Count); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Funnel is the account-to-value path shown on the analytics page.
type Funnel struct {
	Users         int `json:"users"`
	Verified      int `json:"verified"`
	WithGames     int `json:"with_games"`
	WithAnalyses  int `json:"with_analyses"`
	WithNarrative int `json:"with_narrative"`
	Trained       int `json:"trained"`
}

func (s *Store) AnalyticsFunnel(ctx context.Context) (*Funnel, error) {
	var f Funnel
	err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM users WHERE NOT is_system)::int,
			(SELECT COUNT(*) FROM users WHERE NOT is_system AND email_verified_at IS NOT NULL)::int,
			(SELECT COUNT(DISTINCT user_id) FROM games)::int,
			(SELECT COUNT(DISTINCT user_id) FROM games WHERE analysis_status='done')::int,
			(SELECT COUNT(DISTINCT g.user_id) FROM game_narratives n JOIN games g ON g.id=n.game_id)::int,
			(SELECT COUNT(DISTINCT user_id) FROM puzzle_attempts)::int`).
		Scan(&f.Users, &f.Verified, &f.WithGames, &f.WithAnalyses, &f.WithNarrative, &f.Trained)
	return &f, err
}

// ---- feedback ----

func (s *Store) CreateFeedback(ctx context.Context, userID *string, email, message, page string) (string, error) {
	return s.CreateFeedbackWithContext(ctx, userID, email, message, page, "feedback", map[string]any{})
}

func (s *Store) CreateFeedbackWithContext(ctx context.Context, userID *string, email, message, page, kind string, context any) (string, error) {
	body, err := json.Marshal(context)
	if err != nil {
		return "", err
	}
	var id string
	err = s.pool.QueryRow(ctx, `
		INSERT INTO feedback (user_id, email, message, page, kind, context)
		VALUES ($1,$2,$3,$4,$5,$6::jsonb) RETURNING id`,
		userID, nilIfEmpty(email), message, nilIfEmpty(page), kind, string(body)).Scan(&id)
	return id, err
}

func (s *Store) ListFeedback(ctx context.Context, status string, limit int) ([]model.Feedback, error) {
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, user_id::text, email, kind, context, message, page, status, created_at, updated_at
		FROM feedback WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Feedback, 0, limit)
	for rows.Next() {
		var f model.Feedback
		var context []byte
		if err := rows.Scan(&f.ID, &f.UserID, &f.Email, &f.Kind, &context, &f.Message, &f.Page, &f.Status,
			&f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		f.Context = context
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) SetFeedbackStatus(ctx context.Context, id, status string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE feedback SET status=$2, updated_at=now() WHERE id=$1`, id, status)
	return err
}

func (s *Store) OpenFeedbackCount(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM feedback WHERE status='open'`).Scan(&n)
	return n, err
}

// ---- email log ----

func (s *Store) RecentEmails(ctx context.Context, limit int) ([]model.EmailLogEntry, error) {
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, to_email, kind, provider, provider_id, status, error, created_at
		FROM email_log ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.EmailLogEntry, 0, limit)
	for rows.Next() {
		var e model.EmailLogEntry
		if err := rows.Scan(&e.ID, &e.UserID, &e.ToEmail, &e.Kind, &e.Provider,
			&e.ProviderID, &e.Status, &e.Error, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CountEmailsSince(ctx context.Context, since time.Time, status string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM email_log
		WHERE created_at >= $1 AND ($2 = '' OR status = $2)`, since, status).Scan(&n)
	return n, err
}
