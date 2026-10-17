package api

import (
	"net/http"
	"regexp"
	"strings"

	"postmortem/internal/auth"
)

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

type registerReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	if !authLimiter.Allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many requests, slow down")
		return
	}
	var req registerReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if !emailRe.MatchString(req.Email) {
		writeErr(w, http.StatusBadRequest, "invalid email address")
		return
	}
	if len(req.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	if u, err := h.Store.GetUserByEmail(r.Context(), req.Email); err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	} else if u != nil {
		writeErr(w, http.StatusConflict, "an account with this email already exists")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not hash password")
		return
	}
	u, err := h.Store.CreateUser(r.Context(), req.Email, hash)
	if err != nil {
		// A concurrent registration can still hit the unique index.
		if strings.Contains(err.Error(), "duplicate key") {
			writeErr(w, http.StatusConflict, "an account with this email already exists")
			return
		}
		writeErr(w, http.StatusInternalServerError, "could not create account")
		return
	}
	h.issueSession(w, u.ID)
	writeJSON(w, http.StatusCreated, u)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	if !authLimiter.Allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many requests, slow down")
		return
	}
	var req registerReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	u, err := h.Store.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if u == nil || !auth.CheckPassword(u.PasswordHash, req.Password) {
		writeErr(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	h.issueSession(w, u.ID)
	writeJSON(w, http.StatusOK, u)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	auth.ClearSessionCookie(w, h.Cfg.CookieSecure)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) issueSession(w http.ResponseWriter, userID string) {
	token, err := auth.NewToken(h.Cfg.JWTSecret, userID, auth.SessionTTL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create session")
		return
	}
	auth.SetSessionCookie(w, token, h.Cfg.CookieSecure, int(auth.SessionTTL.Seconds()))
}
