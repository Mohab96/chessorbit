package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"chessorbit/internal/auth"
	"chessorbit/internal/email"
	"chessorbit/internal/model"
)

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

type registerReq struct {
	Email            string `json:"email"`
	Password         string `json:"password"`
	LichessUsername  string `json:"lichess_username"`
	ChessComUsername string `json:"chess_com_username"`
}

// settings returns the effective operator settings, falling back to the
// environment-derived defaults if the database read fails.
func (h *Handler) settings(ctx context.Context) *model.AppSettings {
	h.settingsMu.Lock()
	if h.settingsCache != nil && time.Since(h.settingsCachedAt) < 10*time.Second {
		s := *h.settingsCache
		h.settingsMu.Unlock()
		return &s
	}
	h.settingsMu.Unlock()

	d := h.defaultSettings()
	s, err := h.Store.LoadSettings(ctx, d)
	if err != nil {
		log.Printf("settings: %v", err)
		return &d
	}
	s.RequireEmailVerification = true
	h.settingsMu.Lock()
	h.settingsCache = s
	h.settingsCachedAt = time.Now()
	h.settingsMu.Unlock()
	copy := *s
	return &copy
}

func (h *Handler) invalidateSettings() {
	h.settingsMu.Lock()
	h.settingsCache = nil
	h.settingsCachedAt = time.Time{}
	h.settingsMu.Unlock()
}

func (h *Handler) requireVerified(w http.ResponseWriter, r *http.Request) bool {
	u := auth.UserFrom(r.Context())
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return false
	}
	if !u.EmailVerified {
		writeErr(w, http.StatusForbidden, "email_not_verified: verify your email to use this feature")
		return false
	}
	return true
}

func (h *Handler) defaultSettings() model.AppSettings {
	d := model.DefaultSettings()
	d.RequireEmailVerification = true
	return d
}

func (h *Handler) promoteConfiguredAdmin(ctx context.Context, u *model.User) error {
	if u == nil || u.IsAdmin {
		return nil
	}
	for _, email := range h.Cfg.AdminEmails {
		if strings.EqualFold(strings.TrimSpace(email), u.Email) {
			if err := h.Store.SetAdmin(ctx, u.ID, true); err != nil {
				return err
			}
			u.IsAdmin = true
			return nil
		}
	}
	return nil
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	if !authLimiter.Allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many requests, slow down")
		return
	}
	settings := h.settings(r.Context())
	if !settings.SignupEnabled {
		writeErr(w, http.StatusForbidden, "signups are currently closed")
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
	if len(req.Password) > 200 {
		writeErr(w, http.StatusBadRequest, "password is too long")
		return
	}
	req.LichessUsername = strings.TrimSpace(req.LichessUsername)
	req.ChessComUsername = strings.TrimSpace(req.ChessComUsername)
	if req.LichessUsername != "" && !usernameRe.MatchString(req.LichessUsername) {
		writeErr(w, http.StatusBadRequest, "invalid lichess username (letters, digits, _ and - only)")
		return
	}
	if req.ChessComUsername != "" && !usernameRe.MatchString(req.ChessComUsername) {
		writeErr(w, http.StatusBadRequest, "invalid chess.com username (letters, digits, _ and - only)")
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
	ip, ua := clientIP(r), requestUserAgent(r)
	u, err := h.Store.CreateUserWithMeta(r.Context(), req.Email, hash, ip, ua)
	if err != nil {
		// A concurrent registration can still hit the unique index.
		if strings.Contains(err.Error(), "duplicate key") {
			writeErr(w, http.StatusConflict, "an account with this email already exists")
			return
		}
		writeErr(w, http.StatusInternalServerError, "could not create account")
		return
	}
	_ = h.Store.RecordAuthEvent(r.Context(), &u.ID, "register", ip, ua)

	if h.checkSignupAbuse(r.Context(), u, ip) {
		// A high-confidence abuse match is suspended immediately; the admin
		// gets the full details and can reverse it from the panel.
		writeErr(w, http.StatusForbidden, "this signup was blocked; contact support if you believe this is a mistake")
		return
	}
	if req.LichessUsername != "" || req.ChessComUsername != "" {
		var lichess, chesscom *string
		if req.LichessUsername != "" {
			lichess = &req.LichessUsername
		}
		if req.ChessComUsername != "" {
			chesscom = &req.ChessComUsername
		}
		if err := h.Store.UpdateUserProfile(r.Context(), u.ID, lichess, chesscom, u.TimeClasses); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not save connected chess accounts")
			return
		}
		if lichess != nil {
			_ = h.Store.EnqueueJob(r.Context(), "ingest_lichess", map[string]string{"user_id": u.ID}, time.Now())
		}
		if chesscom != nil {
			_ = h.Store.EnqueueJob(r.Context(), "ingest_chesscom", map[string]string{"user_id": u.ID}, time.Now())
		}
	}
	if err := h.promoteConfiguredAdmin(r.Context(), u); err != nil {
		log.Printf("admin bootstrap for new account %s: %v", u.ID, err)
		writeErr(w, http.StatusInternalServerError, "could not finish account setup")
		return
	}

	h.sendVerificationEmail(r.Context(), u)
	h.issueSession(w, u)
	h.track(r.Context(), &u.ID, "signup", "/register", map[string]any{"email_provider": h.Cfg.EmailProvider})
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
	ip, ua := clientIP(r), requestUserAgent(r)
	u, err := h.Store.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if u == nil || !auth.CheckPassword(u.PasswordHash, req.Password) {
		_ = h.Store.RecordAuthEvent(r.Context(), nil, "login_failed", ip, ua)
		writeErr(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	if u.Banned {
		_ = h.Store.RecordAuthEvent(r.Context(), &u.ID, "login_banned", ip, ua)
		writeErr(w, http.StatusForbidden, "this account is suspended")
		return
	}
	if err := h.promoteConfiguredAdmin(r.Context(), u); err != nil {
		log.Printf("admin bootstrap at login for account %s: %v", u.ID, err)
		writeErr(w, http.StatusInternalServerError, "could not complete login")
		return
	}
	_ = h.Store.RecordAuthEvent(r.Context(), &u.ID, "login", ip, ua)
	_ = h.Store.SetLastLoginIP(r.Context(), u.ID, ip)
	h.issueSession(w, u)
	h.track(r.Context(), &u.ID, "login", "/login", nil)
	writeJSON(w, http.StatusOK, u)
}

func (h *Handler) demoLogin(w http.ResponseWriter, r *http.Request) {
	if !demoLimiter.Allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many requests, slow down")
		return
	}
	settings := h.settings(r.Context())
	if !settings.DemoEnabled {
		writeErr(w, http.StatusNotFound, "demo is not available")
		return
	}
	u, err := h.Store.GetUserByEmail(r.Context(), h.Cfg.DemoEmail)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if u == nil || !u.IsDemo {
		writeErr(w, http.StatusNotFound, "demo is not available yet")
		return
	}
	if u.Banned {
		writeErr(w, http.StatusForbidden, "demo is temporarily unavailable")
		return
	}
	_ = h.Store.RecordAuthEvent(r.Context(), &u.ID, "demo_login", clientIP(r), requestUserAgent(r))
	h.issueSession(w, u)
	h.track(r.Context(), &u.ID, "demo_login", "/login", nil)
	writeJSON(w, http.StatusOK, u)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	h.clearSession(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) authConfig(w http.ResponseWriter, r *http.Request) {
	s := h.settings(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"signup_enabled":             s.SignupEnabled,
		"require_email_verification": true,
		"demo_enabled":               s.DemoEnabled,
		"maintenance_mode":           s.MaintenanceMode,
		"email_provider":             h.Cfg.EmailProvider,
	})
}

func (h *Handler) verifyEmail(w http.ResponseWriter, r *http.Request) {
	if !emailLimiter.Allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many requests, slow down")
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Token) == "" {
		writeErr(w, http.StatusBadRequest, "missing verification token")
		return
	}
	tok, err := h.Store.ConsumeEmailToken(r.Context(), "verify", auth.HashOpaqueToken(req.Token))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if tok == nil {
		writeErr(w, http.StatusBadRequest, "this verification link is invalid or has expired")
		return
	}
	if err := h.Store.MarkEmailVerified(r.Context(), tok.UserID); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not verify email")
		return
	}
	h.resumeVerifiedAccount(r.Context(), tok.UserID)
	_ = h.Store.RecordAuthEvent(r.Context(), &tok.UserID, "email_verified", clientIP(r), requestUserAgent(r))
	writeJSON(w, http.StatusOK, map[string]bool{"verified": true})
}

func (h *Handler) queueMissingNarratives(ctx context.Context, userID string) {
	gameIDs, err := h.Store.GamesMissingNarrative(ctx, userID)
	if err != nil {
		log.Printf("email verification: list missing narratives for user %s: %v", userID, err)
		return
	}
	if len(gameIDs) > 50 {
		gameIDs = gameIDs[len(gameIDs)-50:]
	}
	for _, gameID := range gameIDs {
		if err := h.Store.EnqueueJob(ctx, "narrative_game", map[string]string{"game_id": gameID}, time.Now()); err != nil {
			log.Printf("email verification: queue narrative for game %s: %v", gameID, err)
		}
	}
}

func (h *Handler) resumeVerifiedAccount(ctx context.Context, userID string) {
	u, err := h.Store.GetUserByID(ctx, userID)
	if err != nil || u == nil {
		if err != nil {
			log.Printf("email verification: load user %s: %v", userID, err)
		}
		return
	}
	if u.LichessUsername != nil && *u.LichessUsername != "" {
		if err := h.Store.EnqueueJob(ctx, "ingest_lichess", map[string]string{"user_id": u.ID}, time.Now()); err != nil {
			log.Printf("email verification: queue lichess sync for user %s: %v", userID, err)
		}
	}
	if u.ChessComUsername != nil && *u.ChessComUsername != "" {
		if err := h.Store.EnqueueJob(ctx, "ingest_chesscom", map[string]string{"user_id": u.ID}, time.Now()); err != nil {
			log.Printf("email verification: queue chess.com sync for user %s: %v", userID, err)
		}
	}
	h.queueMissingNarratives(ctx, userID)
}

func (h *Handler) resendVerification(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if u.EmailVerified {
		writeJSON(w, http.StatusOK, map[string]bool{"sent": false, "already_verified": true})
		return
	}
	if !emailLimiter.Allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many requests, slow down")
		return
	}
	if age, err := h.Store.LastEmailTokenAge(r.Context(), u.ID, "verify"); err == nil && age < time.Minute {
		writeErr(w, http.StatusTooManyRequests, "a verification email was just sent; wait a minute and try again")
		return
	}
	if err := h.sendVerificationEmail(r.Context(), u); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not send verification email")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"sent": true})
}

func (h *Handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	if !emailLimiter.Allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many requests, slow down")
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	// Always return success: never reveal whether an account exists.
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	if req.Email == "" || !emailRe.MatchString(req.Email) {
		return
	}
	u, err := h.Store.GetUserByEmail(r.Context(), req.Email)
	if err != nil || u == nil {
		return
	}
	if age, err := h.Store.LastEmailTokenAge(r.Context(), u.ID, "reset"); err == nil && age < time.Minute {
		return
	}
	_ = h.sendPasswordReset(r.Context(), u)
	_ = h.Store.RecordAuthEvent(r.Context(), &u.ID, "password_reset_requested", clientIP(r), requestUserAgent(r))
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	if !emailLimiter.Allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many requests, slow down")
		return
	}
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	if len(req.Password) > 200 {
		writeErr(w, http.StatusBadRequest, "password is too long")
		return
	}
	tok, err := h.Store.ConsumeEmailToken(r.Context(), "reset", auth.HashOpaqueToken(req.Token))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if tok == nil {
		writeErr(w, http.StatusBadRequest, "this reset link is invalid or has expired")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not hash password")
		return
	}
	if err := h.Store.SetPasswordAndBumpSession(r.Context(), tok.UserID, hash); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not update password")
		return
	}
	if err := h.Store.MarkEmailVerified(r.Context(), tok.UserID); err == nil {
		h.resumeVerifiedAccount(r.Context(), tok.UserID)
	}
	_ = h.Store.RecordAuthEvent(r.Context(), &tok.UserID, "password_reset", clientIP(r), requestUserAgent(r))
	if u, err := h.Store.GetUserByID(r.Context(), tok.UserID); err == nil && u != nil {
		_ = h.sendMail(r.Context(), &u.ID, u.Email, "password_changed", email.PasswordChanged(u.Email, h.Cfg.BrandName))
	}
	writeJSON(w, http.StatusOK, map[string]bool{"reset": true})
}

// ---- helpers ----

func (h *Handler) issueSession(w http.ResponseWriter, u *model.User) {
	token, err := auth.NewToken(h.Cfg.JWTSecret, u.ID, u.SessionVersion, auth.SessionTTL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create session")
		return
	}
	auth.SetSessionCookie(w, token, h.Cfg.CookieSecure, int(auth.SessionTTL.Seconds()))
}

func (h *Handler) clearSession(w http.ResponseWriter) {
	auth.ClearSessionCookie(w, h.Cfg.CookieSecure)
}

func (h *Handler) sendVerificationEmail(ctx context.Context, u *model.User) error {
	raw, hash, err := auth.NewOpaqueToken()
	if err != nil {
		return err
	}
	if err := h.Store.CreateEmailToken(ctx, u.ID, "verify", hash, time.Now().Add(24*time.Hour)); err != nil {
		return err
	}
	link := h.Cfg.BaseURL + "/verify-email?token=" + url.QueryEscape(raw)
	return h.sendMail(ctx, &u.ID, u.Email, "verify_email", email.Verification(u.Email, link, h.Cfg.BrandName))
}

func (h *Handler) sendPasswordReset(ctx context.Context, u *model.User) error {
	raw, hash, err := auth.NewOpaqueToken()
	if err != nil {
		return err
	}
	if err := h.Store.CreateEmailToken(ctx, u.ID, "reset", hash, time.Now().Add(time.Hour)); err != nil {
		return err
	}
	link := h.Cfg.BaseURL + "/reset-password?token=" + url.QueryEscape(raw)
	return h.sendMail(ctx, &u.ID, u.Email, "password_reset", email.PasswordReset(u.Email, link, h.Cfg.BrandName))
}

func (h *Handler) sendMail(ctx context.Context, userID *string, to, kind string, msg email.Message) error {
	if h.Mailer == nil {
		return errors.New("email sender is not configured")
	}
	id, err := h.Mailer.Send(ctx, msg)
	status, errMsg := "sent", ""
	if err != nil {
		status, errMsg = "failed", err.Error()
		log.Printf("email: %s to %s failed: %v", kind, to, err)
	}
	_ = h.Store.LogEmail(ctx, userID, to, kind, h.Mailer.Name(), id, status, errMsg)
	return err
}

func (h *Handler) notifyAdmins(ctx context.Context, subject, body string) {
	for _, to := range h.Cfg.AdminEmails {
		_ = h.sendMail(ctx, nil, to, "admin_alert", email.Alert(to, subject, body, h.Cfg.BrandName))
	}
}

func requestUserAgent(r *http.Request) string {
	ua := strings.TrimSpace(r.Header.Get("User-Agent"))
	if len(ua) > 300 {
		ua = ua[:300]
	}
	return ua
}
