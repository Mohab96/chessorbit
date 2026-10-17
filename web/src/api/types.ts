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
  cp_loss: number;
  phase: Phase;
  accuracy: number | null;
  clock_seconds?: number | null;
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
  tag: string;
  label: string;
  description: string;
  /** estimated ELO cost (approximation) */
  elo_cost: number;
  occurrences: number;
}

export interface Pattern {
  kind: string;
  headline: string;
  detail: string;
  cta_concept: string | null;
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
  pattern: Pattern | null;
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
}

export interface TrainQueue {
  concept: string;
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
