package api

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/notnil/chess"
	"postmortem/internal/analysis"
	"postmortem/internal/auth"
	"postmortem/internal/narrative"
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

// explainPosition evaluates a move supplied from an arbitrary mainline or
// explored variation, then generates concise coaching from those engine facts.
func (h *Handler) explainPosition(w http.ResponseWriter, r *http.Request) {
	_ = auth.UserFrom(r.Context()) // Route requires a valid session.
	var req struct {
		FEN       string `json:"fen"`
		PlayedUCI string `json:"played_uci"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.FEN = strings.TrimSpace(req.FEN)
	req.PlayedUCI = strings.ToLower(strings.TrimSpace(req.PlayedUCI))
	if len(req.FEN) > 100 || !fenRe.MatchString(req.FEN) || !regexp.MustCompile(`^[a-h][1-8][a-h][1-8][qrbn]?$`).MatchString(req.PlayedUCI) {
		writeErr(w, http.StatusBadRequest, "a valid FEN and UCI move are required")
		return
	}
	client := narrative.NewClient(h.Cfg.LLMProvider, h.Cfg.LLMAPIKey, h.Cfg.LLMModel, h.Cfg.LLMBaseURL)
	if !client.Available() {
		writeErr(w, http.StatusServiceUnavailable, "move explanations are unavailable until an AI coach is configured")
		return
	}
	if h.EnginePool == nil {
		writeErr(w, http.StatusServiceUnavailable, "engine unavailable")
		return
	}
	if !engineLimiter.Allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many evaluations — slow down")
		return
	}
	option, err := chess.FEN(req.FEN)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid FEN")
		return
	}
	position := chess.NewGame(option)
	playedSAN, err := playUCIMove(position, req.PlayedUCI)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "move is not legal in this position")
		return
	}
	playedFEN := position.Position().String()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	e, err := h.EnginePool.Acquire(ctx)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "engine busy — try again")
		return
	}
	before, err := e.EvalFEN(req.FEN)
	h.EnginePool.Release(e)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "engine could not evaluate this position")
		return
	}
	e, err = h.EnginePool.Acquire(ctx)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "engine busy — try again")
		return
	}
	after, err := e.EvalFEN(playedFEN)
	h.EnginePool.Release(e)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "engine could not evaluate the played move")
		return
	}
	bestSAN := ""
	if before.BestMove != "" {
		bestSAN, _ = sanForUCI(req.FEN, before.BestMove)
	}
	beforeCP := before.CP
	if before.HasMate {
		beforeCP = analysis.MateToCP(before.Mate)
	}
	afterCP := after.CP
	if after.HasMate {
		afterCP = analysis.MateToCP(after.Mate)
	}
	beforeWhite := analysis.ToWhite(beforeCP, strings.Fields(req.FEN)[1] == "w")
	afterWhite := analysis.ToWhite(afterCP, strings.Fields(playedFEN)[1] == "w")
	prompt := fmt.Sprintf("Private board data (never repeat or describe this notation): %s\nSide to move: %s\nMove played: %s\nEngine's best move: %s\nEvaluation before: %s\nEvaluation after: %s\n\nExplain this exact move to a 1200-2000 rated club player. Give the concrete chess reason the best move is stronger and what the played move allows or misses. Name pieces or squares only when useful. If the moves are practically equivalent, say so plainly. Do not define terms, mention FEN/UCI/centipawns/engine scores, use jargon, or invent a continuation. Answer in one or two short, natural sentences, at most 28 words.", req.FEN, strings.Fields(req.FEN)[1], playedSAN, bestSAN, formatWhiteScore(beforeWhite), formatWhiteScore(afterWhite))
	text, _, err := client.GenerateText(ctx, "You are a warm, concise chess coach. Give clear, human-readable feedback about the actual board position. Never expose notation or analysis machinery.", prompt, 80)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "could not generate a position-specific explanation")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"explanation": conciseMoveExplanation(text)})
}
