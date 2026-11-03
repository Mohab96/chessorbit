package api

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/notnil/chess"

	"postmortem/internal/auth"
	"postmortem/internal/model"
	"postmortem/internal/narrative"
	"postmortem/internal/store"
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

	conceptSlugs := q.Get("concepts")
	if conceptSlugs == "" && concept != "mixed" {
		if _, ok := weaknessConceptBySlug(concept); ok {
			conceptSlugs = concept
		}
	}

	rating, err := h.Store.UserSkillRating(ctx, u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	bandMin, bandMax := rating-300, rating+150
	if momentID := q.Get("moment"); momentID != "" {
		moment, err := h.Store.MomentPuzzleByID(ctx, u.ID, momentID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "unknown moment")
			return
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "database error")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"concept": "mixed", "source": "moments", "moments_available": 1,
			"puzzles": []map[string]any{momentPuzzleJSON(fmt.Sprintf("moment:%s:%d", moment.GameID, moment.Ply), *moment, rating)},
		})
		return
	}
	if conceptSlugs != "" {
		slugs, err := parseWeaknessConceptSlugs(conceptSlugs)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		h.weaknessConceptQueue(w, r, u.ID, concept, source, count, rating, bandMin, bandMax, slugs)
		return
	}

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
				"commentary":   mp.Commentary,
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
	puzzleID, concept := resolveAttemptAttribution(req.PuzzleID, req.Concept)
	if strings.HasPrefix(req.PuzzleID, "moment:") {
		parts := strings.Split(req.PuzzleID, ":")
		if len(parts) == 3 {
			ply, parseErr := strconv.Atoi(parts[2])
			if parseErr == nil {
				if tag, lookupErr := h.Store.MomentPrimaryTag(r.Context(), parts[1], ply); lookupErr == nil && tag != "" {
					concept = weaknessSlugForTag(tag)
				}
			}
		}
	}
	if err := h.Store.InsertAttempt(r.Context(), u.ID, puzzleID, concept, req.Solved); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not record attempt")
		return
	}
	h.track(r.Context(), &u.ID, "train_attempt", "/train",
		map[string]any{"concept": req.Concept, "solved": req.Solved})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) weaknessConceptQueue(w http.ResponseWriter, r *http.Request, userID, responseConcept, source string, count, rating, bandMin, bandMax int, slugs []string) {
	selected := make([]weaknessConcept, 0, len(slugs))
	sources := make([]store.WeaknessConceptSource, 0, len(slugs))
	for _, slug := range slugs {
		concept, _ := weaknessConceptBySlug(slug)
		selected = append(selected, concept)
		sources = append(sources, store.WeaknessConceptSource{Slug: slug, Tags: conceptAliases(concept)})
	}
	to := time.Now().UTC()
	from := to.AddDate(0, 0, -h.Cfg.WeaknessWindowDays)
	previous := from.AddDate(0, 0, -h.Cfg.WeaknessWindowDays)
	aggregates, err := h.Store.WeaknessProfileAggregates(r.Context(), userID, &from, &previous, to, sources)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	weights := make([]int, len(slugs))
	aggBySlug := make(map[string]int, len(aggregates))
	for _, a := range aggregates {
		aggBySlug[a.Concept] = a.WeightedLoss
	}
	for i, slug := range slugs {
		weights[i] = aggBySlug[slug]
	}
	quotas := distributeConceptCounts(weights, count)

	var totalMoments int
	for _, concept := range selected {
		available, err := h.Store.WeaknessPrimaryMomentCount(r.Context(), userID, concept.Tags, h.Cfg.WeaknessWindowDays)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "database error")
			return
		}
		totalMoments += available
	}

	seen := map[string]bool{}
	out := make([]map[string]any, 0, count)
	for i, concept := range selected {
		quota := quotas[i]
		if quota <= 0 {
			continue
		}
		ownAdded := 0
		if source == "moments" {
			moments, err := h.Store.MomentPuzzlesByPrimaryTags(r.Context(), userID, concept.Tags, h.Cfg.WeaknessWindowDays, quota)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, "database error")
				return
			}
			for _, moment := range moments {
				id := fmt.Sprintf("moment:%s:%d", moment.GameID, moment.Ply)
				if seen[id] {
					continue
				}
				seen[id] = true
				out = append(out, momentPuzzleJSON(id, moment, rating))
				ownAdded++
				if len(out) >= count {
					break
				}
			}
		}
		remaining := quota - ownAdded
		for _, tag := range concept.Tags {
			if remaining <= 0 || len(out) >= count {
				break
			}
			puzzles, err := h.themedPuzzles(r.Context(), tag, bandMin, bandMax, remaining)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, "database error")
				return
			}
			for _, puzzle := range puzzles {
				if seen[puzzle.ID] {
					continue
				}
				prepared, err := training.PreparePuzzle(puzzle.FEN, puzzle.Moves)
				if err != nil {
					continue
				}
				seen[puzzle.ID] = true
				out = append(out, puzzleJSON(fmt.Sprintf("concept:%s:%s", concept.Slug, puzzle.ID), puzzle, prepared, rating))
				remaining--
			}
		}
	}
	if len(out) < count {
		extra, err := h.Store.SelectPuzzlesAny(r.Context(), bandMin, bandMax, count-len(out)+10)
		if err == nil {
			for _, puzzle := range extra {
				if seen[puzzle.ID] {
					continue
				}
				prepared, err := training.PreparePuzzle(puzzle.FEN, puzzle.Moves)
				if err != nil {
					continue
				}
				seen[puzzle.ID] = true
				out = append(out, puzzleJSON(fmt.Sprintf("concept:%s:%s", slugs[0], puzzle.ID), puzzle, prepared, rating))
				if len(out) >= count {
					break
				}
			}
		}
	}
	if responseConcept == "" {
		responseConcept = "mixed"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"concept": responseConcept, "source": source,
		"moments_available": totalMoments, "puzzles": out,
	})
}

func momentPuzzleJSON(id string, moment store.MomentPuzzle, rating int) map[string]any {
	return map[string]any{
		"id": id, "fen": moment.FEN, "solution_uci": []string{moment.SolutionUCI},
		"rating": rating, "themes": moment.Themes, "user_moves": []int{0}, "commentary": moment.Commentary,
		"appeared_in": map[string]any{
			"game_id": moment.GameID, "opponent": moment.Opponent, "result": moment.Result,
			"move_number": moment.MoveNumber, "ply": moment.Ply,
			"played_move_san": moment.PlayedMoveSAN, "best_move_san": moment.BestMoveSAN,
			"cp_loss": moment.CpLoss, "title": moment.Title,
		},
	}
}

func (h *Handler) explainPuzzle(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var req struct {
		PuzzleID string `json:"puzzle_id"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.PuzzleID) == "" {
		writeErr(w, http.StatusBadRequest, "puzzle_id is required")
		return
	}
	var fen, moves, playedSAN string
	var cpLoss int
	var themes []string
	if strings.HasPrefix(req.PuzzleID, "moment:") {
		parts := strings.Split(req.PuzzleID, ":")
		if len(parts) != 3 {
			writeErr(w, http.StatusBadRequest, "invalid moment puzzle id")
			return
		}
		ply, err := strconv.Atoi(parts[2])
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid moment puzzle id")
			return
		}
		moment, err := h.Store.MomentPuzzleByGamePly(r.Context(), u.ID, parts[1], ply)
		if errors.Is(err, pgx.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "puzzle not found")
			return
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "database error")
			return
		}
		if text := strings.TrimSpace(moment.Commentary); text != "" {
			writeJSON(w, http.StatusOK, map[string]string{"explanation": text})
			return
		}
		fen, moves, themes = moment.FEN, moment.SolutionUCI, moment.Themes
		playedSAN, cpLoss = moment.PlayedMoveSAN, moment.CpLoss
	} else {
		id := req.PuzzleID
		if strings.HasPrefix(id, "concept:") {
			parts := strings.SplitN(id, ":", 3)
			if len(parts) != 3 {
				writeErr(w, http.StatusBadRequest, "invalid puzzle id")
				return
			}
			id = parts[2]
		}
		puzzle, err := h.Store.GetPuzzle(r.Context(), id)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "database error")
			return
		}
		if puzzle == nil {
			writeErr(w, http.StatusNotFound, "puzzle not found")
			return
		}
		prepared, err := training.PreparePuzzle(puzzle.FEN, puzzle.Moves)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, "puzzle line is invalid")
			return
		}
		fen, moves, themes = prepared.FEN, strings.Join(prepared.Solution, " "), puzzle.Themes
	}
	client := narrative.NewClient(h.Cfg.LLMProvider, h.Cfg.LLMAPIKey, h.Cfg.LLMModel, h.Cfg.LLMBaseURL)
	if !client.Available() {
		writeErr(w, http.StatusServiceUnavailable, "move explanations are unavailable until an AI coach is configured")
		return
	}
	line, err := puzzleSANLine(fen, moves)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "puzzle line is invalid")
		return
	}
	priorMove := ""
	if playedSAN != "" {
		if cpLoss > 990 {
			priorMove = fmt.Sprintf("The player originally played %s; the supplied line is the stronger mating continuation.", playedSAN)
		} else {
			priorMove = fmt.Sprintf("The player originally played %s; engine analysis found this line better by %.1f pawns.", playedSAN, float64(cpLoss)/100)
		}
	}
	prompt := fmt.Sprintf("Position FEN: %s\nPuzzle theme: %s\nVerified best-play line in SAN: %s\n%s\n\nExplain why the first move is correct and how the line proves it, for a 1200-2000 rated club player. Be concrete about the actual pieces, threats, and resulting material or king safety visible in this position. Use only facts supported by the FEN and supplied line; do not invent variations. Do not define the theme generically. Keep it under 90 words.", fen, strings.Join(themes, ", "), line, priorMove)
	text, _, err := client.GenerateText(r.Context(), "You are a precise chess coach. Explain this exact position and solution line. If the supplied line does not support a claim, omit it.", prompt, 180)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "could not generate a position-specific explanation")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"explanation": text})
}

func puzzleSANLine(fen, moves string) (string, error) {
	option, err := chess.FEN(fen)
	if err != nil {
		return "", err
	}
	g := chess.NewGame(option)
	var san []string
	for _, uci := range strings.Fields(moves) {
		var found *chess.Move
		for _, move := range g.ValidMoves() {
			value := strings.ToLower(move.S1().String() + move.S2().String())
			if move.Promo() != chess.NoPieceType {
				value += strings.ToLower(move.Promo().String()[:1])
			}
			if value == strings.ToLower(uci) {
				found = move
				break
			}
		}
		if found == nil {
			return "", fmt.Errorf("illegal move %q", uci)
		}
		san = append(san, chess.AlgebraicNotation{}.Encode(g.Position(), found))
		if err := g.Move(found); err != nil {
			return "", err
		}
	}
	return strings.Join(san, " "), nil
}

func puzzleJSON(id string, puzzle model.Puzzle, prepared *training.Prepared, rating int) map[string]any {
	return map[string]any{
		"id": id, "fen": prepared.FEN, "solution_uci": prepared.Solution,
		"rating": puzzle.Rating, "themes": puzzle.Themes, "user_moves": prepared.UserMoves,
	}
}

func distributeConceptCounts(weights []int, count int) []int {
	if len(weights) == 0 || count <= 0 {
		return make([]int, len(weights))
	}
	positive := make([]float64, len(weights))
	total := 0.0
	for i, weight := range weights {
		positive[i] = float64(max(0, weight))
		total += positive[i]
	}
	if total == 0 {
		for i := range positive {
			positive[i] = 1
			total++
		}
	}
	out := make([]int, len(weights))
	remainders := make([]float64, len(weights))
	allocated := 0
	for i, weight := range positive {
		quota := float64(count) * weight / total
		out[i] = int(math.Floor(quota))
		remainders[i] = quota - float64(out[i])
		allocated += out[i]
	}
	for allocated < count {
		best := 0
		for i := 1; i < len(remainders); i++ {
			if remainders[i] > remainders[best] {
				best = i
			}
		}
		out[best]++
		remainders[best] = -1
		allocated++
	}
	return out
}

func resolveAttemptAttribution(puzzleID, concept string) (string, string) {
	if strings.HasPrefix(puzzleID, "concept:") {
		parts := strings.SplitN(puzzleID, ":", 3)
		if len(parts) == 3 {
			return parts[2], parts[1]
		}
	}
	return puzzleID, concept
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
