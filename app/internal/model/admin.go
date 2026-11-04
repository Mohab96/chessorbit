package model

import (
	"encoding/json"
	"time"
)

// AppSettings are the operator-tunable switches exposed in the admin panel.
// Values are stored as JSONB keyed by field name; missing keys fall back to
// DefaultSettings (or the caller's defaults, which may depend on the env).
type AppSettings struct {
	SignupEnabled            bool `json:"signup_enabled"`
	RequireEmailVerification bool `json:"require_email_verification"`
	DemoEnabled              bool `json:"demo_enabled"`
	AutoBanEnabled           bool `json:"auto_ban_enabled"`
	AutoBanSameIPAccounts    int  `json:"auto_ban_same_ip_accounts"`
	AutoBanWindowHours       int  `json:"auto_ban_window_hours"`
	ImportDailyLimit         int  `json:"import_daily_limit"`
	LLMEnabled               bool `json:"llm_enabled"`
	MaintenanceMode          bool `json:"maintenance_mode"`
}

// DefaultSettings is the safe baseline for a production deployment. Dev may
// relax verification via config.
func DefaultSettings() AppSettings {
	return AppSettings{
		SignupEnabled:            true,
		RequireEmailVerification: true,
		DemoEnabled:              true,
		AutoBanEnabled:           true,
		AutoBanSameIPAccounts:    5,
		AutoBanWindowHours:       24,
		ImportDailyLimit:         0,
		LLMEnabled:               true,
		MaintenanceMode:          false,
	}
}

type AbuseFlag struct {
	ID         string          `json:"id"`
	UserID     *string         `json:"user_id"`
	Email      *string         `json:"email,omitempty"`
	Kind       string          `json:"kind"`
	Severity   string          `json:"severity"`
	Details    json.RawMessage `json:"details"`
	Status     string          `json:"status"`
	CreatedAt  time.Time       `json:"created_at"`
	ResolvedAt *time.Time      `json:"resolved_at,omitempty"`
}

type AdminAlert struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`
	Severity   string          `json:"severity"`
	Message    string          `json:"message"`
	Details    json.RawMessage `json:"details"`
	NotifiedAt *time.Time      `json:"notified_at,omitempty"`
	ReadAt     *time.Time      `json:"read_at,omitempty"`
	IsRead     bool            `json:"is_read"`
	ResolvedAt *time.Time      `json:"resolved_at,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

type AdminJob struct {
	ID          int64           `json:"id"`
	Type        string          `json:"type"`
	Payload     json.RawMessage `json:"payload"`
	Status      string          `json:"status"`
	Attempts    int             `json:"attempts"`
	MaxAttempts int             `json:"max_attempts"`
	Error       *string         `json:"error,omitempty"`
	RunAfter    time.Time       `json:"run_after"`
	CreatedAt   time.Time       `json:"created_at"`
	StartedAt   *time.Time      `json:"started_at,omitempty"`
	Stalled     bool            `json:"stalled"`
}

type AdminJobEvent struct {
	ID        int64     `json:"id"`
	JobID     int64     `json:"job_id"`
	JobType   string    `json:"job_type"`
	Event     string    `json:"event"`
	Message   string    `json:"message"`
	Attempts  int       `json:"attempts"`
	CreatedAt time.Time `json:"created_at"`
}

type GameExpansionRequest struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Email     string    `json:"email"`
	Source    string    `json:"source"`
	GameLimit int       `json:"game_limit"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type AdminAuditEntry struct {
	ID           int64           `json:"id"`
	AdminID      *string         `json:"admin_id"`
	AdminEmail   *string         `json:"admin_email,omitempty"`
	Action       string          `json:"action"`
	TargetUserID *string         `json:"target_user_id"`
	TargetEmail  *string         `json:"target_email,omitempty"`
	Metadata     json.RawMessage `json:"metadata"`
	CreatedAt    time.Time       `json:"created_at"`
}

type MetricSample struct {
	SampledAt            time.Time `json:"sampled_at"`
	ActiveUsers24h       int       `json:"active_users_24h"`
	Signups24h           int       `json:"signups_24h"`
	Games24h             int       `json:"games_24h"`
	AnalysesDone24h      int       `json:"analyses_done_24h"`
	TrainAttempts24h     int       `json:"train_attempts_24h"`
	DocViews24h          int       `json:"doc_views_24h"`
	QueuePending         int       `json:"queue_pending"`
	QueueRunning         int       `json:"queue_running"`
	QueueFailed          int       `json:"queue_failed"`
	OldestPendingSeconds int       `json:"oldest_pending_seconds"`
	UsersTotal           int       `json:"users_total"`
	GamesTotal           int       `json:"games_total"`
	PuzzlesTotal         int       `json:"puzzles_total"`
	DBBytes              int64     `json:"db_bytes"`
	HeapBytes            int64     `json:"heap_bytes"`
	DiskFreeBytes        int64     `json:"disk_free_bytes"`
	Goroutines           int       `json:"goroutines"`
	HTTPRequests         int64     `json:"http_requests"`
	HTTP5xx              int64     `json:"http_5xx"`
	HTTPAvgMS            int       `json:"http_avg_ms"`
	LLMTokens24h         int64     `json:"llm_tokens_24h"`
}

type HTTPMetricSample struct {
	Bucket       time.Time
	Route        string
	Method       string
	StatusClass  string
	Count        int
	SumLatencyMS int64
	MaxLatencyMS int
}

type WorkerHeartbeat struct {
	Worker     string    `json:"worker"`
	LastSeenAt time.Time `json:"last_seen_at"`
	JobsDone   int64     `json:"jobs_done"`
	JobsFailed int64     `json:"jobs_failed"`
}

type AnalyticsPoint struct {
	Date        string `json:"date"`
	Signups     int    `json:"signups"`
	ActiveUsers int    `json:"active_users"`
	Games       int    `json:"games"`
	Analyses    int    `json:"analyses"`
	Train       int    `json:"train_attempts"`
	DocViews    int    `json:"doc_views"`
	PageViews   int    `json:"page_views"`
}

type Feedback struct {
	ID        string          `json:"id"`
	UserID    *string         `json:"user_id"`
	Email     *string         `json:"email"`
	Kind      string          `json:"kind"`
	Context   json.RawMessage `json:"context"`
	Message   string          `json:"message"`
	Page      *string         `json:"page"`
	Status    string          `json:"status"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type EmailLogEntry struct {
	ID         string    `json:"id"`
	UserID     *string   `json:"user_id"`
	ToEmail    string    `json:"to_email"`
	Kind       string    `json:"kind"`
	Provider   string    `json:"provider"`
	ProviderID *string   `json:"provider_id,omitempty"`
	Status     string    `json:"status"`
	Error      *string   `json:"error,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type LoadTest struct {
	ID             string          `json:"id"`
	CreatedBy      *string         `json:"created_by"`
	Status         string          `json:"status"`
	RequestedGames int             `json:"requested_games"`
	FixtureCount   int             `json:"fixture_count"`
	StartedAt      time.Time       `json:"started_at"`
	FinishedAt     *time.Time      `json:"finished_at,omitempty"`
	Summary        json.RawMessage `json:"summary,omitempty"`
}

type LoadTestGame struct {
	GameID      string     `json:"game_id"`
	JobID       *int64     `json:"job_id"`
	JobStatus   string     `json:"job_status"`
	QueuedAt    time.Time  `json:"queued_at"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	QueueMS     *int64     `json:"queue_ms,omitempty"`
	RunMS       *int64     `json:"run_ms,omitempty"`
	Error       *string    `json:"error,omitempty"`
	OpeningName *string    `json:"opening_name,omitempty"`
}

type LoadTestDetail struct {
	LoadTest
	Games []LoadTestGame `json:"games"`
}
