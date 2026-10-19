/**
 * TypeScript mirrors of the API contracts in spec.md §7.
 * These interfaces are the frontend's single source of truth for wire types.
 */

export interface User {
  id: string;
  email: string;
  lichess_username: string | null;
  chess_com_username: string | null;
  time_classes: string[];
  created_at?: string;
}

/** Time class filter values (settings checkboxes + import filters). */
export type TimeClass = "bullet" | "blitz" | "rapid" | "daily";

export type AnalysisStatus = "pending" | "running" | "done" | "failed" | "skipped";
export type GameResult = "win" | "loss" | "draw";
export type PlayerColor = "white" | "black";
export type Phase = "opening" | "middlegame" | "endgame";
export type MomentType = "tactical" | "strategic" | "opening" | "time_pressure";
export type GameSource = "lichess" | "chess_com" | "manual";

/** `GET /api/games` list item. `primary_tag` is an optional list-only convenience. */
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
  primary_tag: string | null;
  concept_tags: string[];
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
  primary_tag: string | null;
}

/** `GET /api/weaknesses` — the full weakness profile page. */
export interface WeaknessItem extends Weakness {
  example: MomentItem | null;
}

export interface WeaknessProfile {
  window_days: number;
  weaknesses: WeaknessItem[];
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
  games_delta: number;
  win_rate: number;
  win_rate_delta: number;
  avg_accuracy: number | null;
  accuracy_delta: number | null;
  /** null until the user has rated games in the window */
  elo_change: number | null;
}

/** `GET /api/dashboard` */
export interface Dashboard {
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
}
