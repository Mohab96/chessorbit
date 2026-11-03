/**
 * Documentary mode (spec §5.4): full-screen guided replay at 1.2 s/move that
 * auto-pauses at every critical moment. The story is told as a deck of cards —
 * kickoff, chapter cards and turning-point cards — that advance one after
 * another as the board replays the game. Every highlighted move mention in the
 * cards previews on hover and jumps the board on click.
 */
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import type { Moment } from "../api/types";
import { useGame } from "../api/hooks";
import { ApiError, errorMessage } from "../api/errors";
import { BoardView, type BoardBadge } from "../components/BoardView";
import { EvalBar } from "../components/EvalBar";
import { ConceptPill } from "../components/ConceptPill";
import { VariationPanel } from "../components/VariationPanel";
import { MoveProse, MoveText } from "../components/MoveText";
import { EmptyState, ErrorNotice, LoadingBlock, Spinner } from "../components/ui";
import { ThemeToggle } from "../components/ThemeToggle";
import { parseUci, positionEvalWhite, positionForCursor, replayGame } from "../lib/chess";
import { useBoardInput } from "../lib/boardInput";
import { lastMoveCpLoss, useExploration } from "../lib/exploration";
import { classifyCpLoss } from "../lib/moveQuality";
import { eventTypeLabel, momentTypeBadgeClass, momentTypeLabel } from "../lib/concepts";
import { completedMovesForPly, formatClock, resultLabel, totalMovesForPlyCount } from "../lib/format";
import type { MoveRef } from "../lib/moveRefs";
import { buildStoryBeats, type StoryBeat } from "../lib/story";

const BASE_MS_PER_MOVE = 1200;

export function DocumentaryPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const game = useGame(id);

  const [cursor, setCursor] = useState(0);
  const [playing, setPlaying] = useState(true);
  const [speed, setSpeed] = useState(1);
  const [pausedAtMoment, setPausedAtMoment] = useState<Moment | null>(null);
  const [ended, setEnded] = useState(false);
  const [pulse, setPulse] = useState(false);
  const [preview, setPreview] = useState<MoveRef | null>(null);
  const acknowledgedRef = useRef<Set<number>>(new Set());
  const passedBoxRef = useRef<HTMLDivElement | null>(null);
  // On desktop the board fills its half instead of floating in a void: it is
  // capped by the column's height (minus the move caption) as well as its width.
  // A callback ref, because the column only mounts once the game loads.
  const [boardColumnEl, setBoardColumnEl] = useState<HTMLDivElement | null>(null);
  const [boardMax, setBoardMax] = useState(620);

  const evals = game.data?.evals ?? [];
  const moments = game.data?.moments ?? [];
  const replay = useMemo(() => replayGame(evals), [evals]);
  const lastCursor = Math.max(0, replay.fens.length - 1);
  const userColor = game.data?.game.player_color ?? "white";

  const moveByPly = useMemo(() => new Map(replay.moves.map((m) => [m.ply, m])), [replay]);
  const activeMoment = pausedAtMoment;

  // Live line explorer: any legal move on the board branches off the game
  // (picking a piece pauses playback first, see onSelect below).
  const explore = useExploration();
  const exploreLine = explore.line;
  const stopExplore = explore.stop;
  const popExplore = explore.pop;

  // While a line is being explored, card previews stay out of the board's way.
  const effectivePreview = exploreLine ? null : preview;
  const boardCursor = effectivePreview ? Math.min(effectivePreview.ply, lastCursor) : cursor;
  const gameFen = positionForCursor(replay.fens, boardCursor);
  const displayedFen = explore.currentFen ?? gameFen;
  const canExplore = game.data?.game.analysis_status === "done" && evals.length > 0;

  const handlePlay = (from: string, to: string, promotion?: string): boolean => {
    if (!canExplore) return false;
    setPlaying(false);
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
    onSelect: () => setPlaying(false),
  });

  const beats = useMemo(
    () => buildStoryBeats(game.data?.narrative?.text, evals, moments),
    [game.data?.narrative?.text, evals, moments],
  );

  // The visible card: the paused moment wins; otherwise the newest non-moment
  // card whose beat has already started. Acknowledged moment cards become
  // compact "passed" chips.
  const activeIdx = useMemo(() => {
    if (pausedAtMoment) {
      const i = beats.findIndex((b) => b.kind === "moment" && b.moment?.ply === pausedAtMoment.ply);
      if (i >= 0) return i;
    }
    let idx = 0;
    for (let i = 0; i < beats.length; i++) {
      const b = beats[i];
      if (b.kind === "moment") continue;
      if (b.atPly <= cursor) idx = i;
    }
    return idx;
  }, [beats, cursor, pausedAtMoment]);

  // ---- seeking ------------------------------------------------------------
  // Landing on a critical moment's ply always surfaces its card — whether the
  // user scrubbed, stepped with the arrows, or hit "skip to next moment".
  const seekTo = useCallback(
    (ply: number) => {
      const target = Math.max(0, Math.min(ply, lastCursor));
      stopExplore();
      setPreview(null);
      setEnded(false);
      setPausedAtMoment(moments.find((m) => m.ply === target) ?? null);
      setCursor(target);
    },
    [lastCursor, moments, stopExplore],
  );

  const continuePlayback = useCallback(() => {
    stopExplore();
    if (pausedAtMoment) acknowledgedRef.current.add(pausedAtMoment.ply);
    setPausedAtMoment(null);
    setEnded(false);
    setPlaying(true);
    // Play the acknowledged moment's move right away for momentum.
    setCursor((c) => Math.min(lastCursor, c + 1));
  }, [pausedAtMoment, lastCursor, stopExplore]);

  // Size the board to fill its half on desktop (capped so the move caption still
  // fits below it) instead of leaving a void around a fixed-size square.
  useEffect(() => {
    const el = boardColumnEl;
    if (!el) return;
    const mq = window.matchMedia("(min-width: 1024px)");
    const measure = () => {
      if (!mq.matches) {
        setBoardMax(620);
        return;
      }
      const byHeight = Math.min(800, el.clientHeight - 96);
      const byWidth = el.clientWidth - 24;
      setBoardMax(Math.max(360, Math.min(byHeight, byWidth)));
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    mq.addEventListener("change", measure);
    return () => {
      ro.disconnect();
      mq.removeEventListener("change", measure);
    };
  }, [boardColumnEl]);

  // ---- playback loop ------------------------------------------------------
  useEffect(() => {
    if (!playing || pausedAtMoment || ended) return;
    if (cursor >= lastCursor) {
      const t = window.setTimeout(() => setEnded(true), 900);
      return () => window.clearTimeout(t);
    }
    // Pause *before* playing a critical moment's move.
    const upcoming = moments.find((m) => m.ply === cursor);
    if (upcoming && !acknowledgedRef.current.has(upcoming.ply)) {
      setPausedAtMoment(upcoming);
      return;
    }
    const t = window.setTimeout(
      () => setCursor((c) => Math.min(lastCursor, c + 1)),
      BASE_MS_PER_MOVE / speed,
    );
    return () => window.clearTimeout(t);
  }, [playing, pausedAtMoment, ended, cursor, lastCursor, speed, moments]);

  // Pulse the highlighted squares while paused at a moment.
  useEffect(() => {
    if (!pausedAtMoment) return;
    const t = window.setInterval(() => setPulse((p) => !p), 700);
    return () => window.clearInterval(t);
  }, [pausedAtMoment]);

  // Keep the latest passed card in view.
  const passedCount = activeIdx;
  useEffect(() => {
    const box = passedBoxRef.current;
    if (box) box.scrollTop = box.scrollHeight;
  }, [passedCount]);

  // Keyboard: space toggles playback (or continues a paused moment), arrows step.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === " ") {
        e.preventDefault();
        if (pausedAtMoment) {
          continuePlayback();
        } else {
          stopExplore();
          setPlaying((p) => !p);
        }
      } else if (e.key === "ArrowRight") {
        if (exploreLine) return;
        seekTo(cursor + 1);
      } else if (e.key === "ArrowLeft") {
        if (exploreLine) {
          popExplore();
          return;
        }
        seekTo(cursor - 1);
      } else if (e.key === "Escape") {
        // Escape leaves the film: back to the review page.
        stopExplore();
        setPlaying(false);
        navigate(`/games/${id}`);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [continuePlayback, cursor, pausedAtMoment, seekTo, exploreLine, stopExplore, popExplore, navigate, id]);

  const skipToNextMoment = () => {
    const next = moments
      .map((m) => m.ply)
      .filter((p) => p > cursor || p === cursor)
      .sort((a, b) => a - b)[0];
    if (next === undefined) {
      stopExplore();
      setPreview(null);
      setPausedAtMoment(null);
      setEnded(false);
      setCursor(lastCursor);
      return;
    }
    seekTo(next);
  };

  /** Jump to a story card (progress rail / passed chips). */
  const jumpToBeat = (b: StoryBeat) => {
    stopExplore();
    setPreview(null);
    setEnded(false);
    if (b.kind === "moment" && b.moment) {
      setPausedAtMoment(b.moment);
      setCursor(Math.min(b.moment.ply, lastCursor));
      return;
    }
    setPausedAtMoment(null);
    setCursor(Math.min(Math.max(1, b.atPly), lastCursor));
  };

  /** Click on a move mention inside a card: jump there (moments pause). */
  const jumpToMoveRef = (ref: MoveRef) => {
    stopExplore();
    setPreview(null);
    setEnded(false);
    if (ref.moment) {
      setPausedAtMoment(ref.moment);
      setCursor(Math.min(ref.moment.ply, lastCursor));
    } else {
      setPlaying(false);
      setCursor(Math.min(lastCursor, ref.ply + 1));
    }
  };

  // ---- states -------------------------------------------------------------
  if (game.isLoading) return <LoadingBlock label="Loading documentary…" />;
  if (game.isError) {
    const notFound = game.error instanceof ApiError && game.error.status === 404;
    return (
      <div className="p-6">
        {notFound ? (
          <EmptyState title="Game not found" />
        ) : (
          <ErrorNotice
            message={`Could not load this game: ${errorMessage(game.error)}`}
            onRetry={() => game.refetch()}
          />
        )}
      </div>
    );
  }
  const detail = game.data;
  if (!detail) return null;
  if (detail.game.analysis_status !== "done" || evals.length === 0) {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-4 p-6 text-center">
        <Spinner className="h-6 w-6" />
        <p className="text-slate-300">
          {detail.game.analysis_status === "failed"
            ? "This game failed to analyze — retry it from the review page."
            : "This game is still being analyzed. The documentary appears when it's ready."}
        </p>
        <Link className="btn btn-primary" to={`/games/${detail.game.id}`}>
          Back to review
        </Link>
      </div>
    );
  }

  const g = detail.game;
  const activeBeat = beats[activeIdx] ?? beats[0];
  const passedBeats = beats.slice(0, activeIdx);

  const exploredLast =
    exploreLine && exploreLine.moves.length > 0
      ? exploreLine.moves[exploreLine.moves.length - 1]
      : null;

  // Board highlighting: before a moment's move -> best-move arrow + squares;
  // while exploring -> the last played move of the reader's own line.
  const highlightSquares: Record<string, string> = {};
  const arrows: { from: string; to: string; color?: string }[] = [];
  const showMomentVisual = (m: Moment, animate: boolean) => {
    const best = parseUci(m.best_move_uci);
    const played = moveByPly.get(m.ply);
    const greenA = animate ? (pulse ? 0.55 : 0.3) : 0.4;
    const redA = animate ? (pulse ? 0.55 : 0.3) : 0.4;
    if (best) {
      arrows.push({ from: best.from, to: best.to, color: "#22c55e" });
      highlightSquares[best.from] = `rgba(34,197,94,${greenA})`;
      highlightSquares[best.to] = `rgba(34,197,94,${greenA + 0.1})`;
    }
    if (played) {
      highlightSquares[played.from] = `rgba(239,68,68,${redA})`;
      highlightSquares[played.to] = `rgba(239,68,68,${redA + 0.1})`;
    }
  };

  if (exploredLast) {
    highlightSquares[exploredLast.from] = "rgba(167,139,250,0.35)";
    highlightSquares[exploredLast.to] = "rgba(167,139,250,0.5)";
  } else if (effectivePreview?.moment) {
    showMomentVisual(effectivePreview.moment, false);
  } else if (effectivePreview) {
    const mv = moveByPly.get(effectivePreview.ply);
    if (mv) {
      arrows.push({ from: mv.from, to: mv.to, color: "#38bdf8" });
      highlightSquares[mv.from] = "rgba(56,189,248,0.35)";
      highlightSquares[mv.to] = "rgba(56,189,248,0.5)";
    }
  } else if (activeMoment) {
    showMomentVisual(activeMoment, true);
  }
  if (exploredLast && explore.bestMove) {
    arrows.push({ from: explore.bestMove.from, to: explore.bestMove.to, color: "#3fb950" });
  }

  // The move-quality badge rides on the piece that just moved on the board
  // (??/?/?! /✓/★) — it appears the moment the move itself has played, never
  // before it is on the board.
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
    : positionEvalWhite(evals, boardCursor);

  const snippetOf = (b: StoryBeat): string => {
    if (b.kind === "moment") return b.moment?.title ?? "";
    if (b.kind === "intro") return g.opening_name ?? "";
    return b.lines[0] ?? "";
  };

  // The active card's content.
  let activeCard: ReactNode = null;
  if (activeBeat.kind === "intro") {
    activeCard = (
      <>
        <p className="text-xs font-semibold tracking-widest text-emerald-400 uppercase">Kickoff</p>
        <h2 className="mt-1 text-lg font-semibold text-slate-50">
          {g.opponent_username ?? "Opponent"} vs you
        </h2>
        <p className="mt-1 text-sm text-slate-400">
          {g.opening_name ?? "Unknown opening"}
          {g.eco_code ? ` (${g.eco_code})` : ""}
        </p>
        <div className="mt-4 grid grid-cols-2 gap-2">
          {[
            ["You played", userColor === "white" ? "White" : "Black"],
            ["Result", resultLabel(g.result)],
            ["Moves", String(g.num_moves ?? evals.length)],
            ["Time control", g.time_control ?? "—"],
          ].map(([label, value]) => (
            <div key={label} className="rounded-lg border border-slate-800 bg-slate-950/50 p-2.5">
              <p className="text-xs text-slate-500">{label}</p>
              <p className="text-base font-semibold text-slate-50 tabular-nums">{value}</p>
            </div>
          ))}
        </div>
        <p className="mt-4 text-base leading-[1.75] text-slate-300">
          Press play and the game tells its own story. The board replays every move while the
          cards ahead hold each turning point — hover a highlighted move to see it, click to jump
          there.
        </p>
      </>
    );
  } else if (activeBeat.kind === "text") {
    activeCard = (
      <>
        <p className="text-xs font-semibold tracking-widest text-emerald-400 uppercase">
          {activeBeat.title}
        </p>
        <div className="mt-3 flex flex-col gap-3">
          {activeBeat.lines.map((line, i) => (
            <p key={i} className="prose-app">
              <MoveText
                text={line}
                replay={replay}
                moments={moments}
                onPreview={setPreview}
                onSelect={jumpToMoveRef}
              />
            </p>
          ))}
        </div>
      </>
    );
  } else if (activeBeat.moment) {
    const m = activeBeat.moment;
    activeCard = (
      <>
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="text-lg font-semibold text-slate-50">
            Critical moment — Move {m.move_number}
          </h2>
          <span className={`pill ${momentTypeBadgeClass(m.moment_type)}`}>
            {momentTypeLabel(m.moment_type)}
          </span>
          <span className="pill border-slate-700 bg-slate-800 text-slate-300">{eventTypeLabel(m.event_type)}</span>
          <span className={`ml-auto text-xs font-semibold ${m.event_type === "success" ? "text-emerald-400" : "text-red-400"}`}>
            {m.event_type === "success" ? "+" : "−"}{((m.event_type === "success" ? m.eval_impact : m.cp_loss) / 100).toFixed(1)} pawns
          </span>
        </div>

        {m.commentary && (
          <div className="mt-3 rounded-lg border-l-2 border-amber-400/70 bg-slate-950/60 px-3 py-2.5">
            <p className="text-xs font-semibold tracking-wide text-amber-300/90 uppercase">
              Commentary
            </p>
            <p className="prose-app mt-1">
              <MoveText
                text={m.commentary}
                replay={replay}
                moments={moments}
                onPreview={setPreview}
                onSelect={jumpToMoveRef}
              />
            </p>
          </div>
        )}

        <div className="mt-3 rounded-lg border border-red-500/25 bg-red-500/10 p-3 text-sm text-red-100">
          <p className="text-xs font-semibold tracking-wide text-red-300 uppercase">
            What happened
          </p>
          <p className="mt-1">
            You played <span className="font-mono font-semibold">{m.played_move_san ?? "—"}</span>{" "}
            — {m.title}
          </p>
          {m.under_time_pressure && m.clock_seconds != null && (
            <p className="mt-1 text-xs text-red-200/80">
              ⏱ {formatClock(m.clock_seconds)} left on the clock
            </p>
          )}
        </div>

        <div className="mt-2 rounded-lg border border-emerald-500/25 bg-emerald-500/10 p-3 text-sm text-emerald-100">
          <p className="text-xs font-semibold tracking-wide text-emerald-300 uppercase">
            What to play instead
          </p>
          <p className="mt-1">
            <span className="font-mono font-semibold">{m.best_move_san ?? "—"}</span> — see the
            green arrow on the board.{" "}
            <MoveProse
              text={m.explanation.replace(/^You played [^\s]+\s*\.\s*/, "")}
              replay={replay}
              moments={moments}
              onPreview={setPreview}
              onSelect={jumpToMoveRef}
            />
          </p>
        </div>

        <div className="mt-3 flex flex-wrap items-center gap-2">
          <ConceptPill tag={m.tag} onClick={(tag) => navigate(`/train?concept=${encodeURIComponent(tag)}`)} />
          <span className="text-xs text-slate-400">{eventTypeLabel(m.event_type)}</span>
        </div>

        <div className="mt-4 flex flex-wrap gap-2">
          <button type="button" className="btn btn-primary flex-1" onClick={continuePlayback}>
            Continue
          </button>
          <button
            type="button"
            className="btn btn-secondary flex-1"
            onClick={() => {
              navigate(`/train?concept=${encodeURIComponent(m.tag)}`);
            }}
          >
            Train this
          </button>
        </div>
      </>
    );
  }

  return (
    <div className="flex min-h-screen flex-col bg-slate-950 lg:h-screen lg:overflow-hidden">
      {/* Top bar */}
      <header className="flex items-center gap-3 border-b border-slate-800 px-4 py-2">
        <button
          type="button"
          aria-label="Exit documentary"
          title="Exit documentary (Esc)"
          className="btn btn-secondary min-h-11 w-11 p-0 text-lg"
          onClick={() => navigate(`/games/${g.id}`)}
        >
          ×
        </button>
        <div className="min-w-0">
          <p className="truncate text-sm font-medium text-slate-100">
            {g.opponent_username ?? "opponent"} vs you · {g.opening_name ?? "Unknown"} (
            {g.eco_code ?? "—"})
          </p>
          <p className="text-xs italic text-slate-500">
            {completedMovesForPly(Math.min(cursor, lastCursor))} / {totalMovesForPlyCount(lastCursor)} full moves completed ·{" "}
            {pausedAtMoment ? "paused at a critical moment" : playing ? "playing" : "paused"}
          </p>
        </div>
        <span className="ml-auto hidden text-xs text-slate-500 sm:block">Documentary mode</span>
        <ThemeToggle />
      </header>

      {/* Body */}
      <div className="relative flex min-h-0 flex-1 flex-col gap-3 px-4 py-3 lg:flex-row lg:items-stretch">
        {/* Board column */}
        <div
          ref={setBoardColumnEl}
          className="flex min-w-0 flex-col items-center gap-2 lg:flex-1 lg:justify-center"
        >
          <div className="w-full" style={{ maxWidth: boardMax + 44 }}>
            <div className="flex items-stretch gap-2">
              <EvalBar
                evalWhite={displayedEvalWhite}
                orientation={userColor}
                className="w-4 shrink-0"
              />
              <div className="min-w-0 flex-1">
                <BoardView
                  fen={displayedFen}
                  orientation={userColor}
                  interactive={canExplore}
                  arrows={arrows}
                  highlightSquares={{ ...highlightSquares, ...boardInput.highlights }}
                  badges={badges}
                  onMove={handlePlay}
                  onSquareClick={boardInput.onSquareClick}
                  maxWidth={boardMax}
                />
              </div>
            </div>
          </div>
          {exploreLine ? (
            <div className="w-full" style={{ maxWidth: boardMax + 44 }}>
              <VariationPanel
                line={exploreLine}
                evalWhite={explore.currentEvalWhite}
                bestMove={explore.bestMove}
                evalPending={explore.evalPending}
                evalFailed={explore.evalFailed}
                userColor={userColor}
                onPlayBest={(move) => handlePlay(move.from, move.to, move.promotion)}
                onBack={stopExplore}
                backLabel="Back to game"
              />
            </div>
          ) : preview && preview.moment ? (
            <div
              className="w-full rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-sm text-amber-100"
              style={{ maxWidth: boardMax + 44 }}
            >
              Critical moment, move {preview.moment.move_number}: you played{" "}
              <span className="font-mono font-semibold">{preview.moment.played_move_san}</span> —
              best was{" "}
              <span className="font-mono font-semibold">{preview.moment.best_move_san}</span>{" "}
              (green arrow).
            </div>
          ) : preview ? (
            <div
              className="flex w-full flex-wrap items-center gap-2 rounded-lg border border-sky-500/30 bg-sky-500/10 px-3 py-2 text-sm text-sky-100"
              style={{ maxWidth: boardMax + 44 }}
            >
              <span className="font-mono font-semibold">{preview.san}</span>
              <span className="text-sky-200/80">
                move {preview.moveNumber} — click the move in the card to jump here
              </span>
            </div>
          ) : activeMoment ? (
            <div
              className="w-full rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-2 text-sm text-emerald-100"
              style={{ maxWidth: boardMax + 44 }}
            >
              Move {activeMoment.move_number}: you played{" "}
              <span className="font-mono font-semibold">{activeMoment.played_move_san}</span> — best
              was <span className="font-mono font-semibold">{activeMoment.best_move_san}</span>{" "}
              (green arrow).
            </div>
          ) : null}
        </div>

        {/* Story deck column */}
        <aside className="flex min-h-0 w-full flex-col gap-2 lg:w-[460px] lg:shrink-0 xl:w-[540px]">
          {/* Progress rail */}
          <div className="flex shrink-0 items-center gap-3">
            <span className="text-xs font-semibold tracking-wide text-slate-500 uppercase">
              Card {activeIdx + 1} / {beats.length}
            </span>
            <div className="flex flex-1 items-center gap-1">
              {beats.map((b, i) => (
                <button
                  key={b.id}
                  type="button"
                  title={b.title}
                  aria-label={`Go to card ${i + 1}: ${b.title}`}
                  onClick={() => jumpToBeat(b)}
                  className={`h-2 flex-1 rounded-full transition-colors ${
                    i === activeIdx
                      ? "bg-emerald-400"
                      : i < activeIdx
                        ? "bg-emerald-600/70 hover:bg-emerald-500"
                        : "bg-slate-700 hover:bg-slate-600"
                  }`}
                />
              ))}
            </div>
          </div>

          {/* Passed cards — compact chips behind the active one */}
          {passedBeats.length > 0 && (
            <div
              ref={passedBoxRef}
              className="thin-scroll flex max-h-28 shrink-0 flex-col gap-1.5 overflow-y-auto pr-1 lg:max-h-44"
            >
              {passedBeats.map((b) => (
                <button
                  key={b.id}
                  type="button"
                  onClick={() => jumpToBeat(b)}
                  className="flex items-center gap-2 rounded-lg border border-slate-800 bg-slate-900/40 px-3 py-2 text-left text-xs transition-colors hover:border-slate-600 hover:bg-slate-800/60"
                >
                  <span
                    aria-hidden
                    className={`h-1.5 w-1.5 shrink-0 rounded-full ${
                      b.kind === "moment" ? "bg-red-400" : "bg-slate-500"
                    }`}
                  />
                  <span className="shrink-0 font-semibold text-slate-200">{b.title}</span>
                  <span className="min-w-0 truncate text-slate-500">{snippetOf(b)}</span>
                </button>
              ))}
            </div>
          )}

          {/* Active card */}
          <div key={activeBeat.id} className="animate-card-in flex min-h-0 flex-1 flex-col">
            <div className="thin-scroll flex min-h-0 flex-1 flex-col overflow-y-auto rounded-2xl border border-slate-700/70 bg-slate-900/80 p-4 shadow-xl shadow-black/40">
              {activeCard}
            </div>
          </div>
        </aside>

        {/* End screen */}
        {ended && !activeMoment && (
          <div className="absolute inset-0 z-40 flex items-start justify-center overflow-y-auto bg-slate-950/85 p-4 pt-10 backdrop-blur-sm">
            <div className="animate-card-in w-full max-w-lg rounded-2xl border border-slate-700 bg-slate-900 p-5">
              <h2 className="text-xl font-bold tracking-tight text-slate-50">Full time 🏁</h2>
              <p className="mt-1 text-sm text-slate-400">
                {g.result === "win"
                  ? "You won this one."
                  : g.result === "loss"
                    ? "You lost this one."
                    : "Drawn game."}{" "}
                {moments.length > 0
                  ? `${moments.length} critical moment${moments.length === 1 ? "" : "s"} decided this game.`
                  : "No critical moments — a clean game."}
              </p>

              <ol className="mt-4 flex flex-col gap-2">
                {moments.map((m) => (
                  <li
                    key={m.ply}
                    className="rounded-lg border border-slate-800 bg-slate-950/60 p-3 text-sm"
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-semibold text-slate-100">Move {m.move_number}</span>
                      <span className={`pill ${momentTypeBadgeClass(m.moment_type)}`}>
                        {momentTypeLabel(m.moment_type)}
                      </span>
                      <span className="pill border-slate-700 bg-slate-800 text-slate-300">
                        {eventTypeLabel(m.event_type)}
                      </span>
                      <span className={`ml-auto text-xs font-semibold tabular-nums ${m.event_type === "success" ? "text-emerald-400" : "text-red-400"}`}>
                        {m.event_type === "success" ? "+" : "−"}{((m.event_type === "success" ? m.eval_impact : m.cp_loss) / 100).toFixed(1)} pawns
                      </span>
                    </div>
                    <p className="mt-1 text-slate-300">{m.title}</p>
                    <div className="mt-2 flex flex-wrap items-center gap-2">
                      <ConceptPill tag={m.tag} onClick={(tag) => navigate(`/train?concept=${encodeURIComponent(tag)}`)} />
                      <span className="text-xs text-slate-400">{eventTypeLabel(m.event_type)}</span>
                    </div>
                  </li>
                ))}
              </ol>

              <div className="mt-5 flex flex-wrap gap-2">
                <button
                  type="button"
                  className="btn btn-primary flex-1"
                  onClick={() => navigate("/dashboard")}
                >
                  See your weakness profile
                </button>
                <button
                  type="button"
                  className="btn btn-secondary"
                  onClick={() => {
                    acknowledgedRef.current.clear();
                    stopExplore();
                    setPreview(null);
                    setCursor(0);
                    setEnded(false);
                    setPlaying(true);
                  }}
                >
                  Watch again
                </button>
                <button
                  type="button"
                  className="btn btn-ghost"
                  onClick={() => navigate(`/games/${g.id}`)}
                >
                  Exit
                </button>
              </div>
            </div>
          </div>
        )}
      </div>

      {/* Controls bar (thumb-reachable) */}
      <footer className="border-t border-slate-800 px-4 pt-2 pb-[max(0.5rem,env(safe-area-inset-bottom))]">
        <div className="mx-auto flex w-full max-w-[640px] flex-col gap-2">
          <input
            type="range"
            min={0}
            max={lastCursor}
            value={Math.min(cursor, lastCursor)}
            aria-label="Documentary progress"
            className="h-11 w-full accent-emerald-500"
            onChange={(e) => {
              seekTo(Number(e.target.value));
            }}
          />
          <div className="flex items-center justify-between gap-2">
            <button
              type="button"
              aria-label={pausedAtMoment ? "Continue playback" : playing ? "Pause" : "Play"}
              className="btn btn-secondary min-h-11 w-14 p-0 text-lg"
              onClick={() => {
                stopExplore();
                setEnded(false);
                if (pausedAtMoment) {
                  continuePlayback();
                } else {
                  setPlaying((p) => !p);
                }
              }}
            >
              {pausedAtMoment ? "▶" : playing ? "❚❚" : "▶"}
            </button>

            <div className="flex items-center gap-1" role="group" aria-label="Playback speed">
              {[0.5, 1, 2].map((s) => (
                <button
                  key={s}
                  type="button"
                  onClick={() => setSpeed(s)}
                  className={`min-h-11 rounded-lg px-3 text-xs font-medium ${
                    speed === s
                      ? "bg-slate-800 text-emerald-300"
                      : "text-slate-400 hover:bg-slate-800/60 hover:text-slate-200"
                  }`}
                >
                  {s}×
                </button>
              ))}
            </div>

            <button
              type="button"
              aria-label="Skip to next moment"
              className="btn btn-secondary min-h-11 w-14 p-0 text-lg"
              onClick={skipToNextMoment}
            >
              ⏭
            </button>
          </div>
        </div>
      </footer>
    </div>
  );
}
