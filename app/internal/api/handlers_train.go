package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"postmortem/internal/auth"
	"postmortem/internal/model"
	"postmortem/internal/training"
)

// trainQueue returns a puzzle session. concept=mixed builds a blended set
// from the user's top weaknesses with a round-robin quota. source=moments
// builds the session from the user's own critical moments instead of the
// puzzle database.
func (h *Handler) trainQueue(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	ctx := r.Context()
	q := r.URL.Query()

	concept := q.Get("concept")
	if concept == "" {
		concept = "mixed"
	}
	source := q.Get("source")
	if source != "moments" {
		source = "db"
	}
	count := 10
	if v, err := strconv.Atoi(q.Get("count")); err == nil && v > 0 && v <= 20 {
		count = v
	}

	rating, err := h.Store.UserSkillRating(ctx, u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	bandMin, bandMax := rating-300, rating+150

	// How many of the user's own moments this concept has — drives the
	// "your moments (N)" toggle and the honest db-mode provenance line.
	momentTag := ""
	if concept != "mixed" {
		if !training.KnownConcept(concept) {
			writeErr(w, http.StatusBadRequest, "unknown concept")
			return
		}
		momentTag = concept
	}
	momentsAvailable, err := h.Store.WeaknessMomentCount(ctx, u.ID, momentTag, h.Cfg.WeaknessWindowDays)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}

	if source == "moments" && momentsAvailable > 0 {
		mps, err := h.Store.MomentPuzzles(ctx, u.ID, momentTag, h.Cfg.WeaknessWindowDays, count)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "database error")
			return
		}
		out := make([]map[string]any, 0, len(mps))
		for _, mp := range mps {
			out = append(out, map[string]any{
				"id":           fmt.Sprintf("moment:%s:%d", mp.GameID, mp.Ply),
				"fen":          mp.FEN,
				"solution_uci": []string{mp.SolutionUCI},
				"rating":       rating,
				"themes":       mp.Themes,
				"user_moves":   []int{0},
				"appeared_in": map[string]any{
					"game_id":         mp.GameID,
					"opponent":        mp.Opponent,
					"result":          mp.Result,
					"move_number":     mp.MoveNumber,
					"ply":             mp.Ply,
					"played_move_san": mp.PlayedMoveSAN,
					"best_move_san":   mp.BestMoveSAN,
					"cp_loss":         mp.CpLoss,
					"title":           mp.Title,
				},
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"concept":           concept,
			"source":            "moments",
			"moments_available": momentsAvailable,
			"puzzles":           out,
		})
		return
	}

	var puzzles []model.Puzzle
	if concept == "mixed" {
		weaks, err := h.Store.WeaknessAggregate(ctx, u.ID, h.Cfg.WeaknessWindowDays)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "database error")
			return
		}
		var tags []string
		for _, wr := range weaks {
			if training.KnownConcept(wr.Tag) {
				tags = append(tags, wr.Tag)
			}
			if len(tags) == 3 {
				break
			}
		}
		if len(tags) == 0 {
			tags = []string{"fork", "pin", "hanging piece"}
		}
		per := count / len(tags)
		rem := count % len(tags)
		for i, tag := range tags {
			n := per
			if i < rem {
				n++
			}
			ps, err := h.themedPuzzles(ctx, tag, bandMin, bandMax, n)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, "database error")
				return
			}
			puzzles = append(puzzles, ps...)
		}
	} else {
		ps, err := h.themedPuzzles(ctx, concept, bandMin, bandMax, count)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "database error")
			return
		}
		puzzles = append(puzzles, ps...)
	}

	// Fallback: fill up with any puzzles in the rating band.
	if len(puzzles) < count {
		extra, err := h.Store.SelectPuzzlesAny(ctx, bandMin, bandMax, count-len(puzzles))
		if err == nil {
			puzzles = append(puzzles, extra...)
		}
	}

	seen := map[string]bool{}
	out := make([]map[string]any, 0, len(puzzles))
	for _, p := range puzzles {
		if seen[p.ID] {
			continue
		}
		prep, err := training.PreparePuzzle(p.FEN, p.Moves)
		if err != nil {
			continue // skip malformed rows rather than failing the session
		}
		seen[p.ID] = true
		out = append(out, map[string]any{
			"id":           p.ID,
			"fen":          prep.FEN,
			"solution_uci": prep.Solution,
			"rating":       p.Rating,
			"themes":       p.Themes,
			"user_moves":   prep.UserMoves,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"concept":           concept,
		"source":            "db",
		"moments_available": momentsAvailable,
		"puzzles":           out,
	})
}

// themedPuzzles pulls up to count puzzles for a concept, widening the rating
// budget in two passes and deduplicating across themes.
func (h *Handler) themedPuzzles(ctx context.Context, concept string, bandMin, bandMax, count int) ([]model.Puzzle, error) {
	seen := map[string]bool{}
	var out []model.Puzzle
	themes := training.ThemesFor(concept)
	for _, budget := range []int{0, 200} {
		for _, theme := range themes {
			if len(out) >= count {
				return out, nil
			}
			ps, err := h.Store.SelectPuzzles(ctx, theme, bandMin-budget, bandMax+budget, count-len(out)+5)
			if err != nil {
				return out, err
			}
			for _, p := range ps {
				if seen[p.ID] || len(out) >= count {
					continue
				}
				seen[p.ID] = true
				out = append(out, p)
			}
		}
	}
	return out, nil
}

func (h *Handler) trainAttempt(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var req struct {
		PuzzleID string `json:"puzzle_id"`
		Concept  string `json:"concept"`
		Solved   bool   `json:"solved"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.PuzzleID == "" {
		writeErr(w, http.StatusBadRequest, "puzzle_id is required")
		return
	}
	if req.Concept == "" {
		req.Concept = "mixed"
	}
	if err := h.Store.InsertAttempt(r.Context(), u.ID, req.PuzzleID, req.Concept, req.Solved); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not record attempt")
		return
	}
	h.track(r.Context(), &u.ID, "train_attempt", "/train",
		map[string]any{"concept": req.Concept, "solved": req.Solved})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) trainProgress(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	rows, err := h.Store.PuzzleProgress(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if rows == nil {
		rows = []model.ProgressRow{}
	}
	writeJSON(w, http.StatusOK, rows)
}
