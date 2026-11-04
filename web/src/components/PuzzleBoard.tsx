/**
 * PuzzleBoard (spec §5.5): user plays only the moves at `puzzle.user_moves`
 * indexes of `solution_uci`; opponent replies auto-play after ~600 ms.
 * Correct → green flash; wrong → red flash, one retry, then "Show solution".
 */
import { Chess } from "chess.js";
import type { Square } from "chess.js";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link } from "react-router-dom";
import type { Puzzle } from "../api/types";
import { useEngineEval, useExplainPosition, useExplainPuzzle } from "../api/hooks";
import { BoardView } from "./BoardView";
import { EvalBar } from "./EvalBar";
import { ConceptPillRow } from "./ConceptPill";
import { VariationPanel } from "./VariationPanel";
import { useExploration } from "../lib/exploration";
import { plainAIText } from "../lib/format";

export interface PuzzleBoardProps {
  puzzle: Puzzle;
  /** called exactly once when the puzzle line ends: solved without help? */
  onResult: (solved: boolean) => void;
  /** live progress, so a session panel can mirror what's happening on the board */
  onStateChange?: (state: PuzzleBoardState) => void;
  onTrainConcept?: (tag: string) => void;
  /** db puzzles: switch the session over to the user's own moments */
  onTrainOwnMoments?: () => void;
  /** how many moments of their own the user has for this concept */
  ownMoments?: { count: number; label: string | null } | null;
}

export type Phase = "playing" | "solution" | "solved" | "failed";

export interface PuzzleBoardState {
  phase: Phase;
  /** index in the solution line that is next to play (0-based) */
  moveIndex: number;
  lineLength: number;
  /** legal-but-wrong tries so far */
  retries: number;
}

function normalizeUci(uci: string): string {
  return uci.replace(/[^a-z0-9]/gi, "").toLowerCase();
}

export function PuzzleBoard({
  puzzle,
  onResult,
  onStateChange,
  onTrainConcept,
  onTrainOwnMoments,
  ownMoments,
}: PuzzleBoardProps) {
  const explain = useExplainPuzzle();
  const explainPosition = useExplainPosition();
  const [showExplanation, setShowExplanation] = useState(false);
  const gameRef = useRef(new Chess(puzzle.fen));
  const resultSentRef = useRef(false);
  const [fen, setFen] = useState(puzzle.fen);
  const [idx, setIdx] = useState(0);
  const [phase, setPhase] = useState<Phase>("playing");
  const [wrong, setWrong] = useState(0);
  const [flash, setFlash] = useState<{ kind: "green" | "red"; key: number } | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  const [lastMove, setLastMove] = useState<{ from: string; to: string } | null>(null);
  const [wrongAttempt, setWrongAttempt] = useState<{
    fenBefore: string;
    from: string;
    to: string;
    promotion?: string;
    san: string;
  } | null>(null);
  const [exploreMode, setExploreMode] = useState(false);
  const [analysisBase, setAnalysisBase] = useState<{ fen: string; ply: number; evalWhite: number } | null>(null);
  const explore = useExploration();

  const solution = useMemo(() => puzzle.solution_uci.map(normalizeUci), [puzzle]);
  const len = solution.length;
  const sideToMove = useMemo(() => new Chess(puzzle.fen).turn(), [puzzle.fen]);
  const userToMove =
    (phase === "playing" || phase === "solution") &&
    idx < len &&
    puzzle.user_moves.includes(idx);

  // The eval bar judges the live position: the puzzle's swing as it is played.
  const engineEval = useEngineEval(fen);
  const puzzleEvalWhite = engineEval.data?.fen === fen ? engineEval.data.eval_white : null;
  const boardFen = exploreMode ? explore.currentFen ?? fen : fen;

  const flashFor = useCallback((kind: "green" | "red") => {
    setFlash({ kind, key: Date.now() });
  }, []);

  const advance = useCallback(
    (uci: string) => {
      const chess = gameRef.current;
      const from = uci.slice(0, 2);
      const to = uci.slice(2, 4);
      const promotion = uci.slice(4, 5) || undefined;
      try {
        const mv = chess.move({ from, to, promotion: promotion ?? "q" });
        if (!mv) return false;
        setFen(chess.fen());
        setLastMove({ from: mv.from, to: mv.to });
        setIdx((i) => i + 1);
        return true;
      } catch {
        // retry without promotion (chess.js rejects promotion on non-promo moves)
        try {
          const mv = chess.move({ from, to });
          if (!mv) return false;
          setFen(chess.fen());
          setLastMove({ from: mv.from, to: mv.to });
          setIdx((i) => i + 1);
          return true;
        } catch {
          return false;
        }
      }
    },
    [],
  );

  // Auto-play opponent replies (and the whole line after "Show solution").
  useEffect(() => {
    if (exploreMode) return;
    if (phase !== "playing" && phase !== "solution") return;
    if (idx >= len) return;
    if (phase === "playing" && puzzle.user_moves.includes(idx)) return;
    const delay = phase === "solution" ? 900 : 600;
    const timer = window.setTimeout(() => advance(solution[idx]), delay);
    return () => window.clearTimeout(timer);
  }, [idx, phase, len, puzzle.user_moves, solution, advance, exploreMode]);

  // Completion.
  useEffect(() => {
    if (idx < len) return;
    if (phase !== "playing" && phase !== "solution") return;
    if (resultSentRef.current) return;
    resultSentRef.current = true;
    if (phase === "playing") {
      setPhase("solved");
      onResult(true);
    } else {
      setPhase("failed");
      onResult(false);
    }
  }, [idx, len, phase, onResult]);

  const tryUserMove = useCallback(
    (from: string, to: string, promotion?: string): boolean => {
      if (!userToMove) return false;
      const expected = solution[idx];
      const played = normalizeUci(`${from}${to}${promotion ?? ""}`);

      // legality check on a clone (never mutate state for a rejected move)
      const fenBefore = gameRef.current.fen();
      const probe = new Chess(fenBefore);
      let legal = true;
      let san = "";
      try {
        san = probe.move({ from, to, promotion: promotion ?? "q" }).san;
      } catch {
        try {
          san = probe.move({ from, to }).san;
        } catch {
          legal = false;
        }
      }
      if (!legal) return false;

      if (played === expected || (promotion === undefined && `${from}${to}q` === expected)) {
        flashFor("green");
        setWrongAttempt(null);
        advance(expected);
        setSelected(null);
        return true;
      }

      // legal but wrong
      setWrong((w) => w + 1);
      setShowExplanation(false);
      setWrongAttempt({ fenBefore, from, to, promotion, san });
      flashFor("red");
      setSelected(null);
      return false;
    },
    [advance, flashFor, idx, solution, userToMove],
  );

  const playExploreMove = useCallback(
    (from: string, to: string, promotion?: string): boolean => {
      if (!analysisBase) return false;
      return explore.play({
        basePly: analysisBase.ply,
        baseFen: analysisBase.fen,
        baseEvalWhite: analysisBase.evalWhite,
        from,
        to,
        promotion,
      });
    },
    [analysisBase, explore.play],
  );

  const beginWrongMoveAnalysis = useCallback(() => {
    if (!wrongAttempt || puzzleEvalWhite == null) return;
    const basePly = puzzle.appeared_in?.ply ?? (new Chess(wrongAttempt.fenBefore).turn() === "w" ? 0 : 1);
    const base = { fen: wrongAttempt.fenBefore, ply: basePly, evalWhite: puzzleEvalWhite };
    if (!explore.play({
      basePly: base.ply,
      baseFen: base.fen,
      baseEvalWhite: base.evalWhite,
      from: wrongAttempt.from,
      to: wrongAttempt.to,
      promotion: wrongAttempt.promotion,
    })) return;
    setAnalysisBase(base);
    setExploreMode(true);
    setWrongAttempt(null);
    setSelected(null);
  }, [explore.play, puzzle.appeared_in?.ply, puzzleEvalWhite, wrongAttempt]);

  const beginPositionExploration = useCallback(() => {
    if (puzzleEvalWhite == null) return;
    setAnalysisBase({
      fen,
      ply: (puzzle.appeared_in?.ply ?? (new Chess(fen).turn() === "w" ? 0 : 1)) + idx,
      evalWhite: puzzleEvalWhite,
    });
    setSelected(null);
    setExploreMode(true);
  }, [fen, idx, puzzle.appeared_in?.ply, puzzleEvalWhite]);

  const returnToPuzzle = useCallback(() => {
    explore.stop();
    setExploreMode(false);
    setAnalysisBase(null);
    setSelected(null);
  }, [explore.stop]);

  const handleSquareClick = useCallback(
    (square: string) => {
      if (!exploreMode && !userToMove) return;
      if (selected) {
        if (selected === square) {
          setSelected(null);
          return;
        }
        if ((exploreMode ? playExploreMove(selected, square) : tryUserMove(selected, square))) {
          setSelected(null);
          return;
        }
      }
      const current = exploreMode ? new Chess(boardFen) : gameRef.current;
      const piece = current.get(square as Square);
      if (piece && piece.color === current.turn()) {
        setSelected(square);
      } else {
        setSelected(null);
      }
    },
    [boardFen, exploreMode, playExploreMove, selected, tryUserMove, userToMove],
  );

  // Highlights: selected square, its legal destinations, last move, and the
  // best-move arrow while the solution is being shown.
  const highlightSquares: Record<string, string> = {};
  if (selected) highlightSquares[selected] = "rgba(52, 211, 153, 0.45)";
  const boardPosition = exploreMode ? new Chess(boardFen) : gameRef.current;
  if (selected) {
    try {
      const targets = boardPosition.moves({ square: selected as Square, verbose: true });
      for (const t of targets) highlightSquares[t.to] = "rgba(52, 211, 153, 0.18)";
    } catch {
      /* ignore */
    }
  }
  if (lastMove) {
    highlightSquares[lastMove.from] = highlightSquares[lastMove.from] ?? "rgba(148, 163, 184, 0.25)";
    highlightSquares[lastMove.to] = "rgba(52, 211, 153, 0.3)";
  }
  if (exploreMode && explore.line?.moves.length) {
    const lastVariationMove = explore.line.moves[explore.line.moves.length - 1];
    highlightSquares[lastVariationMove.from] = "rgba(167, 139, 250, 0.35)";
    highlightSquares[lastVariationMove.to] = "rgba(167, 139, 250, 0.5)";
  }

  const arrows = exploreMode && explore.bestMove
    ? [{ from: explore.bestMove.from, to: explore.bestMove.to, color: "#3fb950" }]
    : phase === "solution" && idx < len
      ? [{ from: solution[idx].slice(0, 2), to: solution[idx].slice(2, 4), color: "#22c55e" }]
      : [];

  const solved = phase === "solved";
  const failed = phase === "failed";

  // Report state changes (phase, retries) to the session panel.
  useEffect(() => {
    onStateChange?.({ phase, moveIndex: idx, lineLength: len, retries: wrong });
  }, [onStateChange, phase, idx, len, wrong]);

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center justify-between gap-2">
        <div>
          <p className="text-base font-semibold text-slate-50">
            {solved
              ? "Solved!"
              : failed
                ? "Solution shown"
                : `Find the best move — ${sideToMove === "w" ? "White" : "Black"} to play`}
          </p>
          <p className="text-xs text-slate-500 tabular-nums">
            Puzzle {puzzle.id} · rating {puzzle.rating}
            {wrong > 0 && !solved && !failed
              ? wrong === 1
                ? " · one retry left"
                : " · out of retries"
              : ""}
          </p>
        </div>
        <ConceptPillRow tags={puzzle.themes.slice(0, 2)} onTagClick={onTrainConcept} />
      </div>

      <div className="mx-auto w-full max-w-[640px]">
        <div className="flex items-stretch gap-2">
          <EvalBar
            evalWhite={exploreMode ? explore.currentEvalWhite : puzzleEvalWhite}
            orientation={sideToMove === "w" ? "white" : "black"}
            className="w-4 shrink-0"
          />
          <div className="relative min-w-0 flex-1">
            <BoardView
              fen={boardFen}
              orientation={sideToMove === "w" ? "white" : "black"}
              interactive={exploreMode || userToMove}
              arrows={arrows}
              highlightSquares={highlightSquares}
              onMove={exploreMode ? playExploreMove : tryUserMove}
              onSquareClick={handleSquareClick}
              maxWidth={620}
            />
            {flash && (
              <div
                key={flash.key}
                aria-hidden
                className={`pointer-events-none absolute inset-0 rounded-[10px] ${
                  flash.kind === "green" ? "bg-emerald-400 animate-flash-green" : "bg-red-500 animate-flash-red"
                }`}
              />
            )}
          </div>
        </div>
      </div>

      {exploreMode && explore.line && (
        <VariationPanel
          line={explore.line}
          evalWhite={explore.currentEvalWhite}
          bestMove={explore.bestMove}
          evalPending={explore.evalPending}
          evalFailed={explore.evalFailed}
          userColor={sideToMove === "w" ? "white" : "black"}
          onPlayBest={(move) => playExploreMove(move.from, move.to, move.promotion)}
          onExplainMove={(positionFen, uci) => { explainPosition.reset(); explainPosition.mutate({ fen: positionFen, played_uci: uci }); }}
          explanation={explainPosition.data?.explanation}
          explanationPending={explainPosition.isPending}
          explanationError={explainPosition.isError}
          onBack={returnToPuzzle}
          backLabel="Back to puzzle"
        />
      )}

      {!exploreMode && <button type="button" className="btn btn-secondary mx-auto min-h-10 w-full max-w-[640px]" onClick={beginPositionExploration} disabled={puzzleEvalWhite == null} title={puzzleEvalWhite == null ? "Waiting for the position evaluation" : undefined}>
        {puzzleEvalWhite == null ? "Evaluating position…" : "Explore this position"}
      </button>}
      {exploreMode && !explore.line && <div className="mx-auto flex w-full max-w-[640px] flex-wrap items-center justify-between gap-2 rounded-lg border border-violet-500/25 bg-violet-500/5 px-3 py-2 text-sm text-slate-300"><span>Play any move to see its evaluation and best continuation.</span><button type="button" className="btn btn-secondary min-h-9 px-3 text-xs" onClick={returnToPuzzle}>Back to puzzle</button></div>}

      {!exploreMode && (
        <div className="rounded-lg border border-slate-700 bg-slate-900/70 p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-sm text-slate-300">
              {wrongAttempt
                ? <>Want to understand why <span className="font-mono font-normal text-red-300" title={`Move ${wrongAttempt.san}`}>{wrongAttempt.san}</span> was wrong?</>
                : "Want to understand why the engine's move works?"}
            </p>
            <button
              type="button"
              className="btn btn-secondary min-h-10 px-3 py-2 text-sm"
              aria-expanded={showExplanation}
              disabled={explain.isPending}
              onClick={() => {
                setShowExplanation(true);
                explain.reset();
                explain.mutate({
                  puzzle_id: puzzle.id,
                  ...(wrongAttempt ? {
                    played_uci: `${wrongAttempt.from}${wrongAttempt.to}${wrongAttempt.promotion ?? ""}`,
                    move_index: idx,
                  } : {}),
                });
              }}
            >
              {explain.isPending ? "Building explanation…" : wrongAttempt ? "Explain my move" : "Explain the best move"}
            </button>
          </div>
          {showExplanation && (
            <div className="mt-2 rounded-lg border border-sky-500/25 bg-sky-500/5 p-3 text-sm leading-6 text-slate-200" aria-live="polite">
              {explain.data?.explanation && <p className="line-clamp-3">{plainAIText(explain.data.explanation)}</p>}
              {explain.isPending && "Building an explanation from the position and engine line…"}
              {explain.isError && (
                <span className="block text-amber-200">A position-specific explanation is unavailable right now. Try again in a moment.</span>
              )}
            </div>
          )}
        </div>
      )}

      {!exploreMode && wrongAttempt && !solved && !failed && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-violet-500/30 bg-violet-500/10 p-3 text-sm text-violet-100">
          <span>
            See what happens after <span className="font-mono font-normal" title={`Move ${wrongAttempt.san}`}>{wrongAttempt.san}</span>?
          </span>
          <button
            type="button"
            className="btn btn-secondary min-h-9 px-3 py-1.5 text-violet-100"
            onClick={beginWrongMoveAnalysis}
            disabled={puzzleEvalWhite == null}
            title={puzzleEvalWhite == null ? "Waiting for the position evaluation" : undefined}
          >
            {puzzleEvalWhite == null ? "Evaluating…" : "Analyze this move"}
          </button>
        </div>
      )}

      {wrong >= 2 && !exploreMode && !solved && !failed && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 p-3 text-sm text-amber-200">
          <span>Not quite — want to see the line?</span>
          <button
            type="button"
            className="btn btn-secondary min-h-9 px-3 py-1.5 text-amber-100"
            onClick={() => setPhase("solution")}
          >
            Show solution
          </button>
        </div>
      )}

      {(solved || failed) && (
        <div
          className={`rounded-xl border p-4 ${
            solved
              ? "border-emerald-500/30 bg-emerald-500/10"
              : "border-slate-700 bg-slate-900/60"
          }`}
        >
          <p className={`text-base font-semibold ${solved ? "text-emerald-300" : "text-slate-200"}`}>
            {solved ? "Solved! 🎉" : "Solution shown"}
          </p>
          <ConceptPillRow className="mt-2" tags={puzzle.themes} onTagClick={onTrainConcept} />
          {puzzle.appeared_in && (
            <div className="mt-3 rounded-lg border border-amber-500/40 bg-amber-500/10 p-3">
              <p className="text-xs font-bold tracking-widest text-amber-300 uppercase">
                This one came from your game
              </p>
              <p className="mt-1.5 text-base leading-relaxed text-amber-50">
                From your game vs {puzzle.appeared_in.opponent ?? "Anonymous"} — move {puzzle.appeared_in.move_number}.
              </p>
              <Link
                className="btn btn-secondary mt-2 min-h-9 px-3 py-1.5"
                to={`/games/${puzzle.appeared_in.game_id}?ply=${puzzle.appeared_in.ply}`}
              >
                Open in game →
              </Link>
            </div>
          )}

          {solved && !puzzle.appeared_in && (
            <div className="mt-3 rounded-lg border border-slate-700/70 bg-slate-900/50 p-3">
              <p className="text-sm text-slate-400">
                A fresh position matched to your rating.
                {ownMoments && ownMoments.count > 0
                  ? ownMoments.label
                    ? ` You have ${ownMoments.count} of your own ${ownMoments.label} moments waiting.`
                    : ` You have ${ownMoments.count} positions from your own games waiting.`
                  : ""}
              </p>
              {ownMoments && ownMoments.count > 0 && onTrainOwnMoments && (
                <button
                  type="button"
                  className="btn btn-secondary mt-2 min-h-9 px-3 py-1.5"
                  onClick={onTrainOwnMoments}
                >
                  Train your own moments →
                </button>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
