package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"postmortem/internal/model"
)

var ErrExpansionRequestPending = errors.New("a request for this platform is already pending")

func (s *Store) CreateGameExpansionRequest(ctx context.Context, userID, source string) (*model.GameExpansionRequest, error) {
	var request model.GameExpansionRequest
	err := s.pool.QueryRow(ctx, `
		INSERT INTO game_expansion_requests (user_id, source)
		VALUES ($1,$2)
		ON CONFLICT (user_id, source) WHERE status='pending' DO NOTHING
		RETURNING id, user_id, source, game_limit, status, created_at`, userID, source).
		Scan(&request.ID, &request.UserID, &request.Source, &request.GameLimit, &request.Status, &request.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrExpansionRequestPending
	}
	return &request, err
}

func (s *Store) ListGameExpansionRequests(ctx context.Context, status string) ([]model.GameExpansionRequest, error) {
	return s.listGameExpansionRequests(ctx, "", status, true)
}

func (s *Store) ListUserGameExpansionRequests(ctx context.Context, userID string) ([]model.GameExpansionRequest, error) {
	return s.listGameExpansionRequests(ctx, userID, "", false)
}

func (s *Store) listGameExpansionRequests(ctx context.Context, userID, status string, includeEmail bool) ([]model.GameExpansionRequest, error) {
	query := `
		SELECT r.id, r.user_id, COALESCE(u.email,''), r.source, r.game_limit, r.status, r.created_at
		FROM game_expansion_requests r JOIN users u ON u.id=r.user_id
		WHERE ($1='' OR r.status=$1)
		ORDER BY CASE WHEN r.status='pending' THEN 0 ELSE 1 END, r.created_at DESC LIMIT 500`
	args := []any{status}
	if !includeEmail {
		query = `
			SELECT r.id, r.user_id, '', r.source, r.game_limit, r.status, r.created_at
			FROM game_expansion_requests r
			WHERE r.user_id=$1
			ORDER BY r.created_at DESC LIMIT 100`
		args = []any{userID}
	}
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.GameExpansionRequest, 0)
	for rows.Next() {
		var item model.GameExpansionRequest
		if err := rows.Scan(&item.ID, &item.UserID, &item.Email, &item.Source, &item.GameLimit, &item.Status, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ReviewGameExpansionRequest(ctx context.Context, id, adminID, decision string) (*model.GameExpansionRequest, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var request model.GameExpansionRequest
	err = tx.QueryRow(ctx, `
		SELECT r.id, r.user_id, u.email, r.source, r.game_limit, r.status, r.created_at
		FROM game_expansion_requests r JOIN users u ON u.id=r.user_id
		WHERE r.id=$1 FOR UPDATE OF r`, id).
		Scan(&request.ID, &request.UserID, &request.Email, &request.Source, &request.GameLimit, &request.Status, &request.CreatedAt)
	if err != nil {
		return nil, err
	}
	if request.Status != "pending" {
		return nil, errors.New("request has already been reviewed")
	}
	if decision != "approved" && decision != "rejected" {
		return nil, errors.New("invalid decision")
	}
	if decision == "approved" {
		jobType := "ingest_lichess"
		if request.Source == "chess_com" {
			jobType = "ingest_chesscom"
		}
		payload, err := json.Marshal(map[string]any{
			"user_id": request.UserID, "older": true, "limit": request.GameLimit,
		})
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO jobs (type, payload, run_after, owner_user_id) VALUES ($1,$2,$3,$4)`, jobType, payload, time.Now(), request.UserID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE game_expansion_requests SET status=$2, reviewed_by=$3, reviewed_at=now() WHERE id=$1`, id, decision, adminID); err != nil {
		return nil, err
	}
	request.Status = decision
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &request, nil
}
