package api

import (
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"chessorbit/internal/auth"
)

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9_-]{2,30}$`)

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, auth.UserFrom(r.Context()))
}

const maxProfileImageBytes = 5 << 20

func (h *Handler) getProfileImage(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	data, mime, err := h.Store.GetCustomProfileImage(r.Context(), u.ID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *Handler) uploadProfileImage(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if !h.requireVerified(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxProfileImageBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid upload or image exceeds 5 MB")
		return
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "choose an image to upload")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxProfileImageBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxProfileImageBytes {
		writeErr(w, http.StatusBadRequest, "image must be smaller than 5 MB")
		return
	}
	mime := http.DetectContentType(data)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		writeErr(w, http.StatusBadRequest, "use a PNG, JPEG, GIF, or WebP image")
		return
	}
	if err := h.Store.SetCustomProfileImage(r.Context(), u.ID, data, mime); err != nil {
		log.Printf("profile image upload for user %s: %v", u.ID, err)
		writeErr(w, http.StatusInternalServerError, "could not save profile image")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"uploaded": true})
}

func (h *Handler) deleteProfileImage(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if err := h.Store.DeleteCustomProfileImage(r.Context(), u.ID); err != nil {
		log.Printf("profile image removal for user %s: %v", u.ID, err)
		writeErr(w, http.StatusInternalServerError, "could not remove profile image")
		return
	}
	w.WriteHeader(http.StatusNoContent)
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
		if u.LichessUsername != nil && *u.LichessUsername != "" && v != "" && v != *u.LichessUsername {
			writeErr(w, http.StatusConflict, "disconnect the current Lichess account before connecting another")
			return
		}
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
		if u.ChessComUsername != nil && *u.ChessComUsername != "" && v != "" && v != *u.ChessComUsername {
			writeErr(w, http.StatusConflict, "disconnect the current Chess.com account before connecting another")
			return
		}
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

	if req.LichessUsername != nil && strings.TrimSpace(*req.LichessUsername) == "" && u.LichessUsername != nil {
		if err := h.Store.DisconnectPlatform(r.Context(), u.ID, "lichess"); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not disconnect Lichess")
			return
		}
		lichess = nil
	}
	if req.ChessComUsername != nil && strings.TrimSpace(*req.ChessComUsername) == "" && u.ChessComUsername != nil {
		if err := h.Store.DisconnectPlatform(r.Context(), u.ID, "chess_com"); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not disconnect Chess.com")
			return
		}
		chesscom = nil
	}

	tcs := u.TimeClasses
	if req.TimeClasses != nil {
		valid := map[string]bool{"bullet": true, "blitz": true, "rapid": true}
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
