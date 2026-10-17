/**
 * Documentary mode (spec §5.4): full-screen guided replay at 1.2 s/move,
 * auto-pauses at every critical moment with a slide-in panel + best-move arrow
 * overlay, progressively revealed narration, and an end-of-game summary.
 */
import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import type { Moment } from "../api/types";
import { useGame } from "../api/hooks";
import { ApiError, errorMessage } from "../api/errors";
import { BoardView } from "../components/BoardView";
import { ConceptPillRow } from "../components/ConceptPill";
import { EmptyState, ErrorNotice, LoadingBlock, Spinner } from "../components/ui";
import { parseUci, positionForCursor, replayGame } from "../lib/chess";
import { momentTypeBadgeClass, momentTypeLabel } from "../lib/concepts";
import { phaseRange } from "../lib/format";

const BASE_MS_PER_MOVE = 1200;

interface NarrationLine {
  text: string;
  revealAt: number;
}

function buildNarration(
  text: string | undefined,
  evals: { ply: number; phase: string }[],
): NarrationLine[] {
  if (!text) return [];
  const { openingEnd, endgameStart, lastPly } = phaseRange(
    evals as { ply: number; phase: "opening" | "middlegame" | "endgame" }[],
  );
  const paragraphs = text.split(/\n{2,}/).filter(Boolean);
  const ranges: Array<[number, number]> = [
    [0, Math.max(1, openingEnd)],
    [Math.max(1, openingEnd), Math.max(openingEnd + 1, endgameStart)],
    [Math.max(openingEnd + 1, endgameStart), Math.max(endgameStart + 1, lastPly)],
  ];
  const lines: NarrationLine[] = [];
  paragraphs.forEach((paragraph, pi) => {
    const range = ranges[Math.min(pi, ranges.length - 1)];
    const sentences = paragraph.split(/(?<=[.!?])\s+/).filter(Boolean);
    const span = Math.max(1, range[1] - range[0]);
    const step = span / Math.max(1, sentences.length);
    sentences.forEach((sentence, si) => {
      lines.push({
        text: sentence.trim(),
        revealAt: Math.round(range[0] + si * step),
      });
    });
  });
  return lines;
}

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
  const acknowledgedRef = useRef<Set<number>>(new Set());
  const narrationBoxRef = useRef<HTMLDivElement | null>(null);

  const evals = game.data?.evals ?? [];
  const moments = game.data?.moments ?? [];
  const replay = useMemo(() => replayGame(evals), [evals]);
  const lastCursor = Math.max(0, replay.fens.length - 1);
  const userColor = game.data?.game.player_color ?? "white";

  const narration = useMemo(
    () => buildNarration(game.data?.narrative?.text, evals),
    [game.data?.narrative?.text, evals],
  );

  const moveByPly = useMemo(() => new Map(replay.moves.map((m) => [m.ply, m])), [replay]);
  const activeMoment = pausedAtMoment;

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

  // Keep the latest narration line in view.
  const revealed = narration.filter((line) => line.revealAt <= cursor);
  useEffect(() => {
    const box = narrationBoxRef.current;
    if (box) box.scrollTop = box.scrollHeight;
  }, [revealed.length]);

  // Keyboard: space toggles playback, arrows step.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === " ") {
        e.preventDefault();
        setPlaying((p) => !p);
      } else if (e.key === "ArrowRight") {
        setPausedAtMoment(null);
        setCursor((c) => Math.min(lastCursor, c + 1));
      } else if (e.key === "ArrowLeft") {
        setPausedAtMoment(null);
        setCursor((c) => Math.max(0, c - 1));
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [lastCursor]);

  const continuePlayback = () => {
    if (pausedAtMoment) acknowledgedRef.current.add(pausedAtMoment.ply);
    setPausedAtMoment(null);
    setEnded(false);
    setPlaying(true);
    // Play the acknowledged moment's move right away for momentum.
    setCursor((c) => Math.min(lastCursor, c + 1));
  };

  const skipToNextMoment = () => {
    const next = moments
      .map((m) => m.ply)
      .filter((p) => p > cursor || p === cursor)
      .sort((a, b) => a - b)[0];
    setPausedAtMoment(null);
    if (next === undefined) {
      setCursor(lastCursor);
      return;
    }
    setCursor(next);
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

  // Board highlighting: before a moment's move -> best-move arrow + squares.
  const highlightSquares: Record<string, string> = {};
  const arrows: { from: string; to: string; color?: string }[] = [];
  if (activeMoment) {
    const best = parseUci(activeMoment.best_move_uci);
    const played = moveByPly.get(activeMoment.ply);
    const greenA = pulse ? 0.55 : 0.3;
    const redA = pulse ? 0.55 : 0.3;
    if (best) {
      arrows.push({ from: best.from, to: best.to, color: "#22c55e" });
      highlightSquares[best.from] = `rgba(34,197,94,${greenA})`;
      highlightSquares[best.to] = `rgba(34,197,94,${greenA + 0.1})`;
    }
    if (played) {
      highlightSquares[played.from] = `rgba(239,68,68,${redA})`;
      highlightSquares[played.to] = `rgba(239,68,68,${redA + 0.1})`;
    }
  }

  return (
    <div className="flex min-h-screen flex-col bg-slate-950">
      {/* Top bar */}
      <header className="flex items-center gap-3 border-b border-slate-800 px-4 py-2">
        <button
          type="button"
          aria-label="Exit documentary"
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
          <p className="text-[11px] text-slate-500">
            Move {Math.min(cursor, lastCursor)} / {lastCursor} ·{" "}
            {pausedAtMoment ? "paused at a critical moment" : playing ? "playing" : "paused"}
          </p>
        </div>
        <span className="ml-auto hidden text-xs text-slate-500 sm:block">Documentary mode</span>
      </header>

      {/* Body */}
      <div className="relative flex flex-1 flex-col items-center gap-3 px-4 py-3">
        <div className="w-full max-w-[560px]">
          <BoardView
            fen={positionForCursor(replay.fens, cursor)}
            orientation={userColor}
            interactive={false}
            arrows={arrows}
            highlightSquares={highlightSquares}
            maxWidth={560}
          />
        </div>

        {/* Narration */}
        <div
          ref={narrationBoxRef}
          className="thin-scroll w-full max-w-[560px] flex-1 overflow-y-auto rounded-xl border border-slate-800 bg-slate-900/60 p-3"
          aria-live="polite"
        >
          {revealed.length === 0 ? (
            <p className="text-sm text-slate-500">The story begins…</p>
          ) : (
            <div className="flex flex-col gap-2">
              {revealed.slice(-4).map((line, i, arr) => (
                <p
                  key={line.revealAt + "-" + i}
                  className={`text-sm leading-relaxed ${
                    i === arr.length - 1 ? "text-slate-100" : "text-slate-400"
                  }`}
                >
                  {line.text}
                </p>
              ))}
            </div>
          )}
        </div>

        {/* Moment panel: bottom sheet on mobile, right panel on desktop */}
        {activeMoment && (
          <div className="absolute inset-x-0 bottom-0 z-30 sm:inset-y-0 sm:right-0 sm:left-auto sm:w-[380px]">
            <div className="animate-slide-panel max-h-[70vh] overflow-y-auto rounded-t-2xl border border-slate-700 bg-slate-900 p-4 shadow-2xl sm:h-full sm:max-h-none sm:rounded-t-none sm:rounded-l-2xl">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-base font-semibold text-slate-50">
                  Critical moment — Move {activeMoment.move_number}
                </h2>
                <span className={`pill ${momentTypeBadgeClass(activeMoment.moment_type)}`}>
                  {momentTypeLabel(activeMoment.moment_type)}
                </span>
              </div>

              <div className="mt-3 rounded-lg border border-red-500/25 bg-red-500/10 p-3 text-sm text-red-100">
                <p className="text-xs font-semibold tracking-wide text-red-300 uppercase">
                  What happened
                </p>
                <p className="mt-1">
                  You played <span className="font-mono">{activeMoment.played_move_san}</span> —{" "}
                  {activeMoment.title}
                </p>
              </div>

              <div className="mt-2 rounded-lg border border-emerald-500/25 bg-emerald-500/10 p-3 text-sm text-emerald-100">
                <p className="text-xs font-semibold tracking-wide text-emerald-300 uppercase">
                  What to play instead
                </p>
                <p className="mt-1">
                  <span className="font-mono">{activeMoment.best_move_san ?? "—"}</span> — see the
                  green arrow on the board. {activeMoment.explanation}
                </p>
              </div>

              <ConceptPillRow
                className="mt-3"
                tags={activeMoment.concept_tags}
                onTagClick={(tag) => navigate(`/train?concept=${encodeURIComponent(tag)}`)}
              />

              <div className="mt-4 flex flex-wrap gap-2">
                <button type="button" className="btn btn-primary flex-1" onClick={continuePlayback}>
                  Continue
                </button>
                <button
                  type="button"
                  className="btn btn-secondary flex-1"
                  onClick={() => {
                    const concept = activeMoment.primary_tag ?? activeMoment.concept_tags[0];
                    navigate(`/train?concept=${encodeURIComponent(concept ?? "mixed")}`);
                  }}
                >
                  Train this
                </button>
              </div>
            </div>
          </div>
        )}

        {/* End screen */}
        {ended && !activeMoment && (
          <div className="absolute inset-0 z-40 flex items-start justify-center overflow-y-auto bg-slate-950/85 p-4 pt-10 backdrop-blur-sm">
            <div className="w-full max-w-lg rounded-2xl border border-slate-700 bg-slate-900 p-5">
              <h2 className="text-lg font-semibold text-slate-50">Full time 🏁</h2>
              <p className="mt-1 text-sm text-slate-400">
                {g.result === "win" ? "You won this one." : g.result === "loss" ? "You lost this one." : "Drawn game."}{" "}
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
                      <span className="font-medium text-slate-200">Move {m.move_number}</span>
                      <span className={`pill ${momentTypeBadgeClass(m.moment_type)}`}>
                        {momentTypeLabel(m.moment_type)}
                      </span>
                      <span className="ml-auto text-xs text-red-400">
                        −{(m.cp_loss / 100).toFixed(1)} pawns
                      </span>
                    </div>
                    <p className="mt-1 text-slate-300">{m.title}</p>
                    <ConceptPillRow
                      className="mt-2"
                      tags={m.concept_tags}
                      onTagClick={(tag) => navigate(`/train?concept=${encodeURIComponent(tag)}`)}
                    />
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
              setPausedAtMoment(null);
              setEnded(false);
              setCursor(Number(e.target.value));
            }}
          />
          <div className="flex items-center justify-between gap-2">
            <button
              type="button"
              aria-label={playing ? "Pause" : "Play"}
              className="btn btn-secondary min-h-11 w-14 p-0 text-lg"
              onClick={() => {
                setEnded(false);
                setPlaying((p) => !p);
              }}
            >
              {playing ? "❚❚" : "▶"}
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
