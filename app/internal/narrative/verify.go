package narrative

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"chessorbit/internal/model"
)

// Facts is the ground truth a generated text is allowed to touch: every move
// that actually happened in the game (or was the engine's best), the squares
// those moves involve, and every number the prompt contained. Verification is
// the anti-hallucination net: a sentence that mentions anything else is sent
// back for repair, and replaced by deterministic text if it fails again.
type Facts struct {
	sans    map[string]bool
	squares map[string]bool
	numbers []float64
	maxMove int
}

var (
	// SAN-shaped tokens: piece moves, pawn pushes, captures, castling.
	sanTokenRe = regexp.MustCompile(`\b(?:O-O(?:-O)?|[KQRBN]?[a-h]?[1-8]?x?[a-h][1-8](?:=[QRBN])?)[+#]?[!?]?\b`)
	squareRe   = regexp.MustCompile(`^[a-h][1-8]$`)
	numRe      = regexp.MustCompile(`-?\d+(?:\.\d+)?`)
	moveNumRe  = regexp.MustCompile(`(?i)\bmoves?\s+(\d+(?:\s*[-–—]\s*\d+)?)`)
	pawnRe     = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*pawns?`)
	percentRe  = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*%`)
)

// normSAN strips annotation suffixes so "Bxb5+" and "Bxb5" compare equal.
func normSAN(s string) string { return strings.TrimRight(s, "+#!?") }

// FactsForGame derives the allowed vocabulary by reading the game itself and
// the very prompt the model saw: if a move or number is not in there, it may
// not appear in a generated text.
func FactsForGame(evals []model.MoveEval, moments []model.Moment, summary string) Facts {
	f := Facts{sans: map[string]bool{}, squares: map[string]bool{}}

	// Squares prose may legitimately name even though no SAN spells them out:
	// the royal starting squares and the castling paths.
	for _, sq := range []string{"e1", "c1", "d1", "f1", "g1", "e8", "c8", "d8", "f8", "g8"} {
		f.squares[sq] = true
	}

	add := func(san string) {
		if san == "" {
			return
		}
		n := normSAN(san)
		f.sans[n] = true
		// Also remember every square the move touches (from and to), so bare
		// square references like "the knight on f6" are allowed.
		for i := 0; i+1 < len(n); i++ {
			if sq := n[i : i+2]; squareRe.MatchString(sq) {
				f.squares[sq] = true
			}
		}
	}
	for _, e := range evals {
		add(e.MoveSAN)
		if e.BestMoveSAN != nil {
			add(*e.BestMoveSAN)
		}
		if e.MoveNumber > f.maxMove {
			f.maxMove = e.MoveNumber
		}
	}
	for _, m := range moments {
		add(m.PlayedMoveSAN)
		if m.BestMoveSAN != nil {
			add(*m.BestMoveSAN)
		}
		if m.MoveNumber > f.maxMove {
			f.maxMove = m.MoveNumber
		}
	}

	for _, tok := range numRe.FindAllString(summary, -1) {
		if v, err := strconv.ParseFloat(tok, 64); err == nil {
			f.numbers = append(f.numbers, v)
		}
	}
	return f
}

// Verify checks a generated text against the game's facts. It returns the
// problems found (empty = grounded). The checks are about invention, not
// style: moves that never happened, move numbers outside the game, and
// numerical claims the engine data does not support.
func Verify(text string, f Facts) []string {
	var out []string
	seen := map[string]bool{}
	add := func(msg string) {
		if !seen[msg] && len(out) < 8 {
			seen[msg] = true
			out = append(out, msg)
		}
	}

	for _, tok := range sanTokenRe.FindAllString(text, -1) {
		n := normSAN(tok)
		if n == "" {
			continue
		}
		if f.sans[n] {
			continue
		}
		if squareRe.MatchString(n) && f.squares[n] {
			continue
		}
		add(fmt.Sprintf("%q looks like a move, but no such move exists in this game", n))
	}

	for _, m := range moveNumRe.FindAllStringSubmatch(text, -1) {
		for _, d := range numRe.FindAllString(m[1], -1) {
			if n, err := strconv.Atoi(d); err == nil && (n < 1 || n > f.maxMove) {
				add(fmt.Sprintf("move number %d is outside this %d-move game", n, f.maxMove))
			}
		}
	}

	for _, m := range pawnRe.FindAllStringSubmatch(text, -1) {
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			continue
		}
		tol := 0.5 // integer values may be rounded ("3 pawns" for 3.4)
		if strings.Contains(m[1], ".") {
			tol = 0.2
		}
		if !f.numberClose(v, tol) {
			add(fmt.Sprintf("%q pawns does not match any evaluation in the engine data", m[1]))
		}
	}

	for _, m := range percentRe.FindAllStringSubmatch(text, -1) {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil && !f.numberClose(v, 2) {
			add(fmt.Sprintf("%q%% is not a number from the engine data", m[1]))
		}
	}
	return out
}

func (f Facts) numberClose(v, tol float64) bool {
	for _, a := range f.numbers {
		d := a - v
		if d < 0 {
			d = -d
		}
		if d <= tol {
			return true
		}
	}
	return false
}

// RepairPromptNarrative asks for the debrief again after failed verification.
func RepairPromptNarrative(user, previous string, violations []string) string {
	var b strings.Builder
	b.WriteString(user)
	b.WriteString("\n\n---\nYour previous answer contained statements that the facts above do not support:\n")
	for _, v := range violations {
		fmt.Fprintf(&b, "- %s\n", v)
	}
	b.WriteString("\nRewrite the 3-paragraph narrative. Use only moves and numbers that appear in the facts above. Do not mention a move (or a variation) if you are not sure it is in the facts; leave it out entirely. Keep the same format.")
	return b.String()
}

// RepairPromptCommentary asks for the commentary JSON again after per-moment
// verification failures.
func RepairPromptCommentary(user, previous string, violations []string) string {
	var b strings.Builder
	b.WriteString(user)
	b.WriteString("\n\n---\nYour previous JSON contained commentary that the facts above do not support:\n")
	for _, v := range violations {
		fmt.Fprintf(&b, "- %s\n", v)
	}
	if previous != "" {
		fmt.Fprintf(&b, "\nYour previous JSON was:\n%s\n", previous)
	}
	b.WriteString("\nRewrite the commentary. Use only moves and numbers that appear in the facts above. Return only JSON in the same shape: {\"commentary\": [{\"ply\": <ply>, \"text\": \"...\"}]}.")
	return b.String()
}
