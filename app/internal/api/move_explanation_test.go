package api

import (
	"strings"
	"testing"
)

func TestConciseMoveExplanationCapsLongResponses(t *testing.T) {
	input := strings.Repeat("A useful position-specific detail. ", 20)
	got := conciseMoveExplanation(input)
	if words := strings.Fields(got); len(words) > 45 {
		t.Fatalf("got %d words; max 45: %q", len(words), got)
	}
	if !strings.HasSuffix(got, ".") && !strings.HasSuffix(got, "…") {
		t.Fatalf("truncated explanation should end cleanly: %q", got)
	}
}

func TestConciseMoveExplanationKeepsShortResponse(t *testing.T) {
	input := "The move leaves the rook undefended. Taking it wins a pawn."
	if got := conciseMoveExplanation(input); got != input {
		t.Fatalf("got %q, want %q", got, input)
	}
}

func TestFormatWhiteScoreAvoidsSentinelPawnScore(t *testing.T) {
	if got := formatWhiteScore(9970); got != "White has mate in 3" {
		t.Fatalf("mate score formatted as %q", got)
	}
	if got := formatWhiteScore(999); got != "+9.99 pawns" || strings.Contains(got, "10.0 pawns") {
		t.Fatalf("large centipawn score formatted as %q", got)
	}
}
