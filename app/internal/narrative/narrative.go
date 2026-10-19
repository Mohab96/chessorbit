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

const PromptVersion = 2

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

// CommentaryPrompt turns the per-moment verified stories into the words a
// live commentator would say. The model only rephrases facts it is given;
// verification rejects anything else.
const CommentaryPrompt = `You are the commentator on a chess documentary about one player's game.
You are given a structured game summary and, for every critical moment, a
verified factual story of that moment (what was played, the engine's
evaluation, the theme, and where the game went from there).

Turn each verified story into the words a sharp, warm human commentator would
say the moment the move lands on the board: what happened, why it mattered in
that exact situation (the king, the clock, a pin, loose material), and how it
changed the game. Short, spoken sentences. The lesson stays implicit — never
preach, never explain the moral, never say "remember this".

Rules:
- Use ONLY moves and numbers from the input. Never invent a move or variation.
- One entry per moment, 2-3 sentences, at most 55 words per entry.
- Second person. Write like you are narrating right now, not explaining later.
- No headings, no lists, no markdown.
Return only JSON: {"commentary": [{"ply": <ply>, "text": "..."}]}.`

// Client talks to a narrative LLM. Anthropic uses the Messages API; every
// other provider is treated as OpenAI chat-completions compatible, which
// covers OpenAI, Gemini, xAI/Grok, DeepSeek, OpenRouter, Groq and any
// self-hosted gateway (Ollama, vLLM, LiteLLM, ...).
type Client struct {
	Provider string
	APIKey   string
	Model    string
	BaseURL  string
	HTTP     *http.Client
}

func NewClient(provider, apiKey, model, baseURL string) *Client {
	if provider == "" {
		provider = "openai-compatible"
	}
	return &Client{
		Provider: provider,
		APIKey:   apiKey,
		Model:    model,
		BaseURL:  strings.TrimRight(baseURL, "/"),
		HTTP:     &http.Client{Timeout: 120 * time.Second},
	}
}

func (c *Client) Available() bool {
	if c == nil || c.Model == "" || c.BaseURL == "" {
		return false
	}
	// Self-hosted OpenAI-compatible gateways may not require a key.
	return c.APIKey != "" || c.Provider == "openai-compatible"
}

// endpoint is the full completion URL for the provider. LLM_BASE_URL may
// already point at the full path; otherwise the standard suffix is appended.
func (c *Client) endpoint() string {
	if strings.HasSuffix(c.BaseURL, "/chat/completions") || strings.HasSuffix(c.BaseURL, "/v1/messages") {
		return c.BaseURL
	}
	if c.Provider == "anthropic" {
		return c.BaseURL + "/v1/messages"
	}
	return c.BaseURL + "/chat/completions"
}

type Usage struct {
	InputTokens  int
	OutputTokens int
}

// Generate asks the configured provider for the 3-paragraph narrative.
func (c *Client) Generate(ctx context.Context, summary string) (string, Usage, error) {
	return c.GenerateText(ctx, SystemPrompt, summary, 700)
}

// GenerateText sends one system/user prompt pair to the configured provider.
// maxText is the expected answer size in tokens; each provider adds its own
// headroom for reasoning/thinking tokens on top.
func (c *Client) GenerateText(ctx context.Context, system, user string, maxText int) (string, Usage, error) {
	switch c.Provider {
	case "anthropic":
		return c.generateAnthropic(ctx, system, user, maxText)
	case "gemini":
		return c.generateGemini(ctx, system, user, maxText)
	default:
		return c.generateOpenAICompat(ctx, system, user, maxText)
	}
}

// generateAnthropic sends the prompt to the Anthropic Messages API.
func (c *Client) generateAnthropic(ctx context.Context, system, user string, maxText int) (string, Usage, error) {
	body, err := json.Marshal(map[string]any{
		"model":       c.Model,
		"max_tokens":  maxText + 200,
		"temperature": 0.4,
		"system":      system,
		"messages": []map[string]string{
			{"role": "user", "content": user},
		},
	})
	if err != nil {
		return "", Usage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(), bytes.NewReader(body))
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
		return "", Usage{}, fmt.Errorf("anthropic returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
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

// geminiBudget is the maxOutputTokens for Gemini: the text budget plus double
// its size in thinking-token headroom (thinking counts against the cap).
func geminiBudget(maxText int) int { return maxText*2 + 2048 }

// generateGemini uses Google's native generateContent API. The OpenAI-compat
// shim is avoided on purpose: it cannot limit thinking (reasoning models can
// stall for minutes), while the native API accepts thinkingConfig. The model
// lives in the URL, not the body.
func (c *Client) generateGemini(ctx context.Context, system, user string, maxText int) (string, Usage, error) {
	url := c.BaseURL
	if !strings.HasSuffix(url, ":generateContent") {
		url += "/v1beta/models/" + c.Model + ":generateContent"
	}
	body, err := json.Marshal(map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]string{{"text": system}},
		},
		"contents": []map[string]any{
			{"role": "user", "parts": []map[string]string{{"text": user}}},
		},
		"generationConfig": map[string]any{
			// Thinking tokens count against this too: keep text headroom plus
			// a fixed thinking allowance.
			"maxOutputTokens": geminiBudget(maxText),
			"thinkingConfig":  map[string]string{"thinkingLevel": "low"},
		},
	})
	if err != nil {
		return "", Usage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", Usage{}, err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-goog-api-key", c.APIKey)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", Usage{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return "", Usage{}, fmt.Errorf("gemini returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
		PromptFeedback struct {
			BlockReason string `json:"blockReason"`
		} `json:"promptFeedback"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", Usage{}, err
	}
	if len(out.Candidates) == 0 {
		if r := out.PromptFeedback.BlockReason; r != "" {
			return "", Usage{}, fmt.Errorf("gemini blocked the request: %s", r)
		}
		return "", Usage{}, fmt.Errorf("gemini returned empty narrative")
	}
	// A truncated narrative must not be stored; the job retry will re-ask.
	if fr := out.Candidates[0].FinishReason; fr != "" && fr != "STOP" {
		return "", Usage{}, fmt.Errorf("gemini response truncated (finishReason=%s)", fr)
	}
	var sb strings.Builder
	for _, cand := range out.Candidates {
		for _, part := range cand.Content.Parts {
			if !part.Thought {
				sb.WriteString(part.Text)
			}
		}
	}
	text := strings.TrimSpace(sb.String())
	if text == "" {
		return "", Usage{}, fmt.Errorf("gemini returned empty narrative")
	}
	return text, Usage{InputTokens: out.UsageMetadata.PromptTokenCount, OutputTokens: out.UsageMetadata.CandidatesTokenCount}, nil
}

// generateOpenAICompat sends the prompt through the OpenAI chat-completions
// format: OpenAI, Gemini, xAI, DeepSeek, OpenRouter, Groq and local gateways.
func (c *Client) generateOpenAICompat(ctx context.Context, system, user string, maxText int) (string, Usage, error) {
	payload := map[string]any{
		"model": c.Model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
	}
	// Generous headroom, because reasoning models count their thinking tokens
	// against the cap. OpenAI's newer reasoning models require
	// max_completion_tokens and reject max_tokens; every other compatible
	// provider uses max_tokens.
	if c.Provider == "openai" {
		payload["max_completion_tokens"] = maxText + 800
	} else {
		payload["max_tokens"] = maxText + 800
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", Usage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(), bytes.NewReader(body))
	if err != nil {
		return "", Usage{}, err
	}
	req.Header.Set("content-type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", Usage{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return "", Usage{}, fmt.Errorf("%s returned %d: %s", c.Provider, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", Usage{}, err
	}
	text := ""
	finish := ""
	if len(out.Choices) > 0 {
		text = strings.TrimSpace(out.Choices[0].Message.Content)
		finish = out.Choices[0].FinishReason
	}
	// A truncated narrative must not be stored; the job retry will re-ask.
	if finish == "length" {
		return "", Usage{}, fmt.Errorf("%s response truncated (finish_reason=length)", c.Provider)
	}
	if text == "" {
		return "", Usage{}, fmt.Errorf("%s returned empty narrative", c.Provider)
	}
	return text, Usage{InputTokens: out.Usage.PromptTokens, OutputTokens: out.Usage.CompletionTokens}, nil
}

// GenerateCommentary asks for one commented story per critical moment. The
// reply is parsed from JSON (tolerating code fences and stray prose around
// it); the raw text is returned so a repair pass can quote it back.
func (c *Client) GenerateCommentary(ctx context.Context, prompt string) (map[int]string, string, Usage, error) {
	text, usage, err := c.GenerateText(ctx, CommentaryPrompt, prompt, 2600)
	if err != nil {
		return nil, "", usage, err
	}
	out, err := parseCommentary(text)
	return out, text, usage, err
}

func parseCommentary(text string) (map[int]string, error) {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, fmt.Errorf("commentary reply did not contain a JSON object")
	}
	var parsed struct {
		Commentary []struct {
			Ply  int    `json:"ply"`
			Text string `json:"text"`
		} `json:"commentary"`
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &parsed); err != nil {
		return nil, fmt.Errorf("commentary reply was not valid JSON: %w", err)
	}
	out := map[int]string{}
	for _, entry := range parsed.Commentary {
		if t := strings.TrimSpace(entry.Text); t != "" {
			out[entry.Ply] = t
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("commentary reply had no entries")
	}
	return out, nil
}

// BuildCommentaryPrompt appends the per-moment verified stories to the game
// summary. The model rephrases stories; it never sees positions or variations.
func BuildCommentaryPrompt(summary string, moments []model.Moment, stories map[int]string) string {
	var b strings.Builder
	b.WriteString(summary)
	b.WriteString("\nMOMENTS TO NARRATE (one entry per ply):\n")
	for _, m := range moments {
		story := stories[m.Ply]
		if story == "" {
			story = m.Explanation
		}
		fmt.Fprintf(&b, "- ply %d (move %d, you played %s): %s\n", m.Ply, m.MoveNumber, m.PlayedMoveSAN, story)
	}
	return b.String()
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
