// Package api exposes the HTTP JSON API consumed by the web app.
package api

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"golang.org/x/time/rate"

	"chessorbit/internal/auth"
	"chessorbit/internal/config"
	"chessorbit/internal/email"
	"chessorbit/internal/engine"
	"chessorbit/internal/model"
	"chessorbit/internal/monitor"
	"chessorbit/internal/store"
)

type Handler struct {
	Store *store.Store
	Cfg   *config.Config
	// EnginePool serves user-driven evaluations (board explorer, eval bar);
	// nil when Stockfish is not installed.
	EnginePool *engine.Pool
	// Mailer sends verification, reset and operator alerts. Nil falls back to
	// errors (dev typically uses the log provider, not nil).
	Mailer email.Sender
	// Stats aggregates HTTP requests for the monitoring collector.
	Stats *monitor.Stats

	settingsMu       sync.Mutex
	settingsCache    *model.AppSettings
	settingsCachedAt time.Time
}

// NewRouter wires every route. Auth-required routes sit behind the session
// middleware; public ones are rate limited per IP.
func NewRouter(cfg *config.Config, st *store.Store, evalPool *engine.Pool, mailer email.Sender, stats *monitor.Stats) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, realIP(cfg.TrustProxy), middleware.Logger, middleware.Recoverer)
	r.Use(middleware.Timeout(90 * time.Second))

	h := &Handler{Store: st, Cfg: cfg, EnginePool: evalPool, Mailer: mailer, Stats: stats}
	r.Use(h.observeHTTP)
	am := &auth.Middleware{Store: st, Secret: cfg.JWTSecret}

	r.Get("/healthz", h.health)
	r.Get("/metrics", h.prometheusMetrics)

	r.Route("/api", func(r chi.Router) {
		if cfg.Env == "dev" {
			r.Use(corsDev(cfg))
		}

		r.Get("/auth/config", h.authConfig)
		r.Post("/auth/register", h.register)
		r.Post("/auth/login", h.login)
		r.Post("/auth/demo", h.demoLogin)
		r.Post("/auth/logout", h.logout)
		r.Post("/auth/verify-email", h.verifyEmail)
		r.Post("/auth/forgot-password", h.forgotPassword)
		r.Post("/auth/reset-password", h.resetPassword)

		// Anonymous-friendly, first-party analytics and support inbox.
		r.Group(func(r chi.Router) {
			r.Use(am.Optional)
			r.Post("/events", h.recordEvent)
			r.Post("/feedback", h.submitFeedback)
		})

		r.Group(func(r chi.Router) {
			r.Use(am.Require)
			r.Use(h.maintenanceMode)
			r.Use(demoReadOnly)

			r.Post("/auth/resend-verification", h.resendVerification)

			r.Get("/user/me", h.me)
			r.Patch("/user/me", h.updateMe)
			r.Delete("/user/me", h.deleteMe)
			r.Get("/user/me/profile-image", h.getProfileImage)
			r.Put("/user/me/profile-image", h.uploadProfileImage)
			r.Delete("/user/me/profile-image", h.deleteProfileImage)

			r.Post("/games/import", h.importGames)
			r.Post("/games/expansion-requests", h.requestGameExpansion)
			r.Get("/games/expansion-requests", h.listGameExpansionRequests)
			r.Post("/games/report-analysis", h.reportGameAnalysis)
			r.Post("/games/upload", h.uploadGames)
			r.Get("/games", h.listGames)
			r.Post("/games/explain-move", h.explainGameMove)
			r.Get("/games/{id}", h.getGame)
			r.Post("/games/{id}/retry", h.retryGame)
			r.Post("/games/{id}/regenerate-narrative", h.regenerateNarrative)

			r.Get("/dashboard", h.dashboard)

			r.Get("/weaknesses", h.weaknesses)
			r.Get("/weaknesses/{concept}", h.weaknessConceptDetail)
			r.Get("/weaknesses/{tag}/moments", h.weaknessMoments)

			r.Get("/train/queue", h.trainQueue)
			r.Post("/train/explain", h.explainPuzzle)
			r.Post("/train/attempt", h.trainAttempt)
			r.Get("/train/progress", h.trainProgress)

			r.Get("/engine/eval", h.engineEval)
			r.Post("/moves/explain", h.explainPosition)
		})

		r.Route("/admin", func(r chi.Router) {
			r.Use(am.Admin)

			r.Get("/overview", h.adminOverview)
			r.Get("/timeseries", h.adminTimeseries)
			r.Get("/users", h.adminUsers)
			r.Patch("/users/{id}", h.adminUpdateUser)
			r.Post("/users/{id}/analyze-all", h.adminAnalyzeAllUserGames)
			r.Delete("/users/{id}", h.adminDeleteUser)
			r.Get("/audit", h.adminAudit)

			r.Get("/settings", h.adminGetSettings)
			r.Patch("/settings", h.adminUpdateSettings)

			r.Get("/abuse", h.adminAbuse)
			r.Patch("/abuse/{id}", h.adminResolveAbuse)

			r.Get("/feedback", h.adminFeedback)
			r.Patch("/feedback/{id}", h.adminUpdateFeedback)
			r.Get("/emails", h.adminEmails)

			r.Get("/alerts", h.adminAlerts)
			r.Post("/alerts/{id}/resolve", h.adminResolveAlert)
			r.Post("/alerts/{id}/read", h.adminReadAlert)
			r.Get("/jobs", h.adminJobs)
			r.Get("/game-expansion-requests", h.adminGameExpansionRequests)
			r.Post("/game-expansion-requests/{id}/review", h.adminReviewGameExpansionRequest)
			r.Post("/jobs/{id}/restart", h.adminRestartJob)
			r.Post("/test-email", h.adminTestEmail)
			r.Post("/llm/check", h.adminCheckLLM)

			r.Get("/analytics", h.adminAnalytics)
			r.Get("/monitoring", h.adminMonitoring)

			r.Get("/loadtests", h.adminListLoadTests)
			r.Post("/loadtests", h.adminStartLoadTest)
			r.Get("/loadtests/{id}", h.adminGetLoadTest)
			r.Delete("/loadtests/{id}", h.adminDeleteLoadTest)
		})
	})
	return r
}

// demoReadOnly keeps the shared demo account from changing anything. Reads
// remain available; mutations return a clear 403 the UI can explain.
func demoReadOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := auth.UserFrom(r.Context())
		if u != nil && u.IsDemo {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				writeErr(w, http.StatusForbidden, "demo_read_only: the demo is read-only — create a free account to make changes")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// maintenanceMode lets an admin pause the product without stopping the
// process; login, admin routes, health and metrics stay reachable.
func (h *Handler) maintenanceMode(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := auth.UserFrom(r.Context())
		if h.settings(r.Context()).MaintenanceMode && (user == nil || !user.IsAdmin) {
			writeErr(w, http.StatusServiceUnavailable, "maintenance: ChessOrbit is down for maintenance; please check back shortly")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) observeHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.Stats == nil || r.URL.Path == "/metrics" || r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		next.ServeHTTP(ww, r)
		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		route := chi.RouteContext(r.Context()).RoutePattern()
		if route == "" {
			route = r.URL.Path
		}
		h.Stats.Observe(route, r.Method, status, time.Since(start))
	})
}

// realIP rewrites RemoteAddr from proxy headers only when the deployment says
// a trusted proxy is in front of the API. Otherwise a client could spoof
// X-Forwarded-For and evade rate limits or abuse detection.
func realIP(trust bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if trust {
				ip := ""
				if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
					ip = strings.TrimSpace(strings.Split(xff, ",")[0])
				}
				if ip == "" {
					ip = strings.TrimSpace(r.Header.Get("X-Real-IP"))
				}
				if parsed := net.ParseIP(ip); parsed != nil {
					r.RemoteAddr = net.JoinHostPort(parsed.String(), "0")
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	resp := map[string]any{
		"ok":        true,
		"db":        "ok",
		"stockfish": engine.Available(h.Cfg.StockfishPath),
	}
	if err := h.Store.Ping(r.Context()); err != nil {
		resp["ok"] = false
		resp["db"] = "error"
		writeJSON(w, http.StatusInternalServerError, resp)
		return
	}
	if counts, err := h.Store.SystemCounts(r.Context()); err == nil {
		resp["queue"] = map[string]int{
			"pending": counts.QueuePending, "running": counts.QueueRunning,
			"failed": counts.QueueFailed, "oldest_pending_seconds": counts.OldestPendingSecs,
		}
	}
	if worker, _ := h.Store.WorkerHeartbeat(r.Context(), "worker"); worker != nil {
		resp["worker_last_seen"] = worker.LastSeenAt
	}
	writeJSON(w, http.StatusOK, resp)
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	return dec.Decode(dst)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ipLimiter is a tiny per-key token bucket used for auth and import endpoints.
type ipLimiter struct {
	mu      sync.Mutex
	buckets map[string]*rate.Limiter
	limit   rate.Limit
	burst   int
}

func newIPLimiter(perMinute, burst int) *ipLimiter {
	return &ipLimiter{
		buckets: map[string]*rate.Limiter{},
		limit:   rate.Every(time.Minute / time.Duration(perMinute)),
		burst:   burst,
	}
}

func (l *ipLimiter) Allow(key string) bool {
	l.mu.Lock()
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) > 20000 { // shed memory under abuse
			l.buckets = map[string]*rate.Limiter{}
		}
		b = rate.NewLimiter(l.limit, l.burst)
		l.buckets[key] = b
	}
	l.mu.Unlock()
	return b.Allow()
}

var (
	authLimiter     = newIPLimiter(20, 10)
	emailLimiter    = newIPLimiter(6, 3)
	demoLimiter     = newIPLimiter(10, 5)
	eventLimiter    = newIPLimiter(120, 30)
	feedbackLimiter = newIPLimiter(5, 3)
	importLimiter   = newIPLimiter(6, 3)
	// One explored move = one eval; 120/min accommodates rapid clicking while
	// keeping a single client from monopolizing the engine.
	engineLimiter = newIPLimiter(120, 20)
)

// corsDev reflects allowed origins in dev so the Vite dev server can call the
// API with credentials.
func corsDev(cfg *config.Config) func(http.Handler) http.Handler {
	allowed := map[string]bool{
		cfg.BaseURL:             true,
		"http://localhost:5173": true,
		"http://127.0.0.1:5173": true,
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && (allowed[origin] || cfg.AllowAllOrigins) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
