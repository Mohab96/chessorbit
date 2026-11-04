import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import { useQueryClient } from "@tanstack/react-query";
import { useEngineEval, useExplainPosition, useGame, useGameMoveExplanation, useMe, useRegenerateNarrative, useRetryAnalysis } from "../api/hooks";
import { ApiError, errorMessage } from "../api/errors";
import type { Moment } from "../api/types";
import { BoardView, type BoardBadge } from "../components/BoardView";
import { EvalBar } from "../components/EvalBar";
import { EvalCurve } from "../components/EvalCurve";
import { MomentCard } from "../components/MomentCard";
import { AnalysisReportButton } from "../components/AnalysisReportButton";
import { MoveText } from "../components/MoveText";
import { VariationPanel } from "../components/VariationPanel";
import {
  Card,
  CardTitle,
  EmptyState,
  ErrorNotice,
  LoadingBlock,
  Spinner,
} from "../components/ui";
import { useToast } from "../components/Toast";
import { documentaryMinutes, parseUci, positionEvalWhite, positionForCursor, replayGame, scoreLabel } from "../lib/chess";
import type { GameReplay } from "../lib/chess";
import { useBoardInput } from "../lib/boardInput";
import { lastMoveCpLoss, useExploration } from "../lib/exploration";
import { classifyCpLoss } from "../lib/moveQuality";
import type { MoveRef } from "../lib/moveRefs";
import { completedMovesForPly, formatDate, formatOpeningName, resultBadgeClass, resultLabel, timeClassLabel, totalMovesForPlyCount } from "../lib/format";

const MOMENT_COLORS = {
  tactical: "bg-red-500",
  strategic: "bg-orange-500",
  time_pressure: "bg-blue-500",
  opening: "bg-purple-500",
} as const;

/** What the board is temporarily showing while the reader explores the text. */
type Preview = { kind: "moment"; moment: Moment } | { kind: "move"; ref: MoveRef } | null;

export function GameReviewPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { push } = useToast();
  const queryClient = useQueryClient();
  const me = useMe();
  const game = useGame(id);
  const retry = useRetryAnalysis(id ?? "");
  const regenerate = useRegenerateNarrative(id ?? "");
  const explainPosition = useExplainPosition();

  const [cursor, setCursor] = useState(0);
  const [preview, setPreview] = useState<Preview>(null);
  const [engineEnabled, setEngineEnabled] = useState(false);
  const [diagnosisOpen, setDiagnosisOpen] = useState(true);
  const [momentIndex, setMomentIndex] = useState(0);
  const previousAnalysisStatus = useRef<string | null>(null);
  const [searchParams] = useSearchParams();
  const deepLinkRaw = searchParams.get("ply");
  const deepLinkPly =
    deepLinkRaw != null && Number.isInteger(Number(deepLinkRaw)) && Number(deepLinkRaw) >= 0
      ? Number(deepLinkRaw)
      : null;

  const evals = game.data?.evals ?? [];
  const moments = game.data?.moments ?? [];
  useEffect(() => {
    const current = game.data?.game.analysis_status;
    if (!current) return;
    const previous = previousAnalysisStatus.current;
    if (current === "done" && (previous === "pending" || previous === "running")) {
      // These endpoints aggregate analyzed games, so refresh them when this
      // one-game analysis finishes and becomes part of the user's profile.
      for (const queryKey of [
        ["games"], ["dashboard"], ["weaknesses"], ["weaknessMoments"],
        ["conceptDetail"], ["trainProgress"], ["trainQueue"],
      ]) {
        void queryClient.invalidateQueries({ queryKey });
      }
    }
    previousAnalysisStatus.current = current;
  }, [game.data?.game.analysis_status, queryClient]);
  const replay = useMemo(() => replayGame(evals), [evals]);
  const moveByPly = useMemo(() => new Map(replay.moves.map((m) => [m.ply, m])), [replay]);

  // Live line explorer: any legal move on the board branches off the game.
  const explore = useExploration(engineEnabled);
  const exploreLine = explore.line;
  const stopExplore = explore.stop;
  const popExplore = explore.pop;

  const lastCursor = Math.max(0, replay.fens.length - 1);

  // Keep the cursor inside the replayed range when data arrives/changes.
  useEffect(() => {
    setCursor((c) => Math.min(c, Math.max(0, replay.fens.length - 1)));
  }, [replay.fens.length]);

  // ?ply=N deep links (weakness rows, training provenance) land the board on
  // that exact position.
  useEffect(() => {
    if (deepLinkPly == null) return;
    setPreview(null);
    stopExplore();
    setCursor(Math.max(0, Math.min(deepLinkPly, Math.max(0, replay.fens.length - 1))));
  }, [deepLinkPly, replay.fens.length, stopExplore]);

  // And scroll the matching moment card into view once the page has data.
  useEffect(() => {
    if (deepLinkPly == null || !game.data) return;
    document.getElementById(`moment-${deepLinkPly}`)?.scrollIntoView?.({ block: "center" });
  }, [deepLinkPly, game.data]);

  // Keyboard stepping (spec §5.3): ← / →. While exploring, ← walks back
  // through the explored line, Esc returns to the game.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (target && ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName)) return;
      if (e.key === "ArrowLeft") {
        e.preventDefault();
        if (exploreLine) {
          popExplore();
          return;
        }
        setPreview(null);
        setCursor((c) => Math.max(0, c - 1));
      } else if (e.key === "ArrowRight") {
        if (exploreLine) return;
        e.preventDefault();
        setPreview(null);
        setCursor((c) => Math.min(lastCursor, c + 1));
      } else if (e.key === "Escape") {
        stopExplore();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [lastCursor, exploreLine, popExplore, stopExplore]);

  // While a line is being explored, text previews stay out of the board's way.
  const effectivePreview = exploreLine ? null : preview;
  const boardCursor = effectivePreview
    ? Math.min(
        effectivePreview.kind === "moment" ? effectivePreview.moment.ply : effectivePreview.ref.ply,
        lastCursor,
      )
    : cursor;
  const gameFen = positionForCursor(replay.fens, boardCursor);
  const displayedFen = explore.currentFen ?? gameFen;
  const canExplore = game.data?.game.analysis_status === "done" && evals.length > 0;
  const mainlineEngineFen = positionForCursor(replay.fens, cursor);
  const mainlineEngine = useEngineEval(engineEnabled && canExplore && !exploreLine ? mainlineEngineFen : null);

  const handlePlay = (from: string, to: string, promotion?: string): boolean => {
    if (!canExplore) return false;
    setPreview(null);
    return explore.play({
      basePly: boardCursor,
      baseFen: gameFen,
      baseEvalWhite: positionEvalWhite(evals, boardCursor) ?? 0,
      from,
      to,
      promotion,
    });
  };

  const boardInput = useBoardInput({
    fen: displayedFen,
    interactive: canExplore,
    onPlay: handlePlay,
    onSelect: () => setPreview(null),
  });

  if (game.isLoading) return <LoadingBlock label="Loading game…" />;

  if (game.isError) {
    const notFound = game.error instanceof ApiError && game.error.status === 404;
    return notFound ? (
      <EmptyState
        title="Game not found"
        body="It may have been deleted."
        action={
          <Link className="btn btn-primary" to="/games">
            Back to games
          </Link>
        }
      />
    ) : (
      <ErrorNotice
        message={`Could not load this game: ${errorMessage(game.error)}`}
        onRetry={() => game.refetch()}
      />
    );
  }

  const detail = game.data;
  if (!detail) return null;
  const g = detail.game;
  const userColor = g.player_color;
  const status = g.analysis_status;
  const myName =
    me.data?.lichess_username ?? me.data?.chess_com_username ?? null;
  const playerLabel = `You${myName ? ` (${myName})` : ""}`;

  const busy = status === "pending" || status === "running";

  // Moment about to be played at this cursor (position BEFORE the move):
  const activeMoment = moments.find((m) => m.ply === cursor);
  const playedMoment = moments.find((m) => m.ply === cursor - 1);
  const selectedMainlineMove = replay.moves.length
    ? replay.moves[Math.max(0, Math.min(replay.moves.length - 1, cursor === 0 ? 0 : cursor - 1))]
    : null;

  const highlightSquares: Record<string, string> = {};
  const arrows: { from: string; to: string; color?: string }[] = [];
  const showMomentVisual = (m: Moment) => {
    const best = parseUci(m.best_move_uci);
    if (best) {
      arrows.push({ from: best.from, to: best.to, color: "#22c55e" });
      highlightSquares[best.from] = "rgba(34,197,94,0.35)";
      highlightSquares[best.to] = "rgba(34,197,94,0.45)";
    }
    const played = moveByPly.get(m.ply);
    if (played) {
      highlightSquares[played.from] = "rgba(239,68,68,0.4)";
      highlightSquares[played.to] = "rgba(239,68,68,0.5)";
    }
  };

  const exploredLast =
    exploreLine && exploreLine.moves.length > 0
      ? exploreLine.moves[exploreLine.moves.length - 1]
      : null;

  if (exploredLast) {
    highlightSquares[exploredLast.from] = "rgba(167,139,250,0.35)";
    highlightSquares[exploredLast.to] = "rgba(167,139,250,0.5)";
  } else if (effectivePreview?.kind === "moment") {
    showMomentVisual(effectivePreview.moment);
  } else if (effectivePreview?.kind === "move") {
    const mv = moveByPly.get(effectivePreview.ref.ply);
    if (mv) {
      arrows.push({ from: mv.from, to: mv.to, color: "#38bdf8" });
      highlightSquares[mv.from] = "rgba(56,189,248,0.35)";
      highlightSquares[mv.to] = "rgba(56,189,248,0.5)";
    }
  } else if (activeMoment) {
    showMomentVisual(activeMoment);
  } else if (playedMoment) {
    const played = moveByPly.get(playedMoment.ply);
    if (played) {
      highlightSquares[played.from] = "rgba(239,68,68,0.35)";
      highlightSquares[played.to] = "rgba(239,68,68,0.45)";
    }
  }
  if (exploredLast && explore.bestMove) {
    arrows.push({ from: explore.bestMove.from, to: explore.bestMove.to, color: "#3fb950" });
  } else if (engineEnabled && !effectivePreview && !activeMoment && mainlineEngine.data?.fen === gameFen) {
    const best = parseUci(mainlineEngine.data.best_uci);
    if (best) arrows.push({ from: best.from, to: best.to, color: "#3fb950" });
  }

  // The move-quality badge rides on the piece that just moved on the board:
  // ?? blunder, ? mistake, ?! inaccuracy, ★ best, ✓ good. It only appears once
  // that move is actually on the board — never on a move that is only queued
  // up or being previewed.
  const badges: Record<string, BoardBadge> = {};
  const addBadge = (ply: number, cpLoss: number | null | undefined) => {
    const mv = moveByPly.get(ply);
    const quality = classifyCpLoss(cpLoss);
    if (mv && quality) {
      badges[mv.to] = { icon: quality.icon, glyph: quality.glyph, title: quality.label };
    }
  };
  if (exploredLast) {
    const quality = classifyCpLoss(lastMoveCpLoss(exploreLine));
    if (quality) {
      badges[exploredLast.to] = {
        icon: quality.icon,
        glyph: quality.glyph,
        title: quality.label,
      };
    }
  } else if (boardCursor > 0) {
    addBadge(boardCursor - 1, evals[boardCursor - 1]?.cp_loss);
  }

  // The bar shows the stored mainline verdict, or the live engine's while the
  // reader explores a line of their own.
  const displayedEvalWhite = exploreLine
    ? exploredLast
      ? exploredLast.evalWhiteAfter
      : exploreLine.baseEvalWhite
    : engineEnabled && mainlineEngine.data?.fen === gameFen
      ? mainlineEngine.data.eval_white
      : positionEvalWhite(evals, boardCursor);

  const goTo = (ply: number) => {
    setPreview(null);
    stopExplore();
    setCursor(Math.max(0, Math.min(ply, lastCursor)));
  };

  const displayMoments = [...moments]
    .sort((a, b) => b.cp_loss - a.cp_loss)
    .slice(0, 5)
    .sort((a, b) => a.ply - b.ply);
  const linkedMoment =
    deepLinkPly != null ? moments.find((m) => m.ply === deepLinkPly) : undefined;
  if (linkedMoment && !displayMoments.includes(linkedMoment)) {
    displayMoments.push(linkedMoment);
    displayMoments.sort((a, b) => a.ply - b.ply);
  }

  const activeMomentIndex = Math.min(momentIndex, Math.max(0, displayMoments.length - 1));
  const activeDisplayMoment = displayMoments[activeMomentIndex];
  const stepMoment = (delta: number) => {
    setMomentIndex((index) => (index + delta + displayMoments.length) % displayMoments.length);
  };

  const paragraphs = (detail.narrative?.text ?? "").split(/\n{2,}/).filter(Boolean);

  const jumpTo = (ref: MoveRef) => {
    // A decisive moment: land on the position before it so the arrows show.
    // A plain move: step past it, the natural "after this move" view.
    goTo(ref.moment ? ref.ply : ref.ply + 1);
  };

  const handleRegenerate = () => {
    regenerate.mutate(undefined, {
      onSuccess: () => push("Diagnosis regeneration queued.", "success"),
      onError: (err) =>
        push(
          err instanceof ApiError && err.status === 429
            ? "You can regenerate the diagnosis once per day."
            : `Could not regenerate: ${errorMessage(err)}`,
          "error",
        ),
    });
  };

  const handleRetry = () => {
    retry.mutate(undefined, {
      onSuccess: () => push(status === "skipped" ? "Analysis queued for this game." : "Re-analysis queued — hang tight.", "success"),
      onError: (err) => push(`Retry failed: ${errorMessage(err)}`, "error"),
    });
  };

  return (
    <div className="flex flex-col gap-4">
      <header className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 md:grid-cols-[auto_minmax(0,1fr)_auto] md:gap-4">
        <Link className="btn btn-ghost min-h-9 px-2.5 py-1 text-sm" to="/games">
          ← All games
        </Link>
        <div className="col-span-2 row-start-2 min-w-0 text-left md:col-span-1 md:col-start-2 md:row-start-1 md:text-center">
          <h1 className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xl font-bold text-slate-50 md:justify-center md:text-2xl">
            <span>
              {userColor === "white"
                ? `${playerLabel} vs ${g.opponent_username ?? "opponent"}`
                : `${g.opponent_username ?? "opponent"} vs ${playerLabel}`}
            </span>
            <span className="text-sm font-medium text-slate-400 tabular-nums">
              {userColor === "white"
                ? `(${g.user_rating ?? "?"} vs ${g.opponent_rating ?? "?"})`
                : `(${g.opponent_rating ?? "?"} vs ${g.user_rating ?? "?"})`}
            </span>
            <span className={`pill ${resultBadgeClass(g.result)}`}>{resultLabel(g.result)}</span>
          </h1>
          <p className="mt-1 flex flex-wrap gap-x-2 gap-y-1 text-sm text-slate-400 md:justify-center">
            <span>{formatOpeningName(g.opening_name)}</span>
            <span aria-hidden>·</span>
            <span>{formatDate(g.played_at)}</span>
            <span aria-hidden>·</span>
            <span>{g.num_moves ?? evals.length / 2} moves · {timeClassLabel(g.time_class)}</span>
          </p>
        </div>
        {status === "done" && (
          <button
            type="button"
            className="btn btn-primary justify-self-end text-xs"
            onClick={() => navigate(`/games/${g.id}/documentary`)}
          >
            ▶ Watch documentary — {documentaryMinutes(evals, moments.length)} min
          </button>
        )}
        {status !== "done" && <span className="hidden md:block" aria-hidden="true" />}
      </header>

      {busy && (
        <Card className="flex items-center gap-3 border-sky-500/25 bg-sky-500/10">
          <Spinner className="border-sky-300/40 border-t-sky-100" />
          <div>
            <p className="font-medium text-sky-100">
              Analyzing… {status === "running" ? "engine is working on this game" : "queued"}
            </p>
            <p className="text-sm text-sky-200/80">
              Usually 1–3 minutes per game. This page refreshes every 5 seconds.
            </p>
          </div>
        </Card>
      )}

      {status === "failed" && (
        <Card className="border-red-500/30 bg-red-500/10">
          <p className="font-medium text-red-100">Analysis failed</p>
          <p className="mt-1 text-sm text-red-200/90">
            {g.analysis_error ?? "The engine could not finish this game."}
          </p>
          <button
            type="button"
            className="btn btn-secondary mt-3 text-xs"
            onClick={handleRetry}
            disabled={retry.isPending}
          >
            {retry.isPending ? <Spinner className="border-slate-500 border-t-slate-100" /> : "Retry analysis"}
          </button>
        </Card>
      )}

      {status === "skipped" && (
        <Card className="flex flex-wrap items-center justify-between gap-3 border-amber-500/25 bg-amber-500/5">
          <div className="min-w-0">
            <p className="font-medium text-slate-100">This game hasn’t been analyzed yet.</p>
            <p className="mt-1 text-sm text-slate-400">Analyze this game on its own to unlock the full review and include it in your statistics.</p>
            {g.analysis_error && <p className="mt-1 text-xs text-slate-500">{g.analysis_error}</p>}
          </div>
          <button type="button" className="btn btn-primary shrink-0" onClick={handleRetry} disabled={retry.isPending}>
            {retry.isPending ? <Spinner className="border-slate-500 border-t-slate-100" /> : "Analyze this game"}
          </button>
        </Card>
      )}

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-[minmax(0,6fr)_minmax(0,5fr)] xl:grid-cols-[minmax(0,7fr)_minmax(0,5fr)]">
        {/* Board column — sticky while reading the report */}
        <div className="lg:sticky lg:top-16 lg:self-start">
          <div className="sticky top-12 z-20 -mx-4 bg-slate-950/95 px-4 pt-2 pb-2 lg:static lg:mx-0 lg:bg-transparent lg:p-0">
            <div className="mx-auto w-full max-w-[644px]">
              <div className="flex items-stretch gap-2">
                {evals.length > 0 && (
                  <EvalBar
                    evalWhite={displayedEvalWhite}
                    orientation={userColor ?? "white"}
                    className="w-4 shrink-0"
                  />
                )}
                <div className="min-w-0 flex-1">
                  <BoardView
                    fen={displayedFen}
                    orientation={userColor ?? "white"}
                    interactive={canExplore}
                    arrows={arrows}
                    highlightSquares={{ ...highlightSquares, ...boardInput.highlights }}
                    badges={badges}
                    onMove={handlePlay}
                    onSquareClick={boardInput.onSquareClick}
                    maxWidth={620}
                  />
                </div>
              </div>
              {exploreLine ? (
                <VariationPanel
                  className="mt-2"
                  line={exploreLine}
                  gameId={g.id}
                  reportPly={exploreLine.basePly + exploreLine.moves.length - 1}
                  evalWhite={explore.currentEvalWhite}
                  bestMove={explore.bestMove}
                  evalPending={explore.evalPending}
                  evalFailed={explore.evalFailed}
                  userColor={userColor ?? "white"}
                  onPlayBest={(move) => handlePlay(move.from, move.to, move.promotion)}
                  onExplainMove={(fen, uci) => { explainPosition.reset(); explainPosition.mutate({ fen, played_uci: uci }); }}
                  explanation={explainPosition.data?.explanation}
                  explanationPending={explainPosition.isPending}
                  explanationError={explainPosition.isError}
                  onBack={stopExplore}
                  backLabel="Back to game (Esc)"
                />
              ) : (
                <>
                  {effectivePreview?.kind === "move" && (
                    <div className="mt-2 flex flex-wrap items-center gap-2 rounded-lg border border-sky-500/30 bg-sky-500/10 px-3 py-2 text-sm text-sky-100">
                      <span className="font-mono font-normal">{effectivePreview.ref.san}</span>
                      <span className="text-sky-200/80">
                        move {effectivePreview.ref.moveNumber} — click the move in the text to jump here
                      </span>
                    </div>
                  )}
                  {effectivePreview?.kind === "moment" && (
                    <div className="mt-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-sm text-amber-100">
                      {effectivePreview.moment.title}. The green arrow marks the engine's suggested move.
                    </div>
                  )}
                  {!effectivePreview && activeMoment && (
                    <div className="mt-2 rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-2 text-sm text-emerald-100">
                      {activeMoment.title}. The green arrow marks the engine's suggested move.
                    </div>
                  )}
                </>
              )}
            </div>
          </div>

          {/* Step controls */}
          <div className="mx-auto mt-2 flex w-full max-w-[620px] items-center justify-center gap-2">
            <button
              type="button"
              aria-label="First position"
              className="btn btn-secondary min-h-11 w-12 rounded-xl"
              onClick={() => goTo(0)}
              disabled={cursor === 0 && !exploreLine}
            >
              ⏮
            </button>
            <button
              type="button"
              aria-label="Previous move"
              className="btn btn-secondary min-h-11 w-12 rounded-xl"
              onClick={() => (exploreLine ? popExplore() : goTo(cursor - 1))}
              disabled={cursor === 0 && !exploreLine}
            >
              ◀
            </button>
            <span className="min-w-28 rounded-xl border border-slate-700/80 bg-slate-900 px-3 py-2 text-center text-sm font-semibold text-slate-200 tabular-nums shadow-sm">
              {exploreLine
                ? `Exploring · ${exploreLine.moves.length} move${exploreLine.moves.length === 1 ? "" : "s"}`
                : `Move ${completedMovesForPly(cursor)} of ${totalMovesForPlyCount(lastCursor)}`}
            </span>
            <button
              type="button"
              aria-label="Next move"
              className="btn btn-secondary min-h-11 w-12 rounded-xl"
              onClick={() => goTo(cursor + 1)}
              disabled={cursor >= lastCursor}
            >
              ▶
            </button>
            <button
              type="button"
              aria-label="Final position"
              className="btn btn-secondary min-h-11 w-12 rounded-xl"
              onClick={() => goTo(lastCursor)}
              disabled={cursor >= lastCursor}
            >
              ⏭
            </button>
          </div>

          <div className="mx-auto mt-2 flex w-full max-w-[620px] justify-center">
            <button
              type="button"
              className={`btn min-h-10 w-[210px] px-3 text-xs ${engineEnabled ? "border border-emerald-400/40 bg-emerald-400/10 text-emerald-200 hover:bg-emerald-400/20" : "btn-secondary"}`}
              aria-pressed={engineEnabled}
              aria-busy={engineEnabled && (mainlineEngine.isFetching || explore.evalPending)}
              aria-label={`Turn engine analysis ${engineEnabled ? "off" : "on"}`}
              title={canExplore ? "Live engine evaluation and best-move arrow for the current position" : "Available after this game has been analyzed"}
              disabled={!canExplore}
              onClick={() => setEngineEnabled((enabled) => !enabled)}
            >
              <span aria-hidden="true">{engineEnabled ? "●" : "○"}</span>
              Engine analysis: {engineEnabled ? "On" : "Off"}
            </button>
          </div>

          {/* Scrubber */}
          <div className="mx-auto mt-2 w-full max-w-[620px]">
            <input
              type="range"
              min={0}
              max={lastCursor}
              value={cursor}
              aria-label="Scrub through the game"
              className="h-11 w-full accent-emerald-500"
              onChange={(e) => goTo(Number(e.target.value))}
            />
          </div>

          {!exploreLine && selectedMainlineMove && (
            <section className="mx-auto mt-1 w-full max-w-[620px] rounded-xl border border-slate-800 bg-slate-900/70 p-3" aria-label="Selected move review actions">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <p className="min-w-0 text-sm text-slate-300">
                  Selected: <span className="font-mono font-normal text-slate-100" title={`Preview ${selectedMainlineMove.san} on the board`}>{Math.floor(selectedMainlineMove.ply / 2) + 1}{selectedMainlineMove.ply % 2 === 0 ? "." : "…"} {selectedMainlineMove.san}</span>
                </p>
                <MoveExplanationPanel
                  gameId={g.id}
                  ply={selectedMainlineMove.ply}
                  replay={replay}
                  moments={moments}
                  onPreview={(ref) => setPreview(ref ? ref.moment ? { kind: "moment", moment: ref.moment } : { kind: "move", ref } : null)}
                  onSelect={jumpTo}
                />
              </div>
            </section>
          )}

          {/* Move list */}
          {replay.moves.length > 0 && (
            <div className="mx-auto mt-1 w-full max-w-[620px]">
              <div className="thin-scroll max-h-60 overflow-y-auto rounded-lg border border-slate-800 bg-slate-900/50">
                <table className="w-full table-fixed text-sm">
                  <thead className="sticky top-0 border-b border-slate-800 bg-slate-900 text-xs text-slate-500">
                    <tr><th className="w-12 px-3 py-2 text-right font-medium">#</th><th className="px-3 py-2 text-left font-medium">White</th><th className="px-3 py-2 text-left font-medium">Black</th></tr>
                  </thead>
                  <tbody>
                    {Array.from({ length: Math.ceil(replay.moves.length / 2) }, (_, row) => {
                      const whiteMove = replay.moves[row * 2];
                      const blackMove = replay.moves[row * 2 + 1];
                      return <tr key={row} className="border-b border-slate-800/60 last:border-0">
                        <th scope="row" className="px-3 py-1.5 text-right text-xs font-normal tabular-nums text-slate-500">{row + 1}.</th>
                        {[whiteMove, blackMove].map((mv, moveIndex) => {
                          if (!mv) return <td key="black-empty" className="px-2 py-1.5" />;
                          const moment = moments.find((m) => m.ply === mv.ply);
                          const moveRef = { ply: mv.ply, san: mv.san, moveNumber: row + 1, side: moveIndex === 0 ? "white" as const : "black" as const, moment };
                          const active = cursor === mv.ply + 1 || (cursor === mv.ply && activeMoment?.ply === mv.ply);
                          return <td key={mv.ply} className="px-2 py-1.5">
                            <button type="button" onClick={() => goTo(mv.ply + 1)} onMouseEnter={() => setPreview({ kind: "move", ref: moveRef })} onMouseLeave={() => setPreview(null)} onFocus={() => setPreview({ kind: "move", ref: moveRef })} onBlur={() => setPreview(null)} title={moment ? `${moment.title} · preview on board` : `Preview ${mv.san} on board`}
                              aria-current={active ? "step" : undefined}
                              className={`inline-flex min-h-9 max-w-full items-center gap-1.5 rounded px-2 text-left font-mono text-sm font-normal focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-400 ${active ? "bg-slate-700/80 text-emerald-200" : "text-slate-300 hover:bg-slate-800"}`}>
                              {moment && <span aria-label="Key moment" className={`inline-block h-1.5 w-1.5 shrink-0 rounded-full ${MOMENT_COLORS[moment.moment_type]}`} />}
                              <span>{mv.san}</span>
                            </button>
                          </td>;
                        })}
                      </tr>;
                    })}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {canExplore && !exploreLine && (
            <p className="mx-auto mt-1 w-full max-w-[620px] text-xs text-slate-500 italic">
              Drag or click any piece to explore a different line. Turn on engine analysis for live evaluations and best-move arrows.
            </p>
          )}
        </div>

        {/* Analysis column */}
        <div className="flex min-w-0 flex-col gap-4">
          {status === "done" && (
            <Card className="w-full border-emerald-500/20 bg-slate-900/80 p-3 sm:p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2.5">
                  <span className="grid h-9 w-9 place-items-center rounded-lg border border-emerald-400/20 bg-emerald-400/10 text-emerald-300" aria-hidden="true"><svg className="h-5 w-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"><path d="M4 19V5m0 14h16M7 15l4-4 3 2 5-7" /></svg></span>
                  <div><CardTitle>Performance overview</CardTitle><p className="text-xs text-slate-500">Move quality, regardless of the result</p></div>
                </div>
                <span className={`pill ${resultBadgeClass(g.result)}`}>{resultLabel(g.result)}</span>
              </div>
              <div className="mt-3 grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                <section className="min-h-[208px] rounded-xl border border-slate-700/60 bg-slate-950/55 p-3" aria-label="Accuracy by game phase">
                  <div className="mb-3 flex items-center justify-between gap-2">
                    <h3 className="text-sm font-semibold text-slate-200">Accuracy by phase</h3>
                    <span className="text-xs text-slate-500">Overall {g.user_accuracy == null ? "—" : `${g.user_accuracy.toFixed(1)}%`}</span>
                  </div>
                  <div className="space-y-3">
                    {([ ["Opening", g.acc_opening], ["Middlegame", g.acc_middlegame], ["Endgame", g.acc_endgame] ] as const).map(([label, value]) => {
                      const score = value == null ? null : Math.max(0, Math.min(100, value));
                      const color = score == null ? "bg-slate-700" : score >= 75 ? "bg-emerald-400" : score >= 55 ? "bg-amber-400" : "bg-red-400";
                      return <div key={label}>
                        <div className="mb-1 flex items-center justify-between text-xs"><span className="text-slate-400">{label}</span><span className="font-semibold tabular-nums text-slate-200">{value == null ? "—" : `${value.toFixed(1)}%`}</span></div>
                        <div className="h-2 overflow-hidden rounded-full bg-slate-800"><div className={`h-full rounded-full ${color}`} style={{ width: `${score ?? 0}%` }} /></div>
                      </div>;
                    })}
                  </div>
                </section>
                <section className="min-h-[208px] rounded-xl border border-slate-700/60 bg-slate-950/55 p-3" aria-label="Move quality counts">
                  <div className="mb-3 flex items-center justify-between gap-2">
                    <h3 className="text-sm font-semibold text-slate-200">Move quality</h3>
                    <span className="text-xs text-slate-500">Your moves</span>
                  </div>
                  <div className="grid min-w-0 grid-cols-2 gap-2">
                    {([ ["Blunders", "blunder", "text-red-300"], ["Mistakes", "mistake", "text-orange-300"], ["Inaccuracies", "inaccuracy", "text-amber-300"], ["Good", "good", "text-sky-300"], ["Best", "best", "text-emerald-300"] ] as const).map(([label, kind, tone]) => {
                      const count = evals.reduce((total, move) => total + Number(move.side === userColor && classifyCpLoss(move.cp_loss)?.kind === kind), 0);
                      return <div key={kind} className="flex min-w-0 flex-col items-start gap-1 rounded-lg border border-slate-800 bg-slate-900/70 px-2.5 py-2">
                        <span className={`w-full min-w-0 whitespace-normal break-words text-xs leading-snug ${tone}`}>{label}</span><span className="text-sm font-semibold tabular-nums text-slate-100">{count}</span>
                      </div>;
                    })}
                  </div>
                  <p className="mt-3 text-xs text-slate-500">{displayMoments.length} notable positions · {g.num_moves ?? Math.floor(evals.length / 2)} moves played</p>
                </section>
              </div>
            </Card>
          )}
          <Card>
            <div className="flex items-center justify-between gap-2">
              <CardTitle>Game diagnosis</CardTitle>
              <div className="flex items-center gap-2">
                {status === "done" && (
                  <button
                    type="button"
                    className="btn btn-secondary min-h-9 px-3 py-1.5 text-xs"
                    onClick={handleRegenerate}
                    disabled={regenerate.isPending}
                    title="Ask the coach to write a fresh diagnosis"
                  >
                    {regenerate.isPending ? "Regenerating…" : "↻ Regenerate"}
                  </button>
                )}
                <button
                  type="button"
                  className="btn btn-secondary min-h-9 px-3 py-1.5 text-xs"
                  aria-expanded={diagnosisOpen}
                  aria-controls="game-diagnosis-content"
                  onClick={() => setDiagnosisOpen((open) => !open)}
                >
                  {diagnosisOpen ? "Collapse" : "Expand"} <span aria-hidden>{diagnosisOpen ? "⌃" : "⌄"}</span>
                </button>
              </div>
            </div>

            {diagnosisOpen && (
              <div id="game-diagnosis-content">
                {paragraphs.length > 0 ? (
              <div className="mt-3">
                <div className="flex flex-col gap-3">
                  {paragraphs.map((p, i) => (
                    <p
                      key={i}
                      className={`prose-app border-l-2 pl-3 ${
                        i === 0 ? "border-emerald-500/50" : "border-slate-700/60"
                      }`}
                    >
                      <MoveText
                        text={p}
                        replay={replay}
                        moments={moments}
                        onPreview={(ref) =>
                          setPreview(
                            ref
                              ? ref.moment
                                ? { kind: "moment", moment: ref.moment }
                                : { kind: "move", ref }
                              : null,
                          )
                        }
                        onSelect={jumpTo}
                      />
                    </p>
                  ))}
                </div>
                <p className="mt-3 text-xs text-slate-500 italic">
                  Hover a highlighted move to preview it on the board — click to jump there.
                </p>
                {detail.narrative?.generated_at && (
                  <p className="mt-1 text-xs text-slate-600">
                    Generated {formatDate(detail.narrative.generated_at)}
                  </p>
                )}
              </div>
            ) : (
              <div className="mt-2 flex flex-wrap items-center gap-3 text-sm text-slate-400">
                <span>Narrative unavailable — retry.</span>
                <button type="button" className="btn btn-secondary min-h-9 text-xs" onClick={handleRegenerate}>
                  Retry
                </button>
              </div>
                )}
              </div>
            )}
          </Card>

          <Card>
            <div className="flex items-center justify-between">
              <CardTitle>Eval curve</CardTitle>
              <span className="text-sm font-semibold text-slate-300 tabular-nums">
                {scoreLabel(positionEvalWhite(evals, boardCursor) ?? 0, userColor)} (your view)
              </span>
            </div>
            <div className="mt-2">
              <EvalCurve
                evals={evals}
                moments={moments}
                currentPly={cursor}
                userColor={userColor}
                onSeek={goTo}
              />
            </div>
          </Card>

          {displayMoments.length > 0 && (
            <section className="flex flex-col gap-3" aria-label="Key moments in this game">
              <div className="flex items-center justify-between gap-3">
                <CardTitle>Key moments in this game</CardTitle>
                <div className="flex shrink-0 items-center gap-2">
                  <span className="text-xs tabular-nums text-slate-500" aria-label="Key moment position">{activeMomentIndex + 1} / {displayMoments.length}</span>
                  <button type="button" className="btn btn-secondary h-9 min-h-9 w-9 rounded-full px-0" aria-label="Previous key moment" onClick={() => stepMoment(-1)} disabled={displayMoments.length < 2}>‹</button>
                  <button type="button" className="btn btn-secondary h-9 min-h-9 w-9 rounded-full px-0" aria-label="Next key moment" onClick={() => stepMoment(1)} disabled={displayMoments.length < 2}>›</button>
                </div>
              </div>
              {activeDisplayMoment && (
                <div key={activeDisplayMoment.ply} id={`moment-${activeDisplayMoment.ply}`}>
                  <MomentCard
                    gameId={g.id}
                    moment={activeDisplayMoment}
                    userColor={userColor}
                    replay={replay}
                    moments={moments}
                    onPreviewMoment={(moment) => setPreview(moment ? { kind: "moment", moment } : null)}
                    onPreviewMove={(ref) =>
                      setPreview(
                        ref
                          ? ref.moment
                            ? { kind: "moment", moment: ref.moment }
                            : { kind: "move", ref }
                          : null,
                      )
                    }
                    onSelectMove={jumpTo}
                    onShowOnBoard={(moment) => goTo(moment.ply)}
                    onTrainConcept={(tag) => navigate(`/train?concept=${encodeURIComponent(tag)}`)}
                  />
                </div>
              )}
            </section>
          )}

        </div>
      </div>
    </div>
  );
}

function MoveExplanationPanel({
  gameId,
  ply,
  replay,
  moments,
  onPreview,
  onSelect,
}: {
  gameId: string;
  ply: number;
  replay: GameReplay;
  moments: Moment[];
  onPreview: (ref: MoveRef | null) => void;
  onSelect: (ref: MoveRef) => void;
}) {
  const [requestedPly, setRequestedPly] = useState<number | null>(null);
  const requested = requestedPly === ply;
  const explanation = useGameMoveExplanation(gameId, ply, requested);

  return (
    <>
      <button
        type="button"
        className="ai-explain-button btn min-h-10 gap-2 px-3 py-1.5 text-xs"
        onClick={() => {
          if (explanation.isError && requested) void explanation.refetch();
          else setRequestedPly(ply);
        }}
        disabled={explanation.isFetching}
        aria-label="Explain selected move with AI"
      >
        <svg aria-hidden="true" className="h-4 w-4 shrink-0" viewBox="0 0 24 24" fill="currentColor">
          <path d="M12 2.8 14.7 9.3 21.2 12l-6.5 2.7L12 21.2l-2.7-6.5L2.8 12l6.5-2.7L12 2.8Zm7.1 13.1.9 2.1 2.1.9-2.1.9-.9 2.1-.9-2.1-2.1-.9 2.1-.9.9-2.1Z" />
        </svg>
        Explain move
      </button>
      {requested && (
        <div className="mt-2 w-full rounded-lg border border-sky-500/20 bg-sky-500/5 px-3 py-2 text-sm leading-6 text-slate-200" aria-live="polite">
          <p className="mb-1 text-xs font-semibold uppercase tracking-wide text-sky-300">Why this move?</p>
          {explanation.isFetching && <span className="text-slate-400">Building a concise explanation from the position and evaluation…</span>}
          {explanation.isError && <span className="text-amber-200">Could not explain this move. Use the button to retry.</span>}
          {explanation.data && <>
            <p><MoveText text={explanation.data.explanation} replay={replay} moments={moments} onPreview={onPreview} onSelect={onSelect} /></p>
            <AnalysisReportButton gameId={gameId} ply={ply} explanation={explanation.data.explanation} />
          </>}
        </div>
      )}
    </>
  );
}
