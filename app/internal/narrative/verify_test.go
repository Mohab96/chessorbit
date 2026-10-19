package narrative

import (
	"strings"
	"testing"

	"postmortem/internal/model"
)

func testFacts() Facts {
	evals := []model.MoveEval{
		{Ply: 0, MoveNumber: 1, MoveSAN: "e4", BestMoveSAN: strp("e4")},
		{Ply: 1, MoveNumber: 1, MoveSAN: "e5", BestMoveSAN: strp("Nf6")},
		{Ply: 2, MoveNumber: 2, MoveSAN: "Nf3", BestMoveSAN: strp("Nf3")},
		{Ply: 3, MoveNumber: 2, MoveSAN: "Nc6", BestMoveSAN: strp("Nf6")},
		{Ply: 4, MoveNumber: 3, MoveSAN: "Bb5", BestMoveSAN: strp("Bc4")},
		{Ply: 5, MoveNumber: 3, MoveSAN: "a6", BestMoveSAN: strp("Nf6")},
	}
	moments := []model.Moment{
		{Ply: 5, MoveNumber: 3, Side: "black", PlayedMoveSAN: "a6", BestMoveSAN: strp("Nf6"), CpLoss: 160},
	}
	summary := "GAME SUMMARY\n" +
		"Result: you LOST. Final evaluation: -3.4 for you.\n" +
		"- Move 3 (player): played a6. Best was Nf6. Eval before: +0.2 for the player; after: -1.4. Loss: 1.6 pawns.\n"
	return FactsForGame(evals, moments, summary)
}

func TestVerifyGroundedTextPasses(t *testing.T) {
	f := testFacts()
	text := "You played a6 on move 3, and Nf6 kept the evaluation at +0.2. " +
		"The knight on c6 was fine; the cost was 1.6 pawns."
	if v := Verify(text, f); len(v) != 0 {
		t.Fatalf("grounded text flagged: %v", v)
	}
}

func TestVerifyFlagsInventedMoves(t *testing.T) {
	f := testFacts()
	v := Verify("You should have played Qh5 on move 9, winning on the spot.", f)
	if len(v) < 2 {
		t.Fatalf("expected invented move + move number to be flagged, got %v", v)
	}
	joined := strings.Join(v, "\n")
	if !strings.Contains(joined, "Qh5") {
		t.Errorf("Qh5 not named in violations: %v", v)
	}
	if !strings.Contains(joined, "move number 9") {
		t.Errorf("out-of-range move number not flagged: %v", v)
	}
}

func TestVerifyFlagsUnsupportedNumbers(t *testing.T) {
	f := testFacts()
	if v := Verify("The mistake cost you about 2 pawns in the end.", f); len(v) != 0 {
		t.Errorf("rounded pawn claim should pass: %v", v)
	}
	if v := Verify("The mistake cost you 4.6 pawns in the end.", f); len(v) == 0 {
		t.Error("invented pawn value should be flagged")
	}
	if v := Verify("You convert 90% of these positions.", f); len(v) == 0 {
		t.Error("invented percentage should be flagged")
	}
}

func TestParseCommentaryTolerantOfFences(t *testing.T) {
	raw := "Sure! Here is the JSON:\n```json\n" +
		`{"commentary":[{"ply":17,"text":" You played b5. "},{"ply":23,"text":"   "}]}` +
		"\n```\n"
	out, err := parseCommentary(raw)
	if err != nil {
		t.Fatalf("parseCommentary: %v", err)
	}
	if len(out) != 1 || out[17] != "You played b5." {
		t.Fatalf("unexpected commentary map: %#v", out)
	}
}

func TestBuildCommentaryPromptCarriesStories(t *testing.T) {
	moments := []model.Moment{
		{Ply: 17, MoveNumber: 9, Side: "black", PlayedMoveSAN: "b5"},
	}
	stories := map[int]string{17: "Move 9: you played b5."}
	prompt := BuildCommentaryPrompt("GAME SUMMARY\n", moments, stories)
	for _, want := range []string{"GAME SUMMARY", "ply 17", "played b5", "Move 9: you played b5."} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q:\n%s", want, prompt)
		}
	}
}
