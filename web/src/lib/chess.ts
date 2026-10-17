/** chess.js helpers: SAN replay -> FEN array, UCI parsing, eval conversion. */
import { Chess } from "chess.js";
import type { MoveEval, PlayerColor } from "../api/types";

export interface PlyMove {
  ply: number;
  san: string;
  from: string;
  to: string;
}

export interface GameReplay {
  /** fens[0] = start position, fens[i] = position before ply i, fens[N] = final */
  fens: string[];
  /** one entry per successfully replayed ply */
  moves: PlyMove[];
  /** true when every move in `evals` replayed legally */
  complete: boolean;
}

/** Replays the eval SAN list once; the whole board UI is driven from this. */
export function replayGame(evals: MoveEval[]): GameReplay {
  const chess = new Chess();
  const fens: string[] = [chess.fen()];
  const moves: PlyMove[] = [];
  let complete = true;
  for (const ev of evals) {
    try {
      const mv = chess.move(ev.move_san);
      if (!mv) throw new Error("null move");
      fens.push(chess.fen());
      moves.push({ ply: ev.ply, san: mv.san, from: mv.from, to: mv.to });
    } catch {
      complete = false;
      break;
    }
  }
  return { fens, moves, complete };
}

export interface Squares {
  from: string;
  to: string;
  promotion?: string;
}

/** Parses a UCI string ("e2e4", "a7a8q", tolerates a trailing "+"). */
export function parseUci(uci: string | null | undefined): Squares | null {
  if (!uci) return null;
  const clean = uci.replace(/[^a-z0-9]/gi, "");
  if (clean.length < 4) return null;
  return {
    from: clean.slice(0, 2),
    to: clean.slice(2, 4),
    promotion: clean.length > 4 ? clean.slice(4, 5) : undefined,
  };
}

/** Converts a centipawn eval (White POV) to pawns from the user's perspective. */
export function evalToUserPawns(evalWhite: number, userColor: PlayerColor | null): number {
  const sign = userColor === "black" ? -1 : 1;
  return (evalWhite * sign) / 100;
}

export const EVAL_CLAMP = 10;

export function clampPawns(pawns: number): number {
  return Math.max(-EVAL_CLAMP, Math.min(EVAL_CLAMP, pawns));
}

/** Human score label ("+1.4", "-0.3", "M3"). */
export function scoreLabel(evalWhite: number, userColor: PlayerColor | null): string {
  const mate = mateDistance(evalWhite, userColor);
  if (mate !== null) {
    return mate === 0 ? "M" : `M${Math.abs(mate)}`;
  }
  const pawns = evalToUserPawns(evalWhite, userColor);
  const sign = pawns > 0 ? "+" : "";
  return `${sign}${pawns.toFixed(1)}`;
}

/** Mate distance from White's encoded score; positive = White mates. */
export function mateDistance(evalWhite: number, userColor: PlayerColor | null): number | null {
  const abs = Math.abs(evalWhite);
  if (abs < 9900) return null;
  const n = Math.round((10000 - abs) / 10);
  const sign = evalWhite > 0 ? 1 : -1;
  const userSign = userColor === "black" ? -1 : 1;
  return n * sign * userSign;
}

/** Applies a UCI move to a chess.js instance; returns squares or null. */
export function applyUci(chess: Chess, uci: string): PlyMove | null {
  const sq = parseUci(uci);
  if (!sq) return null;
  try {
    const mv = chess.move({ from: sq.from, to: sq.to, promotion: sq.promotion ?? "q" });
    if (!mv) return null;
    return { ply: 0, san: mv.san, from: mv.from, to: mv.to };
  } catch {
    return null;
  }
}

/** Position key for the board component. */
export function positionForCursor(fens: string[], cursor: number): string {
  if (fens.length === 0) return new Chess().fen();
  const idx = Math.max(0, Math.min(cursor, fens.length - 1));
  return fens[idx];
}

/** 1.2s per move documentary estimate, in minutes (for the preview button). */
export function documentaryMinutes(evals: MoveEval[], moments: number): number {
  const seconds = evals.length * 1.2 + moments * 12;
  return Math.max(1, Math.round(seconds / 60));
}
