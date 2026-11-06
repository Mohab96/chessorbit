package ingest

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"chessorbit/internal/analysis"
)

// Fixtures in app/testdata/pgn (spec §12). The Lichess one is a full game in
// Lichess export format with a [%clk] comment after every ply; the chess.com,
// headerless and Chess960 files are hand-written in the formats each source
// produces.
func readPGNFixture(t *testing.T, name string) string {
	t.Helper()
	buf, err := os.ReadFile(filepath.Join("..", "..", "testdata", "pgn", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return string(buf)
}

func TestParseFixtureLichessWithClocks(t *testing.T) {
	pgn := readPGNFixture(t, "lichess_with_clocks.pgn")
	g, err := ParseGame(RawGame{PGN: pgn, Source: "lichess"}, []string{"demo"})
	if err != nil {
		t.Fatalf("ParseGame: %v", err)
	}
	if g.PlayerColor == nil || *g.PlayerColor != "white" {
		t.Errorf("PlayerColor = %v, want white", g.PlayerColor)
	}
	if g.Result == nil || *g.Result != "win" {
		t.Errorf("Result = %v, want win", g.Result)
	}
	if g.OpponentUsername == nil || *g.OpponentUsername != "DukeKarl" {
		t.Errorf("OpponentUsername = %v, want DukeKarl", g.OpponentUsername)
	}
	if g.UserRating == nil || *g.UserRating != 1240 {
		t.Errorf("UserRating = %v, want 1240", g.UserRating)
	}
	if g.TimeClass == nil || *g.TimeClass != "rapid" {
		t.Errorf("TimeClass = %v, want rapid (600+5)", g.TimeClass)
	}
	if g.NumMoves == nil || *g.NumMoves != 17 {
		t.Errorf("NumMoves = %v, want 17 full moves", g.NumMoves)
	}
	want := time.Date(2026, 1, 15, 20, 15, 33, 0, time.UTC)
	if g.PlayedAt == nil || !g.PlayedAt.Equal(want) {
		t.Errorf("PlayedAt = %v, want %v (UTCDate+UTCTime)", g.PlayedAt, want)
	}
	clocks := analysis.ParseClocks(pgn)
	if len(clocks) != 33 {
		t.Fatalf("ParseClocks = %d entries, want 33 (one per ply)", len(clocks))
	}
	for i, c := range clocks {
		if c == nil {
			t.Fatalf("clock %d is nil", i)
		}
	}
	if *clocks[0] != 594 { // 0:09:54
		t.Errorf("first clock = %d, want 594", *clocks[0])
	}
}

func TestParseFixtureChessCom(t *testing.T) {
	pgn := readPGNFixture(t, "chesscom_game.pgn")
	g, err := ParseGame(RawGame{PGN: pgn, Source: "chess_com"}, []string{"demo_user"})
	if err != nil {
		t.Fatalf("ParseGame: %v", err)
	}
	if g.PlayerColor == nil || *g.PlayerColor != "white" {
		t.Errorf("PlayerColor = %v, want white", g.PlayerColor)
	}
	if g.Result == nil || *g.Result != "win" {
		t.Errorf("Result = %v, want win", g.Result)
	}
	if g.OpponentUsername == nil || *g.OpponentUsername != "opponent99" {
		t.Errorf("OpponentUsername = %v, want opponent99", g.OpponentUsername)
	}
	if g.TimeClass == nil || *g.TimeClass != "rapid" {
		t.Errorf("TimeClass = %v, want rapid (600)", g.TimeClass)
	}
	if g.NumMoves == nil || *g.NumMoves != 3 {
		t.Errorf("NumMoves = %v, want 3 full moves", g.NumMoves)
	}
	// chess.com PGNs have no [Opening] header: the book must still name it.
	if g.OpeningName == nil || !strings.Contains(*g.OpeningName, "Italian Game") {
		t.Errorf("OpeningName = %v, want an Italian Game line", g.OpeningName)
	}
}

func TestParseFixtureHeaderlessMovetext(t *testing.T) {
	pgn := readPGNFixture(t, "headerless.pgn")
	g, err := ParseGame(RawGame{PGN: pgn, Source: "manual"}, nil)
	if err != nil {
		t.Fatalf("ParseGame: %v", err)
	}
	// No headers means no account to match: manual uploads fall back to White.
	if g.PlayerColor == nil || *g.PlayerColor != "white" {
		t.Errorf("PlayerColor = %v, want white fallback", g.PlayerColor)
	}
	if g.Result != nil {
		t.Errorf("Result = %v, want nil (no Result header)", g.Result)
	}
	if g.NumMoves == nil || *g.NumMoves != 3 {
		t.Errorf("NumMoves = %v, want 3 full moves", g.NumMoves)
	}
	if g.PlayedAt != nil {
		t.Errorf("PlayedAt = %v, want nil", g.PlayedAt)
	}
}

func TestParseFixtureChess960IsRejected(t *testing.T) {
	pgn := readPGNFixture(t, "chess960.pgn")
	_, err := ParseGame(RawGame{PGN: pgn, Source: "lichess"}, nil)
	if !errors.Is(err, ErrUnsupportedVariant) {
		t.Fatalf("err = %v, want ErrUnsupportedVariant", err)
	}
}
