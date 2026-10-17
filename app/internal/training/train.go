// Package train maps app concept tags to Lichess puzzle themes and normalizes
// puzzle rows for the client.
package training

import (
	"fmt"
	"strings"

	"github.com/notnil/chess"
)

// ThemeMap maps app concept tags (internal/analysis) to Lichess puzzle themes.
// Some concepts intentionally map to several themes; unknown themes simply
// yield no puzzles and the API falls back to unthemed picks.
var ThemeMap = map[string][]string{
	"missed mate":        {"mateIn1", "mateIn2", "mateIn3"},
	"hanging piece":      {"hangingPiece", "capturingDefender"},
	"fork":               {"fork"},
	"pin":                {"pin"},
	"skewer":             {"skewer"},
	"discovered attack":  {"discoveredAttack"},
	"back rank weakness": {"backRankMate"},
	"king safety":        {"kingsideAttack", "defensiveMove"},
	"outpost":            {"outpost"},
	"pawns: isolated":    {"isolatedPawn"},
	"pawns: doubled":     {"doubledPawns"},
	"pawns: backward":    {"backwardPawn"},
	"trapped piece":      {"trappedPiece"},
	"rook activation":    {"rookEndgame"},
	"tempo loss":         {"opening"},
	"development lag":    {"opening"},
	"time pressure":      {"oneMove"},
}

// ThemesFor returns the puzzle themes for a concept (nil if unknown).
func ThemesFor(concept string) []string { return ThemeMap[concept] }

// KnownConcept reports whether a concept is trainable.
func KnownConcept(concept string) bool { _, ok := ThemeMap[concept]; return ok }

// Prepared is a normalized puzzle ready for the client.
type Prepared struct {
	FEN       string   `json:"fen"`
	Solution  []string `json:"solution_uci"`
	UserMoves []int    `json:"user_moves"`
}

// PreparePuzzle normalizes a Lichess puzzle database row.
//
// Convention (verified 2026-10-17 against the official CSV dump and
// cross-checked with https://lichess.org/api/puzzle/{id}):
//   - the stored FEN is the position BEFORE the opponent's setup move
//   - Moves[0] is that setup move (usually the blunder being punished)
//   - the solver is the side to move AFTER the setup move, so the solver's
//     moves are the even indexes of Moves[1:] (they alternate with forced
//     opponent replies)
//
// The returned FEN is the position after the setup with the solver to move,
// and Solution is Moves[1:] — the same shape the Lichess API returns, which
// is what the web client expects.
func PreparePuzzle(fen string, moves string) (*Prepared, error) {
	list := strings.Fields(moves)
	if len(list) < 2 {
		return nil, fmt.Errorf("puzzle has too few moves")
	}
	opt, err := chess.FEN(fen)
	if err != nil {
		return nil, fmt.Errorf("bad puzzle fen: %w", err)
	}
	g := chess.NewGame(opt)
	apply := func(uci string) error {
		for _, m := range g.ValidMoves() {
			if moveUCI(m) == strings.ToLower(uci) {
				return g.Move(m)
			}
		}
		return fmt.Errorf("illegal puzzle move %q", uci)
	}
	if err := apply(list[0]); err != nil {
		return nil, err
	}
	solution := list[1:]
	userMoves := make([]int, 0, len(solution)/2+1)
	for i := range solution {
		if i%2 == 0 {
			userMoves = append(userMoves, i)
		}
	}
	return &Prepared{
		FEN:       g.Position().String(),
		Solution:  solution,
		UserMoves: userMoves,
	}, nil
}

func moveUCI(m *chess.Move) string {
	s := m.S1().String() + m.S2().String()
	if m.Promo() != chess.NoPieceType {
		name := m.Promo().String()
		if name != "" {
			s += string(name[0] | 0x20)
		}
	}
	return strings.ToLower(s)
}
