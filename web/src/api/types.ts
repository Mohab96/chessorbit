/**
 * TypeScript mirrors of the API contracts in spec.md §7.
 * These interfaces are the frontend's single source of truth for wire types.
 */

export interface User {
  id: string;
  email: string;
  lichess_username: string | null;
  chess_com_username: string | null;
  profile_image_url?: string | null;
  profile_image_source?: string | null;
  has_custom_profile_image?: boolean;
  time_classes: string[];
  created_at?: string;
  email_verified?: boolean;
  is_admin?: boolean;
  is_demo?: boolean;
}

export interface AuthConfig {
  signup_enabled: boolean;
  require_email_verification: boolean;
  demo_enabled: boolean;
  maintenance_mode: boolean;
  email_provider: string;
}

export interface AdminUser {
  id: string;
  email: string;
  created_at: string;
  email_verified: boolean;
  banned: boolean;
  ban_reason?: string | null;
  is_admin: boolean;
  is_demo: boolean;
  signup_ip?: string | null;
  last_login_ip?: string | null;
  last_seen_at?: string | null;
  games: number;
  last_game_at?: string | null;
  lichess_username?: string | null;
  chess_com_username?: string | null;
}

export interface AdminSettings {
  signup_enabled: boolean;
  require_email_verification: boolean;
  demo_enabled: boolean;
  auto_ban_enabled: boolean;
  auto_ban_same_ip_accounts: number;
  auto_ban_window_hours: number;
  import_daily_limit: number;
  llm_enabled: boolean;
  maintenance_mode: boolean;
}

export interface AdminOverview {
  counts: Record<string, number>;
  open: { abuse_flags: number; alerts: number; feedback: number };
  health: Record<string, unknown>;
  recent_users: AdminUser[];
  alerts: AdminAlert[];
  failed_jobs_1h: number;
  settings: AdminSettings;
}

export interface AdminAlert {
  id: string;
  kind: string;
  severity: string;
  message: string;
  details: unknown;
  is_read: boolean;
  created_at: string;
  resolved_at?: string | null;
}

export interface AdminJob {
  id: number;
  type: string;
  payload: Record<string, unknown>;
  status: "pending" | "running" | "failed";
  attempts: number;
  max_attempts: number;
  error?: string | null;
  run_after: string;
  created_at: string;
  started_at?: string | null;
  stalled: boolean;
}

export interface AdminJobEvent {
  id: number;
  job_id: number;
  job_type: string;
  event: "started" | "failed" | "completed";
  message: string;
  attempts: number;
  created_at: string;
}

export interface GameExpansionRequest {
  id: string;
  user_id: string;
  email?: string;
  source: Exclude<GameSource, "manual">;
  game_limit: number;
  status: "pending" | "approved" | "rejected";
  created_at: string;
}

export interface AdminLLMCheck {
  configured: boolean;
  working: boolean;
  working_provider: string;
  active_provider: string;
  providers: Array<{
    provider: string;
    model: string;
    status: "working" | "billing_required" | "quota_exhausted" | "invalid_key" | "unavailable";
    message?: string;
  }>;
}

export interface AdminSeriesPoint {
  date: string;
  signups: number;
  active_users: number;
  games: number;
  analyses: number;
  train_attempts: number;
  doc_views: number;
  page_views: number;
}

export interface AdminFeedback {
  id: string;
  user_id?: string | null;
  email?: string | null;
  kind: "feedback" | "analysis_report";
  context?: Record<string, unknown>;
  message: string;
  page?: string | null;
  status: string;
  created_at: string;
  updated_at: string;
}

export interface AdminAbuseFlag {
  id: string;
  user_id?: string | null;
  email?: string | null;
  kind: string;
  severity: string;
  details: unknown;
  status: string;
  created_at: string;
  resolved_at?: string | null;
}

export interface AdminEmail {
  id: string;
  to_email: string;
  kind: string;
  provider: string;
  status: string;
  error?: string | null;
  created_at: string;
}

export interface AdminAuditEntry {
  id: number;
  admin_email?: string | null;
  action: string;
  target_email?: string | null;
  metadata: unknown;
  created_at: string;
}

export interface MetricSample {
  sampled_at: string;
  active_users_24h: number;
  queue_pending: number;
  queue_running: number;
  queue_failed: number;
  oldest_pending_seconds: number;
  users_total: number;
  games_total: number;
  db_bytes: number;
  heap_bytes: number;
  disk_free_bytes: number;
  goroutines: number;
  http_requests: number;
  http_5xx: number;
  http_avg_ms: number;
  llm_tokens_24h: number;
}

export interface AdminLoadTest {
  id: string;
  status: string;
  requested_games: number;
  fixture_count: number;
  started_at: string;
  finished_at?: string | null;
  summary?: Record<string, number> | null;
  games?: Array<{ game_id: string; job_status: string; run_ms?: number; queue_ms?: number; error?: string }>;
}

/** Time class filter values (settings checkboxes + import filters). */
export type TimeClass = "bullet" | "blitz" | "rapid";

export type AnalysisStatus = "pending" | "running" | "done" | "failed" | "skipped";
export type GameResult = "win" | "loss" | "draw";
export type PlayerColor = "white" | "black";
export type Phase = "opening" | "middlegame" | "endgame";
export type MomentType = "tactical" | "strategic" | "opening" | "time_pressure";
export type MomentEventType = "success" | "mistake" | "missed_opportunity";
export type MomentSeverity = "success" | "inaccuracy" | "mistake" | "blunder";
export type GameSource = "lichess" | "chess_com" | "manual";

/** `GET /api/games` list item, including its most informative event. */
export interface Game {
  id: string;
  source: GameSource;
  result: GameResult | null;
  player_color: PlayerColor | null;
  opponent_username: string | null;
  user_rating: number | null;
  opponent_rating: number | null;
  opening_name: string | null;
  eco_code: string | null;
  time_class: string | null;
  time_control: string | null;
  played_at: string;
  num_moves: number | null;
  analysis_status: AnalysisStatus;
  analysis_error?: string | null;
  user_accuracy: number | null;
  acc_opening: number | null;
  acc_middlegame: number | null;
  acc_endgame: number | null;
  /** list endpoint convenience field (nullable) */
  primary_tag?: string | null;
  primary_event_type?: MomentEventType | null;
  primary_insight?: string | null;
}

/** One row of `move_evals` as returned by `GET /api/games/:id`. */
export interface MoveEval {
  ply: number;
  move_san: string;
  side: PlayerColor;
  /** centipawns, White POV (mate encoded as ±(10000 - 10N)) */
  eval_white: number;
  /** White-POV eval of the position AFTER this move (same encoding) */
  eval_white_after?: number;
  cp_loss: number;
  phase: Phase;
  accuracy: number | null;
  clock_seconds?: number | null;
}

/** `GET /api/engine/eval?fen=…` — one live Stockfish verdict for the board
 *  explorer (same encoding as move evals). */
export interface EngineEval {
  fen: string;
  eval_white: number;
  best_uci: string | null;
}

export interface Moment {
  ply: number;
  move_number: number;
  side: PlayerColor;
  played_move_san: string | null;
  best_move_san: string | null;
  best_move_uci: string | null;
  cp_loss: number;
  moment_type: MomentType;
  tag: string;
  event_type: MomentEventType;
  responsible_player: "user" | "opponent";
  eval_impact: number;
  severity: MomentSeverity;
  under_time_pressure: boolean;
  clock_seconds?: number | null;
  title: string;
  explanation: string;
  /** the documentary story of the moment: a fact-checked LLM rendition when
   *  one exists, otherwise the deterministic builder's text. Rendered only in
   *  documentary mode — the review stays a summary. */
  commentary?: string;
}

export interface Narrative {
  text: string;
  generated_at: string;
}

/** `GET /api/games/:id` */
export interface GameDetail {
  game: Game;
  narrative: Narrative | null;
  evals: MoveEval[];
  moments: Moment[];
}

export interface Weakness {
  rank?: number;
  tag: string;
  label: string;
  description: string;
  /** estimated ELO cost (approximation) */
  elo_cost: number;
  occurrences: number;
  train_theme?: string;
}

export interface PatternEvidence {
  label: string;
  value: string;
}

/** One card in the pattern deck: a complex, game-derived insight. Evidence
 *  and the "how to work on it" line are optional — the subtlest patterns have
 *  neither. */
export interface Pattern {
  kind: string;
  headline: string;
  /** the observation, with numbers from the user's own games when honest */
  finding: string;
  /** stat chips behind the finding; absent for patterns too subtle to count */
  evidence?: PatternEvidence[];
  /** the concrete way to work on it; not every pattern has one */
  action?: string;
  /** training concept for the CTA (absent when there is no button) */
  cta_concept?: string;
}

/** One moment plus its game context (weakness drill-down lists). */
export interface MomentItem {
  game_id: string;
  opponent: string | null;
  result: GameResult | null;
  player_color: PlayerColor | null;
  played_at: string | null;
  ply: number;
  move_number: number;
  side: PlayerColor;
  played_move_san: string;
  best_move_san: string | null;
  cp_loss: number;
  phase: Phase;
  title: string;
  explanation: string;
  tag: string;
  event_type: MomentEventType;
  responsible_player: "user" | "opponent";
  severity: MomentSeverity;
  eval_impact: number;
}

/** `GET /api/weaknesses` — the full weakness profile page. */
export interface WeaknessItem extends Weakness {
  example: MomentItem | null;
}

export type WeaknessWindowKey = "30d" | "90d" | "all";
export type WeaknessCategory = "all" | "tactical" | "positional" | "opening";

export interface WeaknessProfileMoment {
  id: string;
  headline: string;
  gameId: string;
  ply: number;
  moveNumber: number;
  userColor: PlayerColor;
  opponent: { name: string | null; rating: number | null };
  result: GameResult;
  playedAt: string;
  phase: Phase;
  fenBefore: string;
  playedSan: string;
  playedUci: string;
  bestSan: string;
  bestUci: string;
  explanation: string;
  swing: { kind: "cp"; pawns: number } | { kind: "mate"; movesToMate: number };
  tag: string;
  eventType: MomentEventType;
  responsiblePlayer: "user" | "opponent";
  severity: MomentSeverity;
  evalImpact: number;
}

export interface WeaknessProfileEntry {
  concept: string;
  label: string;
  category: Exclude<WeaknessCategory, "all">;
  description: string;
  rank: number;
  estEloCost: number;
  impactRelative: number;
  momentCount: number;
  mistakeCount: number;
  missedCount: number;
  gamesAffected: number;
  trend: null | { direction: "worse" | "better" | "flat"; deltaPct: number };
  solve: null | { rate: number; attempts: number };
  worstMoment: WeaknessProfileMoment | null;
}

export interface WeaknessProfile {
  window: { key: WeaknessWindowKey; from: string | null; to: string; gamesAnalyzed: number };
  weaknesses: WeaknessProfileEntry[];
  strengths: StrengthProfileEntry[];
}

export interface StrengthProfileEntry {
  tag: string;
  label: string;
  description: string;
  count: number;
  gamesAffected: number;
  trend: null | { direction: "worse" | "better" | "flat"; deltaPct: number };
}

export type MomentResultFilter = "all" | GameResult;
export type MomentPhaseFilter = "all" | Phase;

export interface ConceptDetailResponse {
  concept: {
    slug: string;
    label: string;
    category: Exclude<WeaknessCategory, "all">;
    description: string;
  };
  window: { key: WeaknessWindowKey; from: string | null; to: string };
  summary: {
    momentCount: number;
    gamesAffected: number;
    estEloCost: number;
    mistakeCount: number;
    missedCount: number;
    solve: null | { rate: number; attempts: number };
    byPhase: { opening: number; middlegame: number; endgame: number };
    byColor: { white: number; black: number };
  };
  moments: WeaknessProfileMoment[];
  pageInfo: { offset: number; limit: number; totalMatching: number; hasMore: boolean };
}

/** `GET /api/weaknesses/:tag/moments` */
export interface WeaknessMoments {
  tag: string;
  label: string;
  description: string;
  total: number;
  items: MomentItem[];
}

export interface DashboardStats {
  games_analyzed: number;
  games_delta: number | null;
  games_previous?: number | null;
  win_rate: number;
  win_rate_delta: number | null;
  avg_accuracy: number | null;
  accuracy_delta: number | null;
  /** null until the user has rated games in the window */
  elo_change: number | null;
}

export type DashboardWindow = "30d" | "90d" | "all";

/** `GET /api/dashboard` */
export interface Dashboard {
  window?: { key: DashboardWindow; days: number };
  window_days: number;
  stats: DashboardStats;
  weaknesses: Weakness[];
  phase_accuracy: {
    opening: number | null;
    middlegame: number | null;
    endgame: number | null;
  };
  /** the pattern deck: strongest insight first, one card shown at a time */
  patterns: Pattern[];
  pattern_status?: "available" | "no_signal" | "unavailable";
  trend?: Array<{ date: string; accuracy: number }>;
}

/** Where a training puzzle came from: the Lichess database or a real moment
 *  from one of the user's own games. */
export interface MomentAppearance {
  game_id: string;
  opponent: string | null;
  result: GameResult | null;
  move_number: number;
  ply: number;
  played_move_san: string;
  best_move_san: string | null;
  cp_loss: number;
  title: string;
}

/** `GET /api/train/queue` */
export interface Puzzle {
  id: string;
  /** position AFTER the opponent's setup move — user to move */
  fen: string;
  solution_uci: string[];
  rating: number;
  themes: string[];
  /** indexes into solution_uci that the user must play */
  user_moves: number[];
  commentary?: string;
  /** present when the puzzle was built from one of the user's moments */
  appeared_in?: MomentAppearance | null;
}

export type TrainSource = "db" | "moments";

export interface TrainQueue {
  concept: string;
  source: TrainSource;
  /** how many of the user's own moments this concept has (0 hides the toggle) */
  moments_available: number;
  puzzles: Puzzle[];
}

/** `GET /api/train/progress` — solve rate per concept + trend. */
export interface ProgressRow {
  concept: string;
  label: string;
  attempts: number;
  solved: number;
  /** 0–100 */
  solve_rate: number;
  /** percentage-point change vs. the previous period */
  trend: number;
  /** optional solve rate of the previous period, for "60% → 70%" copy */
  previous_rate?: number | null;
}

export interface Paginated<T> {
  items: T[];
  total: number;
  page: number;
  per_page: number;
  openings?: string[];
}
