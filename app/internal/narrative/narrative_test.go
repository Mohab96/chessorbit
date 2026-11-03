package narrative

import (
	"strings"
	"testing"

	"postmortem/internal/analysis"
	"postmortem/internal/model"
)

func strp(s string) *string { return &s }
func intp(v int) *int       { return &v }

// The prompt payload must carry the structured summary the model is told to
// narrate: metadata, result + final eval, per-phase sections, the moment
// cards with their tags, and the tag definitions. No API call here.
func TestBuildSummaryWhiteWin(t *testing.T) {
	g := &model.Game{
		PlayerColor:      strp("white"),
		Result:           strp("win"),
		OpponentUsername: strp("DukeKarl"),
		UserRating:       intp(1240),
		OpponentRating:   intp(1265),
		TimeControl:      strp("600+5"),
		TimeClass:        strp("rapid"),
		OpeningName:      strp("Philidor Defense"),
		ECOCode:          strp("C41"),
		NumMoves:         intp(30),
	}
	evals := []model.MoveEval{
		{Ply: 0, MoveNumber: 1, Side: "white", Phase: "opening", EvalWhiteBefore: 20, EvalWhiteAfter: 25},
		{Ply: 1, MoveNumber: 1, Side: "black", Phase: "opening", EvalWhiteBefore: -50, EvalWhiteAfter: -700},
		{Ply: 32, MoveNumber: 17, Side: "white", Phase: "endgame", EvalWhiteBefore: 9990, EvalWhiteAfter: 9990},
	}
	moments := []model.Moment{{
		Ply: 1, MoveNumber: 1, Side: "white",
		PlayedMoveSAN: "Bxd1", BestMoveSAN: strp("dxe5"),
		Tag: "hanging piece", EventType: analysis.EventMistake, ResponsiblePlayer: analysis.ResponsibleUser,
		EvalImpact: 650, Severity: analysis.SeverityBlunder, CpLoss: 650, Phase: "opening",
	}}
	s := BuildSummary(g, evals, moments)

	for _, want := range []string{
		"GAME SUMMARY",
		"Opening: Philidor Defense (C41) | 30 moves | time control 600+5 | rapid",
		"Player: you (White, 1240) vs. DukeKarl (1265)",
		"Result: you WON. Final evaluation: a forced mate for you.",
		"OPENING (moves 1-1): 1 critical moment(s).",
		"- Move 1 (player): played Bxd1. Best was dxe5. Event: Left a piece hanging (mistake). Concept: hanging piece. Eval before: -0.5 for the player; after: -7.0 for the player. Loss: 6.5 pawns.",
		"ENDGAME (moves 17-17): 0 critical moment(s).",
		"Concept definitions for the tags above:",
		"hanging piece — ",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("summary missing %q\n--- summary ---\n%s", want, s)
		}
	}
	if strings.Contains(s, "MIDDLEGAME") {
		t.Error("summary contains MIDDLEGAME section despite no middlegame evals")
	}
}

func TestBuildSummaryBlackLossWithoutEvals(t *testing.T) {
	g := &model.Game{
		PlayerColor: strp("black"),
		Result:      strp("loss"),
	}
	s := BuildSummary(g, nil, nil)
	if !strings.Contains(s, "Player: you (Black, unrated) vs. opponent (unrated)") {
		t.Errorf("missing player line\n--- summary ---\n%s", s)
	}
	if !strings.Contains(s, "Result: you LOST.\n") {
		t.Errorf("missing result line\n--- summary ---\n%s", s)
	}
	if !strings.Contains(s, "Opening: Unknown opening (-) | 0 moves | time control unknown") {
		t.Errorf("missing opening fallback line\n--- summary ---\n%s", s)
	}
	if strings.Contains(s, "OPENING") || strings.Contains(s, "MIDDLEGAME") || strings.Contains(s, "ENDGAME") {
		t.Errorf("phase sections rendered without evals\n--- summary ---\n%s", s)
	}
}

func TestEvalLabel(t *testing.T) {
	if got := evalLabel(200, "you"); got != "+2.0 for you" {
		t.Errorf("evalLabel(200) = %q, want +2.0 for you", got)
	}
	if got := evalLabel(-150, "you"); got != "-1.5 for you" {
		t.Errorf("evalLabel(-150) = %q, want -1.5 for you", got)
	}
	if got := evalLabel(analysis.MateThreshold, "you"); got != "a forced mate for you" {
		t.Errorf("evalLabel(mate for) = %q", got)
	}
	if got := evalLabel(-analysis.MateThreshold, "the opponent"); got != "a forced mate against the opponent" {
		t.Errorf("evalLabel(mate against) = %q", got)
	}
}
