// Package api exposes the HTTP JSON API consumed by the web app.
package api

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"golang.org/x/time/rate"

	"postmortem/internal/auth"
	"postmortem/internal/config"
	"postmortem/internal/engine"
	"postmortem/internal/store"
)

type Handler struct {
	Store *store.Store
	Cfg   *config.Config
	// EnginePool serves user-driven evaluations (board explorer, eval bar);
	// nil when Stockfish is not installed.
	EnginePool *engine.Pool
}

// NewRouter wires every route. Auth-required routes sit behind the session
// middleware; public ones are rate limited per IP.
func NewRouter(cfg *config.Config, st *store.Store, evalPool *engine.Pool) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Logger, middleware.Recoverer)
	r.Use(middleware.Timeout(90 * time.Second))

	h := &Handler{Store: st, Cfg: cfg, EnginePool: evalPool}
	am := &auth.Middleware{Store: st, Secret: cfg.JWTSecret}

	r.Get("/healthz", h.health)

	r.Route("/api", func(r chi.Router) {
		if cfg.Env == "dev" {
			r.Use(corsDev(cfg))
		}

		r.Post("/auth/register", h.register)
		r.Post("/auth/login", h.login)
		r.Post("/auth/logout", h.logout)

		r.Group(func(r chi.Router) {
			r.Use(am.Require)

			r.Get("/user/me", h.me)
			r.Patch("/user/me", h.updateMe)
			r.Delete("/user/me", h.deleteMe)

			r.Post("/games/import", h.importGames)
			r.Post("/games/upload", h.uploadGames)
			r.Get("/games", h.listGames)
			r.Get("/games/{id}", h.getGame)
			r.Post("/games/{id}/retry", h.retryGame)
			r.Post("/games/{id}/regenerate-narrative", h.regenerateNarrative)

			r.Get("/dashboard", h.dashboard)

			r.Get("/weaknesses", h.weaknesses)
			r.Get("/weaknesses/{tag}/moments", h.weaknessMoments)

			r.Get("/train/queue", h.trainQueue)
			r.Post("/train/attempt", h.trainAttempt)
			r.Get("/train/progress", h.trainProgress)

			r.Get("/engine/eval", h.engineEval)
		})
	})
	return r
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
	authLimiter   = newIPLimiter(20, 10)
	importLimiter = newIPLimiter(6, 3)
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
