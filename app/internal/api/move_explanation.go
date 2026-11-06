package api

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"

	"chessorbit/internal/analysis"
	"chessorbit/internal/narrative"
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

// conciseMoveExplanation removes formatting/engine notation and keeps only
// complete sentences within the requested word limit. It never chops a
// sentence into an unhelpful fragment.
func conciseMoveExplanation(text string, maxWords ...int) string {
	limit := 35
	if len(maxWords) > 0 && maxWords[0] > 0 {
		limit = maxWords[0]
	}
	text = sanitizeMoveExplanation(text)
	words := strings.Fields(text)
	if len(words) <= limit {
		return text
	}
	var kept []string
	start := 0
	for i := 0; i < len(text); i++ {
		if text[i] != '.' && text[i] != '!' && text[i] != '?' {
			continue
		}
		if i+1 < len(text) && text[i+1] != ' ' && text[i+1] != '\n' && text[i+1] != '\t' {
			continue
		}
		part := strings.TrimSpace(text[start : i+1])
		if len(strings.Fields(strings.Join(append(kept, part), " "))) > limit {
			break
		}
		kept = append(kept, part)
		start = i + 1
		for start < len(text) && (text[start] == ' ' || text[start] == '\n' || text[start] == '\t') {
			start++
		}
	}
	if len(kept) > 0 {
		return strings.Join(kept, " ")
	}
	return ""
}

func sanitizeMoveExplanation(text string) string {
	text = strings.TrimSpace(text)
	text = strings.NewReplacer("`", "", "*", "", "_", "").Replace(text)
	text = strings.Trim(text, "\"' ")
	text = removeTechnicalSentences(text)
	text = fenStringRE.ReplaceAllString(text, "")
	text = uciMoveStringRE.ReplaceAllString(text, "")
	return strings.Join(strings.Fields(text), " ")
}

func generateMoveExplanation(ctx context.Context, client *narrative.Client, system, prompt string, targetWords, maxWords int) (string, error) {
	text, _, err := client.GenerateText(ctx, system, prompt, maxWords*4)
	if err != nil {
		return "", err
	}
	text = sanitizeMoveExplanation(text)
	for attempt := 0; len(strings.Fields(text)) > maxWords && attempt < 2; attempt++ {
		revision := fmt.Sprintf("Rewrite the coaching response below as one or two complete, natural sentences. Preserve the specific chess reason and useful lesson; remove repetition. Plain text only, no markdown, engine notation, or introduction. Aim for %d words and never exceed %d words.\n\n%s", targetWords, maxWords, text)
		revised, _, revisionErr := client.GenerateText(ctx, system, revision, maxWords*4)
		if revisionErr != nil {
			continue
		}
		text = sanitizeMoveExplanation(revised)
	}
	text = conciseMoveExplanation(text, maxWords)
	if text == "" {
		return "", fmt.Errorf("coach response exceeded the word limit and could not be shortened cleanly")
	}
	return text, nil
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
