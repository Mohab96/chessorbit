/** Formatting helpers shared across pages. */
import type { GameResult, Phase, PlayerColor } from "../api/types";

const exposedFen = /(?:[rnbqkp1-8]+\/){7}[rnbqkp1-8]+\s+[wb]\s+(?:-|K?Q?k?q?)\s+(?:-|[a-h][1-8])\s+\d+\s+\d+/gi;
const technicalAiSentence = /(?:^|[.!?]\s*)[^.!?]*(?:\bfen\b|\buci\b|\bcentipawns?\b|\bengine scores?\b)[^.!?]*[.!?]?/gi;

/** Render generated prose as unformatted text and hide any leaked engine notation. */
export function plainAIText(value: string): string {
  return value
    .replace(exposedFen, "")
    .replace(technicalAiSentence, " ")
    .replace(/[*`_]/g, "")
    .replace(/\s+/g, " ")
    .trim();
}

export function formatDate(iso: string | null | undefined): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "—";
  return d.toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" });
}

export function formatDateTime(iso: string | null | undefined): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "—";
  return d.toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

/** Opening names stay readable without their database ECO annotation. */
export function formatOpeningName(value: string | null | undefined): string {
  return value?.replace(/\s*\[[A-E]\d{2}\]\s*$/i, "").trim() || "Unknown opening";
}

export function formatAccuracy(v: number | null | undefined): string {
  if (v === null || v === undefined) return "—";
  return `${v.toFixed(1)}%`;
}

export function formatDelta(v: number, suffix = ""): string {
  const sign = v > 0 ? "+" : "";
  return `${sign}${v.toFixed(v % 1 === 0 ? 0 : 1)}${suffix}`;
}

export function moveNumberForPly(ply: number): number {
  return Math.floor(ply / 2) + 1;
}

/** Completed full moves at a replay cursor (one full move = White + Black). */
export function completedMovesForPly(ply: number): number {
  return Math.floor(Math.max(0, ply) / 2);
}

/** Full-move count represented by a replay containing `plyCount` plies. */
export function totalMovesForPlyCount(plyCount: number): number {
  return Math.ceil(Math.max(0, plyCount) / 2);
}

export function resultLabel(result: GameResult | null): string {
  switch (result) {
    case "win":
      return "Won";
    case "loss":
      return "Lost";
    case "draw":
      return "Draw";
    default:
      return "—";
  }
}

const RESULT_BADGE: Record<GameResult, string> = {
  win: "border-emerald-500/30 bg-emerald-500/15 text-emerald-300",
  loss: "border-red-500/30 bg-red-500/15 text-red-300",
  draw: "border-slate-500/40 bg-slate-500/15 text-slate-300",
};

export function resultBadgeClass(result: GameResult | null): string {
  if (!result) return "border-slate-600/40 bg-slate-600/10 text-slate-400";
  return RESULT_BADGE[result];
}

export function colorLabel(color: PlayerColor | null): string {
  if (!color) return "—";
  return color === "white" ? "White" : "Black";
}

export function phaseLabel(phase: Phase): string {
  switch (phase) {
    case "opening":
      return "Opening";
    case "middlegame":
      return "Middlegame";
    case "endgame":
      return "Endgame";
  }
}

export function phaseRange(evals: { ply: number; phase: Phase }[]): {
  openingEnd: number;
  endgameStart: number;
  lastPly: number;
} {
  const lastPly = evals.length > 0 ? evals[evals.length - 1].ply + 1 : 1;
  const mg = evals.find((e) => e.phase === "middlegame");
  const eg = evals.find((e) => e.phase === "endgame");
  return {
    openingEnd: mg ? mg.ply : lastPly,
    endgameStart: eg ? eg.ply : lastPly,
    lastPly,
  };
}

export function formatClock(seconds: number | null | undefined): string {
  if (seconds === null || seconds === undefined) return "—";
  const m = Math.floor(seconds / 60);
  const s = Math.floor(seconds % 60);
  return `${m}:${String(s).padStart(2, "0")}`;
}

export function timeClassLabel(t: string | null | undefined): string {
  if (!t) return "—";
  return t[0].toUpperCase() + t.slice(1);
}

export function pluralize(n: number, singular: string, plural?: string): string {
  return n === 1 ? singular : (plural ?? `${singular}s`);
}

export function clamp(v: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, v));
}
