import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import { useGame, useMe, useRegenerateNarrative, useRetryAnalysis } from "../api/hooks";
import { ApiError, errorMessage } from "../api/errors";
import type { Moment } from "../api/types";
import { BoardView, type BoardBadge } from "../components/BoardView";
import { EvalBar } from "../components/EvalBar";
import { EvalCurve } from "../components/EvalCurve";
import { MomentCard } from "../components/MomentCard";
import { MoveText } from "../components/MoveText";
import { ConceptPill } from "../components/ConceptPill";
import {
  Card,
  CardTitle,
  EmptyState,
  ErrorNotice,
  LoadingBlock,
  PageHeader,
  Spinner,
} from "../components/ui";
import { useToast } from "../components/Toast";
import { documentaryMinutes, parseUci, positionEvalWhite, positionForCursor, replayGame, scoreLabel } from "../lib/chess";
import { useBoardInput } from "../lib/boardInput";
import { lastMoveCpLoss, useExploration } from "../lib/exploration";
import { classifyCpLoss } from "../lib/moveQuality";
import type { MoveRef } from "../lib/moveRefs";
import { formatClock, formatDate, resultBadgeClass, resultLabel, timeClassLabel } from "../lib/format";

const MOMENT_COLORS = {
  tactical: "bg-red-500",
  strategic: "bg-orange-500",
  time_pressure: "bg-blue-500",
  opening: "bg-purple-500",
} as const;

/** What the board is temporarily showing while the reader explores the text. */
type Preview = { kind: "moment"; moment: Moment } | { kind: "move"; ref: MoveRef } | null;

/** "Move 12: you played Rd8 — a6 was the move" framing for each mistake. */
function mistakeFixSentence(m: Moment): string {
  const takeaway: Record<string, string> = {
    pin: "it stops the pin before it lands.",
    fork: "it keeps your pieces defended and out of fork range.",
    "hanging piece": "it leaves nothing hanging to grab.",
    "back rank weakness": "it gives the king air before the back rank gets overloaded.",
    "king safety": "it tucks the king away before the attack lands.",
    outpost: "it plants a piece on a square the pawns can never chase it from.",
    "trapped piece": "it keeps an escape square open for the piece.",
    "rook activation": "it brings the rook into the game on the open file.",
    "missed mate": "it was the forced mate.",
    "tempo loss": "it develops with tempo instead of drifting.",
    "development lag": "it finishes development before the fight starts.",
    "time pressure": "you had enough time to look once more before committing.",
    "pawns: isolated": "it keeps the pawn structure connected.",
    "pawns: doubled": "it avoids doubling the pawns.",
    "pawns: backward": "it keeps the pawns defending each other.",
  };
  const tags = [...(m.concept_tags ?? []), m.primary_tag ?? ""].map((t) => t.toLowerCase());
  const fix = tags.map((t) => takeaway[t]).find(Boolean);
  return fix ?? "it keeps the position under control.";
}

export function GameReviewPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { push } = useToast();
  const me = useMe();
  const game = useGame(id);
  const retry = useRetryAnalysis(id ?? "");
  const regenerate = useRegenerateNarrative(id ?? "");

  const [cursor, setCursor] = useState(0);
  const [preview, setPreview] = useState<Preview>(null);
  const [searchParams] = useSearchParams();
  const deepLinkRaw = searchParams.get("ply");
  const deepLinkPly =
    deepLinkRaw != null && Number.isInteger(Number(deepLinkRaw)) && Number(deepLinkRaw) >= 0
      ? Number(deepLinkRaw)
      : null;

  const evals = game.data?.evals ?? [];
  const moments = game.data?.moments ?? [];
  const replay = useMemo(() => replayGame(evals), [evals]);
  const moveByPly = useMemo(() => new Map(replay.moves.map((m) => [m.ply, m])), [replay]);

  // Live line explorer: any legal move on the board branches off the game.
  const explore = useExploration();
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

  // The move-quality badge rides on the piece that just moved (or the one a
  // previewed moment is about to judge): ?? blunder, ? mistake, ?! inaccuracy,
  // ★ best, ✓ good.
  const badges: Record<string, BoardBadge> = {};
  const addBadge = (ply: number, cpLoss: number | null | undefined) => {
    const mv = moveByPly.get(ply);
    const quality = classifyCpLoss(cpLoss);
    if (mv && quality) badges[mv.to] = { glyph: quality.glyph, className: quality.className };
  };
  if (exploredLast) {
    const quality = classifyCpLoss(lastMoveCpLoss(exploreLine));
    if (quality) badges[exploredLast.to] = { glyph: quality.glyph, className: quality.className };
  } else if (effectivePreview?.kind === "moment") {
    addBadge(
      effectivePreview.moment.ply,
      evals[effectivePreview.moment.ply]?.cp_loss ?? effectivePreview.moment.cp_loss,
    );
  } else if (effectivePreview?.kind === "move") {
    addBadge(effectivePreview.ref.ply, evals[effectivePreview.ref.ply]?.cp_loss);
  } else if (activeMoment) {
    addBadge(activeMoment.ply, activeMoment.cp_loss);
  } else if (cursor > 0) {
    addBadge(cursor - 1, evals[cursor - 1]?.cp_loss);
  }

  // The bar shows the stored mainline verdict, or the live engine's while the
  // reader explores a line of their own.
  const displayedEvalWhite = exploreLine
    ? exploredLast
      ? exploredLast.evalWhiteAfter
      : exploreLine.baseEvalWhite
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

  // Concept tags grouped across this game's moments: the diagnosis block
  // frames each repeat-offence with one concrete position to look at.
  const mistakeGroups = (() => {
    const groups = new Map<string, { tag: string; count: number; cost: number; worst: Moment }>();
    for (const m of moments) {
      const tags = new Set([...(m.concept_tags ?? []), ...(m.primary_tag ? [m.primary_tag] : [])]);
      for (const tag of tags) {
        const g = groups.get(tag) ?? { tag, count: 0, cost: 0, worst: m };
        g.count += 1;
        g.cost += m.cp_loss;
        if (m.cp_loss > g.worst.cp_loss) g.worst = m;
        groups.set(tag, g);
      }
    }
    return [...groups.values()].sort((a, b) => b.cost - a.cost).slice(0, 4);
  })();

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
      onSuccess: () => push("Re-analysis queued — hang tight.", "success"),
      onError: (err) => push(`Retry failed: ${errorMessage(err)}`, "error"),
    });
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <Link className="btn btn-ghost min-h-9 px-2.5 py-1 text-sm" to="/games">
          ← All games
        </Link>
        {status === "done" && (
          <button
            type="button"
            className="btn btn-primary ml-auto text-xs"
            onClick={() => navigate(`/games/${g.id}/documentary`)}
          >
            ▶ Watch documentary — {documentaryMinutes(evals, moments.length)} min
          </button>
        )}
      </div>

      <PageHeader
        title={
          <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <span>
              {userColor === "white"
                ? `${playerLabel} vs ${g.opponent_username ?? "opponent"}`
                : `${g.opponent_username ?? "opponent"} vs ${playerLabel}`}
            </span>
            <span className="text-base font-medium text-slate-400 tabular-nums">
              {userColor === "white"
                ? `(${g.user_rating ?? "?"} vs ${g.opponent_rating ?? "?"})`
                : `(${g.opponent_rating ?? "?"} vs ${g.user_rating ?? "?"})`}
            </span>
            <span className={`pill ${resultBadgeClass(g.result)}`}>{resultLabel(g.result)}</span>
          </span>
        }
        subtitle={
          <span className="flex flex-wrap gap-x-2 gap-y-1">
            <span>
              {g.opening_name ?? "Unknown opening"}
              {g.eco_code ? ` (${g.eco_code})` : ""}
            </span>
            <span aria-hidden>·</span>
            <span>{formatDate(g.played_at)}</span>
            <span aria-hidden>·</span>
            <span>
              {g.num_moves ?? evals.length / 2} moves · {g.time_control ?? "?"} (
              {timeClassLabel(g.time_class)})
            </span>
          </span>
        }
      />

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
        <Card>
          <p className="text-sm text-slate-300">
            This game was skipped (variant or unsupported rules) — nothing to review.
          </p>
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
                <div className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border border-violet-500/40 bg-violet-500/10 px-3 py-2 text-sm text-violet-100">
                  <span className="font-semibold">Exploring a new line</span>
                  <span className="min-w-0 truncate font-mono text-violet-200/90">
                    {exploreLine.moves.map((m) => m.san).join(" ")}
                  </span>
                  {exploredLast && exploredLast.evalWhiteAfter == null && !explore.evalFailed && (
                    <span className="text-xs text-violet-300/80">evaluating…</span>
                  )}
                  {explore.evalFailed && (
                    <span className="text-xs text-amber-300">
                      engine unavailable — this position stays unscored
                    </span>
                  )}
                  <button
                    type="button"
                    className="btn btn-secondary ml-auto min-h-8 px-2.5 py-1 text-xs"
                    onClick={stopExplore}
                  >
                    ← Back to game (Esc)
                  </button>
                </div>
              ) : (
                <>
                  {effectivePreview?.kind === "move" && (
                    <div className="mt-2 flex flex-wrap items-center gap-2 rounded-lg border border-sky-500/30 bg-sky-500/10 px-3 py-2 text-sm text-sky-100">
                      <span className="font-mono font-semibold">{effectivePreview.ref.san}</span>
                      <span className="text-sky-200/80">
                        move {effectivePreview.ref.moveNumber} — click the move in the text to jump here
                      </span>
                    </div>
                  )}
                  {effectivePreview?.kind === "moment" && (
                    <div className="mt-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-sm text-amber-100">
                      Critical moment, move {effectivePreview.moment.move_number}: you played{" "}
                      <span className="font-mono font-semibold">{effectivePreview.moment.played_move_san}</span> — best was{" "}
                      <span className="font-mono font-semibold">{effectivePreview.moment.best_move_san}</span> (green arrow).
                    </div>
                  )}
                  {!effectivePreview && activeMoment && (
                    <div className="mt-2 rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-2 text-sm text-emerald-100">
                      Move {activeMoment.move_number}: you played{" "}
                      <span className="font-mono font-semibold">{activeMoment.played_move_san}</span> — best
                      was <span className="font-mono font-semibold">{activeMoment.best_move_san}</span>{" "}
                      (green arrow).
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
              className="btn btn-secondary min-h-11 w-12"
              onClick={() => goTo(0)}
              disabled={cursor === 0 && !exploreLine}
            >
              ⏮
            </button>
            <button
              type="button"
              aria-label="Previous move"
              className="btn btn-secondary min-h-11 w-12"
              onClick={() => (exploreLine ? popExplore() : goTo(cursor - 1))}
              disabled={cursor === 0 && !exploreLine}
            >
              ◀
            </button>
            <span className="min-w-24 text-center text-sm font-medium text-slate-300 tabular-nums">
              {exploreLine
                ? `Exploring · ${exploreLine.moves.length} move${exploreLine.moves.length === 1 ? "" : "s"}`
                : `${
                    cursor === 0 ? "Start position" : `After ${replay.moves[cursor - 1]?.san ?? ""}`
                  } · ${cursor}/${lastCursor}`}
            </span>
            <button
              type="button"
              aria-label="Next move"
              className="btn btn-secondary min-h-11 w-12"
              onClick={() => goTo(cursor + 1)}
              disabled={cursor >= lastCursor}
            >
              ▶
            </button>
            <button
              type="button"
              aria-label="Final position"
              className="btn btn-secondary min-h-11 w-12"
              onClick={() => goTo(lastCursor)}
              disabled={cursor >= lastCursor}
            >
              ⏭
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

          {/* Move list */}
          {replay.moves.length > 0 && (
            <div className="mx-auto mt-1 w-full max-w-[620px]">
              <div className="thin-scroll max-h-52 overflow-y-auto rounded-lg border border-slate-800 bg-slate-900/50 p-2">
                <ol className="grid grid-cols-2 gap-0.5 sm:grid-cols-4 lg:grid-cols-3 xl:grid-cols-4">
                  {replay.moves.map((mv) => {
                    const isWhiteMove = mv.ply % 2 === 0;
                    const moment = moments.find((m) => m.ply === mv.ply);
                    const active =
                      cursor === mv.ply + 1 || (cursor === mv.ply && activeMoment?.ply === mv.ply);
                    return (
                      <li key={mv.ply} className="flex items-center gap-1 text-sm">
                        {isWhiteMove && (
                          <span className="w-6 shrink-0 text-right text-xs text-slate-500 tabular-nums">
                            {Math.floor(mv.ply / 2) + 1}.
                          </span>
                        )}
                        {!isWhiteMove && <span className="w-6 shrink-0" />}
                        <button
                          type="button"
                          onClick={() => goTo(mv.ply + 1)}
                          className={`flex min-h-8 flex-1 items-center gap-1.5 rounded px-1.5 text-left font-mono text-sm font-medium ${
                            active
                              ? "bg-slate-700/80 text-emerald-200"
                              : "text-slate-300 hover:bg-slate-800"
                          }`}
                          title={moment ? moment.title : undefined}
                        >
                          {moment && (
                            <span
                              aria-hidden
                              className={`inline-block h-1.5 w-1.5 rounded-full ${MOMENT_COLORS[moment.moment_type]}`}
                            />
                          )}
                          {mv.san}
                        </button>
                      </li>
                    );
                  })}
                </ol>
              </div>
            </div>
          )}

          {canExplore && !exploreLine && (
            <p className="mx-auto mt-1 w-full max-w-[620px] text-xs text-slate-500 italic">
              Drag or click any piece to explore a different line — the engine scores each move live.
            </p>
          )}
        </div>

        {/* Analysis column */}
        <div className="flex min-w-0 flex-col gap-4">
          <Card>
            <div className="flex items-center justify-between gap-2">
              <CardTitle>Game diagnosis</CardTitle>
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
            </div>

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

            {mistakeGroups.length > 0 && (
              <div className="mt-4 rounded-xl border border-slate-700/70 bg-slate-900/50 p-3">
                <p className="text-xs font-semibold tracking-wide text-slate-400 uppercase">
                  Your mistakes in this game
                </p>
                <ul className="mt-2 flex flex-col gap-3">
                  {mistakeGroups.map((group) => (
                    <li key={group.tag}>
                      <div className="flex flex-wrap items-center gap-2">
                        <ConceptPill
                          tag={group.tag}
                          onClick={(tag) => navigate(`/train?concept=${encodeURIComponent(tag)}`)}
                        />
                        <span className="text-sm text-slate-400 tabular-nums">
                          {group.count} {group.count === 1 ? "moment" : "moments"} · cost{" "}
                          {(group.cost / 100).toFixed(1)} pawns
                        </span>
                        <button
                          type="button"
                          className="ml-auto text-sm font-semibold text-emerald-300 hover:text-emerald-200"
                          onClick={() => navigate(`/train?concept=${encodeURIComponent(group.tag)}&source=moments`)}
                        >
                          Train these →
                        </button>
                      </div>
                      <button
                        type="button"
                        title="Show this position on the board"
                        onClick={() => goTo(group.worst.ply)}
                        className="mt-1 block w-full rounded-lg px-1 py-0.5 text-left text-sm leading-relaxed text-slate-300 hover:bg-slate-800/70"
                      >
                        Move {group.worst.move_number}: you played{" "}
                        <span className="font-mono font-semibold text-red-300">
                          {group.worst.played_move_san}
                        </span>
                        , but{" "}
                        <span className="font-mono font-semibold text-emerald-300">
                          {group.worst.best_move_san}
                        </span>{" "}
                        was the move — {mistakeFixSentence(group.worst)}
                      </button>
                    </li>
                  ))}
                </ul>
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
            <section className="flex flex-col gap-3" aria-label="Critical moments">
              <div className="flex items-center justify-between">
                <CardTitle>Critical moments</CardTitle>
                <span className="text-xs text-slate-500 italic">top {displayMoments.length} by cost</span>
              </div>
              {displayMoments.map((m) => (
                <div key={m.ply} id={`moment-${m.ply}`}>
                  <MomentCard
                    moment={m}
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
              ))}
            </section>
          )}

          {evals.length > 0 && (
            <Card className="text-xs text-slate-400">
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                <span>
                  Accuracy{" "}
                  <span className="block text-base font-semibold text-slate-100 tabular-nums">
                    {g.user_accuracy ?? "—"}
                  </span>
                </span>
                <span>
                  Opening{" "}
                  <span className="block text-base font-semibold text-slate-100 tabular-nums">
                    {g.acc_opening ?? "—"}
                  </span>
                </span>
                <span>
                  Middlegame{" "}
                  <span className="block text-base font-semibold text-slate-100 tabular-nums">
                    {g.acc_middlegame ?? "—"}
                  </span>
                </span>
                <span>
                  Endgame{" "}
                  <span className="block text-base font-semibold text-slate-100 tabular-nums">
                    {g.acc_endgame ?? "—"}
                  </span>
                </span>
              </div>
              {evals[cursor - 1]?.clock_seconds != null && (
                <p className="mt-2">
                  Clock at this move: {formatClock(evals[cursor - 1]?.clock_seconds)}
                  {evals[cursor - 1]?.cp_loss ? ` · cost ${(evals[cursor - 1].cp_loss / 100).toFixed(1)} pawns` : ""}
                </p>
              )}
            </Card>
          )}
        </div>
      </div>
    </div>
  );
}
