package analysis

// Evaluation conventions used across the codebase:
//
//   - Evals are stored in centipawns from WHITE's perspective (eval_white).
//   - A mate score for side-to-move N is encoded as ±(10000 - 10*|N|), sign
//     per the side delivering mate; after converting to White's perspective
//     it is +(...) when White delivers mate and -(...) when Black does.

// MateToCP converts a UCI "score mate N" value (side-to-move perspective) to
// the encoded centipawn scale.
func MateToCP(n int) int {
	m := MateBase - 10*abs(n)
	if n < 0 {
		m = -m
	}
	return m
}

// ToWhite maps a side-to-move score to White's perspective.
func ToWhite(score int, whiteToMove bool) int {
	if whiteToMove {
		return score
	}
	return -score
}

// IsMateFor reports whether cp is a mate score delivered by White.
func IsMateForWhite(cp int) bool { return cp >= MateThreshold }

// IsMateForBlack reports whether cp is a mate score delivered by Black.
func IsMateForBlack(cp int) bool { return cp <= -MateThreshold }

// CpLoss computes the centipawn loss for the mover given White-perspective
// evals before (best play) and after the played move. Always >= 0, capped.
func CpLoss(moverIsWhite bool, wBefore, wAfter int) int {
	s := 1
	if !moverIsWhite {
		s = -1
	}
	l := s * (wBefore - wAfter)
	if l < 0 {
		return 0
	}
	if l > CpLossCap {
		return CpLossCap
	}
	return l
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
