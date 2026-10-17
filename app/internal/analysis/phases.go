package analysis

import "github.com/notnil/chess"

// PlyPhases assigns a phase to every ply (len(result) == len(positions)-1).
//
// opening: everything before OpeningMaxPly (24 plies = 12 moves)
// endgame: from the first ply >= EndgameMinPly where combined non-pawn
// material (Q=9, R=5, B/N=3 for both sides) is <= EndgameMaterial;
// endgame wins over opening.
// middlegame: everything else.
func PlyPhases(positions []*chess.Position) []string {
	n := len(positions) - 1
	if n <= 0 {
		return nil
	}
	openingEnd := OpeningMaxPly
	if openingEnd > n {
		openingEnd = n
	}
	endgameStart := EndgameStart(positions)

	phases := make([]string, n)
	for i := 0; i < n; i++ {
		switch {
		case i >= endgameStart:
			phases[i] = "endgame"
		case i < openingEnd:
			phases[i] = "opening"
		default:
			phases[i] = "middlegame"
		}
	}
	return phases
}

// EndgameStart returns the ply index at which the endgame begins (or n = the
// last ply when the game never reaches an endgame).
//
// A single, material-based rule: the endgame begins once the combined
// non-pawn material of both sides is at most EndgameMaterial (e.g. each side
// has at most a rook + minor, or queens are off and one other piece remains
// each). In longer games it never starts before EndgameMinPly so an early
// piece trade can't swallow the whole middlegame; in games that are shorter
// than that (or that start from an already-bare position) the endgame simply
// starts when the material is low. This covers the games club players
// actually reach — the old double rule (<= 13 points, or queenless past move
// 30) almost never fired, which is why most games showed only two phases.
func EndgameStart(positions []*chess.Position) int {
	n := len(positions) - 1
	if n <= 0 {
		return 0
	}
	first := n
	for k := 0; k < len(positions); k++ {
		if combinedNonPawnMaterial(positions[k].Board()) <= EndgameMaterial {
			first = k
			break
		}
	}
	if first == n {
		return n
	}
	if first > 0 && first < EndgameMinPly && n > EndgameMinPly {
		return EndgameMinPly
	}
	return first
}

// combinedNonPawnMaterial is the sum of both sides' non-pawn, non-king material
// in points (Q=9, R=5, B/N=3).
func combinedNonPawnMaterial(b *chess.Board) int {
	total := 0
	for _, sq := range allSquares() {
		p := b.Piece(sq)
		if p == chess.NoPiece {
			continue
		}
		switch p.Type() {
		case chess.Queen:
			total += 9
		case chess.Rook:
			total += 5
		case chess.Bishop, chess.Knight:
			total += 3
		}
	}
	return total
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
