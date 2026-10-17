// Package narrative builds the structured game summary and asks the LLM for
// the 3-paragraph "Game diagnosis". The LLM never sees raw moves or FENs.
package narrative

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"postmortem/internal/analysis"
	"postmortem/internal/model"
)

const PromptVersion = 1

const SystemPrompt = `You are a chess coach writing a post-game debrief for a club-level player
(rated around 1500). You are given a structured summary of the game. Write a
3-paragraph narrative explaining how and why the game was won or lost, from
the perspective of the review-requesting player.

Paragraph 1: the opening and how the middlegame position was reached.
Paragraph 2: the turning point(s) — explain what went wrong or right
CONCEPTUALLY (e.g. outpost, pin, rook activity), not just "he blundered".
Paragraph 3: how the endgame was played and the final verdict.

Rules:
- Be specific: refer to move numbers and concrete concepts from the summary.
- Talk in pawns, never centipawns or engine terms ("about half a pawn better").
- No generic clichés ("chess is a game of mistakes"), no opening theory dumps.
- Address the player as "you". Warm, direct, honest — like a good club coach.
- Maximum 120 words per paragraph. Plain text only, 3 paragraphs separated by
  blank lines, no headings, no lists, no markdown.`

type Client struct {
	APIKey string
	Model  string
	HTTP   *http.Client
}

func NewClient(apiKey, model string) *Client {
	return &Client{APIKey: apiKey, Model: model, HTTP: &http.Client{Timeout: 120 * time.Second}}
}

func (c *Client) Available() bool { return c != nil && c.APIKey != "" }

type Usage struct {
	InputTokens  int
	OutputTokens int
}

// Generate sends the summary to the Anthropic Messages API.
func (c *Client) Generate(ctx context.Context, summary string) (string, Usage, error) {
	body, err := json.Marshal(map[string]any{
		"model":       c.Model,
		"max_tokens":  700,
		"temperature": 0.4,
		"system":      SystemPrompt,
		"messages": []map[string]string{
			{"role": "user", "content": summary},
		},
	})
	if err != nil {
		return "", Usage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return "", Usage{}, err
	}
	req.Header.Set("x-api-key", c.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", Usage{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return "", Usage{}, fmt.Errorf("anthropic returned %d: %s", resp.StatusCode, string(b))
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", Usage{}, err
	}
	var sb strings.Builder
	for _, block := range out.Content {
		if block.Type == "text" {
			sb.WriteString(block.Text)
		}
	}
	text := strings.TrimSpace(sb.String())
	if text == "" {
		return "", Usage{}, fmt.Errorf("anthropic returned empty narrative")
	}
	return text, Usage{out.Usage.InputTokens, out.Usage.OutputTokens}, nil
}

// BuildSummary renders the structured game summary described in the spec.
func BuildSummary(g *model.Game, evals []model.MoveEval, moments []model.Moment) string {
	player := "white"
	if g.PlayerColor != nil {
		player = *g.PlayerColor
	}
	userIsWhite := player == "white"
	persp := func(cpWhite int) int {
		if userIsWhite {
			return cpWhite
		}
		return -cpWhite
	}

	var b strings.Builder
	fmt.Fprintf(&b, "GAME SUMMARY\n")

	opening := deref(g.OpeningName, "Unknown opening")
	eco := deref(g.ECOCode, "-")
	numMoves := 0
	if g.NumMoves != nil {
		numMoves = *g.NumMoves
	}
	fmt.Fprintf(&b, "Opening: %s (%s) | %d moves | time control %s",
		opening, eco, numMoves, deref(g.TimeControl, "unknown"))
	if g.TimeClass != nil {
		fmt.Fprintf(&b, " | %s", *g.TimeClass)
	}
	fmt.Fprintf(&b, "\n")

	userRating := "unrated"
	if g.UserRating != nil {
		userRating = fmt.Sprintf("%d", *g.UserRating)
	}
	oppRating := "unrated"
	if g.OpponentRating != nil {
		oppRating = fmt.Sprintf("%d", *g.OpponentRating)
	}
	opp := deref(g.OpponentUsername, "opponent")
	fmt.Fprintf(&b, "Player: you (%s, %s) vs. %s (%s)\n",
		capitalize(player), userRating, opp, oppRating)

	resultWord := "did not finish the game"
	switch deref(g.Result, "") {
	case "win":
		resultWord = "WON"
	case "loss":
		resultWord = "LOST"
	case "draw":
		resultWord = "DREW"
	}
	if len(evals) > 0 {
		last := evals[len(evals)-1]
		fmt.Fprintf(&b, "Result: you %s. Final evaluation: %s.\n",
			resultWord, evalLabel(persp(last.EvalWhiteAfter), "you"))
	} else {
		fmt.Fprintf(&b, "Result: you %s.\n", resultWord)
	}

	phases := []struct {
		key, label string
	}{
		{"opening", "OPENING"},
		{"middlegame", "MIDDLEGAME"},
		{"endgame", "ENDGAME"},
	}
	for _, ph := range phases {
		var phaseEvals []model.MoveEval
		for _, e := range evals {
			if e.Phase == ph.key {
				phaseEvals = append(phaseEvals, e)
			}
		}
		if len(phaseEvals) == 0 {
			continue
		}
		firstMove, lastMove := phaseEvals[0].MoveNumber, phaseEvals[len(phaseEvals)-1].MoveNumber
		var phaseMoments []model.Moment
		for _, m := range moments {
			if m.Phase == ph.key {
				phaseMoments = append(phaseMoments, m)
			}
		}
		fmt.Fprintf(&b, "\n%s (moves %d-%d): %d critical moment(s).\n",
			ph.label, firstMove, lastMove, len(phaseMoments))
		for _, m := range phaseMoments {
			who := "player"
			if m.Side != player {
				who = "opponent"
			}
			best := deref(m.BestMoveSAN, "")
			tags := strings.Join(m.ConceptTags, ", ")
			fmt.Fprintf(&b, "- Move %d (%s): played %s.", m.MoveNumber, who, m.PlayedMoveSAN)
			if best != "" {
				fmt.Fprintf(&b, " Best was %s.", best)
			}
			if p := m.PrimaryTag; p != nil {
				fmt.Fprintf(&b, " Main issue: %s.", *p)
			}
			if len(m.ConceptTags) > 0 {
				fmt.Fprintf(&b, " Tags: %s.", tags)
			}
			// eval context from the move list
			if m.Ply < len(evals) {
				e := evals[m.Ply]
				// Evals from the perspective of the side that played the move.
				before, after := e.EvalWhiteBefore, e.EvalWhiteAfter
				if m.Side != "white" {
					before, after = -before, -after
				}
				fmt.Fprintf(&b, " Eval before: %s; after: %s. Loss: %.1f pawns.",
					evalLabel(before, "the "+who), evalLabel(after, "the "+who),
					float64(m.CpLoss)/100.0)
			}
			fmt.Fprintf(&b, "\n")
		}
	}

	// Concept definitions for every tag used.
	used := map[string]bool{}
	for _, m := range moments {
		for _, t := range m.ConceptTags {
			used[t] = true
		}
	}
	if len(used) > 0 {
		fmt.Fprintf(&b, "\nConcept definitions for the tags above:\n")
		for t := range used {
			if d := analysis.TagDefinition(t); d != "" {
				fmt.Fprintf(&b, "%s — %s.\n", t, d)
			}
		}
	}
	return b.String()
}

// evalLabel renders a cp value from the given side's perspective in human
// language: "+2.0 for you", "a forced mate against the opponent", ...
func evalLabel(cp int, subject string) string {
	switch {
	case cp >= analysis.MateThreshold:
		return "a forced mate for " + subject
	case cp <= -analysis.MateThreshold:
		return "a forced mate against " + subject
	default:
		return fmt.Sprintf("%+.1f for %s", float64(cp)/100.0, subject)
	}
}

func deref(s *string, def string) string {
	if s != nil && *s != "" {
		return *s
	}
	return def
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
