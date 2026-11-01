package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"postmortem/internal/auth"
	"postmortem/internal/email"
)

type eventReq struct {
	Name  string          `json:"name"`
	Path  string          `json:"path"`
	Props json.RawMessage `json:"props"`
}

// recordEvent is the single first-party analytics endpoint. It intentionally
// stores no IP address and no third-party identifiers.
func (h *Handler) recordEvent(w http.ResponseWriter, r *http.Request) {
	if !eventLimiter.Allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many requests, slow down")
		return
	}
	var req eventReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Path = strings.TrimSpace(req.Path)
	if req.Name == "" || len(req.Name) > 64 || len(req.Path) > 300 {
		writeErr(w, http.StatusBadRequest, "invalid event")
		return
	}
	var uid *string
	if u := auth.UserFrom(r.Context()); u != nil {
		uid = &u.ID
	}
	var props any = map[string]any{}
	if len(req.Props) > 0 && len(req.Props) < 4096 {
		_ = json.Unmarshal(req.Props, &props)
	}
	if err := h.Store.RecordEvent(r.Context(), uid, req.Name, req.Path, props); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not record event")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// track records a server-side event and never fails the caller.
func (h *Handler) track(ctx context.Context, userID *string, name, path string, props any) {
	_ = h.Store.RecordEvent(ctx, userID, name, path, props)
}

type feedbackReq struct {
	Email   string `json:"email"`
	Message string `json:"message"`
	Page    string `json:"page"`
}

func (h *Handler) submitFeedback(w http.ResponseWriter, r *http.Request) {
	if !feedbackLimiter.Allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many requests, slow down")
		return
	}
	var req feedbackReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Page = strings.TrimSpace(req.Page)
	if len(req.Message) < 5 || len(req.Message) > 5000 {
		writeErr(w, http.StatusBadRequest, "message must be between 5 and 5000 characters")
		return
	}
	if len(req.Page) > 300 {
		req.Page = req.Page[:300]
	}
	var uid *string
	if u := auth.UserFrom(r.Context()); u != nil {
		uid = &u.ID
		if req.Email == "" {
			req.Email = u.Email
		}
	}
	if req.Email != "" && !emailRe.MatchString(req.Email) {
		writeErr(w, http.StatusBadRequest, "invalid email address")
		return
	}
	if _, err := h.Store.CreateFeedback(r.Context(), uid, req.Email, req.Message, req.Page); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not save feedback")
		return
	}
	h.track(r.Context(), uid, "feedback_submitted", req.Page, map[string]any{"authenticated": uid != nil})
	for _, to := range h.Cfg.AdminEmails {
		from := req.Email
		if from == "" {
			from = "anonymous"
		}
		_ = h.sendMail(r.Context(), nil, to, "feedback",
			email.FeedbackNotification(to, from, req.Page, req.Message, h.Cfg.BrandName))
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}
