package api

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"postmortem/internal/auth"
)

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9_-]{2,30}$`)

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, auth.UserFrom(r.Context()))
}

type updateMeReq struct {
	LichessUsername  *string   `json:"lichess_username"`
	ChessComUsername *string   `json:"chess_com_username"`
	TimeClasses      *[]string `json:"time_classes"`
}

func (h *Handler) updateMe(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if !h.requireVerified(w, r) {
		return
	}
	var req updateMeReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}

	lichess, chesscom := u.LichessUsername, u.ChessComUsername
	if req.LichessUsername != nil {
		v := strings.TrimSpace(*req.LichessUsername)
		switch {
		case v == "":
			lichess = nil
		case !usernameRe.MatchString(v):
			writeErr(w, http.StatusBadRequest, "invalid lichess username (letters, digits, _ and - only)")
			return
		default:
			lichess = &v
		}
	}
	if req.ChessComUsername != nil {
		v := strings.TrimSpace(*req.ChessComUsername)
		switch {
		case v == "":
			chesscom = nil
		case !usernameRe.MatchString(v):
			writeErr(w, http.StatusBadRequest, "invalid chess.com username (letters, digits, _ and - only)")
			return
		default:
			chesscom = &v
		}
	}

	tcs := u.TimeClasses
	if req.TimeClasses != nil {
		valid := map[string]bool{"bullet": true, "blitz": true, "rapid": true, "daily": true}
		out := []string{}
		for _, tc := range *req.TimeClasses {
			if valid[tc] {
				out = append(out, tc)
			}
		}
		tcs = out
	}

	if err := h.Store.UpdateUserProfile(r.Context(), u.ID, lichess, chesscom, tcs); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not update profile")
		return
	}

	// A newly set or changed username triggers an initial sync.
	if lichess != nil && (u.LichessUsername == nil || *u.LichessUsername != *lichess) {
		_ = h.Store.EnqueueJob(r.Context(), "ingest_lichess",
			map[string]string{"user_id": u.ID}, time.Now())
	}
	if chesscom != nil && (u.ChessComUsername == nil || *u.ChessComUsername != *chesscom) {
		_ = h.Store.EnqueueJob(r.Context(), "ingest_chesscom",
			map[string]string{"user_id": u.ID}, time.Now())
	}

	updated, err := h.Store.GetUserByID(r.Context(), u.ID)
	if err != nil || updated == nil {
		writeErr(w, http.StatusInternalServerError, "could not reload profile")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) deleteMe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirm string `json:"confirm"`
	}
	_ = decodeJSON(r, &req)
	if req.Confirm != "DELETE" {
		writeErr(w, http.StatusBadRequest, `send {"confirm":"DELETE"} to confirm account deletion`)
		return
	}
	u := auth.UserFrom(r.Context())
	if err := h.Store.DeleteUser(r.Context(), u.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not delete account")
		return
	}
	auth.ClearSessionCookie(w, h.Cfg.CookieSecure)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
