package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"chessorbit/internal/model"
)

// settingsPatch uses pointers so a PATCH only touches keys that were sent.
type settingsPatch struct {
	SignupEnabled            *bool `json:"signup_enabled"`
	RequireEmailVerification *bool `json:"require_email_verification"`
	DemoEnabled              *bool `json:"demo_enabled"`
	AutoBanEnabled           *bool `json:"auto_ban_enabled"`
	AutoBanSameIPAccounts    *int  `json:"auto_ban_same_ip_accounts"`
	AutoBanWindowHours       *int  `json:"auto_ban_window_hours"`
	ImportDailyLimit         *int  `json:"import_daily_limit"`
	LLMEnabled               *bool `json:"llm_enabled"`
	MaintenanceMode          *bool `json:"maintenance_mode"`
}

// LoadSettings merges the stored overrides over the supplied defaults.
func (s *Store) LoadSettings(ctx context.Context, defaults model.AppSettings) (*model.AppSettings, error) {
	out := defaults
	var raw []byte
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(jsonb_object_agg(key, value), '{}'::jsonb)::text FROM app_settings`).
		Scan(&raw); err != nil {
		return nil, err
	}
	var p settingsPatch
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if p.SignupEnabled != nil {
		out.SignupEnabled = *p.SignupEnabled
	}
	if p.RequireEmailVerification != nil {
		out.RequireEmailVerification = *p.RequireEmailVerification
	}
	if p.DemoEnabled != nil {
		out.DemoEnabled = *p.DemoEnabled
	}
	if p.AutoBanEnabled != nil {
		out.AutoBanEnabled = *p.AutoBanEnabled
	}
	if p.AutoBanSameIPAccounts != nil {
		out.AutoBanSameIPAccounts = *p.AutoBanSameIPAccounts
	}
	if p.AutoBanWindowHours != nil {
		out.AutoBanWindowHours = *p.AutoBanWindowHours
	}
	if p.ImportDailyLimit != nil {
		out.ImportDailyLimit = *p.ImportDailyLimit
	}
	if p.LLMEnabled != nil {
		out.LLMEnabled = *p.LLMEnabled
	}
	if p.MaintenanceMode != nil {
		out.MaintenanceMode = *p.MaintenanceMode
	}
	return &out, nil
}

// SaveSettings upserts the supplied JSON keys and returns the merged result.
func (s *Store) SaveSettings(ctx context.Context, adminID string, patch map[string]any, defaults model.AppSettings) (*model.AppSettings, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	for key, value := range patch {
		body, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO app_settings (key, value, updated_at, updated_by)
			VALUES ($1,$2,now(),$3)
			ON CONFLICT (key) DO UPDATE
			SET value=EXCLUDED.value, updated_at=now(), updated_by=EXCLUDED.updated_by`,
			key, body, adminID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.LoadSettings(ctx, defaults)
}

func (s *Store) AddAudit(ctx context.Context, adminID, action string, targetUserID *string, metadata any) error {
	body, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	var target any
	if targetUserID != nil && *targetUserID != "" {
		target = *targetUserID
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO admin_audit (admin_id, action, target_user_id, metadata)
		VALUES ($1,$2,$3,$4)`, adminID, action, target, body)
	return err
}

func (s *Store) ListAudit(ctx context.Context, limit int) ([]model.AdminAuditEntry, error) {
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.admin_id, admin.email, a.action, a.target_user_id, target.email,
		       a.metadata, a.created_at
		FROM admin_audit a
		LEFT JOIN users admin ON admin.id = a.admin_id
		LEFT JOIN users target ON target.id = a.target_user_id
		ORDER BY a.created_at DESC, a.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AdminAuditEntry, 0, limit)
	for rows.Next() {
		var e model.AdminAuditEntry
		if err := rows.Scan(&e.ID, &e.AdminID, &e.AdminEmail, &e.Action, &e.TargetUserID,
			&e.TargetEmail, &e.Metadata, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) AddAbuseFlag(ctx context.Context, userID *string, kind, severity string, details any) error {
	body, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO abuse_flags (user_id, kind, severity, details)
		VALUES ($1,$2,$3,$4)`, userID, kind, severity, body)
	return err
}

func (s *Store) ListAbuseFlags(ctx context.Context, status string, limit int) ([]model.AbuseFlag, error) {
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT f.id, f.user_id, u.email, f.kind, f.severity, f.details, f.status,
		       f.created_at, f.resolved_at
		FROM abuse_flags f
		LEFT JOIN users u ON u.id = f.user_id
		WHERE ($1 = '' OR f.status = $1)
		ORDER BY f.created_at DESC LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AbuseFlag, 0, limit)
	for rows.Next() {
		var f model.AbuseFlag
		if err := rows.Scan(&f.ID, &f.UserID, &f.Email, &f.Kind, &f.Severity, &f.Details,
			&f.Status, &f.CreatedAt, &f.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) ResolveAbuseFlag(ctx context.Context, id, status, adminID string) error {
	if status != "resolved" && status != "dismissed" {
		return errors.New("invalid flag status")
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE abuse_flags SET status=$2, resolved_at=now(), resolved_by=$3 WHERE id=$1`,
		id, status, adminID)
	return err
}

func (s *Store) AddAdminAlert(ctx context.Context, kind, severity, message string, details any) (string, error) {
	body, err := json.Marshal(details)
	if err != nil {
		return "", err
	}
	var id string
	err = s.pool.QueryRow(ctx, `
		INSERT INTO admin_alerts (kind, severity, message, details)
		VALUES ($1,$2,$3,$4) RETURNING id`, kind, severity, message, body).Scan(&id)
	return id, err
}

// RecentAlertExists suppresses duplicate alerts for the same condition.
func (s *Store) RecentAlertExists(ctx context.Context, kind string, since time.Time) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM admin_alerts
		WHERE kind=$1 AND resolved_at IS NULL AND created_at >= $2)`, kind, since).Scan(&exists)
	return exists, err
}

func (s *Store) MarkAlertNotified(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE admin_alerts SET notified_at=now() WHERE id=$1`, id)
	return err
}

func (s *Store) ListAdminAlerts(ctx context.Context, includeResolved bool, limit int) ([]model.AdminAlert, error) {
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, kind, severity, message, details, notified_at, read_at, resolved_at, created_at
		FROM admin_alerts
		WHERE ($1 OR resolved_at IS NULL)
		ORDER BY created_at DESC LIMIT $2`, includeResolved, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AdminAlert, 0, limit)
	for rows.Next() {
		var a model.AdminAlert
		if err := rows.Scan(&a.ID, &a.Kind, &a.Severity, &a.Message, &a.Details,
			&a.NotifiedAt, &a.ReadAt, &a.ResolvedAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.IsRead = a.ReadAt != nil
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) MarkAlertRead(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE admin_alerts SET read_at=now() WHERE id=$1`, id)
	return err
}

func (s *Store) ResolveAlert(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE admin_alerts SET resolved_at=now() WHERE id=$1`, id)
	return err
}

// ResolveAlertsByKind closes every open alert for a condition that has cleared.
func (s *Store) ResolveAlertsByKind(ctx context.Context, kind string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE admin_alerts SET resolved_at=now()
		WHERE kind=$1 AND resolved_at IS NULL`, kind)
	return err
}

// LatestAlertAge is used by the alert loop to enforce a notification cooldown.
func (s *Store) LatestAlertAge(ctx context.Context, kind string) (time.Duration, error) {
	var seconds *float64
	err := s.pool.QueryRow(ctx, `
		SELECT EXTRACT(EPOCH FROM now() - MAX(created_at))::float8
		FROM admin_alerts WHERE kind=$1`, kind).Scan(&seconds)
	if err != nil || seconds == nil {
		return 24 * time.Hour, err
	}
	return time.Duration(*seconds * float64(time.Second)), nil
}

// GetUserByIDForAdmin exists so admin handlers can return a consistent 404.
func (s *Store) GetUserByIDForAdmin(ctx context.Context, id string) (*model.User, error) {
	u, err := s.GetUserByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return u, err
}
