package analysis

import (
	"strings"
	"testing"

	"github.com/notnil/chess"
)

func TestMateToCP(t *testing.T) {
	cases := []struct {
		n    int
		want int
	}{
		{1, 9990}, {3, 9970}, {-1, -9990}, {-2, -9980}, {10, 9900},
	}
	for _, c := range cases {
		if got := MateToCP(c.n); got != c.want {
			t.Errorf("MateToCP(%d) = %d, want %d", c.n, got, c.want)
		}
	}
}

func TestToWhite(t *testing.T) {
	if got := ToWhite(120, true); got != 120 {
		t.Errorf("white to move: got %d, want 120", got)
	}
	if got := ToWhite(120, false); got != -120 {
		t.Errorf("black to move: got %d, want -120", got)
	}
	if got := ToWhite(-40, false); got != 40 {
		t.Errorf("black to move: got %d, want 40", got)
	}
}

func TestCpLoss(t *testing.T) {
	cases := []struct {
		name         string
		moverIsWhite bool
		wBefore      int
		wAfter       int
		want         int
	}{
		{"white loses 50cp", true, 100, 50, 50},
		{"white gains", true, 50, 100, 0},
		{"black loses 50cp", false, -100, -50, 50},
		{"black gains", false, -50, -100, 0},
		{"capped", true, 0, -3000, CpLossCap},
		{"mate loss capped", true, 0, -MateBase, CpLossCap},
		{"no change", true, -20, -20, 0},
	}
	for _, c := range cases {
		if got := CpLoss(c.moverIsWhite, c.wBefore, c.wAfter); got != c.want {
			t.Errorf("%s: CpLoss = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestMoveAccuracy(t *testing.T) {
	// Best move: no eval change -> ~100.
	if got := MoveAccuracy(30, 30); got < 99.9 {
		t.Errorf("equal evals: accuracy = %.2f, want ~100", got)
	}
	// Blunder: queen for a pawn from a balanced position -> very low.
	low := MoveAccuracy(0, -900)
	if low > 20 {
		t.Errorf("big blunder: accuracy = %.2f, want <= 20", low)
	}
	// Monotonic: bigger loss -> lower accuracy.
	a := MoveAccuracy(0, -100)
	b := MoveAccuracy(0, -400)
	if !(a > b) {
		t.Errorf("accuracy not monotonic: loss 100 -> %.2f, loss 400 -> %.2f", a, b)
	}
	// Improvement is never penalized (clamped to 100).
	if got := MoveAccuracy(0, 300); got < 99.9 {
		t.Errorf("improving move: accuracy = %.2f, want ~100", got)
	}
}

func TestWinPctMonotonic(t *testing.T) {
	if got := WinPctForUser(0); got != 50 {
		t.Errorf("winPct(0) = %v, want 50", got)
	}
	if !(WinPctForUser(-300) < WinPctForUser(0) && WinPctForUser(0) < WinPctForUser(300)) {
		t.Error("winPct not monotonic in cp")
	}
}

func positionsFromPGN(t *testing.T, pgn string) []*chess.Position {
	t.Helper()
	opt, err := chess.PGN(strings.NewReader(pgn))
	if err != nil {
		t.Fatalf("pgn: %v", err)
	}
	return chess.NewGame(opt).Positions()
}

func TestPlyPhases(t *testing.T) {
	pos := positionsFromPGN(t, "1. e4 e5 2. Nf3 Nc6 *")
	phases := PlyPhases(pos)
	if len(phases) != len(pos)-1 {
		t.Fatalf("len(phases) = %d, want %d", len(phases), len(pos)-1)
	}
	for i, p := range phases {
		if p != "opening" {
			t.Errorf("ply %d phase = %q, want opening", i, p)
		}
	}

	// Kings + one queen only: endgame from the start (material 9 <= 13).
	endOpt, err := chess.FEN("7k/8/8/8/8/8/8/K5Q1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	endPos := chess.NewGame(endOpt).Position()
	endPhases := PlyPhases([]*chess.Position{endPos, endPos})
	if len(endPhases) != 1 || endPhases[0] != "endgame" {
		t.Errorf("bare ending phases = %v, want [endgame]", endPhases)
	}
}

func TestParseClocks(t *testing.T) {
	pgn := "1. e4 { [%clk 0:04:58] } e5 { [%clk 0:04:59] } 2. Nf3 { [%clk 0:04:50] } *"
	clocks := ParseClocks(pgn)
	if len(clocks) != 3 {
		t.Fatalf("len(clocks) = %d, want 3", len(clocks))
	}
	want := []int{298, 299, 290}
	for i, w := range want {
		if clocks[i] == nil || *clocks[i] != w {
			t.Errorf("clock[%d] = %v, want %d", i, clocks[i], w)
		}
	}
}
