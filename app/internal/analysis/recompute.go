package analysis

import (
	"fmt"
	"strings"

	"github.com/notnil/chess"

	"postmortem/internal/model"
)

// Derived is refreshed analysis state for a stored, already-analyzed game,
// computed purely from the stored per-ply evals — no engine run needed.
// It exists so phase thresholds and accuracy aggregation can be fixed for
// existing games without re-running Stockfish on all of them.
type Derived struct {
	// Phases holds the phase of every ply (same length as the stored evals).
	Phases []string
	// Accuracies holds the mover-POV accuracy of every ply (same length).
	Accuracies []float64
	// NumMoves is the true full-move count (plies rounded up, /2).
	NumMoves      int
	GameAccuracy  *float64
	AccOpening    *float64
	AccMiddlegame *float64
	AccEndgame    *float64
}

// RecomputeDerived replays pgn for board positions and recomputes phases,
// per-move accuracy and the aggregation for userColor ("white"/"black").
// evals must be in ply order. Games without evals still yield NumMoves and
// phases; the accuracy fields come back nil.
func RecomputeDerived(pgn string, evals []model.MoveEval, userColor string) (*Derived, error) {
	opt, err := chess.PGN(strings.NewReader(pgn))
	if err != nil {
		return nil, fmt.Errorf("parse pgn: %w", err)
	}
	game := chess.NewGame(opt)
	positions := game.Positions()
	if len(positions) < 2 {
		return nil, fmt.Errorf("pgn has no moves")
	}
	// positions = plies+1, so len(positions)/2 is ceil(plies/2) — the true
	// full-move count the UI shows.
	d := &Derived{NumMoves: len(positions) / 2}
	allPhases := PlyPhases(positions)
	d.Phases = allPhases
	if len(evals) == 0 {
		return d, nil
	}

	phases := allPhases
	if len(phases) > len(evals) {
		phases = phases[:len(evals)]
	}

	work := append([]model.MoveEval(nil), evals...)
	winSeq := make([]float64, len(work)+1)
	winSeq[0] = winPct(work[0].EvalWhiteBefore)
	for i := range work {
		e := &work[i]
		winSeq[i+1] = winPct(e.EvalWhiteAfter)
		s := 1
		if e.Side == "black" {
			s = -1
		}
		e.Accuracy = MoveAccuracy(s*e.EvalWhiteBefore, s*e.EvalWhiteAfter)
	}

	accs := make([]float64, len(work))
	for i := range work {
		accs[i] = work[i].Accuracy
	}
	d.Accuracies = accs
	d.GameAccuracy, d.AccOpening, d.AccMiddlegame, d.AccEndgame =
		AggregateAccuracies(work, phases, winSeq, userColor)
	return d, nil
}
