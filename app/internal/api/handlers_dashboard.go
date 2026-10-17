package api

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"postmortem/internal/analysis"
	"postmortem/internal/auth"
	"postmortem/internal/store"
)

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
	const statsDays = 30

	stats, err := h.Store.DashboardStats(ctx, u.ID, statsDays)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	weakRows, err := h.Store.WeaknessAggregate(ctx, u.ID, h.Cfg.WeaknessWindowDays)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	gamesInWindow, err := h.Store.GamesAnalyzed(ctx, u.ID, h.Cfg.WeaknessWindowDays)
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

	statsJSON := map[string]any{
		"games_analyzed": stats.Games,
		"games_delta":    stats.Games - stats.GamesPrev,
		"win_rate":       round1(stats.WinRate * 100),
		"win_rate_delta": round1((stats.WinRate - stats.WinRatePrev) * 100),
		"avg_accuracy":   roundPtr(stats.AvgAccuracy),
		"accuracy_delta": deltaPtr(stats.AvgAccuracy, stats.AvgAccuracyPrev),
		"elo_change":     stats.EloChange,
	}
	phaseAcc := map[string]any{
		"opening":    roundPtr(stats.AccOpening),
		"middlegame": roundPtr(stats.AccMiddlegame),
		"endgame":    roundPtr(stats.AccEndgame),
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"window_days":    statsDays,
		"stats":          statsJSON,
		"weaknesses":     weaknesses,
		"phase_accuracy": phaseAcc,
		"pattern":        h.spotlightPattern(ctx, u.ID, stats),
	})
}

type patternEvidence struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// patternCandidate is one game-derived insight. The dashboard presents the
// winner as a case file — what the data shows, what it means, and the drill
// that fixes it — deliberately shaped differently from the weakness profile
// sitting next to it.
type patternCandidate struct {
	kind     string
	headline string
	finding  string // the observation, with real numbers from these games
	why      string // what it means in practical play
	action   string // the concrete way to work on it
	concept  string // training concept for the CTA ("" hides the button)
	evidence []patternEvidence
	score    float64 // effect size × confidence; strongest candidates win
}

// spotlightPattern evaluates the pattern detectors and returns the strongest
// pick, rotating weekly among the top three so the card stays fresh without
// ever showing something the games don't support.
func (h *Handler) spotlightPattern(ctx context.Context, userID string, stats *store.WindowStats) map[string]any {
	cands := h.patternCandidates(ctx, userID, stats)
	if len(cands) == 0 {
		return nil
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].score > cands[j].score })
	top := cands
	if len(top) > 3 {
		top = top[:3]
	}
	week := time.Now().UTC().Format("2006-W02")
	p := top[int(fnv32(userID+"|"+week))%len(top)]
	out := map[string]any{
		"kind":     p.kind,
		"headline": p.headline,
		"finding":  p.finding,
		"why":      p.why,
		"action":   p.action,
		"evidence": p.evidence,
	}
	if p.concept != "" {
		out["cta_concept"] = p.concept
	}
	return out
}

// patternCandidates runs every detector; each returns zero or one candidate
// with a score so the strongest, best-supported insight wins.
func (h *Handler) patternCandidates(ctx context.Context, userID string, stats *store.WindowStats) []patternCandidate {
	days := h.Cfg.WeaknessWindowDays
	var cands []patternCandidate

	// 1. Conversion: reached a clearly winning position, failed to win it.
	if cs, err := h.Store.ConversionStats(ctx, userID, days); err == nil && cs.WinningGames >= 4 {
		lost := cs.WinningGames - cs.Converted
		if lost >= 2 {
			c := patternCandidate{
				kind:     "conversion",
				headline: "Winning positions keep slipping through your fingers",
				finding: fmt.Sprintf("You were 2.5+ pawns ahead in %d games over the last %d days — and only won %d of them.",
					cs.WinningGames, days, cs.Converted),
				why:    "Games are rarely lost in the opening; they get thrown away after the hard part is done. Converting is a teachable skill: trade pieces (not pawns), activate your king in the endgame, and slow down while you're winning.",
				action: "Review the games where the evaluation flipped back, and play them out from the winning side against the engine.",
				evidence: []patternEvidence{
					{Label: "Reached winning", Value: fmt.Sprintf("%d games", cs.WinningGames)},
					{Label: "Converted", Value: fmt.Sprintf("%d", cs.Converted)},
					{Label: "Lost from there", Value: fmt.Sprintf("%d", lost)},
				},
				score: float64(lost) / float64(cs.WinningGames) * 100,
			}
			if cs.SlipTag != nil && cs.SlipTagGames >= 2 {
				label := strings.ToLower(analysis.TagLabel(*cs.SlipTag))
				c.finding += fmt.Sprintf(" In those games, %s was the most common moment that let the advantage go.", label)
				c.concept = *cs.SlipTag
				c.action = fmt.Sprintf("Start with the %s moments below — that is exactly what training can fix.", label)
				c.evidence = append(c.evidence, patternEvidence{
					Label: "Main leak", Value: fmt.Sprintf("%s in %d games", analysis.TagLabel(*cs.SlipTag), cs.SlipTagGames),
				})
			} else {
				c.concept = "mixed"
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
				kind: "phase_drop",
				finding: fmt.Sprintf("Across %d analyzed games your accuracy in the %s is %.0f%% — %.0f points below your best phase.",
					stats.Games, worst.name, worst.acc, bestOther-worst.acc),
				evidence: []patternEvidence{
					{"Opening", fmt.Sprintf("%.0f%%", *stats.AccOpening)},
					{"Middlegame", fmt.Sprintf("%.0f%%", *stats.AccMiddlegame)},
					{"Endgame", fmt.Sprintf("%.0f%%", *stats.AccEndgame)},
				},
				concept: "mixed",
				score:   (bestOther - worst.acc) * 0.8,
			}
			switch worst.name {
			case "endgame":
				c.headline = "Your endgame is where the points leak"
				c.why = "Most club games end in simplified positions where exact technique beats creativity — yet the endgame is the phase nobody practices."
				c.action = "Play one of your lost endgames out against the engine, and drill the moments below."
				if tag, n, err := h.Store.TopEndgameLossTag(ctx, userID, days); err == nil && tag != nil && n >= 2 {
					c.concept = *tag
				}
			case "middlegame":
				c.headline = "Your middlegame plans run out first"
				c.why = "The opening gets studied, the endgame gets played, and the middlegame gets improvised. Losing accuracy there means the plan is over before the tactics start."
				c.action = "Before trading pieces in the middlegame, name the pawn structure you want to reach."
			default:
				c.headline = "You start slowly"
				c.why = "Opening accuracy is development and king safety, not memorized theory. Early inaccuracies create long-term weaknesses."
				c.action = "Castle by move 10 and connect your rooks before looking for plans."
			}
			cands = append(cands, c)
		}
	}

	// 3. Accuracy drop under time pressure.
	if tp, err := h.Store.TimePressureAccuracies(ctx, userID, 30, h.Cfg.TimePressureSeconds); err == nil &&
		tp.AccUnder != nil && tp.AccOverall != nil && tp.MovesUnder >= 20 {
		gap := *tp.AccOverall - *tp.AccUnder
		if gap >= 8 {
			cands = append(cands, patternCandidate{
				kind:     "time_pressure_drop",
				headline: "The clock is beating you",
				finding: fmt.Sprintf("Under %s on the clock your accuracy is %.0f%% — versus %.0f%% with time to think (across %d pressured moves).",
					humanDuration(h.Cfg.TimePressureSeconds), *tp.AccUnder, *tp.AccOverall, tp.MovesUnder),
				why:     "This is a decision gap, not a knowledge gap. In time trouble players play the first move they see — usually the familiar one, not the best one.",
				action:  "In your next 5-minute games, name the opponent's threat out loud after move 15 before touching a piece.",
				concept: analysis.TagTimePressure,
				evidence: []patternEvidence{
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
						kind:     "opening_leak",
						headline: fmt.Sprintf("The %s is costing you games", o.Name),
						finding: fmt.Sprintf("Across %d games in the %s you score %.0f%% — %.0f points below your %.0f%% average.",
							o.Games, o.Name, wr, overall-wr, overall),
						why:     "Opening score is rarely about knowledge; it's about reaching familiar positions. If every game enters a different line, you're solving new problems from move 3.",
						action:  fmt.Sprintf("Pick one line in the %s and play it for your next 10 games — learn the plans, not the moves.", o.Name),
						concept: "mixed",
						evidence: []patternEvidence{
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
				kind:     "color_bias",
				headline: fmt.Sprintf("You play two different games: %.0f%% as White, %.0f%% as Black", wWr, bWr),
				finding: fmt.Sprintf("Over %d games with White and %d with Black, your %s score is %.0f points higher.",
					white.Games, black.Games, stronger, math.Abs(diff)),
				why:     fmt.Sprintf("With %s you are reacting from move one. Without a plan for the first ten moves you drift into passive positions and spend the rest of the game defending.", weaker),
				action:  fmt.Sprintf("Choose one reply to 1.e4 and one to 1.d4 as %s and play them for a month — repetition beats theory.", weaker),
				concept: "mixed",
				evidence: []patternEvidence{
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
				kind:     "late_move_drop",
				headline: "Your accuracy fades in the second half",
				finding: fmt.Sprintf("Through move 15 you average %.0f%% accuracy; after it, %.0f%% — a %.0f-point drop across %d moves.",
					*before, *after, gap, nA),
				why:     "The first half runs on familiar patterns; the second half runs on calculation and stamina. That is where technique separates players — and stamina is trainable.",
				action:  "After move 15, spend five seconds on every move asking what the opponent's last move changed.",
				concept: "mixed",
				evidence: []patternEvidence{
					{Label: "Moves 1–15", Value: fmt.Sprintf("%.0f%%", *before)},
					{Label: "After move 15", Value: fmt.Sprintf("%.0f%%", *after)},
				},
				score: gap * 0.9,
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

func fnv32(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}
