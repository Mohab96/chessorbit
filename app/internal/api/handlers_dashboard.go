package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"chessorbit/internal/analysis"
	"chessorbit/internal/auth"
	"chessorbit/internal/narrative"
	"chessorbit/internal/store"
)

var patternCopyCache = struct {
	sync.Mutex
	items map[string]cachedPatternCopy
}{items: make(map[string]cachedPatternCopy)}

type cachedPatternCopy struct {
	expires time.Time
	items   []patternCandidate
	status  string
}

type weaknessDTO struct {
	Rank        int    `json:"rank"`
	Tag         string `json:"tag"`
	Label       string `json:"label"`
	Occurrences int    `json:"occurrences"`
	EloCost     int    `json:"elo_cost"`
	Description string `json:"description"`
	TrainTheme  string `json:"train_theme"`
}

func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	ctx := r.Context()
	statsDays := 30
	windowKey := "30d"
	switch r.URL.Query().Get("window") {
	case "", "30d":
	case "90d":
		statsDays = 90
		windowKey = "90d"
	case "all":
		statsDays = 0
		windowKey = "all"
	default:
		writeErr(w, http.StatusBadRequest, `window must be "30d", "90d", or "all"`)
		return
	}

	stats, err := h.Store.DashboardStats(ctx, u.ID, statsDays)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	weakRows, err := h.Store.WeaknessAggregate(ctx, u.ID, statsDays)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	gamesInWindow, err := h.Store.GamesAnalyzed(ctx, u.ID, statsDays)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if gamesInWindow < 1 {
		gamesInWindow = 1
	}

	weaknesses := make([]weaknessDTO, 0, len(weakRows))
	for i, wr := range weakRows {
		weaknesses = append(weaknesses, weaknessDTO{
			Rank:        i + 1,
			Tag:         wr.Tag,
			Label:       analysis.TagLabel(wr.Tag),
			Occurrences: wr.Occurrences,
			EloCost:     eloCost(wr.WeightedLoss, gamesInWindow),
			Description: analysis.TagDescription(wr.Tag),
			TrainTheme:  wr.Tag,
		})
	}

	var gamesPrevious, gamesDelta, winRateDelta, accuracyDelta any
	if windowKey == "all" {
		gamesPrevious, gamesDelta, winRateDelta, accuracyDelta = nil, nil, nil, nil
	} else {
		gamesPrevious = stats.GamesPrev
		gamesDelta = stats.Games - stats.GamesPrev
		winRateDelta = round1((stats.WinRate - stats.WinRatePrev) * 100)
		accuracyDelta = deltaPtr(stats.AvgAccuracy, stats.AvgAccuracyPrev)
	}
	statsJSON := map[string]any{
		"games_analyzed": stats.Games,
		"games_previous": gamesPrevious,
		"games_delta":    gamesDelta,
		"win_rate":       round1(stats.WinRate * 100),
		"win_rate_delta": winRateDelta,
		"avg_accuracy":   roundPtr(stats.AvgAccuracy),
		"accuracy_delta": accuracyDelta,
		"elo_change":     stats.EloChange,
	}
	phaseAcc := map[string]any{
		"opening":    roundPtr(stats.AccOpening),
		"middlegame": roundPtr(stats.AccMiddlegame),
		"endgame":    roundPtr(stats.AccEndgame),
	}
	trend, err := h.Store.AccuracyTrend(ctx, u.ID, statsDays)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}

	patterns, patternStatus := h.patternDeck(ctx, u.ID, stats, statsDays)
	writeJSON(w, http.StatusOK, map[string]any{
		"window":         map[string]any{"key": windowKey, "days": statsDays},
		"window_days":    statsDays,
		"stats":          statsJSON,
		"weaknesses":     weaknesses,
		"phase_accuracy": phaseAcc,
		"trend":          trend,
		"patterns":       patterns,
		"pattern_status": patternStatus,
	})
}

type patternEvidence struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// patternCandidate is one game-derived insight for the pattern deck: the
// observation, the numbers behind it when numbers make sense, and — only
// sometimes — a concrete way to work on it. Deliberately the complex stuff:
// simple, fixable weaknesses live in the weakness profile instead.
type patternCandidate struct {
	Kind     string            `json:"kind"`
	Headline string            `json:"headline"`
	Finding  string            `json:"finding"`
	Evidence []patternEvidence `json:"evidence,omitempty"`
	Action   string            `json:"action,omitempty"`
	Concept  string            `json:"cta_concept,omitempty"`
	score    float64
}

// patternDeck evaluates every detector and returns the strongest insights,
// best-supported first. The dashboard shows them one card at a time.
func (h *Handler) patternDeck(ctx context.Context, userID string, stats *store.WindowStats, days int) ([]patternCandidate, string) {
	cands := h.patternCandidates(ctx, userID, stats, days)
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].score > cands[j].score })
	const maxCards = 3
	if len(cands) > maxCards {
		cands = cands[:maxCards]
	}
	if len(cands) == 0 {
		return []patternCandidate{}, "no_signal"
	}
	return h.generatePatternCopy(ctx, userID, days, cands)
}

// generatePatternCopy turns measured detector output into individualized
// coaching notes. With no configured coach it returns no synthetic insight.
func (h *Handler) generatePatternCopy(ctx context.Context, userID string, days int, candidates []patternCandidate) ([]patternCandidate, string) {
	if len(candidates) == 0 {
		return []patternCandidate{}, "no_signal"
	}
	fingerprint, _ := json.Marshal(candidates)
	sum := sha256.Sum256(fingerprint)
	key := fmt.Sprintf("%s:%d:%x", userID, days, sum[:8])
	patternCopyCache.Lock()
	if item, ok := patternCopyCache.items[key]; ok && time.Now().Before(item.expires) {
		patternCopyCache.Unlock()
		return item.items, item.status
	}
	patternCopyCache.Unlock()
	client := narrative.NewClient(h.Cfg.LLMProvider, h.Cfg.LLMAPIKey, h.Cfg.LLMModel, h.Cfg.LLMBaseURL)
	if !client.Available() {
		return []patternCandidate{}, "unavailable"
	}
	type evidenceInput struct {
		Kind     string            `json:"kind"`
		Evidence []patternEvidence `json:"evidence"`
	}
	input := make([]evidenceInput, 0, len(candidates))
	for _, candidate := range candidates {
		input = append(input, evidenceInput{candidate.Kind, candidate.Evidence})
	}
	data, _ := json.Marshal(input)
	prompt := fmt.Sprintf("Write one individualized chess-coach insight for each measured pattern below. These measurements were computed from this player's games in the same selected period. Interpret only the supplied pattern kind and evidence. Do not invent games, percentages, moves, or causes, and do not claim correlation proves causation. Keep numerical facts exactly as supplied. Avoid generic chess advice and canned slogans. For each item, describe what this player's evidence shows and give one concrete next step connected to it. Return only a JSON array with fields kind, headline (max 9 words), finding (1-2 concise sentences), action (one concise sentence). Keep the same kind values and order.\n\nMeasured patterns:\n%s", string(data))
	text, _, err := client.GenerateText(ctx, "You are a careful chess coach. Write grounded, concise feedback from the supplied measurements only.", prompt, 900)
	if err != nil {
		return []patternCandidate{}, "unavailable"
	}
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(strings.TrimPrefix(text, "```json"), "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)
	var generated []struct {
		Kind     string `json:"kind"`
		Headline string `json:"headline"`
		Finding  string `json:"finding"`
		Action   string `json:"action"`
	}
	if json.Unmarshal([]byte(text), &generated) != nil {
		return []patternCandidate{}, "unavailable"
	}
	byKind := make(map[string]struct{ Headline, Finding, Action string }, len(generated))
	for _, item := range generated {
		if len(item.Headline) > 120 || len(item.Finding) > 520 || len(item.Action) > 240 || strings.TrimSpace(item.Headline) == "" || strings.TrimSpace(item.Finding) == "" || strings.TrimSpace(item.Action) == "" {
			continue
		}
		byKind[item.Kind] = struct{ Headline, Finding, Action string }{item.Headline, item.Finding, item.Action}
	}
	out := make([]patternCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		copy, ok := byKind[candidate.Kind]
		if !ok {
			continue
		}
		candidate.Headline, candidate.Finding, candidate.Action = copy.Headline, copy.Finding, copy.Action
		out = append(out, candidate)
	}
	status := "available"
	if len(out) == 0 {
		status = "unavailable"
	}
	patternCopyCache.Lock()
	for cachedKey, item := range patternCopyCache.items {
		if time.Now().After(item.expires) {
			delete(patternCopyCache.items, cachedKey)
		}
	}
	patternCopyCache.items[key] = cachedPatternCopy{expires: time.Now().Add(15 * time.Minute), items: out, status: status}
	patternCopyCache.Unlock()
	return out, status
}

// patternCandidates runs every detector; each returns zero or one candidate
// with a score so the strongest, best-supported insight wins.
func (h *Handler) patternCandidates(ctx context.Context, userID string, stats *store.WindowStats, days int) []patternCandidate {
	var cands []patternCandidate

	// 1. Conversion: reached a clearly winning position, failed to win it.
	if cs, err := h.Store.ConversionStats(ctx, userID, days); err == nil && cs.WinningGames >= 4 {
		lost := cs.WinningGames - cs.Converted
		if lost >= 2 {
			c := patternCandidate{
				Kind:     "conversion",
				Headline: "Winning positions keep slipping through your fingers",
				Finding: fmt.Sprintf("You were 2.5+ pawns ahead in %d games over the last %d days — and only won %d of them. Converting is a skill of its own: trade pieces (not pawns), activate your king, and slow down while you're winning.",
					cs.WinningGames, days, cs.Converted),
				Action: "Review the games where the evaluation flipped back, and play them out from the winning side against the engine.",
				Evidence: []patternEvidence{
					{Label: "Reached winning", Value: fmt.Sprintf("%d games", cs.WinningGames)},
					{Label: "Converted", Value: fmt.Sprintf("%d", cs.Converted)},
					{Label: "Lost from there", Value: fmt.Sprintf("%d", lost)},
				},
				score: float64(lost) / float64(cs.WinningGames) * 100,
			}
			if cs.SlipTag != nil && cs.SlipTagGames >= 2 {
				label := strings.ToLower(analysis.TagLabel(*cs.SlipTag))
				c.Finding += fmt.Sprintf(" In those games, %s was the most common moment that let the advantage go.", label)
				c.Concept = *cs.SlipTag
				c.Action = fmt.Sprintf("Start with the %s moments below — that is exactly what training can fix.", label)
				c.Evidence = append(c.Evidence, patternEvidence{
					Label: "Main leak", Value: fmt.Sprintf("%s in %d games", analysis.TagLabel(*cs.SlipTag), cs.SlipTagGames),
				})
			} else {
				c.Concept = "mixed"
			}
			cands = append(cands, c)
		}
	}

	// 2. A phase whose accuracy collapses against the others.
	if stats.Games >= 5 && stats.AccOpening != nil && stats.AccMiddlegame != nil && stats.AccEndgame != nil {
		phaseAcc := []struct {
			name string
			acc  float64
		}{
			{"opening", *stats.AccOpening},
			{"middlegame", *stats.AccMiddlegame},
			{"endgame", *stats.AccEndgame},
		}
		worst := phaseAcc[0]
		for _, p := range phaseAcc {
			if p.acc < worst.acc {
				worst = p
			}
		}
		bestOther := -1.0
		for _, p := range phaseAcc {
			if p.name != worst.name && p.acc > bestOther {
				bestOther = p.acc
			}
		}
		if bestOther >= 0 && bestOther-worst.acc >= 8 {
			c := patternCandidate{
				Kind: "phase_drop",
				Finding: fmt.Sprintf("Across %d analyzed games your accuracy in the %s is %.0f%% — %.0f points below your best phase. ",
					stats.Games, worst.name, worst.acc, bestOther-worst.acc),
				Evidence: []patternEvidence{
					{"Opening", fmt.Sprintf("%.0f%%", *stats.AccOpening)},
					{"Middlegame", fmt.Sprintf("%.0f%%", *stats.AccMiddlegame)},
					{"Endgame", fmt.Sprintf("%.0f%%", *stats.AccEndgame)},
				},
				Concept: "mixed",
				score:   (bestOther - worst.acc) * 0.8,
			}
			switch worst.name {
			case "endgame":
				c.Headline = "Your endgame is where the points leak"
				c.Finding += "The endgame is decided by exact technique, not creativity — and it is the phase nobody practises."
				c.Action = "Play one of your lost endgames out against the engine, and drill the moments below."
				if tag, n, err := h.Store.TopEndgameLossTag(ctx, userID, days); err == nil && tag != nil && n >= 2 {
					c.Concept = *tag
				}
			case "middlegame":
				c.Headline = "Your middlegame plans run out first"
				c.Finding += "The opening gets studied and the endgame gets played; the middlegame gets improvised."
				c.Action = "Before trading pieces in the middlegame, name the pawn structure you want to reach."
			default:
				c.Headline = "You start slowly"
				c.Finding += "Opening accuracy is development and king safety, not memorised theory."
				c.Action = "Castle by move 10 and connect your rooks before looking for plans."
			}
			cands = append(cands, c)
		}
	}

	// 3. Accuracy drop under time pressure.
	if tp, err := h.Store.TimePressureAccuracies(ctx, userID, days, h.Cfg.TimePressureSeconds); err == nil &&
		tp.AccUnder != nil && tp.AccOverall != nil && tp.MovesUnder >= 20 {
		gap := *tp.AccOverall - *tp.AccUnder
		if gap >= 8 {
			cands = append(cands, patternCandidate{
				Kind:     "time_pressure_drop",
				Headline: "The clock is beating you",
				Finding: fmt.Sprintf("Under %s on the clock your accuracy is %.0f%% — versus %.0f%% with time to think (across %d pressured moves). That is a decision gap, not a knowledge gap: in time trouble you play the first move you see, not the best one.",
					humanDuration(h.Cfg.TimePressureSeconds), *tp.AccUnder, *tp.AccOverall, tp.MovesUnder),
				Action:  "In your next 5-minute games, name the opponent's threat out loud after move 15 before touching a piece.",
				Concept: analysis.TagTimePressure,
				Evidence: []patternEvidence{
					{Label: "Under pressure", Value: fmt.Sprintf("%.0f%%", *tp.AccUnder)},
					{Label: "With time", Value: fmt.Sprintf("%.0f%%", *tp.AccOverall)},
					{Label: "Pressured moves", Value: fmt.Sprintf("%d", tp.MovesUnder)},
				},
				score: gap,
			})
		}
	}

	// 4. Opening leak: a named opening where the user scores below average.
	if stats.WinRate > 0 {
		if opens, err := h.Store.OpeningWinRates(ctx, userID, days); err == nil {
			overall := stats.WinRate * 100
			for _, o := range opens {
				wr := float64(o.Wins) / float64(o.Games) * 100
				if o.Games >= 5 && wr <= overall-15 {
					cands = append(cands, patternCandidate{
						Kind:     "opening_leak",
						Headline: fmt.Sprintf("The %s is costing you games", o.Name),
						Finding: fmt.Sprintf("Across %d games in the %s you score %.0f%% — %.0f points below your %.0f%% average. The problem is rarely theory: it is reaching a position you recognise, and every new line is a new problem.",
							o.Games, o.Name, wr, overall-wr, overall),
						Action:  fmt.Sprintf("Pick one line in the %s and play it for your next 10 games — learn the plans, not the moves.", o.Name),
						Concept: "mixed",
						Evidence: []patternEvidence{
							{Label: "Opening", Value: o.Name},
							{Label: "Games", Value: fmt.Sprintf("%d", o.Games)},
							{Label: "Score", Value: fmt.Sprintf("%.0f%%", wr)},
							{Label: "Your average", Value: fmt.Sprintf("%.0f%%", overall)},
						},
						score: (overall - wr) * 0.6,
					})
					break
				}
			}
		}
	}

	// 5. Color asymmetry.
	if white, black, err := h.Store.ColorWinRates(ctx, userID, days); err == nil && white.Games >= 5 && black.Games >= 5 {
		wWr, bWr := white.WinRate(), black.WinRate()
		diff := wWr - bWr
		if math.Abs(diff) >= 15 {
			stronger, weaker := "White", "Black"
			if diff < 0 {
				stronger, weaker = "Black", "White"
			}
			cands = append(cands, patternCandidate{
				Kind:     "color_bias",
				Headline: fmt.Sprintf("You play two different games: %.0f%% as White, %.0f%% as Black", wWr, bWr),
				Finding: fmt.Sprintf("Over %d games with White and %d with Black, your %s score is %.0f points higher. As %s you are reacting from move one — without a plan for the first ten moves, you drift and defend.",
					white.Games, black.Games, stronger, math.Abs(diff), weaker),
				Action:  fmt.Sprintf("Choose one reply to 1.e4 and one to 1.d4 as %s and play them for a month — repetition beats theory.", weaker),
				Concept: "mixed",
				Evidence: []patternEvidence{
					{Label: "As White", Value: fmt.Sprintf("%.0f%% · %d games", wWr, white.Games)},
					{Label: "As Black", Value: fmt.Sprintf("%.0f%% · %d games", bWr, black.Games)},
				},
				score: math.Abs(diff) * 0.7,
			})
		}
	}

	// 6. Accuracy fades in the second half of your games.
	if before, after, nB, nA, err := h.Store.AccuracySplitByPly(ctx, userID, days, 30); err == nil &&
		before != nil && after != nil && nB >= 80 && nA >= 80 {
		gap := *before - *after
		if gap >= 7 {
			cands = append(cands, patternCandidate{
				Kind:     "late_move_drop",
				Headline: "Your accuracy fades in the second half",
				Finding: fmt.Sprintf("Through move 15 you average %.0f%% accuracy; after it, %.0f%% — a %.0f-point drop across %d moves. The first half runs on familiar patterns; the second half runs on calculation and stamina, and stamina is trainable.",
					*before, *after, gap, nA),
				Action:  "After move 15, spend five seconds on every move asking what the opponent's last move changed.",
				Concept: "mixed",
				Evidence: []patternEvidence{
					{Label: "Moves 1–15", Value: fmt.Sprintf("%.0f%%", *before)},
					{Label: "After move 15", Value: fmt.Sprintf("%.0f%%", *after)},
				},
				score: gap * 0.9,
			})
		}
	}

	// 7. Danger window: moments pile up in one stretch of the game. Too
	// subtle for numbers on the card — the insight is where the attention
	// goes, not a statistic to optimize.
	if bands, err := h.Store.MomentBands(ctx, userID, days); err == nil && bands.Total >= 12 {
		type band struct{ lo, hi, n int }
		all := []band{
			{1, 10, bands.M1to10},
			{11, 20, bands.M11to20},
			{21, 30, bands.M21to30},
			{31, 40, bands.M31to40},
			{41, 0, bands.M41plus},
		}
		best := all[0]
		for _, b := range all {
			if b.n > best.n {
				best = b
			}
		}
		share := float64(best.n) / float64(bands.Total) * 100
		if best.n >= 6 && share >= 45 {
			where := fmt.Sprintf("moves %d–%d", best.lo, best.hi)
			if best.hi == 0 {
				where = "the move-40-plus stretch"
			}
			cands = append(cands, patternCandidate{
				Kind:     "danger_window",
				Headline: "Your games have a danger window",
				Finding: fmt.Sprintf("Your serious mistakes cluster in %s. That is the stretch where the opening plan runs out and the middlegame has not been claimed yet — the position goes quiet for a few moves, and quiet is where attention slips.",
					where),
				Action: "Review the moments in this move range and compare what changed in the position before each one.",
				Evidence: []patternEvidence{
					{Label: "Most frequent range", Value: where},
					{Label: "Serious moments", Value: fmt.Sprintf("%d of %d", best.n, bands.Total)},
				},
				score: share * 0.5,
			})
		}
	}

	// 8. Capture reflex: the user's capture decisions cost far more than the
	// rest of their moves.
	if cs, err := h.Store.CaptureStats(ctx, userID, days); err == nil &&
		cs.Total >= 10 && cs.BigCaptures >= 5 && cs.AvgCapture != nil && cs.AvgQuiet != nil {
		gap := *cs.AvgCapture - *cs.AvgQuiet
		if gap >= 40 {
			cands = append(cands, patternCandidate{
				Kind:     "capture_reflex",
				Headline: "You go wrong when you take",
				Finding: fmt.Sprintf("When a move goes wrong it is often a capture — and those go wrong big: your capture mistakes average %.1f pawns lost, against %.1f for the rest. The capture itself is rarely the blunder; it is what it opens behind it.",
					*cs.AvgCapture/100, *cs.AvgQuiet/100),
				Evidence: []patternEvidence{
					{Label: "Captures costing ≥2 pawns", Value: fmt.Sprintf("%d", cs.BigCaptures)},
					{Label: "Avg cost when taking", Value: fmt.Sprintf("%.1f pawns", *cs.AvgCapture/100)},
					{Label: "Avg cost elsewhere", Value: fmt.Sprintf("%.1f pawns", *cs.AvgQuiet/100)},
				},
				score: gap*0.4 + float64(cs.BigCaptures)*4,
			})
		}
	}

	// 9. Piece blind spot: one piece type keeps starring in the big mistakes.
	if ps, err := h.Store.BigMomentPieceTypes(ctx, userID, days, 200); err == nil && ps.Total >= 8 {
		bestLetter, bestN := "", 0
		for _, l := range []string{"N", "B", "R", "Q", "K"} {
			if n := ps.Count(l); n > bestN {
				bestLetter, bestN = l, n
			}
		}
		share := float64(bestN) / float64(ps.Total) * 100
		if bestN >= 4 && share >= 40 {
			name := map[string]string{"N": "knight", "B": "bishop", "R": "rook", "Q": "queen", "K": "king"}[bestLetter]
			cands = append(cands, patternCandidate{
				Kind:     "piece_blind_spot",
				Headline: fmt.Sprintf("Your %s keeps getting you in trouble", name),
				Finding: fmt.Sprintf("Your %s is the most frequent accomplice: %d of your %d costliest moments moved it. The problem is rarely the piece — it is moving it before checking the square it lands on.",
					name, bestN, ps.Total),
				Action: fmt.Sprintf("Before moving your %s into a new square, list every enemy pawn, knight and bishop that attacks that square.", name),
				Evidence: []patternEvidence{
					{Label: fmt.Sprintf("Costly %s moves", name), Value: fmt.Sprintf("%d", bestN)},
					{Label: "Of your serious moments", Value: fmt.Sprintf("%.0f%%", share)},
				},
				score: share*0.5 + float64(bestN)*3,
			})
		}
	}

	// 10. Early deficit: the user's losses are already decided by move 10.
	if ec, err := h.Store.EvalAtPlyByResult(ctx, userID, days, 19); err == nil &&
		ec.LossAvg != nil && ec.LossGames >= 4 && *ec.LossAvg <= -70 {
		finding := fmt.Sprintf("By move 10 your losing games already average %.1f pawns down. Very little of the damage happens late — the games drift early and never come back",
			-*ec.LossAvg/100)
		ev := []patternEvidence{
			{Label: "Losses by move 10", Value: fmt.Sprintf("−%.1f pawns · %d games", -*ec.LossAvg/100, ec.LossGames)},
		}
		if ec.WinAvg != nil && ec.WinGames >= 3 {
			finding += fmt.Sprintf(", while your wins are %.1f up at the same point", *ec.WinAvg/100)
			ev = append(ev, patternEvidence{
				Label: "Wins by move 10",
				Value: fmt.Sprintf("%+.1f pawns · %d games", *ec.WinAvg/100, ec.WinGames),
			})
		}
		finding += "."
		cands = append(cands, patternCandidate{
			Kind:     "early_deficit",
			Headline: "Your losses are decided early",
			Finding:  finding,
			Action:   "Treat the first ten moves as one rehearsed unit — same structure every game, plans understood — and the middlegame gets a better starting point.",
			Evidence: ev,
			score:    -*ec.LossAvg*0.5 + float64(ec.LossGames)*3,
		})
	}

	// 11. Bishop-pair bias: results swing on one structural feature.
	if yes, no, err := h.Store.FlagSplit(ctx, userID, days, "bishop_pair_user"); err == nil &&
		yes.Games >= 5 && no.Games >= 5 {
		diff := yes.WinRate() - no.WinRate()
		if math.Abs(diff) >= 15 {
			strong, weak, strongName, weakName := yes, no, "holding the bishop pair", "without it"
			if diff < 0 {
				strong, weak, strongName, weakName = no, yes, "without the bishop pair", "holding it"
			}
			cands = append(cands, patternCandidate{
				Kind:     "bishop_pair_bias",
				Headline: "Bishops swing your results",
				Finding: fmt.Sprintf("You score %.0f%% %s and %.0f%% %s — a %.0f-point swing from one structure. The pair is not a bonus; it is a plan: open the position and let the two bishops work on both wings.",
					strong.WinRate(), strongName, weak.WinRate(), weakName, math.Abs(diff)),
				Action:  "When you can keep both bishops, trade pawns rather than pieces — open lines are the pair's whole point.",
				Concept: "mixed",
				Evidence: []patternEvidence{
					{Label: "Bishop pair", Value: fmt.Sprintf("%.0f%% · %d games", yes.WinRate(), yes.Games)},
					{Label: "Without", Value: fmt.Sprintf("%.0f%% · %d games", no.WinRate(), no.Games)},
				},
				score: math.Abs(diff) * 0.6,
			})
		}
	}

	return cands
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// eloCost turns a weighted centipawn loss into the estimated rating points a
// weakness costs per analyzed game in the window.
func eloCost(weightedLoss, gamesInWindow int) int {
	v := int(math.Round(float64(weightedLoss) / float64(gamesInWindow) / 100.0 * 8.0))
	if v < 5 {
		v = 5
	}
	if v > 300 {
		v = 300
	}
	return v
}

func roundPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	r := math.Round(*v*10) / 10
	return &r
}

func deltaPtr(current, prev *float64) *float64 {
	if current == nil || prev == nil {
		return nil
	}
	d := math.Round((*current-*prev)*10) / 10
	return &d
}

func humanDuration(seconds int) string {
	min := seconds / 60
	if min <= 1 {
		return "a minute"
	}
	return fmt.Sprintf("%d minutes", min)
}
