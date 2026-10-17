package analysis

import "github.com/notnil/chess"

// PlyPhases assigns a phase to every ply (len(result) == len(positions)-1).
//
// opening: everything before OpeningMaxPly (24 plies = 12 moves)
// endgame: from the first ply where combined non-pawn material <= EndgameMaterial,
//
//	or (queens off and ply >= EndgameMinPly); endgame wins over opening.
//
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
func EndgameStart(positions []*chess.Position) int {
	n := len(positions) - 1
	if n <= 0 {
		return 0
	}
	for k, pos := range positions {
		if combinedNonPawnMaterial(pos.Board()) <= EndgameMaterial {
			return k
		}
	}
	for k := EndgameMinPly; k < len(positions); k++ {
		if !hasQueens(positions[k].Board()) {
			return k
		}
	}
	return n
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

func hasQueens(b *chess.Board) bool {
	for _, sq := range allSquares() {
		if p := b.Piece(sq); p.Type() == chess.Queen {
			return true
		}
	}
	return false
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
