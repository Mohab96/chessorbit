package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"chessorbit/internal/auth"
	"chessorbit/internal/store"
)

type conceptDetailDTO struct {
	Concept  conceptMetaDTO      `json:"concept"`
	Window   conceptWindowDTO    `json:"window"`
	Summary  conceptSummaryDTO   `json:"summary"`
	Moments  []weaknessMomentDTO `json:"moments"`
	PageInfo conceptPageInfoDTO  `json:"pageInfo"`
}

type conceptMetaDTO struct {
	Slug        string `json:"slug"`
	Label       string `json:"label"`
	Category    string `json:"category"`
	Description string `json:"description"`
}

type conceptWindowDTO struct {
	Key  string  `json:"key"`
	From *string `json:"from"`
	To   string  `json:"to"`
}

type conceptSummaryDTO struct {
	MomentCount   int               `json:"momentCount"`
	MistakeCount  int               `json:"mistakeCount"`
	MissedCount   int               `json:"missedCount"`
	GamesAffected int               `json:"gamesAffected"`
	EstEloCost    int               `json:"estEloCost"`
	Solve         *weaknessSolveDTO `json:"solve"`
	ByPhase       conceptPhaseDTO   `json:"byPhase"`
	ByColor       conceptColorDTO   `json:"byColor"`
}

type conceptPhaseDTO struct {
	Opening    int `json:"opening"`
	Middlegame int `json:"middlegame"`
	Endgame    int `json:"endgame"`
}

type conceptColorDTO struct {
	White int `json:"white"`
	Black int `json:"black"`
}

type conceptPageInfoDTO struct {
	Offset        int  `json:"offset"`
	Limit         int  `json:"limit"`
	TotalMatching int  `json:"totalMatching"`
	HasMore       bool `json:"hasMore"`
}

func (h *Handler) weaknessConceptDetail(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	slug := chi.URLParam(r, "concept")
	concept, ok := weaknessConceptBySlug(slug)
	if !ok {
		writeErr(w, http.StatusNotFound, "unknown concept")
		return
	}

	q := r.URL.Query()
	windowKey, result, phase, err := parseConceptDetailFilters(q.Get("window"), q.Get("result"), q.Get("phase"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	now := time.Now().UTC()
	var from *time.Time
	switch windowKey {
	case "30d":
		v := now.AddDate(0, 0, -30)
		from = &v
	case "90d":
		v := now.AddDate(0, 0, -90)
		from = &v
	case "all":
	}
	limit, offset := conceptPagination(q.Get("limit"), q.Get("offset"))
	to := now
	tags := concept.Tags
	sources := []store.WeaknessConceptSource{{Slug: concept.Slug, Tags: conceptAliases(concept)}}

	ctx := r.Context()
	stats, err := h.Store.WeaknessConceptSummary(ctx, u.ID, from, to, tags)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	games, err := h.Store.WeaknessProfileGames(ctx, u.ID, from, nil, to)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	solves, err := h.Store.WeaknessPuzzleSolves(ctx, u.ID, sources)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	items, totalMatching, err := h.Store.WeaknessConceptMoments(ctx, u.ID, from, to, tags, result, phase, limit, offset)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	items = filterPrimaryConceptMoments(items, concept)

	var solve *weaknessSolveDTO
	for _, row := range solves {
		if row.Concept == concept.Slug && row.Attempts >= 5 {
			solve = &weaknessSolveDTO{Rate: float64(row.Solved) / float64(row.Attempts), Attempts: row.Attempts}
			break
		}
	}
	var elo int
	if stats.WeightedLoss > 0 && games.Current > 0 {
		elo = eloCost(stats.WeightedLoss, games.Current)
	}
	fromString := (*string)(nil)
	if from != nil {
		v := from.Format(time.RFC3339)
		fromString = &v
	}
	moments := make([]weaknessMomentDTO, 0, len(items))
	for _, item := range items {
		moments = append(moments, *weaknessMoment(item))
	}
	writeJSON(w, http.StatusOK, conceptDetailDTO{
		Concept: conceptMetaDTO{Slug: concept.Slug, Label: concept.Label, Category: concept.Category, Description: concept.Description},
		Window:  conceptWindowDTO{Key: windowKey, From: fromString, To: now.Format(time.RFC3339)},
		Summary: conceptSummaryDTO{
			MomentCount: stats.MomentCount, MistakeCount: stats.MistakeCount, MissedCount: stats.MissedCount,
			GamesAffected: stats.GamesAffected, EstEloCost: elo, Solve: solve,
			ByPhase: conceptPhaseDTO{Opening: stats.Opening, Middlegame: stats.Middlegame, Endgame: stats.Endgame},
			ByColor: conceptColorDTO{White: stats.White, Black: stats.Black},
		},
		Moments:  moments,
		PageInfo: conceptPageInfoDTO{Offset: offset, Limit: limit, TotalMatching: totalMatching, HasMore: offset+len(moments) < totalMatching},
	})
}

func parseConceptDetailFilters(windowKey, result, phase string) (string, string, string, error) {
	if windowKey == "" {
		windowKey = "90d"
	}
	if windowKey != "30d" && windowKey != "90d" && windowKey != "all" {
		return "", "", "", errors.New("window must be 30d, 90d, or all")
	}
	if result == "" {
		result = "all"
	}
	if result != "all" && result != "loss" && result != "win" && result != "draw" {
		return "", "", "", errors.New("result must be all, loss, win, or draw")
	}
	if phase == "" {
		phase = "all"
	}
	if phase != "all" && phase != "opening" && phase != "middlegame" && phase != "endgame" {
		return "", "", "", errors.New("phase must be all, opening, middlegame, or endgame")
	}
	return windowKey, result, phase, nil
}

func filterPrimaryConceptMoments(items []store.WeaknessProfileMoment, concept weaknessConcept) []store.WeaknessProfileMoment {
	out := make([]store.WeaknessProfileMoment, 0, len(items))
	for _, item := range items {
		for _, tag := range concept.Tags {
			if item.Tag == tag {
				out = append(out, item)
				break
			}
		}
	}
	return out
}

func conceptPagination(limitRaw, offsetRaw string) (limit, offset int) {
	limit = 12
	if value, err := strconv.Atoi(limitRaw); err == nil && value > 0 && value <= 100 {
		limit = value
	}
	if value, err := strconv.Atoi(offsetRaw); err == nil && value > 0 {
		offset = value
	}
	return limit, offset
}
