package api

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"postmortem/internal/analysis"
)

var (
	fenStringRE     = regexp.MustCompile(`(?i)[rnbqkp1-8]+(?:/[rnbqkp1-8]+){7}\s+[wb]\s+(?:-|K?Q?k?q?)\s+(?:-|[a-h][1-8])\s+\d+\s+\d+`)
	technicalTermRE = regexp.MustCompile(`(?i)\b(?:fen|uci|centipawns?|white pov|engine scores?)\b`)
	uciMoveStringRE = regexp.MustCompile(`(?i)\b[a-h][1-8][a-h][1-8][qrbn]?\b`)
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
	text = strings.TrimSpace(text)
	text = strings.NewReplacer("`", "", "**", "", "__", "").Replace(text)
	text = strings.Trim(text, "\"' ")
	text = removeTechnicalSentences(text)
	text = fenStringRE.ReplaceAllString(text, "")
	text = uciMoveStringRE.ReplaceAllString(text, "")
	text = strings.Join(strings.Fields(text), " ")
	words := strings.Fields(text)
	if len(words) <= 28 {
		return text
	}
	short := strings.Join(words[:28], " ")
	if i := strings.LastIndexAny(short, ".!?;:"); i > len(short)*2/3 {
		short = short[:i+1]
	} else {
		short = strings.TrimRight(short, ",;:-") + "…"
	}
	return short
}

// removeTechnicalSentences keeps user-facing prose from exposing private
// position notation or engine-only evaluation terminology.
func removeTechnicalSentences(text string) string {
	searchFrom := 0
	for {
		matches := technicalTermRE.FindAllStringIndex(text[searchFrom:], -1)
		if len(matches) == 0 {
			return text
		}
		at := searchFrom + matches[0][0]
		start := strings.LastIndexAny(text[:at], ".!?") + 1
		for start < len(text) && (text[start] == ' ' || text[start] == '\n' || text[start] == '\t') {
			start++
		}
		end := at + 3
		if next := strings.IndexAny(text[end:], ".!?"); next >= 0 {
			end += next + 1
		}
		text = text[:start] + " " + text[end:]
		searchFrom = 0
	}
}
