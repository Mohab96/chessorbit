package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"time"

	"postmortem/internal/auth"
	"postmortem/internal/fixtures"
	"postmortem/internal/model"
)

const loadTestEmail = "loadtest@postmortem.local"

func (h *Handler) adminListLoadTests(w http.ResponseWriter, r *http.Request) {
	items, err := h.Store.ListLoadTests(r.Context(), 30)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load tests")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type startLoadTestReq struct {
	Games int `json:"games"`
}

func (h *Handler) adminStartLoadTest(w http.ResponseWriter, r *http.Request) {
	var req startLoadTestReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Games < 1 || req.Games > 20 {
		writeErr(w, http.StatusBadRequest, "choose between 1 and 20 games")
		return
	}
	fixtureGames, err := fixtures.LoadDir(h.Cfg.FixturesDir)
	if err != nil || len(fixtureGames) == 0 {
		writeErr(w, http.StatusInternalServerError, "analysis fixtures are unavailable on this server")
		return
	}
	raw, hash, err := auth.NewOpaqueToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not prepare test user")
		return
	}
	_ = raw
	userID, err := h.Store.LoadTestUserID(r.Context(), loadTestEmail, hash)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not prepare test user")
		return
	}
	actor := auth.UserFrom(r.Context())
	testID, err := h.Store.CreateLoadTest(r.Context(), actor.ID, req.Games, len(fixtureGames))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not start test")
		return
	}
	for i := 0; i < req.Games; i++ {
		fg := fixtureGames[i%len(fixtureGames)]
		ext := fmt.Sprintf("loadtest:%s:%d", testID, i)
		now := time.Now()
		numMoves := fg.NumMoves
		color := fg.PlayerColor
		g := &model.Game{
			UserID:           userID,
			Source:           "manual",
			ExternalID:       &ext,
			PGN:              fg.PGN,
			Result:           fg.Result,
			PlayerColor:      &color,
			OpponentUsername: fg.OpponentUsername,
			UserRating:       fg.UserRating,
			OpponentRating:   fg.OpponentRating,
			TimeClass:        fg.TimeClass,
			TimeControl:      fg.TimeControl,
			OpeningName:      fg.OpeningName,
			ECOCode:          fg.ECOCode,
			NumMoves:         &numMoves,
			PlayedAt:         &now,
		}
		gameID, inserted, err := h.Store.InsertGameIfNew(r.Context(), g)
		if err != nil || !inserted {
			_ = h.Store.FinalizeLoadTest(r.Context(), testID, "failed",
				map[string]any{"error": "could not insert fixture game"})
			writeErr(w, http.StatusInternalServerError, "could not create test game")
			return
		}
		jobID, err := h.Store.EnqueueJobID(r.Context(), "analyze_game", map[string]any{
			"game_id": gameID, "skip_narrative": true,
		}, time.Now())
		if err != nil {
			_ = h.Store.FinalizeLoadTest(r.Context(), testID, "failed",
				map[string]any{"error": "could not queue analysis"})
			writeErr(w, http.StatusInternalServerError, "could not queue test game")
			return
		}
		if err := h.Store.AddLoadTestGame(r.Context(), testID, gameID, jobID); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not record test game")
			return
		}
	}
	_ = h.Store.AddAudit(r.Context(), actor.ID, "loadtest_start", nil,
		map[string]any{"test_id": testID, "games": req.Games})
	h.respondLoadTest(w, r, testID, http.StatusCreated)
}

func (h *Handler) adminGetLoadTest(w http.ResponseWriter, r *http.Request) {
	h.respondLoadTest(w, r, chiURLParam(r, "id"), http.StatusOK)
}

func (h *Handler) respondLoadTest(w http.ResponseWriter, r *http.Request, id string, status int) {
	detail, err := h.Store.GetLoadTest(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load test")
		return
	}
	if detail == nil {
		writeErr(w, http.StatusNotFound, "test not found")
		return
	}
	detail = h.finalizeLoadTest(r.Context(), detail)
	writeJSON(w, status, detail)
}

// finalizeLoadTest computes the report once every job has reached a terminal
// state. It is idempotent and safe to call from every detail poll.
func (h *Handler) finalizeLoadTest(ctx context.Context, d *model.LoadTestDetail) *model.LoadTestDetail {
	if d.Status != "running" || len(d.Games) == 0 {
		return d
	}
	done, failed := 0, 0
	var runs, queues []int64
	var latestFinished time.Time
	for _, g := range d.Games {
		switch g.JobStatus {
		case "done":
			done++
		case "failed":
			failed++
		default:
			return d
		}
		if g.RunMS != nil {
			runs = append(runs, *g.RunMS)
		}
		if g.QueueMS != nil {
			queues = append(queues, *g.QueueMS)
		}
		if g.FinishedAt != nil && g.FinishedAt.After(latestFinished) {
			latestFinished = *g.FinishedAt
		}
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i] < runs[j] })
	sort.Slice(queues, func(i, j int) bool { return queues[i] < queues[j] })
	status := "done"
	if done == 0 {
		status = "failed"
	}
	wall := time.Since(d.StartedAt)
	if !latestFinished.IsZero() {
		wall = latestFinished.Sub(d.StartedAt)
	}
	summary := map[string]any{
		"total": len(d.Games), "done": done, "failed": failed,
		"p50_ms": percentile(runs, 50), "p95_ms": percentile(runs, 95),
		"avg_ms": average(runs), "avg_queue_ms": average(queues),
		"wall_ms": wall.Milliseconds(),
	}
	if err := h.Store.FinalizeLoadTest(ctx, d.ID, status, summary); err != nil {
		return d
	}
	refreshed, err := h.Store.GetLoadTest(ctx, d.ID)
	if err != nil || refreshed == nil {
		return d
	}
	return refreshed
}

func percentile(sorted []int64, p int) int64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := (p * (len(sorted) - 1)) / 100
	return sorted[idx]
}

func average(values []int64) int64 {
	if len(values) == 0 {
		return 0
	}
	var sum int64
	for _, v := range values {
		sum += v
	}
	return sum / int64(len(values))
}

func (h *Handler) adminDeleteLoadTest(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	detail, err := h.Store.GetLoadTest(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load test")
		return
	}
	if detail == nil {
		writeErr(w, http.StatusNotFound, "test not found")
		return
	}
	detail = h.finalizeLoadTest(r.Context(), detail)
	if detail.Status == "running" {
		writeErr(w, http.StatusBadRequest, "wait for the test to finish before deleting it")
		return
	}
	if err := h.Store.DeleteLoadTest(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not delete test")
		return
	}
	actor := auth.UserFrom(r.Context())
	_ = h.Store.AddAudit(r.Context(), actor.ID, "loadtest_delete", nil, map[string]any{"test_id": id})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
