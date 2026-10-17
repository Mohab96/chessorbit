package ingest

import (
	"errors"
	"testing"
	"time"
)

const lichessPGN = `[Event "Rated Blitz game"]
[Site "https://lichess.org/abcd1234"]
[Date "2026.10.01"]
[White "Opponent"]
[Black "MyUser"]
[Result "0-1"]
[UTCDate "2026.10.01"]
[UTCTime "12:00:00"]
[WhiteElo "1500"]
[BlackElo "1520"]
[TimeControl "300+3"]
[Opening "Sicilian Defense"]
[ECO "B20"]
[Variant "Standard"]

1. e4 c5 2. Nf3 d6 3. d4 cxd4 4. Nxd4 Nf6 0-1`

func TestParseGameIdentifiesPlayer(t *testing.T) {
	g, err := ParseGame(RawGame{PGN: lichessPGN, Source: "lichess"}, []string{"myuser"})
	if err != nil {
		t.Fatalf("ParseGame: %v", err)
	}
	if g.PlayerColor == nil || *g.PlayerColor != "black" {
		t.Fatalf("PlayerColor = %v, want black", g.PlayerColor)
	}
	if g.Result == nil || *g.Result != "win" {
		t.Errorf("Result = %v, want win (black won 0-1)", g.Result)
	}
	if g.OpponentUsername == nil || *g.OpponentUsername != "Opponent" {
		t.Errorf("OpponentUsername = %v, want Opponent", g.OpponentUsername)
	}
	if g.UserRating == nil || *g.UserRating != 1520 {
		t.Errorf("UserRating = %v, want 1520", g.UserRating)
	}
	if g.OpponentRating == nil || *g.OpponentRating != 1500 {
		t.Errorf("OpponentRating = %v, want 1500", g.OpponentRating)
	}
	if g.TimeClass == nil || *g.TimeClass != "blitz" {
		t.Errorf("TimeClass = %v, want blitz", g.TimeClass)
	}
	if g.OpeningName == nil || *g.OpeningName != "Sicilian Defense" {
		t.Errorf("OpeningName = %v, want Sicilian Defense", g.OpeningName)
	}
	if g.ECOCode == nil || *g.ECOCode != "B20" {
		t.Errorf("ECOCode = %v, want B20", g.ECOCode)
	}
	if g.NumMoves == nil || *g.NumMoves != 8 {
		t.Errorf("NumMoves = %v, want 8", g.NumMoves)
	}
	want := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	if g.PlayedAt == nil || !g.PlayedAt.Equal(want) {
		t.Errorf("PlayedAt = %v, want %v", g.PlayedAt, want)
	}
	if g.ExternalID == nil || len(*g.ExternalID) < 7 || (*g.ExternalID)[:7] != "manual:" {
		t.Errorf("ExternalID = %v, want manual: prefix hash", g.ExternalID)
	}
}

func TestParseGameManualFallbackToWhite(t *testing.T) {
	pgn := "[Event \"Casual\"]\n[White \"A\"]\n[Black \"B\"]\n[Result \"*\"]\n\n1. e4 e5 *"
	g, err := ParseGame(RawGame{PGN: pgn, Source: "manual"}, nil)
	if err != nil {
		t.Fatalf("ParseGame: %v", err)
	}
	if g.PlayerColor == nil || *g.PlayerColor != "white" {
		t.Errorf("PlayerColor = %v, want white fallback", g.PlayerColor)
	}
	if g.Result != nil {
		t.Errorf("Result = %v, want nil for unfinished game", g.Result)
	}
}

func TestParseGameRejectsVariants(t *testing.T) {
	pgn := "[Event \"x\"]\n[Variant \"Chess960\"]\n\n1. e4 e5 *"
	_, err := ParseGame(RawGame{PGN: pgn, Source: "manual"}, nil)
	if !errors.Is(err, ErrUnsupportedVariant) {
		t.Errorf("err = %v, want ErrUnsupportedVariant", err)
	}
}

func TestParseGameLossForWhite(t *testing.T) {
	pgn := "[Event \"x\"]\n[White \"Me\"]\n[Black \"Other\"]\n[Result \"0-1\"]\n\n1. e4 e5 0-1"
	g, err := ParseGame(RawGame{PGN: pgn, Source: "manual"}, []string{"me"})
	if err != nil {
		t.Fatalf("ParseGame: %v", err)
	}
	if g.PlayerColor == nil || *g.PlayerColor != "white" {
		t.Fatalf("PlayerColor = %v, want white", g.PlayerColor)
	}
	if g.Result == nil || *g.Result != "loss" {
		t.Errorf("Result = %v, want loss", g.Result)
	}
}

func TestClassifyTimeControl(t *testing.T) {
	cases := map[string]string{
		"60":     "bullet",
		"179":    "bullet",
		"300+3":  "blitz",
		"599":    "blitz",
		"600":    "rapid",
		"900+10": "rapid",
		"1800":   "daily",
		"":       "unknown",
		"-":      "daily",
		"abc":    "unknown",
	}
	for tc, want := range cases {
		if got := ClassifyTimeControl(tc); got != want {
			t.Errorf("ClassifyTimeControl(%q) = %q, want %q", tc, got, want)
		}
	}
}

func TestSplitPGN(t *testing.T) {
	stream := lichessPGN + "\n\n" + lichessPGN
	games := SplitPGN(stream)
	if len(games) != 2 {
		t.Fatalf("len(games) = %d, want 2", len(games))
	}
	for i, g := range games {
		if _, err := ParseGame(RawGame{PGN: g, Source: "manual"}, nil); err != nil {
			t.Errorf("game %d does not parse: %v", i, err)
		}
	}
}
