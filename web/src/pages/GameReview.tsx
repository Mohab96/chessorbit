import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { useGame, useMe, useRegenerateNarrative, useRetryAnalysis } from "../api/hooks";
import { ApiError, errorMessage } from "../api/errors";
import { BoardView } from "../components/BoardView";
import { EvalCurve } from "../components/EvalCurve";
import { MomentCard } from "../components/MomentCard";
import { ConceptPillRow } from "../components/ConceptPill";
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
import { documentaryMinutes, parseUci, positionForCursor, replayGame, scoreLabel } from "../lib/chess";
import { formatClock, formatDate, resultBadgeClass, resultLabel, timeClassLabel } from "../lib/format";

const MOMENT_COLORS = {
  tactical: "bg-red-500",
  strategic: "bg-orange-500",
  time_pressure: "bg-blue-500",
  opening: "bg-purple-500",
} as const;

export function GameReviewPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { push } = useToast();
  const me = useMe();
  const game = useGame(id);
  const retry = useRetryAnalysis(id ?? "");
  const regenerate = useRegenerateNarrative(id ?? "");

  const [cursor, setCursor] = useState(0);

  const evals = game.data?.evals ?? [];
  const moments = game.data?.moments ?? [];
  const replay = useMemo(() => replayGame(evals), [evals]);
  const moveByPly = useMemo(() => new Map(replay.moves.map((m) => [m.ply, m])), [replay]);

  // Keep the cursor inside the replayed range when data arrives/changes.
  useEffect(() => {
    setCursor((c) => Math.min(c, Math.max(0, replay.fens.length - 1)));
  }, [replay.fens.length]);

  // Keyboard stepping (spec §5.3): ← / →.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (target && ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName)) return;
      if (e.key === "ArrowLeft") {
        e.preventDefault();
        setCursor((c) => Math.max(0, c - 1));
      } else if (e.key === "ArrowRight") {
        e.preventDefault();
        setCursor((c) => Math.min(replay.fens.length - 1, c + 1));
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [replay.fens.length]);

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
  const lastCursor = Math.max(0, replay.fens.length - 1);

  // Moment about to be played at this cursor (position BEFORE the move):
  const activeMoment = moments.find((m) => m.ply === cursor);
  const playedMoment = moments.find((m) => m.ply === cursor - 1);

  const highlightSquares: Record<string, string> = {};
  const arrows: { from: string; to: string; color?: string }[] = [];
  if (activeMoment) {
    const best = parseUci(activeMoment.best_move_uci);
    if (best) {
      arrows.push({ from: best.from, to: best.to, color: "#22c55e" });
      highlightSquares[best.from] = "rgba(34,197,94,0.35)";
      highlightSquares[best.to] = "rgba(34,197,94,0.45)";
    }
    const played = moveByPly.get(activeMoment.ply);
    if (played) {
      highlightSquares[played.from] = "rgba(239,68,68,0.4)";
      highlightSquares[played.to] = "rgba(239,68,68,0.5)";
    }
  }
  if (playedMoment) {
    const played = moveByPly.get(playedMoment.ply);
    if (played) {
      highlightSquares[played.from] = "rgba(239,68,68,0.35)";
      highlightSquares[played.to] = "rgba(239,68,68,0.45)";
    }
  }

  const displayMoments = [...moments]
    .sort((a, b) => b.cp_loss - a.cp_loss)
    .slice(0, 5)
    .sort((a, b) => a.ply - b.ply);

  const paragraphs = (detail.narrative?.text ?? "").split(/\n{2,}/).filter(Boolean);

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
        <Link className="text-sm text-slate-400 hover:text-slate-200" to="/games">
          ← Games
        </Link>
      </div>

      <PageHeader
        title={
          <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <span>
              {userColor === "white"
                ? `${playerLabel} vs ${g.opponent_username ?? "opponent"}`
                : `${g.opponent_username ?? "opponent"} vs ${playerLabel}`}
            </span>
            <span className="text-base font-normal text-slate-400">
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
        right={
          status === "done" ? (
            <button
              type="button"
              className="btn btn-primary text-xs"
              onClick={() => navigate(`/games/${g.id}/documentary`)}
            >
              ▶ Watch documentary — {documentaryMinutes(evals, moments.length)} min
            </button>
          ) : undefined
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

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-[1.15fr_1fr]">
        {/* Board column — sticky on mobile while stepping */}
        <div className="lg:sticky lg:top-16 lg:self-start">
          <div className="sticky top-12 z-20 -mx-4 bg-slate-950/95 px-4 pt-2 pb-2 lg:static lg:mx-0 lg:bg-transparent lg:p-0">
            <div className="mx-auto w-full max-w-[560px]">
              <BoardView
                fen={positionForCursor(replay.fens, cursor)}
                orientation={userColor ?? "white"}
                interactive={false}
                arrows={arrows}
                highlightSquares={highlightSquares}
                maxWidth={560}
              />
              {activeMoment && (
                <div className="mt-2 rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-2 text-xs text-emerald-100">
                  Move {activeMoment.move_number}: you played{" "}
                  <span className="font-mono">{activeMoment.played_move_san}</span> — best was{" "}
                  <span className="font-mono">{activeMoment.best_move_san}</span> (green arrow).
                </div>
              )}
            </div>
          </div>

          {/* Step controls */}
          <div className="mx-auto mt-2 flex w-full max-w-[560px] items-center justify-center gap-2">
            <button
              type="button"
              aria-label="First position"
              className="btn btn-secondary min-h-11 w-12"
              onClick={() => setCursor(0)}
              disabled={cursor === 0}
            >
              ⏮
            </button>
            <button
              type="button"
              aria-label="Previous move"
              className="btn btn-secondary min-h-11 w-12"
              onClick={() => setCursor((c) => Math.max(0, c - 1))}
              disabled={cursor === 0}
            >
              ◀
            </button>
            <span className="min-w-24 text-center text-xs text-slate-400">
              {cursor === 0
                ? "Start position"
                : `After ${replay.moves[cursor - 1]?.san ?? ""}`}{" "}
              · {cursor}/{lastCursor}
            </span>
            <button
              type="button"
              aria-label="Next move"
              className="btn btn-secondary min-h-11 w-12"
              onClick={() => setCursor((c) => Math.min(lastCursor, c + 1))}
              disabled={cursor >= lastCursor}
            >
              ▶
            </button>
            <button
              type="button"
              aria-label="Final position"
              className="btn btn-secondary min-h-11 w-12"
              onClick={() => setCursor(lastCursor)}
              disabled={cursor >= lastCursor}
            >
              ⏭
            </button>
          </div>

          {/* Scrubber */}
          <div className="mx-auto mt-2 w-full max-w-[560px]">
            <input
              type="range"
              min={0}
              max={lastCursor}
              value={cursor}
              aria-label="Scrub through the game"
              className="h-11 w-full accent-emerald-500"
              onChange={(e) => setCursor(Number(e.target.value))}
            />
          </div>

          {/* Move list */}
          {replay.moves.length > 0 && (
            <div className="mx-auto mt-1 w-full max-w-[560px]">
              <div className="thin-scroll max-h-52 overflow-y-auto rounded-lg border border-slate-800 bg-slate-900/50 p-2">
                <ol className="grid grid-cols-2 gap-0.5 sm:grid-cols-3">
                  {replay.moves.map((mv) => {
                    const isWhiteMove = mv.ply % 2 === 0;
                    const moment = moments.find((m) => m.ply === mv.ply);
                    const active =
                      cursor === mv.ply + 1 || (cursor === mv.ply && activeMoment?.ply === mv.ply);
                    return (
                      <li key={mv.ply} className="flex items-center gap-1 text-sm">
                        {isWhiteMove && (
                          <span className="w-6 shrink-0 text-right text-xs text-slate-500">
                            {Math.floor(mv.ply / 2) + 1}.
                          </span>
                        )}
                        {!isWhiteMove && <span className="w-6 shrink-0" />}
                        <button
                          type="button"
                          onClick={() => setCursor(mv.ply + 1)}
                          className={`flex min-h-8 flex-1 items-center gap-1.5 rounded px-1.5 text-left font-mono text-xs ${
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
        </div>

        {/* Analysis column */}
        <div className="flex min-w-0 flex-col gap-4">
          <Card>
            <div className="flex items-center justify-between">
              <CardTitle>Eval curve</CardTitle>
              <span className="text-xs text-slate-400">
                {cursor > 0 ? scoreLabel(evals[cursor - 1]?.eval_white ?? 0, userColor) : "0.0"}{" "}
                (your view)
              </span>
            </div>
            <div className="mt-2">
              <EvalCurve
                evals={evals}
                moments={moments}
                currentPly={cursor}
                userColor={userColor}
                onSeek={(ply) => setCursor(Math.max(0, Math.min(ply, lastCursor)))}
              />
            </div>
          </Card>

          <Card>
            <div className="flex items-center justify-between gap-2">
              <CardTitle>Game diagnosis</CardTitle>
              {status === "done" && (
                <button
                  type="button"
                  className="link text-xs disabled:opacity-50"
                  onClick={handleRegenerate}
                  disabled={regenerate.isPending}
                >
                  {regenerate.isPending ? "regenerating…" : "regenerate"}
                </button>
              )}
            </div>
            {paragraphs.length > 0 ? (
              <div className="mt-2 flex flex-col gap-3">
                {paragraphs.map((p, i) => (
                  <p key={i} className="text-sm leading-relaxed text-slate-300">
                    {p}
                  </p>
                ))}
                {detail.narrative?.generated_at && (
                  <p className="text-[11px] text-slate-500">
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
          </Card>

          {displayMoments.length > 0 && (
            <section className="flex flex-col gap-3" aria-label="Critical moments">
              <div className="flex items-center justify-between">
                <CardTitle>Critical moments</CardTitle>
                <span className="text-xs text-slate-500">top {displayMoments.length} by cost</span>
              </div>
              {displayMoments.map((m) => (
                <MomentCard
                  key={m.ply}
                  moment={m}
                  userColor={userColor}
                  onShowOnBoard={() => setCursor(m.ply)}
                  onTrainConcept={(tag) => navigate(`/train?concept=${encodeURIComponent(tag)}`)}
                />
              ))}
            </section>
          )}

          {moments.length > 0 && (
            <Card>
              <CardTitle>Concepts in this game</CardTitle>
              <ConceptPillRow
                className="mt-2"
                tags={Array.from(new Set(moments.flatMap((m) => m.concept_tags)))}
                onTagClick={(tag) => navigate(`/train?concept=${encodeURIComponent(tag)}`)}
              />
            </Card>
          )}

          {evals.length > 0 && (
            <Card className="text-xs text-slate-400">
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                <span>
                  Accuracy <span className="block text-sm text-slate-200">{g.user_accuracy ?? "—"}</span>
                </span>
                <span>
                  Opening <span className="block text-sm text-slate-200">{g.acc_opening ?? "—"}</span>
                </span>
                <span>
                  Middlegame{" "}
                  <span className="block text-sm text-slate-200">{g.acc_middlegame ?? "—"}</span>
                </span>
                <span>
                  Endgame <span className="block text-sm text-slate-200">{g.acc_endgame ?? "—"}</span>
                </span>
              </div>
              {evals[cursor - 1]?.clock_seconds !== null && evals[cursor - 1] !== undefined && (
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
