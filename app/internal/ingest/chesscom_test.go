package ingest

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type chessComRoundTripFunc func(*http.Request) (*http.Response, error)

func (f chessComRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestFetchGamesCapsSingleArchiveAt50(t *testing.T) {
	games := make([]map[string]any, 75)
	for i := range games {
		games[i] = map[string]any{
			"uuid":       "game-id",
			"pgn":        "[Event \"Test\"]\n\n1. e4 e5 1-0",
			"end_time":   1_730_000_000 - i,
			"time_class": "rapid",
			"rules":      "chess",
		}
	}
	archiveBody, err := json.Marshal(map[string]any{"archives": []string{"https://api.chess.com/pub/player/test/games/2024/10"}})
	if err != nil {
		t.Fatal(err)
	}
	gamesBody, err := json.Marshal(map[string]any{"games": games})
	if err != nil {
		t.Fatal(err)
	}
	client := NewChessComClient("test")
	client.HTTP = &http.Client{Transport: chessComRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := string(archiveBody)
		if strings.Contains(req.URL.Path, "/2024/10") {
			body = string(gamesBody)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	})}

	got, err := client.FetchGames(context.Background(), "test", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 50 {
		t.Fatalf("FetchGames returned %d games; want 50", len(got))
	}
	if got[0].EndTime.Unix() != 1_730_000_000 || got[49].EndTime.Unix() != 1_729_999_951 {
		t.Fatalf("FetchGames did not return the latest 50 games: first=%d last=%d", got[0].EndTime.Unix(), got[49].EndTime.Unix())
	}
}
