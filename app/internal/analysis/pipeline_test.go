//go:build integration

package analysis

import (
	"context"
	"os/exec"
	"testing"

	"chessorbit/internal/engine"
	"chessorbit/internal/model"
)

func testEngine(t *testing.T) *engine.Engine {
	t.Helper()
	path, err := exec.LookPath("stockfish")
	if err != nil {
		t.Skip("stockfish not on PATH; skipping engine-dependent test")
	}
	eng, err := engine.Start(path, 12)
	if err != nil {
		t.Fatalf("start engine: %v", err)
	}
	t.Cleanup(eng.Close)
	return eng
}

// A game where the user (White) gives away the queen for a pawn on move 3.
// The pipeline must flag exactly that move as the user's critical moment and
// must not attribute the opponent's forced recapture as a moment.
const queenSacPGN = `[Event "Test"]
[White "user"]
[Black "opponent"]
[Result "*"]

1. e4 e5 2. Qh5 Nc6 3. Qxf7+ Kxf7 *`

func TestAnalyzeFlagsUserBlunder(t *testing.T) {
	eng := testEngine(t)
	res, err := Analyze(context.Background(), eng, queenSacPGN, "white", Options{})
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	if len(res.Evals) != 6 {
		t.Fatalf("len(evals) = %d, want 6", len(res.Evals))
	}

	// The blunder is move index 4 (3. Qxf7+).
	e := res.Evals[4]
	if e.Side != "white" {
		t.Errorf("evals[4].Side = %q, want white", e.Side)
	}
	if e.CpLoss < 300 {
		t.Errorf("evals[4].CpLoss = %d, want >= 300", e.CpLoss)
	}
	if e.MoveSAN != "Qxf7+" {
		t.Errorf("evals[4].MoveSAN = %q, want Qxf7+", e.MoveSAN)
	}

	if len(res.Moments) == 0 {
		t.Fatal("expected at least one critical moment")
	}
	for _, m := range res.Moments {
		if m.Side != "white" {
			t.Errorf("moment at ply %d has side %q; only the user's moves may be moments", m.Ply, m.Side)
		}
	}
	var blunder *model.Moment
	for i := range res.Moments {
		if res.Moments[i].Ply == 4 {
			blunder = &res.Moments[i]
		}
	}
	if blunder == nil {
		t.Fatalf("no moment for the queen sacrifice at ply 4 (got %d moments)", len(res.Moments))
	}
	if blunder.PlayedMoveSAN != "Qxf7+" {
		t.Errorf("moment move = %q, want Qxf7+", blunder.PlayedMoveSAN)
	}
	if blunder.CpLoss < 300 {
		t.Errorf("moment cp loss = %d, want >= 300", blunder.CpLoss)
	}
	if blunder.Title == "" || blunder.Explanation == "" {
		t.Error("moment missing title/explanation")
	}
	if blunder.MoveNumber != 3 {
		t.Errorf("moment move number = %d, want 3", blunder.MoveNumber)
	}

	// White lost the queen: accuracy must be well below perfect.
	if res.Accuracy == nil || *res.Accuracy > 90 {
		t.Errorf("white accuracy = %v, want < 90", res.Accuracy)
	}
	if res.NumMoves != 6 {
		t.Errorf("NumMoves = %d, want 6", res.NumMoves)
	}
}

func TestAnalyzeOpponentMovesNotFlagged(t *testing.T) {
	eng := testEngine(t)
	// Same game from Black's seat: black played fine, so no black moments.
	pgn := `[Event "Test"]
[White "opponent"]
[Black "user"]
[Result "*"]

1. f3 e5 2. g4 Qh4# *`
	res, err := Analyze(context.Background(), eng, pgn, "black", Options{})
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	for _, m := range res.Moments {
		if m.Side != "black" {
			t.Errorf("moment at ply %d has side %q, want black only", m.Ply, m.Side)
		}
	}
}
