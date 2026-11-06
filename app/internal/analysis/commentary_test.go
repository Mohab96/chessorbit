package analysis

import (
	"strings"
	"testing"

	"chessorbit/internal/model"
)

func pstr(s string) *string { return &s }

func commentaryGame(color string) *model.Game {
	return &model.Game{PlayerColor: pstr(color)}
}

// A decisive mistake: the story names the move, the eval collapse, the theme,
// and the fact that nothing brought the position back.
func TestMomentCommentaryDecisive(t *testing.T) {
	g := commentaryGame("black")
	evals := []model.MoveEval{
		{Ply: 0, MoveNumber: 1, Side: "white", EvalWhiteBefore: 10, EvalWhiteAfter: 20},
		{Ply: 1, MoveNumber: 1, Side: "black", EvalWhiteBefore: 20, EvalWhiteAfter: 25},
		{Ply: 2, MoveNumber: 2, Side: "white", EvalWhiteBefore: 25, EvalWhiteAfter: 20},
		{Ply: 3, MoveNumber: 2, Side: "black", EvalWhiteBefore: 20, EvalWhiteAfter: 340},
		{Ply: 4, MoveNumber: 3, Side: "white", EvalWhiteBefore: 340, EvalWhiteAfter: 330},
		{Ply: 5, MoveNumber: 3, Side: "black", EvalWhiteBefore: 330, EvalWhiteAfter: 350},
	}
	m := model.Moment{
		Ply: 3, MoveNumber: 2, Side: "black", PlayedMoveSAN: "b5", CpLoss: 320,
		Tag: TagPin, EventType: EventMistake, Phase: "middlegame",
	}
	out := MomentCommentary(g, evals, m)
	for _, want := range []string{
		"Move 2: you played b5",
		"went from -0.2 to -3.4",
		"The move allowed this: a pin was the whole story",
		"never got above -3.3",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("commentary missing %q:\n%s", want, out)
		}
	}
}

// A position that could have been saved: the story says so, and the clock is
// named when the moment happened under time pressure.
func TestMomentCommentaryWayBackAndClock(t *testing.T) {
	g := commentaryGame("white")
	evals := []model.MoveEval{
		{Ply: 0, MoveNumber: 1, Side: "white", EvalWhiteBefore: 40, EvalWhiteAfter: 60},
		{Ply: 1, MoveNumber: 1, Side: "black", EvalWhiteBefore: 60, EvalWhiteAfter: 50},
		{Ply: 2, MoveNumber: 2, Side: "white", EvalWhiteBefore: 50, EvalWhiteAfter: 60},
		{Ply: 3, MoveNumber: 2, Side: "black", EvalWhiteBefore: 60, EvalWhiteAfter: 120},
		{Ply: 4, MoveNumber: 3, Side: "white", EvalWhiteBefore: 120, EvalWhiteAfter: 40},
		{Ply: 5, MoveNumber: 3, Side: "black", EvalWhiteBefore: 40, EvalWhiteAfter: 60},
		{Ply: 6, MoveNumber: 4, Side: "white", EvalWhiteBefore: 60, EvalWhiteAfter: 200},
		{Ply: 7, MoveNumber: 4, Side: "black", EvalWhiteBefore: 200, EvalWhiteAfter: -500},
	}
	m := model.Moment{
		Ply: 4, MoveNumber: 3, Side: "white", PlayedMoveSAN: "Nd5", CpLoss: 80,
		Tag: TagFork, EventType: EventMissedOpportunity,
		UnderTimePressure: true, ClockSeconds: intPtr(47), Phase: "middlegame",
	}
	out := MomentCommentary(g, evals, m)
	for _, want := range []string{
		"The clock was down to 0:47. The chance you missed was this: a fork was the point",
		"returned to +2.0 later, before slipping away again",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("commentary missing %q:\n%s", want, out)
		}
	}
}

// A mistake in an already-won game, and a moment without eval data: both must
// still produce a truthful story.
func TestMomentCommentaryStillBetterAndNoEvals(t *testing.T) {
	g := commentaryGame("white")
	evals := []model.MoveEval{
		{Ply: 0, MoveNumber: 1, Side: "white", EvalWhiteBefore: 250, EvalWhiteAfter: 300},
		{Ply: 1, MoveNumber: 1, Side: "black", EvalWhiteBefore: 300, EvalWhiteAfter: 260},
		{Ply: 2, MoveNumber: 2, Side: "white", EvalWhiteBefore: 260, EvalWhiteAfter: 250},
	}
	m := model.Moment{
		Ply: 2, MoveNumber: 2, Side: "white", PlayedMoveSAN: "h3", CpLoss: 10,
		Phase: "opening",
	}
	out := MomentCommentary(g, evals, m)
	if !strings.Contains(out, "still better after it (+2.5)") {
		t.Errorf("missing still-better sentence:\n%s", out)
	}
	if !strings.Contains(out, "This came while both sides were still finding their squares.") {
		t.Errorf("missing phase fallback (no tags):\n%s", out)
	}

	bare := model.Moment{Ply: 99, MoveNumber: 12, Side: "white", PlayedMoveSAN: "Qh5", CpLoss: 160}
	out = MomentCommentary(g, evals, bare)
	if !strings.Contains(out, "the engine billed that move 1.6 pawns") {
		t.Errorf("missing no-evals fallback:\n%s", out)
	}
}
