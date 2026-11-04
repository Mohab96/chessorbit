package api

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"postmortem/internal/auth"
	"postmortem/internal/email"
)

var reportUCIRE = regexp.MustCompile(`^[a-h][1-8][a-h][1-8][qrbn]?$`)

type analysisReportRequest struct {
	GameID      string `json:"game_id"`
	Ply         int    `json:"ply"`
	Explanation string `json:"explanation"`
	Comments    string `json:"comments"`
	PositionFEN string `json:"position_fen,omitempty"`
	PlayedUCI   string `json:"played_uci,omitempty"`
}

func (h *Handler) reportGameAnalysis(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var req analysisReportRequest
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.GameID) == "" || req.Ply < 0 {
		writeErr(w, http.StatusBadRequest, "game_id and a valid move are required")
		return
	}
	req.Explanation = strings.TrimSpace(req.Explanation)
	req.Comments = strings.TrimSpace(req.Comments)
	if req.Explanation == "" || len(req.Explanation) > 5000 || len(req.Comments) > 3000 {
		writeErr(w, http.StatusBadRequest, "explanation is required and comments must be under 3000 characters")
		return
	}
	game, err := h.Store.GetGame(r.Context(), u.ID, req.GameID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load the reported game")
		return
	}
	if game == nil {
		writeErr(w, http.StatusNotFound, "game not found")
		return
	}
	if len(game.PGN) > 500_000 {
		writeErr(w, http.StatusRequestEntityTooLarge, "the game record is too large to attach to a report")
		return
	}

	moveNumber := req.Ply/2 + 1
	playedSAN, bestSAN := "", ""
	var positionFEN string
	if req.PositionFEN != "" {
		positionFEN = strings.TrimSpace(req.PositionFEN)
		req.PlayedUCI = strings.ToLower(strings.TrimSpace(req.PlayedUCI))
		if len(positionFEN) > 100 || !fenRe.MatchString(positionFEN) || !reportUCIRE.MatchString(req.PlayedUCI) {
			writeErr(w, http.StatusBadRequest, "invalid explored position or move")
			return
		}
		var err error
		playedSAN, err = sanForUCI(positionFEN, req.PlayedUCI)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, "the reported move is not legal in this position")
			return
		}
	} else {
		move, err := h.Store.MoveEvalForExplanation(r.Context(), req.GameID, req.Ply)
		if err != nil {
			writeErr(w, http.StatusNotFound, "move analysis not found")
			return
		}
		playedSAN, bestSAN, moveNumber = move.MoveSAN, derefString(move.BestMoveSAN), move.MoveNumber
	}

	comment := req.Comments
	if comment == "" {
		comment = "The player flagged this explanation as potentially incorrect."
	}
	context := map[string]any{
		"game_id":      game.ID,
		"game_pgn":     game.PGN,
		"opponent":     game.OpponentUsername,
		"result":       game.Result,
		"played_at":    game.PlayedAt,
		"move_number":  moveNumber,
		"ply":          req.Ply,
		"played_san":   playedSAN,
		"best_san":     bestSAN,
		"explanation":  req.Explanation,
		"comments":     req.Comments,
		"position_fen": positionFEN,
		"played_uci":   req.PlayedUCI,
	}
	page := "/games/" + game.ID
	if _, err := h.Store.CreateFeedbackWithContext(r.Context(), &u.ID, u.Email, comment, page, "analysis_report", context); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not send analysis report")
		return
	}
	h.track(r.Context(), &u.ID, "analysis_report_submitted", page, map[string]any{"ply": req.Ply})
	notification := fmt.Sprintf("User comment: %s\nGame: %s\nMove %d: %s (best: %s)\nExplanation: %s", comment, game.ID, moveNumber, playedSAN, bestSAN, req.Explanation)
	for _, to := range h.Cfg.AdminEmails {
		_ = h.sendMail(r.Context(), nil, to, "analysis_report",
			email.FeedbackNotification(to, u.Email, page, notification, h.Cfg.BrandName))
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
