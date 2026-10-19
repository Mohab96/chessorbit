package api

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	"postmortem/internal/analysis"
)

// Full FEN: piece placement, side to move, castling (KQkq in order), en
// passant target, halfmove clock, fullmove number.
var fenRe = regexp.MustCompile(
	`^([rnbqkpRNBQKP1-8]+/){7}[rnbqkpRNBQKP1-8]+ [wb] (-|K?Q?k?q?) (-|[a-h][1-8]) \d+ \d+$`)

// engineEval evaluates one position with the shallow interactive engine pool.
// It powers the analysis board's live explorer and the eval bar: the client
// sends the FEN it is showing, the engine answers with a White-POV score in
// the same encoding move_evals uses (centipawns, mate as ±(10000-10N)).
func (h *Handler) engineEval(w http.ResponseWriter, r *http.Request) {
	if h.EnginePool == nil {
		writeErr(w, http.StatusServiceUnavailable, "engine unavailable")
		return
	}
	if !engineLimiter.Allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many evaluations — slow down")
		return
	}
	fen := strings.TrimSpace(r.URL.Query().Get("fen"))
	if len(fen) > 100 || !fenRe.MatchString(fen) {
		writeErr(w, http.StatusBadRequest, "invalid fen")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	e, err := h.EnginePool.Acquire(ctx)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "engine busy — try again")
		return
	}
	ev, err := e.EvalFEN(fen)
	h.EnginePool.Release(e)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "engine could not evaluate this position")
		return
	}

	cp := ev.CP
	if ev.HasMate {
		cp = analysis.MateToCP(ev.Mate)
	}
	cp = analysis.ToWhite(cp, strings.Fields(fen)[1] == "w")

	best := any(nil)
	if ev.BestMove != "" {
		best = ev.BestMove
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"fen":        fen,
		"eval_white": cp,
		"best_uci":   best,
	})
}
