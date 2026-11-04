package store

import (
	"context"
	"strings"
	"time"
)

// AdminUserRow is the account view used by the admin users table. It never
// includes the password hash.
type AdminUserRow struct {
	ID               string     `json:"id"`
	Email            string     `json:"email"`
	CreatedAt        time.Time  `json:"created_at"`
	EmailVerified    bool       `json:"email_verified"`
	Banned           bool       `json:"banned"`
	BanReason        *string    `json:"ban_reason,omitempty"`
	IsAdmin          bool       `json:"is_admin"`
	IsDemo           bool       `json:"is_demo"`
	SignupIP         *string    `json:"signup_ip,omitempty"`
	LastLoginIP      *string    `json:"last_login_ip,omitempty"`
	LastSeenAt       *time.Time `json:"last_seen_at,omitempty"`
	Games            int        `json:"games"`
	LastGameAt       *time.Time `json:"last_game_at,omitempty"`
	LichessUsername  *string    `json:"lichess_username,omitempty"`
	ChessComUsername *string    `json:"chess_com_username,omitempty"`
}

func (s *Store) AdminListUsers(ctx context.Context, query, status string, page, perPage int) ([]AdminUserRow, int, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 25
	}
	query = strings.TrimSpace(query)
	args := []any{}
	where := []string{"NOT u.is_system"}
	if query != "" {
		args = append(args, "%"+query+"%")
		n := len(args)
		where = append(where, "(u.email ILIKE $"+itoa(n)+" OR COALESCE(u.lichess_username,'') ILIKE $"+itoa(n)+" OR COALESCE(u.chess_com_username,'') ILIKE $"+itoa(n)+")")
	}
	switch status {
	case "banned":
		where = append(where, "u.banned_at IS NOT NULL")
	case "unverified":
		where = append(where, "u.email_verified_at IS NULL")
	case "admin":
		where = append(where, "u.is_admin")
	case "demo":
		where = append(where, "u.is_demo")
	case "active":
		where = append(where, "u.banned_at IS NULL")
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM users u WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, perPage, (page-1)*perPage)
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.email, u.created_at, u.email_verified_at IS NOT NULL,
		       u.banned_at IS NOT NULL, u.ban_reason, u.is_admin, u.is_demo,
		       u.signup_ip, u.last_login_ip, u.last_seen_at,
		       (SELECT COUNT(*) FROM games g WHERE g.user_id=u.id)::int,
		       (SELECT MAX(g.created_at) FROM games g WHERE g.user_id=u.id),
		       u.lichess_username, u.chess_com_username
		FROM users u
		WHERE `+whereSQL+`
		ORDER BY u.created_at DESC
		LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]AdminUserRow, 0, perPage)
	for rows.Next() {
		var r AdminUserRow
		if err := rows.Scan(&r.ID, &r.Email, &r.CreatedAt, &r.EmailVerified, &r.Banned,
			&r.BanReason, &r.IsAdmin, &r.IsDemo, &r.SignupIP, &r.LastLoginIP, &r.LastSeenAt,
			&r.Games, &r.LastGameAt, &r.LichessUsername, &r.ChessComUsername); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// QueueFullUserAnalysis refreshes every imported game, including games outside
// the normal latest-50 analysis window. Existing queued/running analyses are
// left alone; completed/failed games have their derived analysis rebuilt.
func (s *Store) QueueFullUserAnalysis(ctx context.Context, userID string) (queued, alreadyActive int, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT id::text FROM games WHERE user_id=$1 AND COALESCE(pgn,'') <> '' ORDER BY COALESCE(played_at,created_at),id`, userID)
	if err != nil {
		return 0, 0, err
	}
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, 0, err
	}
	rows.Close()
	for _, gameID := range ids {
		var active bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM jobs WHERE type='analyze_game' AND payload->>'game_id'=$1 AND status IN ('pending','running'))`, gameID).Scan(&active); err != nil {
			return 0, 0, err
		}
		if active {
			alreadyActive++
			continue
		}
		for _, q := range []string{
			`DELETE FROM move_evals WHERE game_id=$1`,
			`DELETE FROM critical_moments WHERE game_id=$1`,
			`DELETE FROM game_narratives WHERE game_id=$1`,
		} {
			if _, err := tx.Exec(ctx, q, gameID); err != nil {
				return 0, 0, err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE games SET analysis_status='pending',analysis_error=NULL,user_accuracy=NULL,acc_opening=NULL,acc_middlegame=NULL,acc_endgame=NULL WHERE id=$1`, gameID); err != nil {
			return 0, 0, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO jobs(type,payload,run_after,owner_user_id) VALUES ('analyze_game',jsonb_build_object('game_id',$1),now(),$2)`, gameID, userID); err != nil {
			return 0, 0, err
		}
		queued++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, err
	}
	return queued, alreadyActive, nil
}

func (s *Store) OpenAbuseCount(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM abuse_flags WHERE status='open'`).Scan(&n)
	return n, err
}

func (s *Store) OpenAlertCount(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM admin_alerts WHERE resolved_at IS NULL`).Scan(&n)
	return n, err
}

// itoa is a tiny local int formatter for positional SQL parameters.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
