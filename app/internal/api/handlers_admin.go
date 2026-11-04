package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/jackc/pgx/v5"
	"postmortem/internal/auth"
	"postmortem/internal/config"
	"postmortem/internal/email"
	"postmortem/internal/engine"
	"postmortem/internal/model"
	"postmortem/internal/narrative"
)

// ---- overview / health ----

func (h *Handler) healthInfo(ctx context.Context) map[string]any {
	dbOK := h.Store.Ping(ctx) == nil
	worker, _ := h.Store.WorkerHeartbeat(ctx, "worker")
	workerInfo := map[string]any{"status": "unknown", "last_seen_at": nil}
	if worker != nil {
		age := time.Since(worker.LastSeenAt)
		status := "ok"
		if age > 2*time.Minute {
			status = "stale"
		}
		workerInfo = map[string]any{
			"status":       status,
			"last_seen_at": worker.LastSeenAt,
			"age_seconds":  int(age.Seconds()),
			"jobs_done":    worker.JobsDone,
			"jobs_failed":  worker.JobsFailed,
		}
	}
	dbStatus := "ok"
	if !dbOK {
		dbStatus = "error"
	}
	return map[string]any{
		"db":             dbStatus,
		"stockfish":      engine.Available(h.Cfg.StockfishPath),
		"llm_configured": h.Cfg.LLMProvider != "" && h.Cfg.LLMAPIKey != "",
		"llm_provider":   h.Cfg.LLMProvider,
		"email_provider": h.Cfg.EmailProvider,
		"worker":         workerInfo,
		"version":        "dev",
	}
}

func (h *Handler) adminOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	counts, err := h.Store.SystemCounts(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load overview")
		return
	}
	recent, _, err := h.Store.AdminListUsers(ctx, "", "", 1, 6)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load users")
		return
	}
	flags, _ := h.Store.OpenAbuseCount(ctx)
	alertsCount, _ := h.Store.OpenAlertCount(ctx)
	feedbackCount, _ := h.Store.OpenFeedbackCount(ctx)
	alerts, _ := h.Store.ListAdminAlerts(ctx, false, 8)
	failed, _ := h.Store.FailedJobsSince(ctx, time.Now().Add(-time.Hour))
	settings := h.settings(ctx)
	writeJSON(w, http.StatusOK, map[string]any{
		"counts": counts,
		"open": map[string]int{
			"abuse_flags": flags,
			"alerts":      alertsCount,
			"feedback":    feedbackCount,
		},
		"health":         h.healthInfo(ctx),
		"recent_users":   recent,
		"alerts":         alerts,
		"failed_jobs_1h": failed,
		"settings":       settings,
	})
}

func (h *Handler) adminTimeseries(w http.ResponseWriter, r *http.Request) {
	days := queryInt(r, "days", 30, 1, 90)
	points, err := h.Store.AnalyticsSeries(r.Context(), days)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load timeseries")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days, "points": points})
}

// ---- users ----

func (h *Handler) adminUsers(w http.ResponseWriter, r *http.Request) {
	page := queryInt(r, "page", 1, 1, 100000)
	perPage := queryInt(r, "per_page", 25, 1, 100)
	items, total, err := h.Store.AdminListUsers(r.Context(),
		r.URL.Query().Get("q"), r.URL.Query().Get("status"), page, perPage)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load users")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "page": page, "per_page": perPage,
	})
}

type adminUserAction struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

func (h *Handler) adminUpdateUser(w http.ResponseWriter, r *http.Request) {
	actor := auth.UserFrom(r.Context())
	target, err := h.Store.GetUserByID(r.Context(), chiURLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if target == nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	var req adminUserAction
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if len(reason) > 300 {
		reason = reason[:300]
	}
	switch req.Action {
	case "ban":
		if target.ID == actor.ID {
			writeErr(w, http.StatusBadRequest, "you cannot ban your own account")
			return
		}
		if target.IsDemo {
			writeErr(w, http.StatusBadRequest, "the demo account cannot be banned")
			return
		}
		if reason == "" {
			reason = "manual ban by admin"
		}
		if err := h.Store.SetBanned(r.Context(), target.ID, true, reason); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not ban user")
			return
		}
		_, _ = h.Store.AddAdminAlert(r.Context(), "manual_ban", "warning",
			"Account banned by admin: "+target.Email, map[string]any{
				"user_id": target.ID, "actor": actor.Email, "reason": reason,
			})
	case "unban":
		if err := h.Store.SetBanned(r.Context(), target.ID, false, ""); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not unban user")
			return
		}
	case "verify":
		if err := h.Store.MarkEmailVerified(r.Context(), target.ID); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not verify user")
			return
		}
	case "promote":
		if err := h.Store.SetAdmin(r.Context(), target.ID, true); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not promote user")
			return
		}
	case "demote":
		if target.ID == actor.ID {
			writeErr(w, http.StatusBadRequest, "you cannot remove your own admin access")
			return
		}
		if err := h.Store.SetAdmin(r.Context(), target.ID, false); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not demote user")
			return
		}
	case "send_reset":
		if target.Banned {
			writeErr(w, http.StatusBadRequest, "unban the account before sending a reset")
			return
		}
		if err := h.sendPasswordReset(r.Context(), target); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not send reset email")
			return
		}
	default:
		writeErr(w, http.StatusBadRequest, "unknown action")
		return
	}
	_ = h.Store.AddAudit(r.Context(), actor.ID, "user_"+req.Action, &target.ID,
		map[string]any{"email": target.Email, "reason": reason})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) adminAnalyzeAllUserGames(w http.ResponseWriter, r *http.Request) {
	target, err := h.Store.GetUserByID(r.Context(), chiURLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if target == nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	queued, active, err := h.Store.QueueFullUserAnalysis(r.Context(), target.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not queue full-history analysis")
		return
	}
	actor := auth.UserFrom(r.Context())
	_ = h.Store.AddAudit(r.Context(), actor.ID, "user_analyze_all_games", &target.ID, map[string]any{"queued": queued, "already_active": active})
	writeJSON(w, http.StatusAccepted, map[string]int{"queued": queued, "already_active": active})
}

func (h *Handler) adminDeleteUser(w http.ResponseWriter, r *http.Request) {
	actor := auth.UserFrom(r.Context())
	target, err := h.Store.GetUserByID(r.Context(), chiURLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "database error")
		return
	}
	if target == nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	if target.ID == actor.ID {
		writeErr(w, http.StatusBadRequest, "you cannot delete your own account from here")
		return
	}
	if target.IsDemo {
		writeErr(w, http.StatusBadRequest, "the demo account cannot be deleted")
		return
	}
	if err := h.Store.DeleteUser(r.Context(), target.ID); err != nil {
		log.Printf("admin delete user %s: %v", target.ID, err)
		writeErr(w, http.StatusInternalServerError, "could not delete user")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) adminAudit(w http.ResponseWriter, r *http.Request) {
	items, err := h.Store.ListAudit(r.Context(), queryInt(r, "limit", 100, 1, 500))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load audit log")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ---- settings ----

type adminSettingsPatch struct {
	SignupEnabled            *bool `json:"signup_enabled"`
	RequireEmailVerification *bool `json:"require_email_verification"`
	DemoEnabled              *bool `json:"demo_enabled"`
	AutoBanEnabled           *bool `json:"auto_ban_enabled"`
	AutoBanSameIPAccounts    *int  `json:"auto_ban_same_ip_accounts"`
	AutoBanWindowHours       *int  `json:"auto_ban_window_hours"`
	ImportDailyLimit         *int  `json:"import_daily_limit"`
	LLMEnabled               *bool `json:"llm_enabled"`
	MaintenanceMode          *bool `json:"maintenance_mode"`
}

func (h *Handler) adminGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.settings(r.Context()))
}

func (h *Handler) adminUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req adminSettingsPatch
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.RequireEmailVerification != nil && !*req.RequireEmailVerification {
		writeErr(w, http.StatusBadRequest, "email verification is required before users can access imports and AI reviews")
		return
	}
	patch := map[string]any{}
	if req.SignupEnabled != nil {
		patch["signup_enabled"] = *req.SignupEnabled
	}
	if req.RequireEmailVerification != nil {
		patch["require_email_verification"] = *req.RequireEmailVerification
	}
	if req.DemoEnabled != nil {
		patch["demo_enabled"] = *req.DemoEnabled
	}
	if req.AutoBanEnabled != nil {
		patch["auto_ban_enabled"] = *req.AutoBanEnabled
	}
	if req.AutoBanSameIPAccounts != nil {
		if *req.AutoBanSameIPAccounts < 2 || *req.AutoBanSameIPAccounts > 100 {
			writeErr(w, http.StatusBadRequest, "auto-ban threshold must be between 2 and 100")
			return
		}
		patch["auto_ban_same_ip_accounts"] = *req.AutoBanSameIPAccounts
	}
	if req.AutoBanWindowHours != nil {
		if *req.AutoBanWindowHours < 1 || *req.AutoBanWindowHours > 168 {
			writeErr(w, http.StatusBadRequest, "auto-ban window must be between 1 and 168 hours")
			return
		}
		patch["auto_ban_window_hours"] = *req.AutoBanWindowHours
	}
	if req.ImportDailyLimit != nil {
		if *req.ImportDailyLimit < 0 || *req.ImportDailyLimit > 10000 {
			writeErr(w, http.StatusBadRequest, "import limit must be between 0 and 10000")
			return
		}
		patch["import_daily_limit"] = *req.ImportDailyLimit
	}
	if req.LLMEnabled != nil {
		patch["llm_enabled"] = *req.LLMEnabled
	}
	if req.MaintenanceMode != nil {
		patch["maintenance_mode"] = *req.MaintenanceMode
	}
	actor := auth.UserFrom(r.Context())
	settings, err := h.Store.SaveSettings(r.Context(), actor.ID, patch, h.defaultSettings())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not save settings")
		return
	}
	_ = h.Store.AddAudit(r.Context(), actor.ID, "settings_update", nil, patch)
	h.invalidateSettings()
	writeJSON(w, http.StatusOK, settings)
}

// ---- abuse ----

func (h *Handler) adminAbuse(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	items, err := h.Store.ListAbuseFlags(r.Context(), status, queryInt(r, "limit", 100, 1, 500))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load abuse flags")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "settings": h.settings(r.Context()),
	})
}

func (h *Handler) adminResolveAbuse(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Status != "resolved" && req.Status != "dismissed" {
		writeErr(w, http.StatusBadRequest, "status must be resolved or dismissed")
		return
	}
	actor := auth.UserFrom(r.Context())
	if err := h.Store.ResolveAbuseFlag(r.Context(), chiURLParam(r, "id"), req.Status, actor.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not update flag")
		return
	}
	_ = h.Store.AddAudit(r.Context(), actor.ID, "abuse_flag_"+req.Status, nil,
		map[string]any{"flag_id": chiURLParam(r, "id")})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- feedback / email / alerts ----

func (h *Handler) adminFeedback(w http.ResponseWriter, r *http.Request) {
	items, err := h.Store.ListFeedback(r.Context(), r.URL.Query().Get("status"),
		queryInt(r, "limit", 100, 1, 500))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load feedback")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) adminUpdateFeedback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Status != "open" && req.Status != "read" && req.Status != "closed" {
		writeErr(w, http.StatusBadRequest, "invalid status")
		return
	}
	actor := auth.UserFrom(r.Context())
	if err := h.Store.SetFeedbackStatus(r.Context(), chiURLParam(r, "id"), req.Status); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not update feedback")
		return
	}
	_ = h.Store.AddAudit(r.Context(), actor.ID, "feedback_"+req.Status, nil,
		map[string]any{"feedback_id": chiURLParam(r, "id")})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) adminEmails(w http.ResponseWriter, r *http.Request) {
	items, err := h.Store.RecentEmails(r.Context(), queryInt(r, "limit", 100, 1, 500))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load email log")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "provider": h.Cfg.EmailProvider})
}

func (h *Handler) adminAlerts(w http.ResponseWriter, r *http.Request) {
	include := r.URL.Query().Get("resolved") == "true"
	items, err := h.Store.ListAdminAlerts(r.Context(), include, queryInt(r, "limit", 100, 1, 500))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load alerts")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) adminResolveAlert(w http.ResponseWriter, r *http.Request) {
	actor := auth.UserFrom(r.Context())
	if err := h.Store.ResolveAlert(r.Context(), chiURLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not resolve alert")
		return
	}
	_ = h.Store.AddAudit(r.Context(), actor.ID, "alert_resolve", nil,
		map[string]any{"alert_id": chiURLParam(r, "id")})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) adminReadAlert(w http.ResponseWriter, r *http.Request) {
	id := chiURLParam(r, "id")
	if err := h.Store.MarkAlertRead(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not mark alert as read")
		return
	}
	actor := auth.UserFrom(r.Context())
	_ = h.Store.AddAudit(r.Context(), actor.ID, "alert_read", nil, map[string]any{"alert_id": id})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) adminJobs(w http.ResponseWriter, r *http.Request) {
	items, err := h.Store.AdminListJobs(r.Context(), queryInt(r, "limit", 100, 1, 200))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load jobs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) adminRestartJob(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		writeErr(w, http.StatusBadRequest, "invalid job id")
		return
	}
	if err := h.Store.AdminRestartJob(r.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeErr(w, http.StatusConflict, "job is not failed or stalled")
			return
		}
		writeErr(w, http.StatusInternalServerError, "could not restart job")
		return
	}
	actor := auth.UserFrom(r.Context())
	_ = h.Store.AddAudit(r.Context(), actor.ID, "job_restart", nil, map[string]any{"job_id": id})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) adminGameExpansionRequests(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status != "" && status != "pending" && status != "approved" && status != "rejected" {
		writeErr(w, http.StatusBadRequest, "invalid request status")
		return
	}
	items, err := h.Store.ListGameExpansionRequests(r.Context(), status)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load game expansion requests")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) adminReviewGameExpansionRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Decision string `json:"decision"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Decision != "approved" && req.Decision != "rejected" {
		writeErr(w, http.StatusBadRequest, "decision must be approved or rejected")
		return
	}
	admin := auth.UserFrom(r.Context())
	request, err := h.Store.ReviewGameExpansionRequest(r.Context(), chiURLParam(r, "id"), admin.ID, req.Decision)
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "request not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	_ = h.Store.AddAudit(r.Context(), admin.ID, "game_expansion_"+req.Decision, &request.UserID,
		map[string]any{"request_id": request.ID, "source": request.Source, "game_limit": request.GameLimit})
	writeJSON(w, http.StatusOK, request)
}

func (h *Handler) adminTestEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To string `json:"to"`
	}
	_ = decodeJSON(r, &req)
	to := strings.ToLower(strings.TrimSpace(req.To))
	if to == "" && len(h.Cfg.AdminEmails) > 0 {
		to = h.Cfg.AdminEmails[0]
	}
	if to == "" || !emailRe.MatchString(to) {
		writeErr(w, http.StatusBadRequest, "provide a valid recipient or set ADMIN_EMAILS")
		return
	}
	if err := h.sendMail(r.Context(), nil, to, "test", email.Test(to, h.Cfg.BrandName)); err != nil {
		writeErr(w, http.StatusBadGateway, "email failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "provider": h.Cfg.EmailProvider})
}

func (h *Handler) adminCheckLLM(w http.ResponseWriter, r *http.Request) {
	type providerCheck struct {
		Provider string `json:"provider"`
		Model    string `json:"model"`
		Status   string `json:"status"`
		Message  string `json:"message,omitempty"`
	}
	options := config.ConfiguredLLMOptions()
	checks := make([]providerCheck, 0, len(options))
	workingProvider := ""
	for _, option := range options {
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		client := narrative.NewClient(option.Provider, option.APIKey, option.Model, option.BaseURL)
		client.HTTP.Timeout = 12 * time.Second
		_, _, err := client.GenerateText(ctx, "Reply with only OK.", "Reply with only OK.", 8)
		cancel()
		check := providerCheck{Provider: option.Provider, Model: option.Model, Status: "working"}
		if err != nil {
			message := err.Error()
			message = strings.ReplaceAll(message, option.APIKey, "[redacted]")
			if len(message) > 400 {
				message = message[:400]
			}
			check.Message = message
			lower := strings.ToLower(message)
			switch {
			case strings.Contains(lower, "credit_balance_exhausted"), strings.Contains(lower, "insufficient_quota"):
				check.Status = "billing_required"
			case strings.Contains(lower, "429"), strings.Contains(lower, "quota"):
				check.Status = "quota_exhausted"
			case strings.Contains(lower, "401"), strings.Contains(lower, "invalid_api_key"):
				check.Status = "invalid_key"
			default:
				check.Status = "unavailable"
			}
		}
		checks = append(checks, check)
		if check.Status == "working" {
			workingProvider = option.Provider
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": len(options) > 0, "working": workingProvider != "",
		"working_provider": workingProvider, "active_provider": h.Cfg.LLMProvider,
		"providers": checks,
	})
}

// ---- analytics / monitoring ----

func (h *Handler) adminAnalytics(w http.ResponseWriter, r *http.Request) {
	days := queryInt(r, "days", 30, 1, 90)
	points, err := h.Store.AnalyticsSeries(r.Context(), days)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load analytics")
		return
	}
	since := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	events, _ := h.Store.TopEvents(r.Context(), since, 15)
	pages, _ := h.Store.TopPages(r.Context(), since, 15)
	funnel, _ := h.Store.AnalyticsFunnel(r.Context())
	var totals model.AnalyticsPoint
	for _, p := range points {
		totals.Signups += p.Signups
		totals.Games += p.Games
		totals.Analyses += p.Analyses
		totals.Train += p.Train
		totals.DocViews += p.DocViews
		totals.PageViews += p.PageViews
		if p.ActiveUsers > totals.ActiveUsers {
			totals.ActiveUsers = p.ActiveUsers
		}
	}
	openFeedback, _ := h.Store.OpenFeedbackCount(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"days": days, "points": points, "totals": totals, "funnel": funnel,
		"top_events": events, "top_pages": pages, "open_feedback": openFeedback,
	})
}

type httpRouteSummary struct {
	Route  string `json:"route"`
	Method string `json:"method"`
	Count  int    `json:"count"`
	Errors int    `json:"errors"`
	AvgMS  int    `json:"avg_ms"`
	MaxMS  int    `json:"max_ms"`
}

func (h *Handler) adminMonitoring(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	hours := queryInt(r, "hours", 24, 1, 168)
	since := time.Now().Add(-time.Duration(hours) * time.Hour)
	series, err := h.Store.MetricSeries(ctx, since, 5000)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load metrics")
		return
	}
	latest, _ := h.Store.LatestMetric(ctx)
	samples, _ := h.Store.HTTPMetrics(ctx, since, 20000)
	type agg struct {
		count, errors, sum, max int
	}
	byRoute := map[string]*agg{}
	total := &agg{}
	for _, s := range samples {
		key := s.Method + " " + s.Route
		a := byRoute[key]
		if a == nil {
			a = &agg{}
			byRoute[key] = a
		}
		a.count += s.Count
		a.sum += int(s.SumLatencyMS)
		if s.MaxLatencyMS > a.max {
			a.max = s.MaxLatencyMS
		}
		if strings.HasPrefix(s.StatusClass, "5") {
			a.errors += s.Count
			total.errors += s.Count
		}
		total.count += s.Count
		total.sum += int(s.SumLatencyMS)
		if s.MaxLatencyMS > total.max {
			total.max = s.MaxLatencyMS
		}
	}
	routes := make([]httpRouteSummary, 0, len(byRoute))
	for key, a := range byRoute {
		parts := strings.SplitN(key, " ", 2)
		avg := 0
		if a.count > 0 {
			avg = a.sum / a.count
		}
		routes = append(routes, httpRouteSummary{
			Method: parts[0], Route: parts[1], Count: a.count, Errors: a.errors, AvgMS: avg, MaxMS: a.max,
		})
	}
	totalAvg := 0
	if total.count > 0 {
		totalAvg = total.sum / total.count
	}
	alerts, _ := h.Store.ListAdminAlerts(ctx, false, 20)
	jobs, jobsErr := h.Store.AdminListJobs(ctx, 100)
	if jobsErr != nil {
		writeErr(w, http.StatusInternalServerError, "could not load jobs")
		return
	}
	jobEvents, eventsErr := h.Store.RecentJobEvents(ctx, 100)
	if eventsErr != nil {
		writeErr(w, http.StatusInternalServerError, "could not load job logs")
		return
	}
	emails, _ := h.Store.RecentEmails(ctx, 25)
	failed, _ := h.Store.FailedJobsSince(ctx, since)
	settings := h.settings(ctx)
	writeJSON(w, http.StatusOK, map[string]any{
		"hours": hours, "health": h.healthInfo(ctx), "latest": latest, "series": series,
		"http": map[string]any{
			"total_requests": total.count, "total_errors": total.errors,
			"avg_ms": totalAvg, "max_ms": total.max, "routes": routes,
		},
		"alerts": alerts, "jobs": jobs, "job_events": jobEvents, "emails": emails, "failed_jobs": failed, "settings": settings,
	})
}

// ---- query helpers ----

func queryInt(r *http.Request, key string, def, min, max int) int {
	n, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil {
		return def
	}
	if n < min {
		return min
	}
	if n > max {
		return max
	}
	return n
}

func chiURLParam(r *http.Request, key string) string {
	return chi.URLParam(r, key)
}
