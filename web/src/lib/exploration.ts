/**
 * Interactive line explorer (Game Review / Documentary).
 *
 * The reader can play any legal move on the board to branch off the game.
 * Each explored position is evaluated live by the shallow engine pool
 * (`GET /api/engine/eval`) and the delta against the previous position gives
 * the move its cp loss — so explored moves get the same ??/?/?! badges as the
 * game's own moves.
 */
import { Chess } from "chess.js";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useEngineEval } from "../api/hooks";
import { cpLossBetween, moverOfPly } from "./chess";

export interface ExploreMove {
  san: string;
  from: string;
  to: string;
  uci: string;
  fenAfter: string;
  /** White-POV eval of the position after the move; null while the engine thinks */
  evalWhiteAfter: number | null;
}

export interface ExploreLine {
  /** game ply the line branched from */
  basePly: number;
  baseFen: string;
  /** White-POV eval of the base position (the stored mainline verdict) */
  baseEvalWhite: number;
  moves: ExploreMove[];
}

export interface ExploreBestMove {
  san: string;
  from: string;
  to: string;
  promotion?: string;
}

export interface PlayArgs {
  basePly: number;
  baseFen: string;
  baseEvalWhite: number;
  from: string;
  to: string;
  promotion?: string;
}

export interface Exploration {
  line: ExploreLine | null;
  /** FEN the board should show while exploring (null = not exploring) */
  currentFen: string | null;
  /** White-POV eval of the explored position; null while the engine thinks */
  currentEvalWhite: number | null;
  /** Engine's best move from the current explored position, when available. */
  bestMove: ExploreBestMove | null;
  /** True while the current explored position is waiting for an engine result. */
  evalPending: boolean;
  /** true when the last engine lookup failed (stockfish down, rate limit…) */
  evalFailed: boolean;
  lastMove: { san: string; from: string; to: string } | null;
  play: (args: PlayArgs) => boolean;
  /** step back one explored move; at the first move this exits exploration */
  pop: () => void;
  stop: () => void;
}

/** cp loss of the most recent explored move (null until its eval lands). */
export function lastMoveCpLoss(line: ExploreLine | null): number | null {
  if (!line || line.moves.length === 0) return null;
  const i = line.moves.length - 1;
  const before = i === 0 ? line.baseEvalWhite : line.moves[i - 1].evalWhiteAfter;
  return cpLossBetween(before, line.moves[i].evalWhiteAfter, moverOfPly(line.basePly + i) === "white");
}

export function useExploration(enabled = true): Exploration {
  // The ref is the synchronous source of truth (a move's legality must be
  // answered before React re-renders); state mirrors it for rendering.
  const lineRef = useRef<ExploreLine | null>(null);
  const [line, setLineState] = useState<ExploreLine | null>(null);

  const commit = useCallback((next: ExploreLine | null) => {
    lineRef.current = next;
    setLineState(next);
  }, []);

  const lastFen = line && line.moves.length > 0 ? line.moves[line.moves.length - 1].fenAfter : null;
  const engine = useEngineEval(enabled ? lastFen : null);
  const currentEngineEval = enabled && engine.data?.fen === lastFen ? engine.data : undefined;
  const bestMove = useMemo<ExploreBestMove | null>(() => {
    if (!lastFen || !currentEngineEval?.best_uci) return null;
    const uci = currentEngineEval.best_uci.replace(/[^a-z0-9]/gi, "").toLowerCase();
    if (uci.length < 4) return null;
    try {
      const chess = new Chess(lastFen);
      const move = chess.move({
        from: uci.slice(0, 2),
        to: uci.slice(2, 4),
        promotion: uci.slice(4, 5) || "q",
      });
      return move
        ? { san: move.san, from: move.from, to: move.to, promotion: uci.slice(4, 5) || undefined }
        : null;
    } catch {
      return null;
    }
  }, [currentEngineEval, lastFen]);

  // Latch the engine's verdict into the move it belongs to.
  useEffect(() => {
    if (!enabled) return;
    const data = engine.data;
    const cur = lineRef.current;
    if (!data || !cur || cur.moves.length === 0) return;
    const last = cur.moves[cur.moves.length - 1];
    if (last.fenAfter !== data.fen || last.evalWhiteAfter === data.eval_white) return;
    const moves = cur.moves.slice(0, -1).concat({ ...last, evalWhiteAfter: data.eval_white });
    commit({ ...cur, moves });
  }, [enabled, engine.data, commit]);

  const play = useCallback(
    (args: PlayArgs): boolean => {
      const cur = lineRef.current;
      const currentFen = cur
        ? cur.moves.length > 0
          ? cur.moves[cur.moves.length - 1].fenAfter
          : cur.baseFen
        : args.baseFen;
      const chess = new Chess(currentFen);
      let mv: ReturnType<Chess["move"]> | null = null;
      try {
        mv = chess.move({ from: args.from, to: args.to, promotion: args.promotion ?? "q" });
      } catch {
        try {
          mv = chess.move({ from: args.from, to: args.to });
        } catch {
          mv = null;
        }
      }
      if (!mv) return false;
      const move: ExploreMove = {
        san: mv.san,
        from: mv.from,
        to: mv.to,
        uci: `${mv.from}${mv.to}${mv.promotion ?? ""}`,
        fenAfter: chess.fen(),
        evalWhiteAfter: null,
      };
      commit(
        cur
          ? { ...cur, moves: cur.moves.concat(move) }
          : {
              basePly: args.basePly,
              baseFen: args.baseFen,
              baseEvalWhite: args.baseEvalWhite,
              moves: [move],
            },
      );
      return true;
    },
    [commit],
  );

  const pop = useCallback(() => {
    const cur = lineRef.current;
    if (!cur) return;
    if (cur.moves.length <= 1) {
      commit(null);
      return;
    }
    commit({ ...cur, moves: cur.moves.slice(0, -1) });
  }, [commit]);

  const stop = useCallback(() => {
    if (lineRef.current) commit(null);
  }, [commit]);

  const last = line && line.moves.length > 0 ? line.moves[line.moves.length - 1] : null;

  return {
    line,
    currentFen: last?.fenAfter ?? null,
    currentEvalWhite: last ? currentEngineEval?.eval_white ?? last.evalWhiteAfter : null,
    bestMove,
    evalPending: Boolean(enabled && last && !currentEngineEval && !engine.isError),
    evalFailed: enabled && engine.isError,
    lastMove: last ? { san: last.san, from: last.from, to: last.to } : null,
    play,
    pop,
    stop,
  };
}
