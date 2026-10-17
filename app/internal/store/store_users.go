package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"postmortem/internal/model"
)

const userCols = `id, email, password_hash, lichess_username, chess_com_username,
	time_classes, last_lichess_sync, last_chesscom_sync, created_at`

func scanUser(row pgx.Row) (*model.User, error) {
	var u model.User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.LichessUsername, &u.ChessComUsername,
		&u.TimeClasses, &u.LastLichessSync, &u.LastChessComSync, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) CreateUser(ctx context.Context, email, passwordHash string) (*model.User, error) {
	row := s.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash) VALUES ($1, $2)
		RETURNING `+userCols, email, passwordHash)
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
		UPDATE users SET lichess_username=$2, chess_com_username=$3, time_classes=$4 WHERE id=$1`,
		id, lichess, chesscom, timeClasses)
	return err
}

func (s *Store) SetPassword(ctx context.Context, id, passwordHash string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET password_hash=$2 WHERE id=$1`, id, passwordHash)
	return err
}

func (s *Store) DeleteUser(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, id)
	return err
}

func (s *Store) TouchSync(ctx context.Context, userID, source string) error {
	col := "last_lichess_sync"
	if source == "chess_com" {
		col = "last_chesscom_sync"
	}
	_, err := s.pool.Exec(ctx, `UPDATE users SET `+col+`=now() WHERE id=$1`, userID)
	return err
}

// UsersDueForSync returns users that have a connected account not synced in
// the last 24 hours. Used by the nightly scheduler.
func (s *Store) UsersDueForSync(ctx context.Context) ([]model.User, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+userCols+` FROM users
		WHERE (lichess_username IS NOT NULL AND (last_lichess_sync IS NULL OR last_lichess_sync < now() - interval '24 hours'))
		   OR (chess_com_username IS NOT NULL AND (last_chesscom_sync IS NULL OR last_chesscom_sync < now() - interval '24 hours'))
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
