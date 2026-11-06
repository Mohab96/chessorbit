package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"chessorbit/internal/model"
)

const userCols = `id, email, password_hash, lichess_username, chess_com_username,
	CASE WHEN has_custom_profile_image THEN '/api/user/me/profile-image' ELSE profile_image_url END,
	profile_image_source, has_custom_profile_image,
	time_classes, last_lichess_sync, last_chesscom_sync, created_at,
	email_verified_at, banned_at, ban_reason, is_admin, is_demo, is_system,
	session_version, signup_ip, signup_user_agent, last_login_ip, last_seen_at`

func scanUser(row pgx.Row) (*model.User, error) {
	var u model.User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.LichessUsername, &u.ChessComUsername,
		&u.ProfileImageURL, &u.ProfileImageSource, &u.HasCustomProfileImage,
		&u.TimeClasses, &u.LastLichessSync, &u.LastChessComSync, &u.CreatedAt,
		&u.EmailVerifiedAt, &u.BannedAt, &u.BanReason, &u.IsAdmin, &u.IsDemo, &u.IsSystem,
		&u.SessionVersion, &u.SignupIP, &u.SignupUserAgent, &u.LastLoginIP, &u.LastSeenAt)
	if err != nil {
		return nil, err
	}
	u.EmailVerified = u.EmailVerifiedAt != nil
	u.Banned = u.BannedAt != nil
	return &u, nil
}

// SetProfileImageIfAbsent preserves the avatar from the first synced provider
// that supplies one. The conditional update makes simultaneous initial syncs safe.
func (s *Store) SetProfileImageIfAbsent(ctx context.Context, userID, source, imageURL string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET profile_image_url=$3, profile_image_source=$2
		WHERE id=$1 AND profile_image_url IS NULL
		  AND (($2='lichess' AND lichess_username IS NOT NULL)
		       OR ($2='chess_com' AND chess_com_username IS NOT NULL))`, userID, source, imageURL)
	return err
}

func (s *Store) SetCustomProfileImage(ctx context.Context, userID string, data []byte, mime string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET custom_profile_image=$2, custom_profile_image_mime=$3,
			has_custom_profile_image=true WHERE id=$1`, userID, data, mime)
	return err
}

func (s *Store) GetCustomProfileImage(ctx context.Context, userID string) ([]byte, string, error) {
	var data []byte
	var mime string
	err := s.pool.QueryRow(ctx, `SELECT custom_profile_image, custom_profile_image_mime
		FROM users WHERE id=$1 AND has_custom_profile_image=true`, userID).Scan(&data, &mime)
	return data, mime, err
}

func (s *Store) DeleteCustomProfileImage(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET custom_profile_image=NULL,
		custom_profile_image_mime=NULL, has_custom_profile_image=false WHERE id=$1`, userID)
	return err
}

func nilIfEmpty(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func (s *Store) CreateUser(ctx context.Context, email, passwordHash string) (*model.User, error) {
	return s.CreateUserWithMeta(ctx, email, passwordHash, "", "")
}

// CreateUserWithMeta inserts a user and records the signup IP/user-agent used
// by the abuse detector. Empty values are stored as NULL.
func (s *Store) CreateUserWithMeta(ctx context.Context, email, passwordHash, ip, userAgent string) (*model.User, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, signup_ip, signup_user_agent)
		VALUES ($1, $2, $3, $4)
		RETURNING `+userCols, email, passwordHash, nilIfEmpty(ip), nilIfEmpty(userAgent))
	return scanUser(row)
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*model.User, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE lower(email)=lower($1)`, email)
	u, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return u, err
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*model.User, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id=$1`, id)
	u, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return u, err
}

func (s *Store) UpdateUserProfile(ctx context.Context, id string, lichess, chesscom *string, timeClasses []string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET
			last_lichess_sync = CASE WHEN lichess_username IS DISTINCT FROM $2 THEN NULL ELSE last_lichess_sync END,
			last_chesscom_sync = CASE WHEN chess_com_username IS DISTINCT FROM $3 THEN NULL ELSE last_chesscom_sync END,
			lichess_username=$2, chess_com_username=$3, time_classes=$4
		WHERE id=$1`,
		id, lichess, chesscom, timeClasses)
	return err
}

// DisconnectPlatform removes only that provider's imported games and clears
// its sync cursor together with the saved username.
func (s *Store) DisconnectPlatform(ctx context.Context, userID, source string) error {
	column, jobType := "", ""
	switch source {
	case "lichess":
		column, jobType = "lichess_username", "ingest_lichess"
	case "chess_com":
		column, jobType = "chess_com_username", "ingest_chesscom"
	default:
		return fmt.Errorf("unsupported platform %q", source)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin platform disconnect: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM jobs WHERE type=$2 AND payload->>'user_id'=$1`, userID, jobType); err != nil {
		return fmt.Errorf("cancel platform sync jobs: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM games WHERE user_id=$1 AND source=$2`, userID, source); err != nil {
		return fmt.Errorf("delete platform games: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET `+column+`=NULL, `+map[string]string{"lichess_username": "last_lichess_sync", "chess_com_username": "last_chesscom_sync"}[column]+`=NULL WHERE id=$1`, userID); err != nil {
		return fmt.Errorf("clear platform connection: %w", err)
	}
	return tx.Commit(ctx)
}

func (s *Store) SetPassword(ctx context.Context, id, passwordHash string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET password_hash=$2 WHERE id=$1`, id, passwordHash)
	return err
}

// SetPasswordAndBumpSession updates the password and revokes every outstanding
// session by incrementing the session version checked by the auth middleware.
func (s *Store) SetPasswordAndBumpSession(ctx context.Context, id, passwordHash string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET password_hash=$2, session_version=session_version+1 WHERE id=$1`,
		id, passwordHash)
	return err
}

func (s *Store) DeleteUser(ctx context.Context, id string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin account deletion: %w", err)
	}
	defer tx.Rollback(ctx)

	var email string
	if err := tx.QueryRow(ctx, `SELECT email FROM users WHERE id=$1 FOR UPDATE`, id).Scan(&email); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return tx.Commit(ctx)
		}
		return fmt.Errorf("load account for deletion: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM jobs
		WHERE owner_user_id=$1
		   OR id IN (
			SELECT ltg.job_id FROM load_test_games ltg
			JOIN load_tests lt ON lt.id=ltg.test_id
			WHERE lt.created_by=$1 AND ltg.job_id IS NOT NULL
		   )`, id); err != nil {
		return fmt.Errorf("delete account jobs: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM games
		WHERE id IN (
			SELECT ltg.game_id FROM load_test_games ltg
			JOIN load_tests lt ON lt.id=ltg.test_id
			WHERE lt.created_by=$1
		)`, id); err != nil {
		return fmt.Errorf("delete load-test games: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM load_tests WHERE created_by=$1`, id); err != nil {
		return fmt.Errorf("delete account load tests: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM auth_events WHERE user_id=$1`, id); err != nil {
		return fmt.Errorf("delete account auth events: %w", err)
	}
	for _, item := range []struct{ label, query string }{
		{"email log", `DELETE FROM email_log WHERE user_id=$1 OR lower(to_email)=lower($2)`},
		{"analytics events", `DELETE FROM analytics_events WHERE user_id=$1 OR lower(props->>'email')=lower($2)`},
		{"feedback", `DELETE FROM feedback WHERE user_id=$1 OR lower(email)=lower($2)`},
		{"admin audit", `DELETE FROM admin_audit WHERE admin_id=$1 OR target_user_id=$1 OR metadata->>'user_id'=$1::text OR lower(metadata->>'email')=lower($2) OR lower(metadata->>'actor')=lower($2)`},
		{"admin alerts", `DELETE FROM admin_alerts WHERE details->>'user_id'=$1::text OR lower(details->>'email')=lower($2) OR message ILIKE '%' || $2 || '%'`},
		{"abuse flags", `DELETE FROM abuse_flags WHERE user_id=$1 OR details->>'user_id'=$1::text OR lower(details->>'email')=lower($2)`},
	} {
		if _, err := tx.Exec(ctx, item.query, id, email); err != nil {
			return fmt.Errorf("delete account %s: %w", item.label, err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id=$1`, id); err != nil {
		return fmt.Errorf("delete account row: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit account deletion: %w", err)
	}
	return nil
}

func (s *Store) TouchSync(ctx context.Context, userID, source string) error {
	col := "last_lichess_sync"
	if source == "chess_com" {
		col = "last_chesscom_sync"
	}
	_, err := s.pool.Exec(ctx, `UPDATE users SET `+col+`=now() WHERE id=$1`, userID)
	return err
}

// TouchLastSeen updates presence at most once every five minutes so every
// request does not turn into a write.
func (s *Store) TouchLastSeen(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET last_seen_at=now()
		WHERE id=$1 AND (last_seen_at IS NULL OR last_seen_at < now() - interval '5 minutes')`,
		userID)
	return err
}

func (s *Store) SetLastLoginIP(ctx context.Context, userID, ip string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET last_login_ip=$2 WHERE id=$1`, userID, nilIfEmpty(ip))
	return err
}

func (s *Store) MarkEmailVerified(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET email_verified_at=COALESCE(email_verified_at, now()) WHERE id=$1`, userID)
	return err
}

// SetBanned bans or unbans a user. Banning revokes existing sessions.
func (s *Store) SetBanned(ctx context.Context, userID string, banned bool, reason string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET
			banned_at = CASE WHEN $2 THEN COALESCE(banned_at, now()) ELSE NULL END,
			ban_reason = CASE WHEN $2 THEN $3 ELSE NULL END,
			session_version = CASE WHEN $2 THEN session_version + 1 ELSE session_version END
		WHERE id=$1`, userID, banned, nilIfEmpty(reason))
	return err
}

func (s *Store) SetAdmin(ctx context.Context, userID string, admin bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET is_admin=$2 WHERE id=$1`, userID, admin)
	return err
}

func (s *Store) SetDemo(ctx context.Context, userID string, demo bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET is_demo=$2 WHERE id=$1`, userID, demo)
	return err
}

// PromoteAdminsByEmail makes every matching account an administrator. Used at
// startup so ADMIN_EMAILS bootstraps the first admin without a shell.
func (s *Store) PromoteAdminsByEmail(ctx context.Context, emails []string) (int64, error) {
	if len(emails) == 0 {
		return 0, nil
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE users SET is_admin=true
		WHERE lower(email) = ANY(SELECT lower(unnest($1::text[])))
		  AND is_admin=false`, emails)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// RecordAuthEvent writes the security/abuse trail. userID may be nil for a
// failed login with an unknown email.
func (s *Store) RecordAuthEvent(ctx context.Context, userID *string, kind, ip, userAgent string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO auth_events (user_id, kind, ip, user_agent)
		VALUES ($1, $2, $3, $4)`, userID, kind, nilIfEmpty(ip), nilIfEmpty(userAgent))
	return err
}

// CountRecentSignupsByIP counts accounts created from an IP inside a window.
func (s *Store) CountRecentSignupsByIP(ctx context.Context, ip string, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM users
		WHERE signup_ip=$1 AND created_at >= $2 AND NOT is_system`, ip, since).Scan(&n)
	return n, err
}

// RecentAccountsByIP returns the addresses of accounts created from an IP,
// for the admin abuse details (never exposed publicly).
func (s *Store) RecentAccountsByIP(ctx context.Context, ip string, since time.Time) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT email FROM users
		WHERE signup_ip=$1 AND created_at >= $2 AND NOT is_system
		ORDER BY created_at DESC LIMIT 20`, ip, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var email string
		if err := rows.Scan(&email); err != nil {
			return nil, err
		}
		out = append(out, email)
	}
	return out, rows.Err()
}

// ---- email tokens ----

// CreateEmailToken stores the hash of a new single-use token and expires any
// older unused token of the same kind.
func (s *Store) CreateEmailToken(ctx context.Context, userID, kind, tokenHash string, expires time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		UPDATE email_tokens SET used_at=now()
		WHERE user_id=$1 AND kind=$2 AND used_at IS NULL`, userID, kind); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO email_tokens (user_id, kind, token_hash, expires_at)
		VALUES ($1,$2,$3,$4)`, userID, kind, tokenHash, expires); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ConsumeEmailToken atomically marks a valid token used and returns it.
// Returns nil when the token is unknown, expired, or already used.
func (s *Store) ConsumeEmailToken(ctx context.Context, kind, tokenHash string) (*model.EmailToken, error) {
	var t model.EmailToken
	err := s.pool.QueryRow(ctx, `
		UPDATE email_tokens SET used_at=now()
		WHERE token_hash=$1 AND kind=$2 AND used_at IS NULL AND expires_at > now()
		RETURNING id, user_id, kind, token_hash, expires_at, used_at, created_at`,
		tokenHash, kind).
		Scan(&t.ID, &t.UserID, &t.Kind, &t.TokenHash, &t.ExpiresAt, &t.UsedAt, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// LastEmailTokenAge returns how long ago the newest token of a kind was
// created, used to throttle resend requests.
func (s *Store) LastEmailTokenAge(ctx context.Context, userID, kind string) (time.Duration, error) {
	var ageSeconds *float64
	err := s.pool.QueryRow(ctx, `
		SELECT EXTRACT(EPOCH FROM now() - MAX(created_at))::float8
		FROM email_tokens WHERE user_id=$1 AND kind=$2`, userID, kind).Scan(&ageSeconds)
	if err != nil {
		return 0, err
	}
	if ageSeconds == nil {
		return 24 * time.Hour, nil
	}
	return time.Duration(*ageSeconds * float64(time.Second)), nil
}

func (s *Store) LogEmail(ctx context.Context, userID *string, to, kind, provider, providerID, status, errMsg string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO email_log (user_id, to_email, kind, provider, provider_id, status, error)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		userID, to, kind, provider, nilIfEmpty(providerID), status, nilIfEmpty(errMsg))
	return err
}

// UsersDueForSync returns users that have a connected account not synced in
// the last 24 hours. Used by the nightly scheduler.
func (s *Store) UsersDueForSync(ctx context.Context) ([]model.User, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+userCols+` FROM users
		WHERE email_verified_at IS NOT NULL AND (
			(lichess_username IS NOT NULL AND (last_lichess_sync IS NULL OR last_lichess_sync < now() - interval '24 hours'))
			OR (chess_com_username IS NOT NULL AND (last_chesscom_sync IS NULL OR last_chesscom_sync < now() - interval '24 hours'))
		)
		LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []model.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, *u)
	}
	return users, rows.Err()
}
