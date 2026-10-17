package analysis

import "github.com/notnil/chess"

// Small board helpers used by the concept tagger. These implement pseudo-legal
// attack maps by hand (we do not rely on engine-quality move generation);
// precision is intentionally conservative — see tags.go principles.

type delta struct{ df, dr int }

var (
	knightDeltas = []delta{{1, 2}, {2, 1}, {2, -1}, {1, -2}, {-1, -2}, {-2, -1}, {-2, 1}, {-1, 2}}
	kingDeltas   = []delta{{1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}, {0, -1}, {1, -1}}
	rookDirs     = []delta{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	bishopDirs   = []delta{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
)

func allSquares() []chess.Square {
	out := make([]chess.Square, 0, 64)
	for f := 0; f < 8; f++ {
		for r := 0; r < 8; r++ {
			out = append(out, chess.NewSquare(chess.File(f), chess.Rank(r)))
		}
	}
	return out
}

func fr(s chess.Square) (int, int) { return int(s.File()), int(s.Rank()) }

func sqAt(f, r int) (chess.Square, bool) {
	if f < 0 || f > 7 || r < 0 || r > 7 {
		return 0, false
	}
	return chess.NewSquare(chess.File(f), chess.Rank(r)), true
}

// attacksFrom returns the squares the piece on sq attacks (pseudo-legal;
// ignores pins and own-king safety; pawns attack diagonally).
func attacksFrom(b *chess.Board, sq chess.Square) []chess.Square {
	p := b.Piece(sq)
	if p == chess.NoPiece {
		return nil
	}
	f, r := fr(sq)
	var out []chess.Square

	vision := func(ds []delta) {
		for _, d := range ds {
			if t, ok := sqAt(f+d.df, r+d.dr); ok {
				out = append(out, t)
			}
		}
	}
	sliding := func(dirs []delta) {
		for _, d := range dirs {
			cf, cr := f+d.df, r+d.dr
			for {
				t, ok := sqAt(cf, cr)
				if !ok {
					break
				}
				out = append(out, t)
				if b.Piece(t) != chess.NoPiece {
					break
				}
				cf += d.df
				cr += d.dr
			}
		}
	}

	switch p.Type() {
	case chess.Pawn:
		dir := 1
		if p.Color() == chess.Black {
			dir = -1
		}
		vision([]delta{{-1, dir}, {1, dir}})
	case chess.Knight:
		vision(knightDeltas)
	case chess.King:
		vision(kingDeltas)
	case chess.Rook:
		sliding(rookDirs)
	case chess.Bishop:
		sliding(bishopDirs)
	case chess.Queen:
		sliding(append(append([]delta{}, rookDirs...), bishopDirs...))
	}
	return out
}

// attackersTo returns the squares of all pieces of color c that attack target.
func attackersTo(b *chess.Board, target chess.Square, c chess.Color) []chess.Square {
	var out []chess.Square
	for _, sq := range allSquares() {
		p := b.Piece(sq)
		if p == chess.NoPiece || p.Color() != c {
			continue
		}
		for _, a := range attacksFrom(b, sq) {
			if a == target {
				out = append(out, sq)
				break
			}
		}
	}
	return out
}

// defendersTo returns pieces of color c (other than the occupant of sq itself)
// attacking sq.
func defendersTo(b *chess.Board, sq chess.Square, c chess.Color) []chess.Square {
	var out []chess.Square
	for _, a := range attackersTo(b, sq, c) {
		if a == sq {
			continue
		}
		// a piece does not defend itself (attackersTo can include the piece
		// on a square only for pawns/others in odd cases; filter anyway)
		out = append(out, a)
	}
	return out
}

func pieceValue(t chess.PieceType) int {
	switch t {
	case chess.Pawn:
		return 1
	case chess.Knight, chess.Bishop:
		return 3
	case chess.Rook:
		return 5
	case chess.Queen:
		return 9
	case chess.King:
		return 100
	}
	return 0
}

// kingSquare finds the king of color c. ok=false if not found (should not happen).
func kingSquare(b *chess.Board, c chess.Color) (chess.Square, bool) {
	for _, sq := range allSquares() {
		p := b.Piece(sq)
		if p != chess.NoPiece && p.Type() == chess.King && p.Color() == c {
			return sq, true
		}
	}
	return 0, false
}

// captureWinsMaterial is a lightweight static-exchange approximation: would
// capturing from→to (with from's piece) win material for the capturing side?
func captureWinsMaterial(b *chess.Board, from, to chess.Square) bool {
	attacker := b.Piece(from)
	target := b.Piece(to)
	if attacker == chess.NoPiece || target == chess.NoPiece || from == to {
		return false
	}
	if attacker.Color() == target.Color() {
		return false
	}
	av, tv := pieceValue(attacker.Type()), pieceValue(target.Type())
	defs := len(defendersTo(b, to, target.Color()))
	if defs == 0 {
		return tv >= av // free capture (even trade or better)
	}
	return tv > av // defended target: profitable only if worth more than attacker
}

// opponentCaptureWins returns true if any capture by color c (the side NOT to
// move is irrelevant here — pass the board and color) wins material of at
// least minValue on the target square.
func opponentCaptureWins(b *chess.Board, c chess.Color, minValue int) bool {
	for _, from := range allSquares() {
		p := b.Piece(from)
		if p == chess.NoPiece || p.Color() != c {
			continue
		}
		for _, to := range attacksFrom(b, from) {
			victim := b.Piece(to)
			if victim == chess.NoPiece || victim.Color() == c {
				continue
			}
			if pieceValue(victim.Type()) < minValue {
				continue
			}
			if captureWinsMaterial(b, from, to) {
				return true
			}
		}
	}
	return false
}

// pawnCountsPerFile counts pawns per file for color c.
func pawnCountsPerFile(b *chess.Board, c chess.Color) map[int]int {
	out := map[int]int{}
	for _, sq := range allSquares() {
		p := b.Piece(sq)
		if p != chess.NoPiece && p.Type() == chess.Pawn && p.Color() == c {
			f, _ := fr(sq)
			out[f]++
		}
	}
	return out
}

// hasFriendlyPawnOnAdjacentFile reports whether color c has any pawn on file±1.
func hasFriendlyPawnOnAdjacentFile(b *chess.Board, sq chess.Square, c chess.Color) bool {
	f, _ := fr(sq)
	for df := -1; df <= 1; df += 2 {
		nf := f + df
		if nf < 0 || nf > 7 {
			continue
		}
		for r := 0; r < 8; r++ {
			p := b.Piece(chess.NewSquare(chess.File(nf), chess.Rank(r)))
			if p != chess.NoPiece && p.Type() == chess.Pawn && p.Color() == c {
				return true
			}
		}
	}
	return false
}

// attackedByPawn reports whether sq is attacked by a pawn of color c.
func attackedByPawn(b *chess.Board, sq chess.Square, c chess.Color) bool {
	f, r := fr(sq)
	dir := 1 // white pawns attack upward
	if c == chess.Black {
		dir = -1
	}
	for _, df := range []int{-1, 1} {
		origin, ok := sqAt(f-df, r-dir)
		if !ok {
			continue
		}
		p := b.Piece(origin)
		if p != chess.NoPiece && p.Type() == chess.Pawn && p.Color() == c {
			return true
		}
	}
	return false
}

// defendedByPawn reports whether sq is defended by a friendly pawn of color c.
func defendedByPawn(b *chess.Board, sq chess.Square, c chess.Color) bool {
	return attackedByPawn(b, sq, c)
}

// undevelopedMinors counts knights and bishops still on their home squares.
func undevelopedMinors(b *chess.Board, c chess.Color) int {
	var homes []chess.Square
	if c == chess.White {
		homes = []chess.Square{
			chess.NewSquare(chess.FileB, chess.Rank1),
			chess.NewSquare(chess.FileC, chess.Rank1),
			chess.NewSquare(chess.FileF, chess.Rank1),
			chess.NewSquare(chess.FileG, chess.Rank1),
		}
	} else {
		homes = []chess.Square{
			chess.NewSquare(chess.FileB, chess.Rank8),
			chess.NewSquare(chess.FileC, chess.Rank8),
			chess.NewSquare(chess.FileF, chess.Rank8),
			chess.NewSquare(chess.FileG, chess.Rank8),
		}
	}
	n := 0
	for _, sq := range homes {
		p := b.Piece(sq)
		if p != chess.NoPiece && p.Color() == c && (p.Type() == chess.Knight || p.Type() == chess.Bishop) {
			n++
		}
	}
	return n
}

// shieldPawns counts own pawns on the three squares directly in front of the
// king's file (the classic pawn shield), one rank toward the enemy.
func shieldPawns(b *chess.Board, king chess.Square) int {
	f, r := fr(king)
	p := b.Piece(king)
	if p == chess.NoPiece || p.Type() != chess.King {
		return 0
	}
	dir := 1
	if p.Color() == chess.Black {
		dir = -1
	}
	n := 0
	for df := -1; df <= 1; df++ {
		sq, ok := sqAt(f+df, r+dir)
		if !ok {
			continue
		}
		q := b.Piece(sq)
		if q != chess.NoPiece && q.Type() == chess.Pawn && q.Color() == p.Color() {
			n++
		}
	}
	return n
}

// squareColor returns 0/1 for the two board colors (0 = dark, 1 = light).
func squareColor(s chess.Square) int {
	f, r := fr(s)
	return (f + r) % 2
}
