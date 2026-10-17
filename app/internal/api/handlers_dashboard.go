package api

import (
	"context"
	"fmt"
	"math"
	"net/http"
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
		eloCost := int(math.Round(float64(wr.WeightedLoss) / float64(gamesInWindow) / 100.0 * 8.0))
		if eloCost < 5 {
			eloCost = 5
		}
		if eloCost > 300 {
			eloCost = 300
		}
		weaknesses = append(weaknesses, weaknessDTO{
			Rank:        i + 1,
			Tag:         wr.Tag,
			Label:       analysis.TagLabel(wr.Tag),
			Occurrences: wr.Occurrences,
			EloCost:     eloCost,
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

type patternCandidate struct {
	kind     string
	headline string
	detail   string
	concept  string
}

// spotlightPattern evaluates the five pattern detectors described in the spec
// and returns one deterministic pick per user per week (or nil).
func (h *Handler) spotlightPattern(ctx context.Context, userID string, stats *store.WindowStats) map[string]any {
	var cands []patternCandidate

	// 1. Accuracy drop under time pressure.
	if tp, err := h.Store.TimePressureAccuracies(ctx, userID, 30, h.Cfg.TimePressureSeconds); err == nil &&
		tp.AccUnder != nil && tp.AccOverall != nil &&
		tp.MovesUnder >= 20 && *tp.AccOverall-*tp.AccUnder >= 10 {
		cands = append(cands, patternCandidate{
			kind:     "time_pressure_drop",
			headline: "Your accuracy drops under time pressure",
			detail: fmt.Sprintf(
				"Across the last 30 days your accuracy is %.0f%% while under %s on the clock, versus %.0f%% overall. Practicing fast recognition helps here.",
				*tp.AccUnder, humanDuration(h.Cfg.TimePressureSeconds), *tp.AccOverall),
			concept: analysis.TagTimePressure,
		})
	}

	// 2. Opening leak: an opening where the user scores far below their average.
	if opens, err := h.Store.OpeningWinRates(ctx, userID, h.Cfg.WeaknessWindowDays); err == nil {
		if overall, err := h.Store.DashboardStats(ctx, userID, h.Cfg.WeaknessWindowDays); err == nil && overall.WinRate > 0 {
			overallPct := overall.WinRate * 100
			for _, o := range opens {
				wr := float64(o.Wins) / float64(o.Games) * 100
				if o.Games >= 5 && wr <= overallPct-15 {
					cands = append(cands, patternCandidate{
						kind:     "opening_leak",
						headline: fmt.Sprintf("Trouble in the %s", o.Name),
						detail: fmt.Sprintf(
							"You score %.0f%% in the %s across %d games, versus %.0f%% overall. A few notes on its main plans would go a long way.",
							wr, o.Name, o.Games, overallPct),
						concept: "mixed",
					})
					break
				}
			}
		}
	}

	// 3. Endgame cluster: most common concept in endgame losses.
	if tag, losses, err := h.Store.TopEndgameLossTag(ctx, userID, h.Cfg.WeaknessWindowDays); err == nil && tag != nil && losses >= 3 {
		cands = append(cands, patternCandidate{
			kind:     "endgame_cluster",
			headline: "Your endgames keep coming down to one thing",
			detail: fmt.Sprintf(
				"%d of your recent losses included critical endgame moments tagged \"%s\". Endgame technique is the cheapest rating you'll ever buy.",
				losses, *tag),
			concept: *tag,
		})
	}

	// 4. Color bias.
	if white, black, err := h.Store.ColorWinRates(ctx, userID, h.Cfg.WeaknessWindowDays); err == nil &&
		white.Games >= 5 && black.Games >= 5 {
		diff := white.WinRate() - black.WinRate()
		if math.Abs(diff) >= 15 {
			stronger, weaker := "White", "Black"
			if diff < 0 {
				stronger, weaker = "Black", "White"
			}
			cands = append(cands, patternCandidate{
				kind:     "color_bias",
				headline: fmt.Sprintf("You are much stronger with %s", stronger),
				detail: fmt.Sprintf(
					"Win rate with White: %.0f%%; with Black: %.0f%%. Learning a solid %s repertoire is the quickest fix.",
					white.WinRate(), black.WinRate(), weaker),
				concept: "mixed",
			})
		}
	}

	// 5. Bishop pair / opposite-colored bishops conversion.
	if yes, no, err := h.Store.FlagSplit(ctx, userID, h.Cfg.WeaknessWindowDays, "bishop_pair_user"); err == nil &&
		yes.Games >= 5 && no.Games >= 5 {
		diff := yes.WinRate() - no.WinRate()
		if math.Abs(diff) >= 15 {
			verdict := "thrive"
			if diff < 0 {
				verdict = "struggle"
			}
			cands = append(cands, patternCandidate{
				kind:     "bishop_pair",
				headline: "The bishop pair changes your games",
				detail: fmt.Sprintf(
					"With the bishop pair you score %.0f%%, without it %.0f%% — you %s when you have it. Trading into it (or avoiding trades) is a practical lever.",
					yes.WinRate(), no.WinRate(), verdict),
				concept: "king safety",
			})
		}
	}
	if yes, no, err := h.Store.FlagSplit(ctx, userID, h.Cfg.WeaknessWindowDays, "ocb"); err == nil &&
		yes.Games >= 5 && no.Games >= 5 {
		diff := yes.WinRate() - no.WinRate()
		if math.Abs(diff) >= 20 {
			cands = append(cands, patternCandidate{
				kind:     "opposite_bishops",
				headline: "Opposite-colored bishops are decisive for you",
				detail: fmt.Sprintf(
					"In opposite-colored bishop games you score %.0f%% versus %.0f%% otherwise. In these positions the attacker usually wins — be the attacker.",
					yes.WinRate(), no.WinRate()),
				concept: "mixed",
			})
		}
	}

	if len(cands) == 0 {
		return nil
	}
	// Deterministic weekly pick.
	week := time.Now().UTC().Format("2006-W02")
	idx := int(fnv32(userID+"|"+week)) % len(cands)
	p := cands[idx]
	out := map[string]any{
		"kind":     p.kind,
		"headline": p.headline,
		"detail":   p.detail,
	}
	if p.concept != "" {
		out["cta_concept"] = p.concept
	}
	return out
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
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
