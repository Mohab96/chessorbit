package ingest

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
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

var lichessIDRe = regexp.MustCompile(`\[Site\s+"https?://lichess\.org/([A-Za-z0-9]{8,12})"\]`)

// FetchGames returns the most recent games for a user as raw PGNs.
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
	q.Set("rated", "true")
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
		})
	}
	return out, nil
}

// ExtractLichessID pulls the game id out of the PGN's Site header.
func ExtractLichessID(pgn string) string {
	if m := lichessIDRe.FindStringSubmatch(pgn); len(m) == 2 {
		return m[1]
	}
	return ""
}
