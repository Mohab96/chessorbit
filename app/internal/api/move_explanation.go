package api

import (
	"fmt"
	"math"
	"strings"

	"postmortem/internal/analysis"
)

func formatWhiteScore(score int) string {
	if int(math.Abs(float64(score))) >= analysis.MateThreshold {
		winner := "White"
		if score < 0 {
			winner = "Black"
		}
		moves := (analysis.MateBase - int(math.Abs(float64(score)))) / 10
		return fmt.Sprintf("%s has mate in %d", winner, moves)
	}
	if int(math.Abs(float64(score))) >= 995 {
		return fmt.Sprintf("%+.2f pawns", float64(score)/100)
	}
	return fmt.Sprintf("%+.1f pawns", float64(score)/100)
}

// conciseMoveExplanation applies a final length guard to generated coaching
// copy so a model response cannot turn a move note into an essay.
func conciseMoveExplanation(text string) string {
	words := strings.Fields(strings.TrimSpace(text))
	if len(words) <= 45 {
		return strings.Join(words, " ")
	}
	short := strings.Join(words[:45], " ")
	if i := strings.LastIndexAny(short, ".!?;:"); i > len(short)*2/3 {
		short = short[:i+1]
	} else {
		short = strings.TrimRight(short, ",;:-") + "…"
	}
	return short
}
