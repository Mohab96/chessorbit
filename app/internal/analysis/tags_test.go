package analysis

import (
	"testing"

	"github.com/notnil/chess"
)

// ---- helpers ----

func posFromFEN(t *testing.T, fen string) *chess.Position {
	t.Helper()
	opt, err := chess.FEN(fen)
	if err != nil {
		t.Fatalf("bad FEN %q: %v", fen, err)
	}
	return chess.NewGame(opt).Position()
}

func moveFromUCI(t *testing.T, pos *chess.Position, uci string) *chess.Move {
	t.Helper()
	for _, m := range pos.ValidMoves() {
		if uciOf(m) == uci {
			return m
		}
	}
	t.Fatalf("move %s is not legal in position %s", uci, pos.String())
	return nil
}

func sq(t *testing.T, s string) chess.Square {
	t.Helper()
	if len(s) != 2 {
		t.Fatalf("bad square %q", s)
	}
	return chess.NewSquare(chess.File(s[0]-'a'), chess.Rank(s[1]-'1'))
}

// ctxAfter builds a TagContext from a FEN + the played move in UCI.
func ctxAfter(t *testing.T, fen, uci string) *TagContext {
	t.Helper()
	before := posFromFEN(t, fen)
	m := moveFromUCI(t, before, uci)
	after := before.Update(m)
	return &TagContext{
		Before:     before,
		After:      after,
		PlayedMove: m,
		Mover:      before.Turn(),
	}
}

func hasTag(tags []string, tag string) bool {
	for _, x := range tags {
		if x == tag {
			return true
		}
	}
	return false
}

func intPtr(v int) *int { return &v }

// ---- flag-style tags ----

func TestTagMissedMateFlag(t *testing.T) {
	tc := ctxAfter(t, "7k/8/8/8/8/8/8/K5Q1 w - - 0 1", "g1g7")
	tc.Phase = "endgame"
	tc.MissedMate = true
	tc.MateInN = 2
	if tags := DetectTags(tc); !hasTag(tags, TagMissedMate) {
		t.Errorf("tags = %v, want %q", tags, TagMissedMate)
	}

	tc.MissedMate = false
	if tags := DetectTags(tc); hasTag(tags, TagMissedMate) {
		t.Errorf("tags = %v, should not contain %q", tags, TagMissedMate)
	}
}

func TestTagTimePressure(t *testing.T) {
	tc := ctxAfter(t, "7k/8/8/8/8/8/8/K5Q1 w - - 0 1", "g1g7")
	tc.Phase = "endgame"
	tc.Clock = intPtr(30)
	if tags := DetectTags(tc); !hasTag(tags, TagTimePressure) {
		t.Errorf("tags = %v, want %q at 30s", tags, TagTimePressure)
	}

	tc.Clock = intPtr(3600)
	if tags := DetectTags(tc); hasTag(tags, TagTimePressure) {
		t.Errorf("tags = %v, should not contain %q at 3600s", tags, TagTimePressure)
	}
}

// ---- "conceded" detectors ----

func TestTagHangingPiece(t *testing.T) {
	// The white knight on c3 is undefended and Black's b4 pawn can take it.
	tc := ctxAfter(t, "4k3/8/8/8/1p6/2N5/8/4K3 w - - 0 1", "e1d1")
	tc.Phase = "middlegame"
	if tags := DetectTags(tc); !hasTag(tags, TagHangingPiece) {
		t.Errorf("tags = %v, want %q (knight on c3 is capturable by the b4 pawn)", tags, TagHangingPiece)
	}

	// Nothing valuable is capturable: the only capture is a pawn.
	tc = ctxAfter(t, "4k3/8/8/3q4/3P4/8/8/4K3 w - - 0 1", "e1f1")
	tc.Phase = "middlegame"
	if tags := DetectTags(tc); hasTag(tags, TagHangingPiece) {
		t.Errorf("tags = %v, should not contain %q (only a pawn was capturable)", tags, TagHangingPiece)
	}
}

func TestTagFork(t *testing.T) {
	// Black knight on d5 attacks both the white king (b4) and queen (c7).
	pos := posFromFEN(t, "8/2Q5/8/3n4/1K6/8/8/6k1 w - - 0 1")
	if !detectFork(pos, sq(t, "d5"), chess.White) {
		t.Errorf("detectFork(d5) = false, want true (king + queen)")
	}

	// Knight attacks the king and a pawn only: not a fork worth tagging.
	pos = posFromFEN(t, "8/8/8/3n4/1K6/2P5/8/6k1 w - - 0 1")
	if detectFork(pos, sq(t, "d5"), chess.White) {
		t.Errorf("detectFork(d5) = true, want false (king + pawn is not enough)")
	}
}

func TestTagPinSkewer(t *testing.T) {
	tests := []struct {
		name string
		fen  string
		from string
		want string
	}{
		{
			name: "knight pinned to king",
			fen:  "4k3/3n4/8/1B6/8/8/8/4K3 w - - 0 1",
			from: "b5",
			want: "pin",
		},
		{
			name: "pawns are never pinned",
			fen:  "4k3/3p4/8/1B6/8/8/8/4K3 w - - 0 1",
			from: "b5",
			want: "",
		},
		{
			name: "equal value alignment is not a pin",
			fen:  "4b2k/3n4/8/1B6/8/8/8/4K3 w - - 0 1",
			from: "b5",
			want: "",
		},
		{
			name: "king in front, queen behind: skewer",
			fen:  "q7/8/8/8/k7/8/8/R3K3 w - - 0 1",
			from: "a1",
			want: "skewer",
		},
		{
			name: "king in front, pawn behind is noise",
			fen:  "p7/8/8/8/k7/8/8/R3K3 w - - 0 1",
			from: "a1",
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pos := posFromFEN(t, tt.fen)
			if got := detectPinSkewer(pos, sq(t, tt.from), chess.Black); got != tt.want {
				t.Errorf("detectPinSkewer(%s) = %q, want %q", tt.from, got, tt.want)
			}
		})
	}
}

func TestTagDiscoveredAttack(t *testing.T) {
	// The missed best move: the bishop leaves d3 and the d1 rook now hits the
	// d7 queen through d3.
	before := posFromFEN(t, "4k3/3q4/8/8/8/3B4/8/3RK3 w - - 0 1")
	played := moveFromUCI(t, before, "e1f1")
	best := moveFromUCI(t, before, "d3e2")
	tc := &TagContext{
		Before:     before,
		After:      before.Update(played),
		PlayedMove: played,
		Mover:      chess.White,
		BestMove:   best,
		BestAfter:  before.Update(best),
		Phase:      "middlegame",
	}
	if tags := DetectTags(tc); !hasTag(tags, TagDiscoveredAttack) {
		t.Errorf("tags = %v, want %q", tags, TagDiscoveredAttack)
	}

	// Same missed move with no target behind d3.
	before = posFromFEN(t, "4k3/8/8/8/8/3B4/8/3RK3 w - - 0 1")
	played = moveFromUCI(t, before, "e1f1")
	best = moveFromUCI(t, before, "d3e2")
	tc = &TagContext{
		Before:     before,
		After:      before.Update(played),
		PlayedMove: played,
		Mover:      chess.White,
		BestMove:   best,
		BestAfter:  before.Update(best),
		Phase:      "middlegame",
	}
	if tags := DetectTags(tc); hasTag(tags, TagDiscoveredAttack) {
		t.Errorf("tags = %v, should not contain %q", tags, TagDiscoveredAttack)
	}
}

func TestTagBackRankWeak(t *testing.T) {
	// King g8 behind f7/g7/h7 with a white rook hitting the 8th rank.
	b := posFromFEN(t, "R5k1/5ppp/8/8/8/8/8/4K3 b - - 0 1").Board()
	if !backRankWeak(b, chess.Black) {
		t.Error("backRankWeak = false, want true (rook on the rank)")
	}

	// h-pawn advanced: there is a flight square.
	b = posFromFEN(t, "R5k1/5pp1/7p/8/8/8/8/4K3 b - - 0 1").Board()
	if backRankWeak(b, chess.Black) {
		t.Error("backRankWeak = true, want false (h7 is empty)")
	}

	// Pawn shield intact but no heavy piece hits the rank.
	b = posFromFEN(t, "6k1/5ppp/8/8/8/8/8/4K3 w - - 0 1").Board()
	if backRankWeak(b, chess.Black) {
		t.Error("backRankWeak = true, want false (no attacker on the rank)")
	}
}

// ---- structural detectors ----

func TestTagKingSafety(t *testing.T) {
	// Middlegame, king on g1 with no pawn shield left.
	tc := ctxAfter(t, "4k3/8/8/8/8/8/5P2/6K1 w - - 0 1", "g1f1")
	tc.Phase = "middlegame"
	if tags := DetectTags(tc); !hasTag(tags, TagKingSafety) {
		t.Errorf("tags = %v, want %q (no shield pawns)", tags, TagKingSafety)
	}

	// Full shield: no tag.
	tc = ctxAfter(t, "4k3/8/8/8/8/8/5PPP/6K1 w - - 0 1", "g1h1")
	tc.Phase = "middlegame"
	if tags := DetectTags(tc); hasTag(tags, TagKingSafety) {
		t.Errorf("tags = %v, should not contain %q (shield intact)", tags, TagKingSafety)
	}
}

func TestTagOutpost(t *testing.T) {
	const fen = "rnbqkb1r/pp2pppp/5n2/3p4/3PP3/2N5/PPP2PPP/R1BQKBNR w KQkq - 0 5"
	before := posFromFEN(t, fen)
	played := moveFromUCI(t, before, "c1f4") // an alternative, non-outpost move
	best := moveFromUCI(t, before, "c3d5")   // knight to d5: supported, unassailable
	tc := &TagContext{
		Before:     before,
		After:      before.Update(played),
		PlayedMove: played,
		Mover:      chess.White,
		BestMove:   best,
		BestAfter:  before.Update(best),
		Phase:      "opening",
	}
	if tags := DetectTags(tc); !hasTag(tags, TagOutpost) {
		t.Errorf("tags = %v, want %q (Nd5 is a supported outpost)", tags, TagOutpost)
	}

	// Without the e4 pawn the knight on d5 is not defended by a pawn.
	const fenNoE4 = "rnbqkb1r/pp2pppp/5n2/3p4/3P4/2N5/PPP1PPPP/R1BQKBNR w KQkq - 0 5"
	before = posFromFEN(t, fenNoE4)
	played = moveFromUCI(t, before, "c1f4")
	best = moveFromUCI(t, before, "c3d5")
	tc = &TagContext{
		Before:     before,
		After:      before.Update(played),
		PlayedMove: played,
		Mover:      chess.White,
		BestMove:   best,
		BestAfter:  before.Update(best),
		Phase:      "opening",
	}
	if tags := DetectTags(tc); hasTag(tags, TagOutpost) {
		t.Errorf("tags = %v, should not contain %q (d5 is not pawn-defended)", tags, TagOutpost)
	}
}

func TestTagPawnStructureIsolated(t *testing.T) {
	// cxd3-style capture: capturing on b3 breaks the c/d pair and isolates d2.
	tc := ctxAfter(t, "4k3/8/8/8/8/1n6/2PP4/4K3 w - - 0 1", "c2b3")
	tc.Phase = "middlegame"
	if tags := DetectTags(tc); !hasTag(tags, TagIsolatedPawns) {
		t.Errorf("tags = %v, want %q (b3 and d2 are isolated)", tags, TagIsolatedPawns)
	}

	// b2-b3 keeps the c-pawn next to it: nothing is isolated.
	tc = ctxAfter(t, "4k3/8/8/8/8/8/1PP5/4K3 w - - 0 1", "b2b3")
	tc.Phase = "middlegame"
	if tags := DetectTags(tc); hasTag(tags, TagIsolatedPawns) {
		t.Errorf("tags = %v, should not contain %q", tags, TagIsolatedPawns)
	}
}

func TestTagPawnStructureDoubled(t *testing.T) {
	// exd5 doubles the d-pawns (d2 + d5).
	tc := ctxAfter(t, "4k3/8/8/3p4/4P3/8/3P4/4K3 w - - 0 1", "e4d5")
	tc.Phase = "middlegame"
	if tags := DetectTags(tc); !hasTag(tags, TagDoubledPawns) {
		t.Errorf("tags = %v, want %q", tags, TagDoubledPawns)
	}

	// d2-d3 keeps one pawn per file.
	tc = ctxAfter(t, "4k3/8/8/3p4/4P3/8/3P4/4K3 w - - 0 1", "d2d3")
	tc.Phase = "middlegame"
	if tags := DetectTags(tc); hasTag(tags, TagDoubledPawns) {
		t.Errorf("tags = %v, should not contain %q", tags, TagDoubledPawns)
	}
}

func TestTagPawnStructureBackward(t *testing.T) {
	// c4-c5 abandons d4; its advance square d5 is covered by the e6 pawn.
	tc := ctxAfter(t, "4k3/8/4p3/8/2PP4/8/8/4K3 w - - 0 1", "c4c5")
	tc.Phase = "middlegame"
	if tags := DetectTags(tc); !hasTag(tags, TagBackwardPawns) {
		t.Errorf("tags = %v, want %q", tags, TagBackwardPawns)
	}

	// With the black pawn on e7, d5 is not attacked: no new backward pawn.
	tc = ctxAfter(t, "4k3/4p3/8/8/2PP4/8/8/4K3 w - - 0 1", "c4c5")
	tc.Phase = "middlegame"
	if tags := DetectTags(tc); hasTag(tags, TagBackwardPawns) {
		t.Errorf("tags = %v, should not contain %q", tags, TagBackwardPawns)
	}
}

func TestTagTrappedPiece(t *testing.T) {
	// Knight lands on a8: b6 is covered by the a7 pawn and c7 by the rook,
	// bishop and knight (outnumbering the knight's own defense of c7).
	tc := ctxAfter(t, "1br1n2k/p1N5/8/8/8/8/8/4K3 w - - 0 1", "c7a8")
	tc.Phase = "endgame"
	if tags := DetectTags(tc); !hasTag(tags, TagTrappedPiece) {
		t.Errorf("tags = %v, want %q", tags, TagTrappedPiece)
	}

	// Without the bishop, c7 has a single attacker: the knight is fine.
	tc = ctxAfter(t, "2r4k/p1N5/8/8/8/8/8/4K3 w - - 0 1", "c7a8")
	tc.Phase = "endgame"
	if tags := DetectTags(tc); hasTag(tags, TagTrappedPiece) {
		t.Errorf("tags = %v, should not contain %q", tags, TagTrappedPiece)
	}
}

func TestTagRookActivation(t *testing.T) {
	// Rook lands on the closed d-file while the e-file is open for White.
	tc := ctxAfter(t, "4k3/8/8/3p4/8/8/PPPP1PPP/R5K1 w - - 0 1", "a1d1")
	tc.Phase = "middlegame"
	if tags := DetectTags(tc); !hasTag(tags, TagRookActivation) {
		t.Errorf("tags = %v, want %q (d-file closed, e-file open)", tags, TagRookActivation)
	}

	// Every file has a white pawn: no open file to prefer.
	tc = ctxAfter(t, "4k3/8/8/3p4/8/8/PPPPPPPP/R5K1 w - - 0 1", "a1d1")
	tc.Phase = "middlegame"
	if tags := DetectTags(tc); hasTag(tags, TagRookActivation) {
		t.Errorf("tags = %v, should not contain %q (no open file)", tags, TagRookActivation)
	}
}

func TestTagTempoLossAndDevelopment(t *testing.T) {
	// Non-capturing second move by the same piece type in the opening.
	tc := ctxAfter(t, "4k3/8/8/8/8/8/8/3RK3 w - - 0 1", "d1d4")
	tc.Phase = "opening"
	tc.PieceTypeMovedBefore = true
	if tags := DetectTags(tc); !hasTag(tags, TagTempoLoss) {
		t.Errorf("tags = %v, want %q", tags, TagTempoLoss)
	}

	// The same situation, but the move is a capture: never a tempo loss.
	tc = ctxAfter(t, "4k3/8/8/8/8/8/3p4/3RK3 w - - 0 1", "d1d2")
	tc.Phase = "opening"
	tc.PieceTypeMovedBefore = true
	if tags := DetectTags(tc); hasTag(tags, TagTempoLoss) {
		t.Errorf("tags = %v, should not contain %q (captures gain material, not tempo)", tags, TagTempoLoss)
	}

	// White has all four minors home while Black developed two.
	tc = ctxAfter(t, "r2qkbnr/pppppppp/2n5/8/6b1/8/PPPPPPPP/RNBQKBNR w KQkq - 0 3", "d2d3")
	tc.Phase = "opening"
	if tags := DetectTags(tc); !hasTag(tags, TagDevelopmentLag) {
		t.Errorf("tags = %v, want %q", tags, TagDevelopmentLag)
	}

	// White already developed a knight: no longer a "lag".
	tc = ctxAfter(t, "r2qkbnr/pppppppp/2n5/8/6b1/2N5/PPPPPPPP/R1BQKBNR w KQkq - 0 3", "d2d3")
	tc.Phase = "opening"
	if tags := DetectTags(tc); hasTag(tags, TagDevelopmentLag) {
		t.Errorf("tags = %v, should not contain %q", tags, TagDevelopmentLag)
	}
}

func TestPrimaryTagPriority(t *testing.T) {
	tags := []string{TagTempoLoss, TagPin, TagMissedMate}
	p := PrimaryTag(tags)
	if p == nil || *p != TagMissedMate {
		t.Errorf("PrimaryTag(%v) = %v, want %q", tags, p, TagMissedMate)
	}
	if got := PrimaryTag([]string{TagDoubledPawns}); got == nil || *got != TagDoubledPawns {
		t.Errorf("PrimaryTag(single) = %v, want %q", got, TagDoubledPawns)
	}
	if got := PrimaryTag(nil); got != nil {
		t.Errorf("PrimaryTag(nil) = %v, want nil", got)
	}
}

func TestClassifyEventCollapsesOverlappingDetectorsToOneTag(t *testing.T) {
	tc := ctxAfter(t, "4k3/8/8/3q4/3P4/8/8/4K3 w - - 0 1", "e1f1")
	tc.Phase = "middlegame"
	tc.Clock = intPtr(30)
	decision := ClassifyEvent(tc, 220)
	if decision.Tag == "" || decision.EventType != EventMistake || decision.Severity == "" || decision.EvalImpact != 220 {
		t.Fatalf("event decision = %#v; want one tagged user mistake", decision)
	}
	if decision.Tag != TagKingSafety {
		t.Fatalf("overlapping detectors chose %q; want prioritized tag %q", decision.Tag, TagKingSafety)
	}
}

func TestClassifyEventKeepsMissedMateAsMissedOpportunity(t *testing.T) {
	tc := ctxAfter(t, "7k/8/8/8/8/8/8/K5Q1 w - - 0 1", "g1g2")
	tc.MissedMate = true
	decision := ClassifyEvent(tc, 500)
	if decision.Tag != TagMissedMate || decision.EventType != EventMissedOpportunity {
		t.Fatalf("missed-mate decision = %#v", decision)
	}
}

func TestSuccessTagRecognizesSafeForkAsSingleSuccessConcept(t *testing.T) {
	before := posFromFEN(t, "8/2q5/8/8/1k6/2N5/8/6K1 w - - 0 1")
	move := moveFromUCI(t, before, "c3d5")
	tc := &TagContext{Before: before, After: before.Update(move), PlayedMove: move, Mover: chess.White}
	if got := SuccessTag(tc); got != TagFork {
		t.Fatalf("SuccessTag() = %q, want exactly %q", got, TagFork)
	}
	decision := SuccessDecision(SuccessTag(tc), 180)
	if decision.EventType != EventSuccess || decision.Tag != TagFork || decision.Severity != SeveritySuccess || decision.EvalImpact != 180 {
		t.Fatalf("success event = %#v", decision)
	}
}
