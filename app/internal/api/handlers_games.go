package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"postmortem/internal/analysis"
	"postmortem/internal/auth"
	"postmortem/internal/ingest"
	"postmortem/internal/model"
	"postmortem/internal/store"
)

type importReq struct {
	Source   string `json:"source"`   // lichess | chess_com
	Username string `json:"username"` // optional; saved to profile
	Older    bool   `json:"older"`    // fetch a page of older games
}

func (h *Handler) importGames(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if !h.requireVerified(w, r) {
		return
	}
	if !importLimiter.Allow(u.ID) {
		writeErr(w, http.StatusTooManyRequests, "one import at a time, please")
		return
	}
	if limit := h.settings(r.Context()).ImportDailyLimit; limit > 0 {
		if n, err := h.Store.CountGamesCreatedSince(r.Context(), u.ID, time.Now().Add(-24*time.Hour)); err == nil && n >= limit {
			writeErr(w, http.StatusTooManyRequests, "daily import limit reached; try again tomorrow")
			return
		}
	}
	var req importReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Source != "lichess" && req.Source != "chess_com" {
		writeErr(w, http.StatusBadRequest, `source must be "lichess" or "chess_com"`)
		return
	}
	if req.Older {
		writeErr(w, http.StatusBadRequest, "older games require an admin-approved expansion request")
		return
	}
	if req.Username != "" && !usernameRe.MatchString(req.Username) {
		writeErr(w, http.StatusBadRequest, "invalid username")
		return
	}

	// Save a provided username to the profile (and sync on the same job).
	lichess, chesscom := u.LichessUsername, u.ChessComUsername
	if req.Username != "" {
		v := req.Username
		if req.Source == "lichess" {
			lichess = &v
		} else {
			chesscom = &v
		}
		if err := h.Store.UpdateUserProfile(r.Context(), u.ID, lichess, chesscom, u.TimeClasses); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not save username")
			return
		}
	}

	jobType := "ingest_lichess"
	if req.Source == "chess_com" {
		jobType = "ingest_chesscom"
	}
	// Final check that a username exists for the chosen source.
	username := ""
	if req.Username != "" {
		username = req.Username
	} else if req.Source == "lichess" && lichess != nil {
		username = *lichess
	} else if req.Source == "chess_com" && chesscom != nil {
		username = *chesscom
	}
	if username == "" {
		writeErr(w, http.StatusBadRequest, "no "+req.Source+" username configured")
		return
	}

	if err := h.Store.EnqueueJob(r.Context(), jobType,
		map[string]any{"user_id": u.ID, "older": req.Older}, time.Now()); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not queue import")
		return
	}
	h.track(r.Context(), &u.ID, "import_queued", "/games", map[string]any{"source": req.Source})
	writeJSON(w, http.StatusAccepted, map[string]any{"queued": true})
}

func (h *Handler) requestGameExpansion(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if !h.requireVerified(w, r) {
		return
	}
	var req struct {
		Source string `json:"source"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Source != "lichess" && req.Source != "chess_com" {
		writeErr(w, http.StatusBadRequest, `source must be "lichess" or "chess_com"`)
		return
	}
	usernameConfigured := req.Source == "lichess" && u.LichessUsername != nil && *u.LichessUsername != "" ||
		req.Source == "chess_com" && u.ChessComUsername != nil && *u.ChessComUsername != ""
	if !usernameConfigured {
		writeErr(w, http.StatusBadRequest, "connect the selected platform in Settings before requesting more games")
		return
	}
	request, err := h.Store.CreateGameExpansionRequest(r.Context(), u.ID, req.Source)
	if errors.Is(err, store.ErrExpansionRequestPending) {
		writeErr(w, http.StatusConflict, "you already have a pending request for this platform")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not submit expansion request")
		return
	}
	h.track(r.Context(), &u.ID, "game_expansion_requested", "/games", map[string]any{"source": req.Source})
	writeJSON(w, http.StatusAccepted, request)
}

func (h *Handler) listGameExpansionRequests(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	items, err := h.Store.ListUserGameExpansionRequests(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load expansion request status")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) uploadGames(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if !h.requireVerified(w, r) {
		return
	}

	var pgnText string
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(2 << 20); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid upload")
			return
		}
		file, _, err := r.FormFile("pgn")
		if err != nil {
			file, _, err = r.FormFile("file")
		}
		if err != nil {
			writeErr(w, http.StatusBadRequest, `attach the PGN as form field "pgn"`)
			return
		}
		defer file.Close()
		b, err := io.ReadAll(io.LimitReader(file, 2<<20))
		if err != nil {
			writeErr(w, http.StatusBadRequest, "could not read upload")
			return
		}
		pgnText = string(b)
	} else {
		var req struct {
			PGN string `json:"pgn"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid request body")
			return
		}
		pgnText = req.PGN
	}
	if strings.TrimSpace(pgnText) == "" {
		writeErr(w, http.StatusBadRequest, "empty PGN")
		return
	}
	if len(pgnText) > 2<<20 {
		writeErr(w, http.StatusBadRequest, "PGN too large (2 MB max)")
		return
	}

	usernames := []string{}
	if u.LichessUsername != nil {
		usernames = append(usernames, *u.LichessUsername)
	}
	if u.ChessComUsername != nil {
		usernames = append(usernames, *u.ChessComUsername)
	}

	budget := -1
	if limit := h.settings(r.Context()).ImportDailyLimit; limit > 0 {
		n, err := h.Store.CountGamesCreatedSince(r.Context(), u.ID, time.Now().Add(-24*time.Hour))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "database error")
			return
		}
		budget = limit - n
		if budget <= 0 {
			writeErr(w, http.StatusTooManyRequests, "daily import limit reached; try again tomorrow")
			return
		}
	}

	imported, skipped := 0, 0
	var ids []string
	for _, raw := range ingest.SplitPGN(pgnText) {
		if budget == 0 {
			skipped++
			continue
		}
		g, err := ingest.ParseGame(ingest.RawGame{PGN: raw, Source: "manual"}, usernames)
		if err != nil {
			skipped++
			continue
		}
		g.UserID = u.ID
		id, inserted, err := h.Store.InsertGameIfNew(r.Context(), g)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "database error")
			return
		}
		if !inserted {
			skipped++
			continue
		}
		imported++
		if budget > 0 {
			budget--
		}
		ids = append(ids, id)
		_ = h.Store.EnqueueJob(r.Context(), "analyze_game",
			map[string]string{"game_id": id}, time.Now())
	}
	if imported == 0 && skipped == 0 {
		writeErr(w, http.StatusBadRequest, "no games found in PGN")
		return
	}
	h.track(r.Context(), &u.ID, "games_uploaded", "/games",
		map[string]any{"imported": imported, "skipped": skipped})
	writeJSON(w, http.StatusCreated, map[string]any{
		"imported": imported, "skipped": skipped, "game_ids": ids,
	})
}

func (h *Handler) listGames(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	color := strings.ToLower(strings.TrimSpace(q.Get("color")))
	if color != "" && color != "white" && color != "black" {
		writeErr(w, http.StatusBadRequest, "color must be white or black")
		return
	}
	opponent := strings.TrimSpace(q.Get("opponent"))
	opening := strings.TrimSpace(q.Get("opening"))
	windowDays, _ := strconv.Atoi(q.Get("window_days"))
	if windowDays < 0 || windowDays > 3650 {
		writeErr(w, http.StatusBadRequest, "window_days must be between 1 and 3650")
		return
	}
	if len(opponent) > 80 || len(opening) > 80 {
		writeErr(w, http.StatusBadRequest, "search filters must be 80 characters or less")
		return
	}

	games, total, err := h.Store.ListGames(r.Context(), store.ListGamesParams{
		UserID:     u.ID,
		Page:       page,
		PerPage:    perPage,
		Result:     q.Get("result"),
		Status:     q.Get("status"),
		TimeClass:  q.Get("time_class"),
		Opponent:   opponent,
		Color:      color,
		Opening:    opening,
		WindowDays: windowDays,
		Sort:       q.Get("sort"),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if games == nil {
		games = []model.Game{}
	}
	for i := range games {
		if games[i].PrimaryTag != nil && games[i].PrimaryEventType != nil {
			insight := analysis.EventHeadline(*games[i].PrimaryTag, *games[i].PrimaryEventType)
			games[i].PrimaryInsight = &insight
		}
	}
	openings, err := h.Store.ListGameOpenings(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load opening filters")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":    games,
		"total":    total,
		"page":     page,
		"per_page": perPage,
		"openings": openings,
	})
}

func (h *Handler) getGame(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	id := chi.URLParam(r, "id")

	g, err := h.Store.GetGame(r.Context(), u.ID, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if g == nil {
		writeErr(w, http.StatusNotFound, "game not found")
		return
	}
	evals, err := h.Store.GetMoveEvals(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	moments, err := h.Store.GetMoments(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	var nar *model.Narrative
	if u.EmailVerified {
		nar, err = h.Store.GetNarrative(r.Context(), id)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "database error")
			return
		}
	}
	if evals == nil {
		evals = []model.MoveEval{}
	}
	if moments == nil {
		moments = []model.Moment{}
	}
	// Every moment always carries a story: the stored one (LLM-generated and
	// fact-checked, or written by an earlier job), or the deterministic
	// builder over the engine data. The documentary reads the same field.
	for i := range moments {
		if !u.EmailVerified {
			moments[i].Commentary = analysis.MomentCommentary(g, evals, moments[i])
		} else if moments[i].Commentary == "" {
			moments[i].Commentary = analysis.MomentCommentary(g, evals, moments[i])
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"game":      g,
		"narrative": nar,
		"evals":     evals,
		"moments":   moments,
	})
}

func (h *Handler) retryGame(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if !h.requireVerified(w, r) {
		return
	}
	id := chi.URLParam(r, "id")

	if err := h.Store.RequeueGameForAnalysis(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "game not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, "could not requeue game")
		return
	}
	if err := h.Store.EnqueueJob(r.Context(), "analyze_game",
		map[string]string{"game_id": id}, time.Now()); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not queue analysis")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"requeued": true})
}

func (h *Handler) regenerateNarrative(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if !h.requireVerified(w, r) {
		return
	}
	id := chi.URLParam(r, "id")

	g, err := h.Store.GetGame(r.Context(), u.ID, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if g == nil {
		writeErr(w, http.StatusNotFound, "game not found")
		return
	}
	if g.AnalysisStatus != "done" {
		writeErr(w, http.StatusBadRequest, "game is not analyzed yet")
		return
	}
	if nar, err := h.Store.GetNarrative(r.Context(), id); err == nil && nar != nil {
		if time.Since(nar.GeneratedAt) < 24*time.Hour {
			writeErr(w, http.StatusTooManyRequests, "narrative can be regenerated once per day")
			return
		}
	}
	if err := h.Store.DeleteNarrative(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if err := h.Store.EnqueueJob(r.Context(), "narrative_game",
		map[string]string{"game_id": id}, time.Now()); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not queue narrative")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"queued": true})
}
