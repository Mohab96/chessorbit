package training

import (
	"strings"
	"testing"
)

// The stored FEN is the position before the opponent's setup move; Moves[0]
// is that setup move; the user answers from Moves[1] onward.
func TestPreparePuzzleAppliesSetupMove(t *testing.T) {
	fen := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
	moves := "e2e4 e7e5 g1f3"
	p, err := PreparePuzzle(fen, moves)
	if err != nil {
		t.Fatalf("PreparePuzzle: %v", err)
	}
	if !strings.HasPrefix(p.FEN, "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b") {
		t.Errorf("FEN after setup = %q, want position after e2e4 with black to move", p.FEN)
	}
	if len(p.Solution) != 2 || p.Solution[0] != "e7e5" || p.Solution[1] != "g1f3" {
		t.Errorf("Solution = %v, want [e7e5 g1f3]", p.Solution)
	}
	// The solver is the side to move after the setup (black here), so the
	// solver's moves are even indexes of Solution: e7e5 = index 0.
	if len(p.UserMoves) != 1 || p.UserMoves[0] != 0 {
		t.Errorf("UserMoves = %v, want [0]", p.UserMoves)
	}
}

// Real puzzle rows from the official Lichess puzzle dump, cross-checked on
// 2026-10-17 against https://lichess.org/api/puzzle/{id}: the dump's FEN is the
// position BEFORE the setup move, Moves[0] is that setup, the solver is the
// side to move afterwards, and the API's `solution` is exactly Moves[1:].
// Covers both colors: 00008 has a white solver, 0000D and 0000H black.
func TestPreparePuzzleMatchesLichessData(t *testing.T) {
	cases := []struct {
		id       string
		csvFEN   string
		csvMoves string
		wantFEN  string // board + side to move after the setup
		wantSol  []string
		wantUser []int
	}{
		{
			id:       "00008 white solver",
			csvFEN:   "r6k/pp2r2p/4Rp1Q/3p4/8/1N1P2R1/PqP2bPP/7K b - - 0 24",
			csvMoves: "f2g3 e6e7 b2b1 b3c1 b1c1 h6c1",
			wantFEN:  "r6k/pp2r2p/4Rp1Q/3p4/8/1N1P2b1/PqP3PP/7K w",
			wantSol:  []string{"e6e7", "b2b1", "b3c1", "b1c1", "h6c1"},
			wantUser: []int{0, 2, 4},
		},
		{
			id:       "0000D black solver",
			csvFEN:   "5rk1/1p3ppp/pq3b2/8/8/1P1Q1N2/P4PPP/3R2K1 w - - 2 27",
			csvMoves: "d3d6 f8d8 d6d8 f6d8",
			wantFEN:  "5rk1/1p3ppp/pq1Q1b2/8/8/1P3N2/P4PPP/3R2K1 b",
			wantSol:  []string{"f8d8", "d6d8", "f6d8"},
			wantUser: []int{0, 2},
		},
		{
			id:       "0000H black solver mate in 1",
			csvFEN:   "r4rk1/pp3ppp/8/2bqp2b/3N4/P2Bn2P/1PPN1P2/R1BQ1RK1 w - - 1 15",
			csvMoves: "d1h5 d5g2",
			wantFEN:  "r4rk1/pp3ppp/8/2bqp2Q/3N4/P2Bn2P/1PPN1P2/R1B2RK1 b",
			wantSol:  []string{"d5g2"},
			wantUser: []int{0},
		},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			p, err := PreparePuzzle(tc.csvFEN, tc.csvMoves)
			if err != nil {
				t.Fatalf("PreparePuzzle: %v", err)
			}
			if !strings.HasPrefix(p.FEN, tc.wantFEN) {
				t.Errorf("normalized FEN = %q, want position after setup, %q", p.FEN, tc.wantFEN)
			}
			if len(p.Solution) != len(tc.wantSol) {
				t.Fatalf("Solution = %v, want %v", p.Solution, tc.wantSol)
			}
			for i := range tc.wantSol {
				if p.Solution[i] != tc.wantSol[i] {
					t.Errorf("Solution[%d] = %q, want %q", i, p.Solution[i], tc.wantSol[i])
				}
			}
			if len(p.UserMoves) != len(tc.wantUser) {
				t.Fatalf("UserMoves = %v, want %v", p.UserMoves, tc.wantUser)
			}
			for i := range tc.wantUser {
				if p.UserMoves[i] != tc.wantUser[i] {
					t.Errorf("UserMoves[%d] = %d, want %d", i, p.UserMoves[i], tc.wantUser[i])
				}
			}
		})
	}
}

func TestPreparePuzzleRejectsBadInput(t *testing.T) {
	if _, err := PreparePuzzle("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "e2e4"); err == nil {
		t.Error("expected error for single-move puzzle")
	}
	if _, err := PreparePuzzle("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "e2e5 d8h4"); err == nil {
		t.Error("expected error for illegal setup move")
	}
	if _, err := PreparePuzzle("not-a-fen", "e2e4 e7e5"); err == nil {
		t.Error("expected error for bad FEN")
	}
}

func TestThemeMapIsSane(t *testing.T) {
	for concept, themes := range ThemeMap {
		if len(themes) == 0 {
			t.Errorf("concept %q maps to no themes", concept)
		}
		if !KnownConcept(concept) {
			t.Errorf("KnownConcept(%q) = false", concept)
		}
	}
	if KnownConcept("not a concept") {
		t.Error("KnownConcept accepted an unknown concept")
	}
	if len(ThemesFor("fork")) == 0 {
		t.Error("fork should map to themes")
	}
}
