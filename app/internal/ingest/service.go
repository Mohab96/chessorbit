package ingest

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"chessorbit/internal/model"
	"chessorbit/internal/store"
)

// Service orchestrates fetch → parse → insert → enqueue for one user.
type Service struct {
	Store    *store.Store
	Lichess  *LichessClient
	ChessCom *ChessComClient
}

type Result struct {
	Fetched        int `json:"fetched"`
	Inserted       int `json:"inserted"`
	Skipped        int `json:"skipped"`
	analysisQueued int
}

// IngestLichess imports new games (or older games when older=true).
func (s *Service) IngestLichess(ctx context.Context, userID string, older bool) (*Result, error) {
	return s.ingestLichess(ctx, userID, older, 50)
}

func (s *Service) IngestLichessOlder(ctx context.Context, userID string, limit int) (*Result, error) {
	return s.ingestLichess(ctx, userID, true, limit)
}

func (s *Service) ingestLichess(ctx context.Context, userID string, older bool, limit int) (*Result, error) {
	u, err := s.Store.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil || u.LichessUsername == nil || *u.LichessUsername == "" {
		return nil, errors.New("no lichess username configured")
	}
	username := *u.LichessUsername
	s.syncProfileImage(ctx, u, "lichess", username)

	var sinceMs, untilMs int64
	if older {
		if t, err := s.Store.OldestGameTime(ctx, userID, "lichess"); err == nil && t != nil {
			untilMs = t.UnixMilli() - 1
		}
	} else if u.LastLichessSync != nil {
		sinceMs = u.LastLichessSync.Add(-10 * time.Minute).UnixMilli()
	}

	var raw []RawGame
	initialSync := !older && u.LastLichessSync == nil
	if initialSync {
		raw, err = s.Lichess.FetchAllGames(ctx, username, 0)
	} else {
		raw, err = s.Lichess.FetchGamesLimit(ctx, username, sinceMs, untilMs, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("fetch lichess: %w", err)
	}
	analysisLimit := 0
	if initialSync {
		analysisLimit = 50
	} else {
		raw = limitRawGames(raw, limit)
	}
	res, err := s.ingestRaw(ctx, userID, raw, s.usernames(u), u.TimeClasses, analysisLimit)
	if err != nil {
		return res, err
	}
	_ = s.Store.TouchSync(ctx, userID, "lichess")
	return res, nil
}

// IngestChessCom imports new games.
func (s *Service) IngestChessCom(ctx context.Context, userID string) (*Result, error) {
	u, err := s.Store.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil || u.ChessComUsername == nil || *u.ChessComUsername == "" {
		return nil, errors.New("no chess.com username configured")
	}
	username := *u.ChessComUsername
	s.syncProfileImage(ctx, u, "chess_com", username)

	var sinceMs int64
	if u.LastChessComSync != nil {
		sinceMs = u.LastChessComSync.Add(-10 * time.Minute).UnixMilli()
	}

	initialSync := u.LastChessComSync == nil
	var raw []RawGame
	if initialSync {
		raw, err = s.ChessCom.FetchAllGames(ctx, username, 0)
	} else {
		raw, err = s.ChessCom.FetchGames(ctx, username, sinceMs)
	}
	if err != nil {
		return nil, fmt.Errorf("fetch chess.com: %w", err)
	}
	analysisLimit := 0
	if initialSync {
		analysisLimit = 50
	} else {
		raw = limitRawGames(raw, 50)
	}
	res, err := s.ingestRaw(ctx, userID, raw, s.usernames(u), u.TimeClasses, analysisLimit)
	if err != nil {
		return res, err
	}
	_ = s.Store.TouchSync(ctx, userID, "chess_com")
	return res, nil
}

func (s *Service) syncProfileImage(ctx context.Context, u *model.User, source, username string) {
	if u.ProfileImageURL != nil && *u.ProfileImageURL != "" {
		return
	}
	var imageURL string
	var err error
	switch source {
	case "lichess":
		imageURL, err = s.Lichess.FetchAvatar(ctx, username)
	case "chess_com":
		imageURL, err = s.ChessCom.FetchAvatar(ctx, username)
	}
	if err != nil {
		log.Printf("profile image: fetch %s avatar for %s: %v", source, username, err)
		return
	}
	if imageURL == "" {
		return
	}
	if err := s.Store.SetProfileImageIfAbsent(ctx, u.ID, source, strings.TrimSpace(imageURL)); err != nil {
		log.Printf("profile image: save %s avatar for user %s: %v", source, u.ID, err)
	}
}

func (s *Service) IngestChessComOlder(ctx context.Context, userID string, limit int) (*Result, error) {
	u, err := s.Store.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil || u.ChessComUsername == nil || *u.ChessComUsername == "" {
		return nil, errors.New("no chess.com username configured")
	}
	var beforeMs int64
	if t, err := s.Store.OldestGameTime(ctx, userID, "chess_com"); err == nil && t != nil {
		beforeMs = t.UnixMilli()
	}
	raw, err := s.ChessCom.FetchGamesOlder(ctx, *u.ChessComUsername, beforeMs, limit)
	if err != nil {
		return nil, fmt.Errorf("fetch older chess.com games: %w", err)
	}
	raw = limitRawGames(raw, limit)
	res, err := s.ingestRaw(ctx, userID, raw, s.usernames(u), u.TimeClasses, 0)
	if err != nil {
		return res, err
	}
	return res, nil
}

func limitRawGames(raw []RawGame, limit int) []RawGame {
	if limit > 0 && len(raw) > limit {
		return raw[:limit]
	}
	return raw
}

// usernames returns the user's known account names (for header matching).
func (s *Service) usernames(u *model.User) []string {
	var out []string
	if u.LichessUsername != nil && *u.LichessUsername != "" {
		out = append(out, *u.LichessUsername)
	}
	if u.ChessComUsername != nil && *u.ChessComUsername != "" {
		out = append(out, *u.ChessComUsername)
	}
	return out
}

// ingestRaw normalizes, dedupes and inserts games; new games get an analyze job.
// Games whose time class is not in allowedTimeClasses are stored as skipped.
func (s *Service) ingestRaw(ctx context.Context, userID string, raw []RawGame, usernames, allowedTimeClasses []string, analysisLimit int) (*Result, error) {
	res := &Result{Fetched: len(raw)}
	allowed := map[string]bool{}
	for _, tc := range allowedTimeClasses {
		allowed[tc] = true
	}
	for _, rg := range raw {
		g, err := ParseGame(rg, usernames)
		if err != nil {
			if errors.Is(err, ErrUnsupportedVariant) {
				res.Skipped++
				continue
			}
			// A single unparseable game must not fail the whole import.
			res.Skipped++
			continue
		}
		g.UserID = userID
		id, inserted, err := s.Store.InsertGameIfNew(ctx, g)
		if err != nil {
			return res, err
		}
		if !inserted {
			continue
		}
		res.Inserted++

		if g.TimeClass != nil && len(allowed) > 0 && !allowed[*g.TimeClass] {
			msg := "time class excluded by user settings"
			if err := s.Store.SetGameStatus(ctx, id, "skipped", &msg); err != nil {
				return res, err
			}
			continue
		}
		if analysisLimit > 0 && res.analysisQueued >= analysisLimit {
			msg := "available for individual analysis"
			if err := s.Store.SetGameStatus(ctx, id, "skipped", &msg); err != nil {
				return res, err
			}
			continue
		}
		if err := s.Store.EnqueueJob(ctx, "analyze_game", map[string]string{"game_id": id}, time.Now()); err != nil {
			return res, err
		}
		res.analysisQueued++
	}
	return res, nil
}
