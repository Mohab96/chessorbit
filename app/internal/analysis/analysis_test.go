package analysis

import (
	"strings"
	"testing"

	"github.com/notnil/chess"

	"postmortem/internal/model"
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
	if got := WinPercent(0); got != 50 {
		t.Errorf("winPct(0) = %v, want 50", got)
	}
	if !(WinPercent(-300) < WinPercent(0) && WinPercent(0) < WinPercent(300)) {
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

	// Kings + one queen only: endgame from the start.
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

func TestPlyPhasesEndgameGuard(t *testing.T) {
	full := chess.NewGame().Position()
	bareOpt, err := chess.FEN("7k/8/8/8/8/8/8/K5Q1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	bare := chess.NewGame(bareOpt).Position()

	// Long game (40 positions) where material collapses at ply 30: three
	// phases appear and the endgame starts exactly at the drop.
	pos := make([]*chess.Position, 0, 40)
	for i := 0; i < 30; i++ {
		pos = append(pos, full)
	}
	for i := 0; i < 10; i++ {
		pos = append(pos, bare)
	}
	phases := PlyPhases(pos)
	if phases[23] != "opening" || phases[24] != "middlegame" || phases[29] != "middlegame" || phases[30] != "endgame" {
		t.Errorf("phases around drop = [%s %s %s %s], want [opening middlegame middlegame endgame]",
			phases[23], phases[24], phases[29], phases[30])
	}

	// Early collapse in a long game: the endgame may not start before
	// EndgameMinPly, otherwise the middlegame would vanish entirely.
	pos2 := make([]*chess.Position, 0, 40)
	for i := 0; i < 10; i++ {
		pos2 = append(pos2, full)
	}
	for i := 0; i < 30; i++ {
		pos2 = append(pos2, bare)
	}
	phases2 := PlyPhases(pos2)
	if phases2[EndgameMinPly-1] != "middlegame" || phases2[EndgameMinPly] != "endgame" {
		t.Errorf("early collapse: phases[%d]=%s phases[%d]=%s, want middlegame/endgame",
			EndgameMinPly-1, phases2[EndgameMinPly-1], EndgameMinPly, phases2[EndgameMinPly])
	}
}

func TestAggregateAccuracyMixesHarmonicMean(t *testing.T) {
	// Twenty clean moves plus one disaster: the Lichess-style aggregate must
	// land well below the plain mean (that is exactly the inflation bug).
	accs := make([]float64, 0, 21)
	weights := make([]float64, 0, 21)
	for i := 0; i < 20; i++ {
		accs = append(accs, 95)
		weights = append(weights, 1)
	}
	accs = append(accs, 10)
	weights = append(weights, 8)
	got := AggregateAccuracy(accs, weights)
	plain := (20*95.0 + 10) / 21
	if got == nil {
		t.Fatal("aggregate = nil")
	}
	if *got >= plain-10 {
		t.Fatalf("aggregate = %.1f, want clearly below plain mean %.1f", *got, plain)
	}
	if *got < 40 || *got > 80 {
		t.Fatalf("aggregate = %.1f, want a plausible midrange value", *got)
	}
}

func TestVolatilityWeights(t *testing.T) {
	winSeq := []float64{50, 50, 50, 50, 50, 50, 50, 20, 80, 20, 80, 20, 80, 20, 80}
	w := VolatilityWeights(winSeq)
	if len(w) != len(winSeq)-1 {
		t.Fatalf("len(weights) = %d, want %d", len(w), len(winSeq)-1)
	}
	for i, x := range w {
		if x < 0.5 || x > 12 {
			t.Errorf("weight[%d] = %.2f, want within [0.5, 12]", i, x)
		}
	}
	if !(w[1] < w[len(w)-2]) {
		t.Errorf("flat stretch weight %.2f should be below swing weight %.2f", w[1], w[len(w)-2])
	}
}

func TestRecomputeDerived(t *testing.T) {
	pgn := "1. e4 e5 2. Nf3 *"
	evals := []model.MoveEval{
		{Ply: 0, Side: "white", EvalWhiteBefore: 20, EvalWhiteAfter: 30, Accuracy: 100},
		{Ply: 1, Side: "black", EvalWhiteBefore: 30, EvalWhiteAfter: 25, Accuracy: 90},
		{Ply: 2, Side: "white", EvalWhiteBefore: 25, EvalWhiteAfter: 20, Accuracy: 95},
	}
	d, err := RecomputeDerived(pgn, evals, "white")
	if err != nil {
		t.Fatal(err)
	}
	if d.NumMoves != 2 {
		t.Errorf("NumMoves = %d, want 2", d.NumMoves)
	}
	if len(d.Phases) != 3 || len(d.Accuracies) != 3 {
		t.Fatalf("phases=%d accuracies=%d, want 3/3", len(d.Phases), len(d.Accuracies))
	}
	for i, p := range d.Phases {
		if p != "opening" {
			t.Errorf("phase[%d] = %s, want opening", i, p)
		}
	}
	if d.GameAccuracy == nil || d.AccOpening == nil {
		t.Fatal("game/opening accuracy = nil")
	}
	if *d.AccOpening != *d.GameAccuracy {
		t.Errorf("opening accuracy %.2f != game accuracy %.2f (all plies are opening)",
			*d.AccOpening, *d.GameAccuracy)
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
