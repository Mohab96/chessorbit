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

// LichessClient talks to the public Lichess games endpoint (no auth needed).
type LichessClient struct {
	BaseURL string
	HTTP    *http.Client
	Max     int
}

func NewLichessClient() *LichessClient {
	return &LichessClient{
		BaseURL: "https://lichess.org",
		HTTP:    &http.Client{Timeout: 90 * time.Second},
		Max:     50,
	}
}

// FetchAvatar returns a public profile picture URL when the Lichess user has one.
func (c *LichessClient) FetchAvatar(ctx context.Context, username string) (string, error) {
	var user struct {
		Profile *struct {
			Picture string `json:"picture"`
		} `json:"profile"`
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/user/"+url.PathEscape(username), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("lichess profile request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("lichess profile returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&user); err != nil {
		return "", fmt.Errorf("decode lichess profile: %w", err)
	}
	if user.Profile == nil {
		return "", nil
	}
	return strings.TrimSpace(user.Profile.Picture), nil
}

var lichessIDRe = regexp.MustCompile(`\[Site\s+"https?://lichess\.org/([A-Za-z0-9]{8,12})"\]`)
var lichessUTCDateRe = regexp.MustCompile(`\[UTCDate\s+"(\d{4}\.\d{2}\.\d{2})"\]`)
var lichessUTCTimeRe = regexp.MustCompile(`\[UTCTime\s+"(\d{2}:\d{2}:\d{2})"\]`)

// FetchGames returns the most recent games (rated and casual) for a user as raw PGNs.
// sinceMs/untilMs filter by game timestamp in milliseconds (0 = no bound).
func (c *LichessClient) FetchGames(ctx context.Context, username string, sinceMs, untilMs int64) ([]RawGame, error) {
	return c.FetchGamesLimit(ctx, username, sinceMs, untilMs, c.Max)
}

func (c *LichessClient) FetchGamesLimit(ctx context.Context, username string, sinceMs, untilMs int64, limit int) ([]RawGame, error) {
	u, err := url.Parse(c.BaseURL + "/api/games/user/" + url.PathEscape(username))
	if err != nil {
		return nil, err
	}
	q := u.Query()
	if limit < 1 || limit > 200 {
		limit = c.Max
	}
	q.Set("max", strconv.Itoa(limit))
	q.Set("clocks", "true")
	q.Set("opening", "true")
	q.Set("ongoing", "false")
	if sinceMs > 0 {
		q.Set("since", strconv.FormatInt(sinceMs, 10))
	}
	if untilMs > 0 {
		q.Set("until", strconv.FormatInt(untilMs, 10))
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/x-chess-pgn")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("lichess request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("lichess user %q not found", username)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("lichess returned %d: %s", resp.StatusCode, string(body))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return nil, err
	}
	var out []RawGame
	for _, pgn := range SplitPGN(string(raw)) {
		out = append(out, RawGame{
			PGN:        pgn,
			Source:     "lichess",
			ExternalID: ExtractLichessID(pgn),
			EndTime:    lichessPGNTime(pgn),
		})
	}
	return out, nil
}

// FetchAllGames pages through a full public archive. A zero since timestamp
// walks all history; a nonzero timestamp restricts the walk to newer games.
func (c *LichessClient) FetchAllGames(ctx context.Context, username string, sinceMs int64) ([]RawGame, error) {
	var all []RawGame
	var untilMs int64
	for page := 0; page < 10000; page++ {
		batch, err := c.FetchGamesLimit(ctx, username, sinceMs, untilMs, 200)
		if err != nil {
			return all, err
		}
		all = append(all, batch...)
		if len(batch) < 200 {
			break
		}
		oldest := time.Time{}
		for _, game := range batch {
			if !game.EndTime.IsZero() && (oldest.IsZero() || game.EndTime.Before(oldest)) {
				oldest = game.EndTime
			}
		}
		if oldest.IsZero() {
			return all, fmt.Errorf("lichess returned a full page without timestamps; cannot safely paginate")
		}
		nextUntil := oldest.UnixMilli() - 1
		if nextUntil <= 0 || nextUntil == untilMs {
			break
		}
		untilMs = nextUntil
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].EndTime.After(all[j].EndTime) })
	return all, nil
}

func lichessPGNTime(pgn string) time.Time {
	date := lichessUTCDateRe.FindStringSubmatch(pgn)
	if len(date) != 2 {
		return time.Time{}
	}
	clock := lichessUTCTimeRe.FindStringSubmatch(pgn)
	value := date[1]
	layout := "2006.01.02"
	if len(clock) == 2 {
		value += " " + clock[1]
		layout += " 15:04:05"
	}
	parsed, err := time.ParseInLocation(layout, strings.TrimSpace(value), time.UTC)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

// ExtractLichessID pulls the game id out of the PGN's Site header.
func ExtractLichessID(pgn string) string {
	if m := lichessIDRe.FindStringSubmatch(pgn); len(m) == 2 {
		return m[1]
	}
	return ""
}
