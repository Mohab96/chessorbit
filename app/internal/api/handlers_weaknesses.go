package api

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"postmortem/internal/analysis"
	"postmortem/internal/auth"
	"postmortem/internal/store"
)

// weaknessItemDTO is one row on the weakness profile page: the dashboard DTO
// plus a worst-moment example that proves the count is real.
type weaknessItemDTO struct {
	weaknessDTO
	Example *store.MomentItem `json:"example"`
}

// weaknesses lists every concept weakness over the window (the dashboard
// shows only the top few and links here).
func (h *Handler) weaknesses(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	ctx := r.Context()
	rows, err := h.Store.WeaknessAggregate(ctx, u.ID, h.Cfg.WeaknessWindowDays)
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
	items := make([]weaknessItemDTO, 0, len(rows))
	for i, wr := range rows {
		item := weaknessItemDTO{
			weaknessDTO: weaknessDTO{
				Rank:        i + 1,
				Tag:         wr.Tag,
				Label:       analysis.TagLabel(wr.Tag),
				Occurrences: wr.Occurrences,
				EloCost:     eloCost(wr.WeightedLoss, gamesInWindow),
				Description: analysis.TagDescription(wr.Tag),
				TrainTheme:  wr.Tag,
			},
		}
		if ms, _, err := h.Store.WeaknessMoments(ctx, u.ID, wr.Tag, h.Cfg.WeaknessWindowDays, 1, 0); err == nil && len(ms) > 0 {
			item.Example = &ms[0]
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"window_days": h.Cfg.WeaknessWindowDays,
		"weaknesses":  items,
	})
}

// weaknessMoments pages through every moment behind a weakness — the
// "see those 152 moments" drill-down.
func (h *Handler) weaknessMoments(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	ctx := r.Context()
	tag := chi.URLParam(r, "tag")
	limit, offset := 50, 0
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 && v <= 200 {
		limit = v
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && v >= 0 {
		offset = v
	}
	items, total, err := h.Store.WeaknessMoments(ctx, u.ID, tag, h.Cfg.WeaknessWindowDays, limit, offset)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if items == nil {
		items = []store.MomentItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tag":         tag,
		"label":       analysis.TagLabel(tag),
		"description": analysis.TagDescription(tag),
		"total":       total,
		"items":       items,
	})
}
