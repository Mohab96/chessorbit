package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ChessComClient talks to the public chess.com published-data API. A
// User-Agent header is required by chess.com or requests may be refused.
type ChessComClient struct {
	BaseURL   string
	UserAgent string
	HTTP      *http.Client
}

func NewChessComClient(userAgent string) *ChessComClient {
	return &ChessComClient{
		BaseURL:   "https://api.chess.com",
		UserAgent: userAgent,
		HTTP:      &http.Client{Timeout: 90 * time.Second},
	}
}

type chessComGame struct {
	URL       string `json:"url"`
	PGN       string `json:"pgn"`
	TimeClass string `json:"time_class"`
	Rules     string `json:"rules"`
	UUID      string `json:"uuid"`
	EndTime   int64  `json:"end_time"`
	White     struct {
		Username string `json:"username"`
		Rating   int    `json:"rating"`
	} `json:"white"`
	Black struct {
		Username string `json:"username"`
		Rating   int    `json:"rating"`
	} `json:"black"`
}

func (c *ChessComClient) get(ctx context.Context, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("chess.com resource not found: %s", url)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("chess.com returned %d: %s", resp.StatusCode, string(body))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// FetchAvatar returns the public player avatar URL from the Chess.com profile API.
func (c *ChessComClient) FetchAvatar(ctx context.Context, username string) (string, error) {
	var profile struct {
		Avatar string `json:"avatar"`
	}
	endpoint := c.BaseURL + "/pub/player/" + url.PathEscape(username)
	if err := c.get(ctx, endpoint, &profile); err != nil {
		return "", err
	}
	return strings.TrimSpace(profile.Avatar), nil
}

var archiveRe = regexp.MustCompile(`/(\d{4})/(\d{2})$`)

// FetchGames walks monthly archives newest-first and returns up to 50 games
// (standard chess only), newest first.
func (c *ChessComClient) FetchGames(ctx context.Context, username string, sinceMs int64) ([]RawGame, error) {
	return c.fetchGames(ctx, username, sinceMs, 0, 50)
}

// FetchAllGames reads every public monthly archive, newest first.
func (c *ChessComClient) FetchAllGames(ctx context.Context, username string, sinceMs int64) ([]RawGame, error) {
	return c.fetchGames(ctx, username, sinceMs, 0, 0)
}

func (c *ChessComClient) FetchGamesOlder(ctx context.Context, username string, beforeMs int64, limit int) ([]RawGame, error) {
	if limit < 1 || limit > 200 {
		limit = 200
	}
	return c.fetchGames(ctx, username, 0, beforeMs, limit)
}

func (c *ChessComClient) fetchGames(ctx context.Context, username string, sinceMs, beforeMs int64, maxGames int) ([]RawGame, error) {
	var arch struct {
		Archives []string `json:"archives"`
	}
	if err := c.get(ctx, c.BaseURL+"/pub/player/"+url.PathEscape(username)+"/games/archives", &arch); err != nil {
		return nil, fmt.Errorf("chess.com archives: %w", err)
	}
	var since time.Time
	if sinceMs > 0 {
		since = time.UnixMilli(sinceMs)
	}
	var before time.Time
	if beforeMs > 0 {
		before = time.UnixMilli(beforeMs)
	}
	var out []RawGame
	for i := len(arch.Archives) - 1; i >= 0 && (maxGames <= 0 || len(out) < maxGames); i-- {
		archiveURL := arch.Archives[i]
		if !since.IsZero() {
			if m := archiveRe.FindStringSubmatch(archiveURL); len(m) == 3 {
				y, _ := strconv.Atoi(m[1])
				mo, _ := strconv.Atoi(m[2])
				monthEnd := time.Date(y, time.Month(mo)+1, 1, 0, 0, 0, 0, time.UTC).Add(-time.Second)
				if monthEnd.Before(since) {
					continue // whole month is older than the since bound
				}
			}
		}
		var month struct {
			Games []chessComGame `json:"games"`
		}
		if err := c.get(ctx, archiveURL, &month); err != nil {
			return out, fmt.Errorf("chess.com month %s: %w", archiveURL, err)
		}
		for _, g := range month.Games {
			if g.Rules != "" && g.Rules != "chess" {
				continue
			}
			if g.PGN == "" {
				continue
			}
			end := time.Unix(g.EndTime, 0)
			if !since.IsZero() && end.Before(since) {
				continue
			}
			if !before.IsZero() && !end.Before(before) {
				continue
			}
			out = append(out, RawGame{
				PGN:        g.PGN,
				Source:     "chess_com",
				ExternalID: g.UUID,
				TimeClass:  g.TimeClass,
				EndTime:    end,
			})
		}
		time.Sleep(time.Second) // be polite to the API
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].EndTime.After(out[j].EndTime)
	})
	if maxGames > 0 && len(out) > maxGames {
		out = out[:maxGames]
	}
	return out, nil
}
