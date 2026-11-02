package config

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime configuration. Everything is driven by environment
// variables so the same binary runs in dev and prod.
type Config struct {
	Env          string // dev | prod
	Port         string
	DatabaseURL  string
	JWTSecret    string
	CookieSecure bool
	BrandName    string
	BaseURL      string // frontend origin, used in emails and CORS in dev

	// Admin bootstrap. ADMIN_EMAILS is a comma-separated list; matching
	// accounts are promoted at startup so the panel is reachable without SQL.
	AdminEmails []string

	// Email delivery. EMAIL_PROVIDER=log (dev) | brevo | resend | gmail. With log the
	// full message (including verification links) is written to the API log.
	EmailProvider string
	EmailAPIKey   string
	EmailFrom     string
	EmailFromName string
	SMTPHost      string
	SMTPPort      string
	SMTPUsername  string
	SMTPPassword  string
	SMTPFrom      string
	SMTPFromName  string

	DemoEmail                string
	FixturesDir              string
	TrustProxy               bool
	RequireEmailVerification bool
	MetricsToken             string

	// Narrative LLM. Any supported provider works: the provider is detected
	// from whichever API-key env var is set, or chosen explicitly with
	// LLM_PROVIDER (see llm.go).
	LLMProvider string
	LLMAPIKey   string
	LLMModel    string
	LLMBaseURL  string

	StockfishPath     string
	StockfishPoolSize int
	StockfishDepth    int
	AnalysisMaxPlies  int // 0 = analyze entire game (prod). Dev can shorten.

	// Interactive evaluation (the board explorer): a separate, small, shallow
	// pool so user-driven position evals never queue behind deep analysis.
	StockfishEvalDepth    int
	StockfishEvalPoolSize int

	CriticalCPThreshold int
	TimePressureSeconds int
	WeaknessWindowDays  int

	// Narrative job pacing: minimum spacing between LLM narrative calls.
	// Free tiers rate-limit bursts (HTTP 429); 6000ms ≈ 10 calls/minute.
	NarrativeMinInterval time.Duration

	AllowAllOrigins bool // dev convenience for the Vite proxy-less setups
}

func Load() *Config {
	cfg := &Config{
		Env:          getenv("POSTMORTEM_ENV", "dev"),
		Port:         getenv("PORT", "8787"),
		DatabaseURL:  getenv("DATABASE_URL", "postgres:///postmortem?host=/var/run/postgresql"),
		JWTSecret:    getenv("JWT_SECRET", "dev-secret-change-me"),
		CookieSecure: getenvBool("COOKIE_SECURE", false),
		BrandName:    getenv("BRAND_NAME", "Postmortem"),
		BaseURL:      strings.TrimRight(getenv("BASE_URL", "http://localhost:5173"), "/"),

		AdminEmails:   getenvList("ADMIN_EMAILS", "ADMIN_EMAIL"),
		EmailProvider: strings.ToLower(getenv("EMAIL_PROVIDER", "log")),
		EmailAPIKey:   getenv("EMAIL_API_KEY", ""),
		EmailFrom:     getenv("EMAIL_FROM", "no-reply@postmortem.local"),
		EmailFromName: getenv("EMAIL_FROM_NAME", getenv("BRAND_NAME", "Postmortem")),
		SMTPHost:      getenv("SMTP_HOST", "smtp.gmail.com"),
		SMTPPort:      getenv("SMTP_PORT", "587"),
		SMTPUsername:  getenv("SMTP_USERNAME", ""),
		SMTPPassword:  getenv("SMTP_PASSWORD", ""),
		SMTPFrom:      getenv("SMTP_FROM", getenv("EMAIL_FROM", "")),
		SMTPFromName:  getenv("SMTP_FROM_NAME", getenv("EMAIL_FROM_NAME", getenv("BRAND_NAME", "Postmortem"))),

		DemoEmail:                getenv("DEMO_EMAIL", "demo@postmortem.local"),
		FixturesDir:              getenv("FIXTURES_DIR", "testdata/fixtures"),
		TrustProxy:               getenvBool("TRUST_PROXY", false),
		RequireEmailVerification: getenvBool("REQUIRE_EMAIL_VERIFICATION", false),
		MetricsToken:             getenv("METRICS_TOKEN", ""),

		StockfishPath:     getenv("STOCKFISH_PATH", "stockfish"),
		StockfishPoolSize: getenvInt("STOCKFISH_POOL_SIZE", 2),
		StockfishDepth:    getenvInt("STOCKFISH_DEPTH", 18),
		AnalysisMaxPlies:  getenvInt("ANALYSIS_MAX_PLIES", 0),

		StockfishEvalDepth:    getenvInt("STOCKFISH_EVAL_DEPTH", 14),
		StockfishEvalPoolSize: getenvInt("STOCKFISH_EVAL_POOL_SIZE", 1),

		CriticalCPThreshold: getenvInt("CRITICAL_CP_THRESHOLD", 100),
		TimePressureSeconds: getenvInt("TIME_PRESSURE_SECONDS", 180),
		WeaknessWindowDays:  getenvInt("WEAKNESS_WINDOW_DAYS", 90),

		NarrativeMinInterval: time.Duration(getenvInt("NARRATIVE_MIN_INTERVAL_MS", 6000)) * time.Millisecond,

		AllowAllOrigins: getenvBool("ALLOW_ALL_ORIGINS", false),
	}
	if cfg.Env == "prod" {
		cfg.RequireEmailVerification = getenvBool("REQUIRE_EMAIL_VERIFICATION", true)
	} else {
		cfg.RequireEmailVerification = getenvBool("REQUIRE_EMAIL_VERIFICATION", false)
	}
	cfg.LLMProvider, cfg.LLMAPIKey, cfg.LLMModel, cfg.LLMBaseURL = resolveLLM()
	if cfg.Env == "prod" && cfg.JWTSecret == "dev-secret-change-me" {
		log.Println("FATAL: JWT_SECRET must be set in production")
		os.Exit(1)
	}
	if cfg.EmailProvider == "gmail" && (cfg.SMTPHost == "" || cfg.SMTPPort == "" || cfg.SMTPUsername == "" || cfg.SMTPPassword == "" || cfg.SMTPFrom == "") {
		log.Printf("WARN: EMAIL_PROVIDER=gmail without SMTP settings — falling back to log")
		cfg.EmailProvider = "log"
	} else if cfg.EmailProvider != "log" && cfg.EmailProvider != "gmail" && (cfg.EmailAPIKey == "" || cfg.EmailFrom == "") {
		log.Printf("WARN: EMAIL_PROVIDER=%s without EMAIL_API_KEY/EMAIL_FROM — falling back to log", cfg.EmailProvider)
		cfg.EmailProvider = "log"
	}
	return cfg
}

func getenvList(keys ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, key := range keys {
		for _, part := range strings.Split(os.Getenv(key), ",") {
			v := strings.ToLower(strings.TrimSpace(part))
			if v != "" && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	return out
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getenvBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}
