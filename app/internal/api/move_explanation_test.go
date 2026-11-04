package api

import (
	"regexp"
	"strings"
	"testing"
)

func TestConciseMoveExplanationCapsLongResponses(t *testing.T) {
	input := strings.Repeat("A useful position-specific detail. ", 20)
	got := conciseMoveExplanation(input)
	if words := strings.Fields(got); len(words) > 35 {
		t.Fatalf("got %d words; max 35: %q", len(words), got)
	}
	if !strings.HasSuffix(got, ".") && !strings.HasSuffix(got, "!") && !strings.HasSuffix(got, "?") {
		t.Fatalf("explanation should end at a complete sentence: %q", got)
	}
}

func TestConciseMoveExplanationDoesNotReturnSentenceFragments(t *testing.T) {
	input := strings.Repeat("A position-specific lesson is useful for this example ", 10)
	if got := conciseMoveExplanation(input, 12); got != "" {
		t.Fatalf("expected no chopped sentence, got %q", got)
	}
}

func TestConciseMoveExplanationRemovesPositionNotation(t *testing.T) {
	input := "The FEN is rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1. The UCI move e2e4 was played. The knight has no defenders."
	got := conciseMoveExplanation(input)
	if regexp.MustCompile(`(?i)\b(?:fen|uci)\b`).MatchString(got) || strings.Contains(got, "rnbqkbnr") || strings.Contains(got, "e2e4") {
		t.Fatalf("technical position notation leaked into explanation: %q", got)
	}
	if !strings.Contains(got, "knight") {
		t.Fatalf("human-readable explanation was lost: %q", got)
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
