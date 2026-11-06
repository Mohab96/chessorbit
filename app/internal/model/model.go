// Package model holds the core domain types shared by the store, analysis,
// jobs and api packages.
package model

import "time"

type User struct {
	ID                    string     `json:"id"`
	Email                 string     `json:"email"`
	PasswordHash          string     `json:"-"`
	LichessUsername       *string    `json:"lichess_username"`
	ChessComUsername      *string    `json:"chess_com_username"`
	ProfileImageURL       *string    `json:"profile_image_url"`
	ProfileImageSource    *string    `json:"profile_image_source"`
	HasCustomProfileImage bool       `json:"has_custom_profile_image"`
	TimeClasses           []string   `json:"time_classes"`
	LastLichessSync       *time.Time `json:"last_lichess_sync"`
	LastChessComSync      *time.Time `json:"last_chesscom_sync"`
	CreatedAt             time.Time  `json:"created_at"`

	// Account lifecycle. The booleans are derived for the web API; the
	// timestamps stay server-side except in admin responses.
	EmailVerifiedAt *time.Time `json:"-"`
	EmailVerified   bool       `json:"email_verified"`
	BannedAt        *time.Time `json:"-"`
	Banned          bool       `json:"banned"`
	BanReason       *string    `json:"-"`
	IsAdmin         bool       `json:"is_admin"`
	IsDemo          bool       `json:"is_demo"`
	IsSystem        bool       `json:"-"`
	SessionVersion  int        `json:"-"`
	SignupIP        *string    `json:"-"`
	SignupUserAgent *string    `json:"-"`
	LastLoginIP     *string    `json:"-"`
	LastSeenAt      *time.Time `json:"-"`
}

// EmailToken is an opaque, single-use verification or password-reset token.
// Only the SHA-256 hash is stored in the database.
type EmailToken struct {
	ID        string
	UserID    string
	Kind      string
	TokenHash string
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

type Game struct {
	ID               string     `json:"id"`
	UserID           string     `json:"user_id"`
	Source           string     `json:"source"` // lichess | chess_com | manual
	ExternalID       *string    `json:"external_id"`
	PGN              string     `json:"-"`
	Result           *string    `json:"result"`       // win | loss | draw
	PlayerColor      *string    `json:"player_color"` // white | black
	OpponentUsername *string    `json:"opponent_username"`
	UserRating       *int       `json:"user_rating"`
	OpponentRating   *int       `json:"opponent_rating"`
	TimeClass        *string    `json:"time_class"`
	TimeControl      *string    `json:"time_control"`
	OpeningName      *string    `json:"opening_name"`
	ECOCode          *string    `json:"eco_code"`
	NumMoves         *int       `json:"num_moves"`
	PlayedAt         *time.Time `json:"played_at"`
	AnalysisStatus   string     `json:"analysis_status"` // pending|running|done|failed|skipped
	AnalysisError    *string    `json:"analysis_error"`
	UserAccuracy     *float64   `json:"user_accuracy"`
	AccOpening       *float64   `json:"acc_opening"`
	AccMiddlegame    *float64   `json:"acc_middlegame"`
	AccEndgame       *float64   `json:"acc_endgame"`
	BishopPairUser   *bool      `json:"bishop_pair_user"`
	OCB              *bool      `json:"ocb"`
	CreatedAt        time.Time  `json:"created_at"`
	// PrimaryTag and PrimaryEventType are list-only conveniences describing
	// the game's most significant event. They are never scanned from the games
	// table itself.
	PrimaryTag       *string `json:"primary_tag,omitempty"`
	PrimaryEventType *string `json:"primary_event_type,omitempty"`
	PrimaryInsight   *string `json:"primary_insight,omitempty"`
}

type MoveEval struct {
	Ply              int     `json:"ply"`
	MoveNumber       int     `json:"move_number"`
	Side             string  `json:"side"`
	FenBefore        string  `json:"-"`
	MoveUCI          string  `json:"-"`
	MoveSAN          string  `json:"move_san"`
	BestMoveUCI      *string `json:"-"`
	BestMoveSAN      *string `json:"best_move_san,omitempty"`
	EvalWhiteBefore  int     `json:"eval_white"`
	EvalWhiteAfter   int     `json:"eval_white_after"`
	CpLoss           int     `json:"cp_loss"`
	Phase            string  `json:"phase"`
	ClockSeconds     *int    `json:"clock_seconds,omitempty"`
	Accuracy         float64 `json:"accuracy"`
	CoachExplanation *string `json:"-"`
	IsCritical       bool    `json:"-"`
	MomentType       string  `json:"-"`
	MomentEventType  string  `json:"-"`
}

type Moment struct {
	Ply               int     `json:"ply"`
	MoveNumber        int     `json:"move_number"`
	Side              string  `json:"side"`
	PlayedMoveUCI     string  `json:"-"`
	PlayedMoveSAN     string  `json:"played_move_san"`
	BestMoveUCI       *string `json:"best_move_uci,omitempty"`
	BestMoveSAN       *string `json:"best_move_san,omitempty"`
	CpLoss            int     `json:"cp_loss"`
	MomentType        string  `json:"moment_type"` // tactical|strategic|opening|time_pressure
	Tag               string  `json:"tag"`
	EventType         string  `json:"event_type"`         // success|mistake|missed_opportunity
	ResponsiblePlayer string  `json:"responsible_player"` // user|opponent
	EvalImpact        int     `json:"eval_impact"`        // centipawn impact, always positive
	Severity          string  `json:"severity"`           // success|inaccuracy|mistake|blunder
	UnderTimePressure bool    `json:"under_time_pressure"`
	ClockSeconds      *int    `json:"clock_seconds,omitempty"`
	Phase             string  `json:"phase"`
	Title             string  `json:"title"`
	Explanation       string  `json:"explanation"`
	Commentary        string  `json:"commentary,omitempty"`
}

type Narrative struct {
	GameID        string    `json:"-"`
	Narrative     string    `json:"text"`
	Model         *string   `json:"model,omitempty"`
	PromptVersion int       `json:"prompt_version"`
	InputTokens   *int      `json:"-"`
	OutputTokens  *int      `json:"-"`
	GeneratedAt   time.Time `json:"generated_at"`
}

type Job struct {
	ID          int64
	Type        string // ingest_lichess|ingest_chesscom|analyze_game|narrative_game
	Payload     []byte
	Status      string // pending|running|done|failed
	Attempts    int
	MaxAttempts int
	Error       *string
	RunAfter    time.Time
	CreatedAt   time.Time
	StartedAt   *time.Time
	FinishedAt  *time.Time
}

type Puzzle struct {
	ID              string   `json:"id"`
	FEN             string   `json:"-"`
	Moves           string   `json:"-"`
	Rating          int      `json:"rating"`
	RatingDeviation *int     `json:"-"`
	Popularity      *int     `json:"-"`
	NbPlays         *int     `json:"-"`
	Themes          []string `json:"themes"`
}

// WeaknessRow is one aggregated concept weakness over a time window.
type WeaknessRow struct {
	Tag          string `json:"tag"`
	Occurrences  int    `json:"occurrences"`
	WeightedLoss int    `json:"weighted_loss"`
}

type ProgressRow struct {
	Concept      string `json:"concept"`
	Label        string `json:"label"`
	Attempts     int    `json:"attempts"`
	Solved       int    `json:"solved"`
	SolveRate    int    `json:"solve_rate"` // percent, last 7 days when available
	Trend        int    `json:"trend"`      // percentage points vs. the older period
	PreviousRate *int   `json:"previous_rate,omitempty"`
	// recent_* power the trend math; kept for debugging clients.
	RecentAttempts int `json:"recent_attempts,omitempty"`
	RecentSolved   int `json:"recent_solved,omitempty"`
}
