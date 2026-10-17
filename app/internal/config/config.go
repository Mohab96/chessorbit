package config

import (
	"log"
	"os"
	"strconv"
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
	BaseURL      string // frontend origin, used in emails later and CORS in dev

	AnthropicAPIKey string
	AnthropicModel  string

	StockfishPath     string
	StockfishPoolSize int
	StockfishDepth    int
	AnalysisMaxPlies  int // 0 = analyze entire game (prod). Dev can shorten.

	CriticalCPThreshold int
	TimePressureSeconds int
	WeaknessWindowDays  int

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
		BaseURL:      getenv("BASE_URL", "http://localhost:5173"),

		AnthropicAPIKey: getenv("ANTHROPIC_API_KEY", ""),
		AnthropicModel:  getenv("ANTHROPIC_MODEL", "claude-sonnet-latest"),

		StockfishPath:     getenv("STOCKFISH_PATH", "stockfish"),
		StockfishPoolSize: getenvInt("STOCKFISH_POOL_SIZE", 2),
		StockfishDepth:    getenvInt("STOCKFISH_DEPTH", 18),
		AnalysisMaxPlies:  getenvInt("ANALYSIS_MAX_PLIES", 0),

		CriticalCPThreshold: getenvInt("CRITICAL_CP_THRESHOLD", 100),
		TimePressureSeconds: getenvInt("TIME_PRESSURE_SECONDS", 180),
		WeaknessWindowDays:  getenvInt("WEAKNESS_WINDOW_DAYS", 90),

		AllowAllOrigins: getenvBool("ALLOW_ALL_ORIGINS", false),
	}
	if cfg.Env == "prod" && cfg.JWTSecret == "dev-secret-change-me" {
		log.Println("FATAL: JWT_SECRET must be set in production")
		os.Exit(1)
	}
	return cfg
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
