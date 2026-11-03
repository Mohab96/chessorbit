package analysis

import (
	"sort"
	"strings"

	"github.com/notnil/chess"
)

// Tag name constants. These strings are user-visible and power the weakness
// profile and the training theme mapping (internal/train). Rename with care.
const (
	TagMissedMate       = "missed mate"
	TagHangingPiece     = "hanging piece"
	TagFork             = "fork"
	TagPin              = "pin"
	TagSkewer           = "skewer"
	TagDiscoveredAttack = "discovered attack"
	TagBackRank         = "back rank weakness"
	TagKingSafety       = "king safety"
	TagOutpost          = "outpost"
	TagIsolatedPawns    = "pawns: isolated"
	TagDoubledPawns     = "pawns: doubled"
	TagBackwardPawns    = "pawns: backward"
	TagTrappedPiece     = "trapped piece"
	TagRookActivation   = "rook activation"
	TagTempoLoss        = "tempo loss"
	TagDevelopmentLag   = "development lag"
	TagTimePressure     = "time pressure"
	TagCalculation      = "calculation"
)

// One critical moment represents one of these events. Successes feed the
// strengths profile; mistakes and missed opportunities feed the weakness
// profile and training. They are never mixed.
const (
	EventSuccess           = "success"
	EventMistake           = "mistake"
	EventMissedOpportunity = "missed_opportunity"

	ResponsibleUser     = "user"
	ResponsibleOpponent = "opponent"

	SeveritySuccess    = "success"
	SeverityInaccuracy = "inaccuracy"
	SeverityMistake    = "mistake"
	SeverityBlunder    = "blunder"
)

// TagPriority orders tags for choosing the single tag on a moment (first
// match wins). Tunable.
var TagPriority = []string{
	TagMissedMate, TagHangingPiece, TagFork, TagPin, TagSkewer, TagDiscoveredAttack,
	TagBackRank, TagKingSafety, TagIsolatedPawns, TagDoubledPawns, TagBackwardPawns,
	TagTrappedPiece, TagRookActivation, TagOutpost, TagTempoLoss, TagDevelopmentLag,
	TagTimePressure, TagCalculation,
}

// SuccessTagPriority orders the tags a positive event can carry.
var SuccessTagPriority = []string{
	TagFork, TagDiscoveredAttack, TagPin, TagSkewer, TagHangingPiece, TagBackRank,
	TagKingSafety, TagOutpost, TagRookActivation, TagDevelopmentLag,
}

// TacticalTags marks the tags that make a moment type "tactical".
var TacticalTags = map[string]bool{
	TagMissedMate: true, TagHangingPiece: true, TagFork: true, TagPin: true,
	TagSkewer: true, TagDiscoveredAttack: true, TagBackRank: true,
}

// TagDecision is the single concept attached to a critical moment, plus the
// direction of the event. It is the contract the database and UI receive.
type TagDecision struct {
	Tag        string
	EventType  string
	Severity   string
	EvalImpact int
}

// TagContext carries everything the detectors need about one critical move.
// All positions are chess.Position values; nil fields mean "not available".
type TagContext struct {
	Before     *chess.Position // position before the played move
	After      *chess.Position // after the played move
	PlayedMove *chess.Move
	Mover      chess.Color
	BestMove   *chess.Move     // engine best move at Before (nil if unknown)
	BestAfter  *chess.Position // position after best move (nil if best == played)
	Phase      string
	Clock      *int
	MissedMate bool
	MateInN    int
	// Did the mover move a piece of this type earlier in the game? (tempo loss)
	PieceTypeMovedBefore bool
}

// DetectTags runs every applicable detector and returns a deduplicated,
// alphabetically sorted tag list.
func DetectTags(tc *TagContext) []string {
	set := map[string]bool{}

	if tc.Clock != nil && *tc.Clock < TimePressureSeconds {
		set[TagTimePressure] = true
	}
	if tc.MissedMate {
		set[TagMissedMate] = true
	}
	if tc.After != nil {
		for _, t := range punishTags(tc.After, tc.Mover) {
			set[t] = true
		}
	}
	if tc.BestAfter != nil && tc.BestMove != nil &&
		(tc.PlayedMove == nil || uciOf(tc.BestMove) != uciOf(tc.PlayedMove)) {
		for _, t := range missedTags(tc) {
			set[t] = true
		}
	}
	for _, t := range structuralTags(tc) {
		set[t] = true
	}

	out := make([]string, 0, len(set))
	for t := range set {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// PrimaryTag returns the highest-priority tag, or nil.
func PrimaryTag(tags []string) *string {
	for _, p := range TagPriority {
		for _, t := range tags {
			if t == p {
				v := p
				return &v
			}
		}
	}
	return nil
}

// ClassifyEvent chooses exactly one tag and one event direction for a
// critical move. Concrete tactical candidates outrank structural ones, and a
// missed opportunity is only chosen when the engine's better move actually
// executed the concept. If no detector fires, the move is still tagged
// (time pressure or calculation) so every stored moment has one concept.
func ClassifyEvent(tc *TagContext, cpLoss int) TagDecision {
	missed := map[string]bool{}
	if tc.MissedMate {
		missed[TagMissedMate] = true
	}
	if tc.BestAfter != nil && tc.BestMove != nil &&
		(tc.PlayedMove == nil || uciOf(tc.BestMove) != uciOf(tc.PlayedMove)) {
		for _, tag := range missedTags(tc) {
			missed[tag] = true
		}
	}

	mistakes := map[string]bool{}
	if tc.After != nil {
		for _, tag := range punishTags(tc.After, tc.Mover) {
			mistakes[tag] = true
		}
	}
	for _, tag := range structuralTags(tc) {
		mistakes[tag] = true
	}
	underTimePressure := tc.Clock != nil && *tc.Clock < TimePressureSeconds
	if underTimePressure {
		mistakes[TagTimePressure] = true
	}

	for _, tag := range TagPriority {
		if missed[tag] {
			return newDecision(tag, EventMissedOpportunity, cpLoss)
		}
		if mistakes[tag] {
			return newDecision(tag, EventMistake, cpLoss)
		}
	}

	// The fallback is intentionally a real concept, not an empty tag. A
	// critical calculation error is a weakness the user can train.
	return newDecision(TagCalculation, EventMistake, cpLoss)
}

// SuccessTag returns the single concept the played move executed, or "" when
// the move was not a positive tactical event.
func SuccessTag(tc *TagContext) string {
	if tc.Before == nil || tc.After == nil || tc.PlayedMove == nil {
		return ""
	}
	set := map[string]bool{}
	to := tc.PlayedMove.S2()
	opp := tc.Mover.Other()
	b := tc.After.Board()

	if detectFork(tc.After, to, opp) {
		set[TagFork] = true
	}
	if tag := detectPinSkewer(tc.After, to, opp); tag != "" {
		set[tag] = true
	}
	if detectDiscovered(tc.After, tc.PlayedMove, tc.Mover) {
		set[TagDiscoveredAttack] = true
	}
	if tc.PlayedMove.HasTag(chess.Capture) {
		bb := tc.Before.Board()
		if p := bb.Piece(to); p != chess.NoPiece && p.Type() != chess.King &&
			pieceValue(p.Type()) >= 3 && captureWinsMaterial(bb, tc.PlayedMove.S1(), to) {
			set[TagHangingPiece] = true
		}
	}
	if p := b.Piece(to); p != chess.NoPiece &&
		(p.Type() == chess.Knight || p.Type() == chess.Bishop) &&
		isOutpostSquare(b, to, tc.Mover) {
		set[TagOutpost] = true
	}
	if backRankWeak(b, opp) && (tc.Before == nil || !backRankWeak(tc.Before.Board(), opp)) {
		set[TagBackRank] = true
	}
	if tc.PlayedMove.HasTag(chess.KingSideCastle) || tc.PlayedMove.HasTag(chess.QueenSideCastle) {
		set[TagKingSafety] = true
	}
	fromPiece := tc.Before.Board().Piece(tc.PlayedMove.S1())
	if tc.Phase == "opening" && fromPiece != chess.NoPiece &&
		(fromPiece.Type() == chess.Knight || fromPiece.Type() == chess.Bishop) &&
		isHomeRank(tc.PlayedMove.S1(), tc.Mover) && !isHomeRank(to, tc.Mover) {
		set[TagDevelopmentLag] = true
	}
	if fromPiece != chess.NoPiece && fromPiece.Type() == chess.Rook {
		file, _ := fr(to)
		if !fileClosed(b, file) {
			set[TagRookActivation] = true
		}
	}
	for _, tag := range SuccessTagPriority {
		if set[tag] {
			return tag
		}
	}
	return ""
}

func isHomeRank(square chess.Square, color chess.Color) bool {
	_, rank := fr(square)
	if color == chess.White {
		return rank == 0
	}
	return rank == 7
}

// SuccessDecision wraps a positive event in the same contract used by the
// rest of the pipeline. The impact is a positive evaluation gain.
func SuccessDecision(tag string, evalGain int) TagDecision {
	if evalGain < 0 {
		evalGain = 0
	}
	if evalGain > CpLossCap {
		evalGain = CpLossCap
	}
	return TagDecision{Tag: tag, EventType: EventSuccess, Severity: SeveritySuccess, EvalImpact: evalGain}
}

// SeverityFor maps a centipawn loss onto the user-facing severity label.
func SeverityFor(cpLoss int) string {
	switch {
	case cpLoss >= 300:
		return SeverityBlunder
	case cpLoss >= 150:
		return SeverityMistake
	default:
		return SeverityInaccuracy
	}
}

func newDecision(tag, eventType string, cpLoss int) TagDecision {
	impact := maxInt(cpLoss, 0)
	impact = minInt(impact, CpLossCap)
	return TagDecision{Tag: tag, EventType: eventType, Severity: SeverityFor(cpLoss), EvalImpact: impact}
}

// ---- "conceded" detectors: the played move lets the opponent exploit X ----

func punishTags(after *chess.Position, mover chess.Color) []string {
	opp := mover.Other()
	b := after.Board()
	var tags []string

	// A piece of the mover worth >= 3 can be captured profitably.
	if opponentCaptureWins(b, opp, 3) {
		tags = append(tags, TagHangingPiece)
	}

	// Look one opponent reply deep for forks / pins / skewers.
	haveFork, havePin, haveSkewer := false, false, false
	for _, om := range after.ValidMoves() {
		if haveFork && havePin && haveSkewer {
			break
		}
		next := after.Update(om)
		to := om.S2()
		if !haveFork && detectFork(next, to, mover) {
			haveFork = true
		}
		if !havePin || !haveSkewer {
			switch detectPinSkewer(next, to, mover) {
			case "pin":
				havePin = true
			case "skewer":
				haveSkewer = true
			}
		}
	}
	if haveFork {
		tags = append(tags, TagFork)
	}
	if havePin {
		tags = append(tags, TagPin)
	}
	if haveSkewer {
		tags = append(tags, TagSkewer)
	}

	if backRankWeak(b, mover) {
		tags = append(tags, TagBackRank)
	}
	return tags
}

// ---- "missed" detectors: what the best move would have achieved ----

func missedTags(tc *TagContext) []string {
	var tags []string
	b := tc.BestAfter.Board()
	to := tc.BestMove.S2()
	opp := tc.Mover.Other()

	if detectFork(tc.BestAfter, to, opp) {
		tags = append(tags, TagFork)
	}
	if t := detectPinSkewer(tc.BestAfter, to, opp); t != "" {
		tags = append(tags, t)
	}
	if detectDiscovered(tc.BestAfter, tc.BestMove, tc.Mover) {
		tags = append(tags, TagDiscoveredAttack)
	}
	// best move wins a hanging piece worth >= 3
	if tc.BestMove.HasTag(chess.Capture) && tc.Before != nil {
		bb := tc.Before.Board()
		if p := bb.Piece(to); p != chess.NoPiece && pieceValue(p.Type()) >= 3 {
			if captureWinsMaterial(bb, tc.BestMove.S1(), to) {
				tags = append(tags, TagHangingPiece)
			}
		}
	}
	// best move places a minor piece on an outpost
	if p := b.Piece(to); p != chess.NoPiece &&
		(p.Type() == chess.Knight || p.Type() == chess.Bishop) &&
		isOutpostSquare(b, to, tc.Mover) {
		tags = append(tags, TagOutpost)
	}
	// opponent's back rank would be weak after the best move
	if backRankWeak(b, opp) {
		tags = append(tags, TagBackRank)
	}
	return tags
}

// ---- static / structural detectors ----

func structuralTags(tc *TagContext) []string {
	var tags []string
	b := tc.After.Board()

	if tc.Phase == "opening" {
		// A capture never loses tempo, and "you're behind in development"
		// only matters when it is actually your problem (>= 3 minors at
		// home) and not merely true of both sides.
		isCapture := tc.PlayedMove != nil && tc.PlayedMove.HasTag(chess.Capture)
		if !isCapture {
			if tc.PieceTypeMovedBefore {
				tags = append(tags, TagTempoLoss)
			}
			undMe := undevelopedMinors(b, tc.Mover)
			if undMe >= 3 && undMe >= undevelopedMinors(b, tc.Mover.Other())+2 {
				tags = append(tags, TagDevelopmentLag)
			}
		}
	}
	if tc.Phase == "middlegame" {
		if ks, ok := kingSquare(b, tc.Mover); ok && shieldPawns(b, ks) <= 1 {
			tags = append(tags, TagKingSafety)
		}
	}

	if tc.Before != nil {
		tags = append(tags, pawnStructureChanges(tc.Before.Board(), b, tc.Mover)...)
	}

	if tc.PlayedMove != nil {
		to := tc.PlayedMove.S2()
		p := b.Piece(to)
		if p != chess.NoPiece {
			if (p.Type() == chess.Knight || p.Type() == chess.Bishop) &&
				len(safeDestinations(b, to, tc.Mover)) == 0 {
				tags = append(tags, TagTrappedPiece)
			}
			if p.Type() == chess.Rook {
				df, _ := fr(to)
				if fileClosed(b, df) && existsOpenFileFor(b, tc.Mover) {
					tags = append(tags, TagRookActivation)
				}
			}
		}
	}
	return tags
}

// ---- individual tactic detectors ----

// detectFork checks whether the piece on `from` attacks >= 2 valuable enemy
// pieces, or the king + at least one valuable piece, and can capture at least
// one non-king target without an immediate legal recapture.
func detectFork(pos *chess.Position, from chess.Square, victim chess.Color) bool {
	b := pos.Board()
	p := b.Piece(from)
	if p == chess.NoPiece {
		return false
	}
	valuableTargets := make([]chess.Square, 0, 2)
	attacksKing := false
	for _, t := range attacksFrom(b, from) {
		v := b.Piece(t)
		if v == chess.NoPiece || v.Color() != victim {
			continue
		}
		switch {
		case v.Type() == chess.King:
			attacksKing = true
		case pieceValue(v.Type()) >= 3:
			valuableTargets = append(valuableTargets, t)
		}
	}
	if !(len(valuableTargets) >= 2 || (attacksKing && len(valuableTargets) >= 1)) {
		return false
	}
	for _, target := range valuableTargets {
		if safeForkCapture(pos, from, target, p.Color()) {
			return true
		}
	}
	return false
}

// safeForkCapture checks the hypothetical next capture by the forking piece.
// The position is replayed with the attacker to move, then the defender's
// legal replies are checked for an immediate capture of that piece.
func safeForkCapture(pos *chess.Position, from, target chess.Square, attacker chess.Color) bool {
	fields := strings.Fields(pos.String())
	if len(fields) < 2 {
		return false
	}
	if attacker == chess.White {
		fields[1] = "w"
	} else {
		fields[1] = "b"
	}
	fenOpt, err := chess.FEN(strings.Join(fields, " "))
	if err != nil {
		return false
	}
	attackerPos := chess.NewGame(fenOpt).Position()
	var capture *chess.Position
	for _, move := range attackerPos.ValidMoves() {
		if move.S1() == from && move.S2() == target && move.HasTag(chess.Capture) {
			capture = attackerPos.Update(move)
			break
		}
	}
	if capture == nil {
		return false
	}

	fields = strings.Fields(capture.String())
	if len(fields) < 2 {
		return false
	}
	if attacker == chess.White {
		fields[1] = "b"
	} else {
		fields[1] = "w"
	}
	fenOpt, err = chess.FEN(strings.Join(fields, " "))
	if err != nil {
		return false
	}
	defenderPos := chess.NewGame(fenOpt).Position()
	for _, reply := range defenderPos.ValidMoves() {
		if reply.S2() == target && reply.HasTag(chess.Capture) {
			return false
		}
	}
	return true
}

// detectPinSkewer scans the rays of the slider on `from` for an enemy piece
// shielded from a more valuable enemy piece (pin) or a valuable piece whose
// flight exposes another (skewer).
func detectPinSkewer(pos *chess.Position, from chess.Square, victim chess.Color) string {
	b := pos.Board()
	p := b.Piece(from)
	if p == chess.NoPiece {
		return ""
	}
	var dirs []delta
	switch p.Type() {
	case chess.Rook:
		dirs = rookDirs
	case chess.Bishop:
		dirs = bishopDirs
	case chess.Queen:
		dirs = append(append([]delta{}, rookDirs...), bishopDirs...)
	default:
		return ""
	}
	f, r := fr(from)
	for _, d := range dirs {
		var first, second *chess.Square
		cf, cr := f+d.df, r+d.dr
		for {
			t, ok := sqAt(cf, cr)
			if !ok {
				break
			}
			piece := b.Piece(t)
			if piece != chess.NoPiece {
				if piece.Color() != victim {
					break // own piece of the attacker blocks the line
				}
				if first == nil {
					first = &t
				} else {
					second = &t
					break
				}
			}
			cf += d.df
			cr += d.dr
		}
		if first == nil || second == nil {
			continue
		}
		v1 := pieceValue(b.Piece(*first).Type())
		v2 := pieceValue(b.Piece(*second).Type())
		firstIsKing := b.Piece(*first).Type() == chess.King
		secondIsKing := b.Piece(*second).Type() == chess.King

		// Precision rules: pins/skewers only count when real value is at
		// stake. Pinning a pawn (or exposing a pawn behind the king) is
		// noise; equal-value alignments are even trades.
		switch {
		case firstIsKing:
			if v2 >= 3 {
				return "skewer" // check forces the king away, exposing a piece
			}
		case secondIsKing:
			if v1 >= 3 {
				return "pin"
			}
		case v1 >= 3 && v2 >= 3 && v1 < v2:
			return "pin"
		case v1 >= 3 && v2 >= 3 && v1 > v2:
			return "skewer"
		}
	}
	return ""
}

// detectDiscovered checks whether the moved piece vacated a line between a
// friendly slider and a valuable enemy target.
func detectDiscovered(after *chess.Position, move *chess.Move, mover chess.Color) bool {
	b := after.Board()
	from := move.S1()
	for _, s := range allSquares() {
		sp := b.Piece(s)
		if sp == chess.NoPiece || sp.Color() != mover || s == move.S2() {
			continue
		}
		if sp.Type() != chess.Bishop && sp.Type() != chess.Rook && sp.Type() != chess.Queen {
			continue
		}
		if rayHitsThrough(b, s, from, mover.Other()) {
			return true
		}
	}
	return false
}

// rayHitsThrough: does the slider's (empty) ray pass through `through` and
// then hit an enemy piece worth >= 3 (or the king)?
func rayHitsThrough(b *chess.Board, slider, through chess.Square, victim chess.Color) bool {
	sp := b.Piece(slider)
	if sp == chess.NoPiece {
		return false
	}
	var dirs []delta
	switch sp.Type() {
	case chess.Rook:
		dirs = rookDirs
	case chess.Bishop:
		dirs = bishopDirs
	case chess.Queen:
		dirs = append(append([]delta{}, rookDirs...), bishopDirs...)
	default:
		return false
	}
	f, r := fr(slider)
	tf, tr := fr(through)
	for _, d := range dirs {
		// walk towards `through`
		cf, cr := f+d.df, r+d.dr
		found := false
		for {
			t, ok := sqAt(cf, cr)
			if !ok {
				break
			}
			if t == through {
				found = true
				break
			}
			if b.Piece(t) != chess.NoPiece {
				break
			}
			cf += d.df
			cr += d.dr
		}
		if !found {
			continue
		}
		// continue beyond `through`
		cf, cr = tf+d.df, tr+d.dr
		for {
			t, ok := sqAt(cf, cr)
			if !ok {
				break
			}
			p := b.Piece(t)
			if p != chess.NoPiece {
				if p.Color() == victim && (pieceValue(p.Type()) >= 3 || p.Type() == chess.King) {
					return true
				}
				break
			}
			cf += d.df
			cr += d.dr
		}
	}
	return false
}

// backRankWeak: king on its home rank with all three pawn-rank squares in
// front blocked by own pieces, and an enemy queen/rook hitting that rank.
// (The lateral flight squares are assumed covered by that same heavy piece
// once it lands on the rank — this is the classic back-rank pattern.)
func backRankWeak(b *chess.Board, victim chess.Color) bool {
	k, ok := kingSquare(b, victim)
	if !ok {
		return false
	}
	f, r := fr(k)
	homeRank := 0
	if victim == chess.Black {
		homeRank = 7
	}
	if r != homeRank {
		return false
	}
	forward := 1
	if victim == chess.Black {
		forward = -1
	}
	for df := -1; df <= 1; df++ {
		sq, ok := sqAt(f+df, r+forward)
		if !ok {
			return false // king on the edge can sidestep
		}
		if b.Piece(sq) == chess.NoPiece {
			return false
		}
	}
	attacker := victim.Other()
	for _, sq := range allSquares() {
		p := b.Piece(sq)
		if p == chess.NoPiece || p.Color() != attacker {
			continue
		}
		if p.Type() != chess.Queen && p.Type() != chess.Rook {
			continue
		}
		for _, t := range attacksFrom(b, sq) {
			if _, tr := fr(t); tr == homeRank {
				return true
			}
		}
	}
	return false
}

// isOutpostSquare: in the opponent's half, not attackable by enemy pawns,
// defended by a friendly pawn.
func isOutpostSquare(b *chess.Board, sq chess.Square, mover chess.Color) bool {
	f, r := fr(sq)
	inOppHalf := (mover == chess.White && r >= 4) || (mover == chess.Black && r <= 3)
	if !inOppHalf {
		return false
	}
	_ = f
	if attackedByPawn(b, sq, mover.Other()) {
		return false
	}
	return defendedByPawn(b, sq, mover)
}

// ---- pawn structure helpers ----

func pawnStructureChanges(before, after *chess.Board, c chess.Color) []string {
	var out []string
	pcB := pawnCountsPerFile(before, c)
	pcA := pawnCountsPerFile(after, c)
	for f, n := range pcA {
		if n >= 2 && pcB[f] < 2 {
			out = append(out, TagDoubledPawns)
			break
		}
	}
	if isolatedCount(after, c) > isolatedCount(before, c) {
		out = append(out, TagIsolatedPawns)
	}
	if backwardCount(after, c) > backwardCount(before, c) {
		out = append(out, TagBackwardPawns)
	}
	return out
}

func isolatedCount(b *chess.Board, c chess.Color) int {
	pc := pawnCountsPerFile(b, c)
	n := 0
	for f, cnt := range pc {
		if cnt == 0 {
			continue
		}
		left := f > 0 && pc[f-1] > 0
		right := f < 7 && pc[f+1] > 0
		if !left && !right {
			n += cnt
		}
	}
	return n
}

func backwardCount(b *chess.Board, c chess.Color) int {
	dir := 1
	if c == chess.Black {
		dir = -1
	}
	n := 0
	for _, sq := range allSquares() {
		p := b.Piece(sq)
		if p == chess.NoPiece || p.Type() != chess.Pawn || p.Color() != c {
			continue
		}
		f, r := fr(sq)
		supported := false
		for df := -1; df <= 1; df += 2 {
			nf := f + df
			if nf < 0 || nf > 7 {
				continue
			}
			for rr := 0; rr < 8; rr++ {
				q := b.Piece(chess.NewSquare(chess.File(nf), chess.Rank(rr)))
				if q != chess.NoPiece && q.Type() == chess.Pawn && q.Color() == c && dir*(rr-r) <= 0 {
					supported = true
				}
			}
		}
		if !supported {
			if adv, ok := sqAt(f, r+dir); ok && attackedByPawn(b, adv, c.Other()) {
				n++
			}
		}
	}
	return n
}

// safeDestinations returns pseudo-moves of the piece on `from` that land on
// squares where the piece is not immediately vulnerable.
func safeDestinations(b *chess.Board, from chess.Square, c chess.Color) []chess.Square {
	var out []chess.Square
	p := b.Piece(from)
	if p == chess.NoPiece {
		return out
	}
	v := pieceValue(p.Type())
	for _, t := range attacksFrom(b, from) {
		q := b.Piece(t)
		if q != chess.NoPiece && q.Color() == c {
			continue
		}
		if attackedByPawn(b, t, c.Other()) {
			continue
		}
		unsafe := false
		for _, a := range attackersTo(b, t, c.Other()) {
			if pieceValue(b.Piece(a).Type()) < v {
				unsafe = true
				break
			}
		}
		if len(attackersTo(b, t, c.Other())) > len(attackersTo(b, t, c))+1 {
			unsafe = true
		}
		if !unsafe {
			out = append(out, t)
		}
	}
	return out
}

// fileClosed: both sides have at least one pawn on the file.
func fileClosed(b *chess.Board, f int) bool {
	white, black := false, false
	for r := 0; r < 8; r++ {
		p := b.Piece(chess.NewSquare(chess.File(f), chess.Rank(r)))
		if p != chess.NoPiece && p.Type() == chess.Pawn {
			if p.Color() == chess.White {
				white = true
			} else {
				black = true
			}
		}
	}
	return white && black
}

// existsOpenFileFor: some file where color c has no pawns (open or semi-open).
func existsOpenFileFor(b *chess.Board, c chess.Color) bool {
	for f := 0; f < 8; f++ {
		hasOwn := false
		for r := 0; r < 8; r++ {
			p := b.Piece(chess.NewSquare(chess.File(f), chess.Rank(r)))
			if p != chess.NoPiece && p.Type() == chess.Pawn && p.Color() == c {
				hasOwn = true
				break
			}
		}
		if !hasOwn {
			return true
		}
	}
	return false
}

// uciOf renders a move as UCI (e.g. "e2e4", "e7e8q").
func uciOf(m *chess.Move) string {
	if m == nil {
		return ""
	}
	s := m.S1().String() + m.S2().String()
	if m.Promo() != chess.NoPieceType {
		name := m.Promo().String()
		if name != "" {
			s += string(name[0] | 0x20) // lowercase first letter: Queen → q
		}
	}
	return s
}
