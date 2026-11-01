package api

import (
	"context"
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"postmortem/internal/model"
)

// A small, deliberately conservative list. A disposable domain alone is a
// review flag; combining it with several accounts from one IP is the
// high-confidence case that auto-bans.
var disposableDomains = map[string]bool{
	"10minutemail.com": true, "10minutemail.net": true, "20minutemail.com": true,
	"dispostable.com": true, "fakeinbox.com": true, "getnada.com": true,
	"guerrillamail.com": true, "guerrillamail.net": true, "maildrop.cc": true,
	"mailinator.com": true, "mailnesia.com": true, "sharklasers.com": true,
	"temp-mail.org": true, "tempmail.com": true, "tempmailo.com": true,
	"throwawaymail.com": true, "trashmail.com": true, "yopmail.com": true,
	"mohmal.com": true, "emailondeck.com": true, "spam4.me": true,
}

// checkSignupAbuse records flags and, for high-confidence matches, suspends the
// account and emails the operator. It returns true when the account was banned.
//
// Auto-ban is skipped for private/loopback request IPs. That covers local dev
// and a proxy that was not configured to forward the client address — exactly
// the situations where every signup appears to come from one machine.
func (h *Handler) checkSignupAbuse(ctx context.Context, u *model.User, ip string) bool {
	if u == nil || u.IsAdmin || u.IsDemo || u.IsSystem || ip == "" {
		return false
	}
	settings := h.settings(ctx)
	hours := settings.AutoBanWindowHours
	if hours < 1 {
		hours = 24
	}
	window := time.Duration(hours) * time.Hour
	since := time.Now().Add(-window)

	count, err := h.Store.CountRecentSignupsByIP(ctx, ip, since)
	if err != nil {
		log.Printf("abuse: count signups: %v", err)
		return false
	}
	disposable := isDisposableEmail(u.Email)
	details := map[string]any{
		"ip":             ip,
		"accounts":       count,
		"window_hours":   hours,
		"disposable":     disposable,
		"user_agent":     stringValue(u.SignupUserAgent),
		"account_emails": []string{},
	}
	if accounts, err := h.Store.RecentAccountsByIP(ctx, ip, since); err == nil {
		details["account_emails"] = accounts
	}

	// Low-noise review flags.
	if disposable {
		_ = h.Store.AddAbuseFlag(ctx, &u.ID, "disposable_email", "medium", details)
	}
	if count >= 3 && !disposable {
		_ = h.Store.AddAbuseFlag(ctx, &u.ID, "multi_account_ip", "low", details)
	}
	if !settings.AutoBanEnabled || !isPublicIP(ip) {
		return false
	}

	reason := ""
	switch {
	case disposable && count >= 2:
		reason = fmt.Sprintf("disposable email plus %d accounts from %s in %dh", count, ip, hours)
	case count >= settings.AutoBanSameIPAccounts:
		reason = fmt.Sprintf("%d accounts from %s in %dh", count, ip, hours)
	}
	if reason == "" {
		return false
	}

	if err := h.Store.SetBanned(ctx, u.ID, true, "auto: "+reason); err != nil {
		log.Printf("abuse: ban %s: %v", u.Email, err)
		return false
	}
	_ = h.Store.AddAbuseFlag(ctx, &u.ID, "signup_abuse", "high", map[string]any{
		"reason":         reason,
		"ip":             ip,
		"accounts":       count,
		"window_hours":   hours,
		"disposable":     disposable,
		"account_emails": details["account_emails"],
	})
	_ = h.Store.RecordAuthEvent(ctx, &u.ID, "auto_ban", ip, stringValue(u.SignupUserAgent))
	_, _ = h.Store.AddAdminAlert(ctx, "abuse_auto_ban", "critical",
		"Account auto-banned: "+u.Email, map[string]any{
			"user_id": u.ID,
			"email":   u.Email,
			"ip":      ip,
			"reason":  reason,
		})
	body := fmt.Sprintf("Account: %s\nUser ID: %s\nReason: %s\nIP: %s\nAccounts from IP in window: %d\nDisposable domain: %v\n\nReview and reverse it in the admin panel.",
		u.Email, u.ID, reason, ip, count, disposable)
	h.notifyAdmins(ctx, "Postmortem auto-banned an account", body)
	return true
}

func isDisposableEmail(address string) bool {
	i := strings.LastIndex(address, "@")
	if i < 0 {
		return false
	}
	return disposableDomains[strings.ToLower(address[i+1:])]
}

func isPublicIP(raw string) bool {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return false
	}
	return true
}

func stringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
