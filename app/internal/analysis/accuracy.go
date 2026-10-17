package analysis

import "math"

// Per-move accuracy using the published Lichess-style formulas.
// Inputs are centipawn scores from the MOVER's perspective.
//
//	win_pct(cp)   = 50 + 50 * (2 / (1 + exp(-0.00368208 * cp)) - 1)
//	move_accuracy = clamp(103.1668 * exp(-0.04354 * (win_before-win_after)) - 3.1669, 0, 100)
//
// The constants can be re-verified against Lichess's published write-up; if
// they ever change, only this file needs adjusting.

func winPct(cp int) float64 {
	if cp > 1500 {
		cp = 1500
	}
	if cp < -1500 {
		cp = -1500
	}
	return 50 + 50*(2/(1+math.Exp(-0.00368208*float64(cp)))-1)
}

// MoveAccuracy returns 0-100 accuracy for one move given the mover's
// perspective cp before (best play) and after the played move.
func MoveAccuracy(cpBeforeMover, cpAfterMover int) float64 {
	wb, wa := winPct(cpBeforeMover), winPct(cpAfterMover)
	if wa > wb {
		wa = wb // never reward noise
	}
	acc := 103.1668*math.Exp(-0.04354*(wb-wa)) - 3.1669
	if acc < 0 {
		acc = 0
	}
	if acc > 100 {
		acc = 100
	}
	return math.Round(acc*100) / 100
}

// WinPctForUser exposes the win probability (0-100) for a mover-perspective cp.
func WinPctForUser(cp int) float64 { return winPct(cp) }
