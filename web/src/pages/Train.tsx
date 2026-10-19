/**
 * Training session (spec §5.5): GET /api/train/queue?concept=&count=10,
 * user plays puzzle.user_moves against the stored solution line, attempts are
 * posted per puzzle, then a summary screen. `source=moments` draws from the
 * user's own critical moments instead of the Lichess database.
 */
import { useEffect, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { useRecordAttempt, useTrainProgress, useTrainQueue } from "../api/hooks";
import { errorMessage } from "../api/errors";
import { PuzzleBoard, type PuzzleBoardState } from "../components/PuzzleBoard";
import { Card, CardTitle, EmptyState, ErrorNotice, LoadingBlock, PageHeader } from "../components/ui";
import { useToast } from "../components/Toast";
import { conceptOneLiner, prettyTag } from "../lib/concepts";

export interface SessionResult {
  concept: string;
  solved: boolean;
}

/** What the session panel says about the puzzle on the board right now. */
function sessionStatus(state: PuzzleBoardState | null): string {
  if (!state) return "Preparing the position…";
  if (state.phase === "solved") return "Solved — nice finish. On to the next one when you're ready.";
  if (state.phase === "failed") return "Solution shown. Study the line, then try the next puzzle.";
  if (state.phase === "solution") return "Playing out the solution — watch the green arrow.";
  if (state.retries >= 2) return "Out of retries — show the solution when you're ready.";
  if (state.retries === 1) return "Not quite — one more try.";
  return state.moveIndex === 0
    ? "Your move — find the best continuation."
    : "On track — keep the line going.";
}

export function TrainPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const concept = searchParams.get("concept") || "mixed";
  const source: "db" | "moments" = searchParams.get("source") === "moments" ? "moments" : "db";
  const navigate = useNavigate();
  const { push } = useToast();

  const queue = useTrainQueue(concept, 10, source);
  const progress = useTrainProgress();
  const recordAttempt = useRecordAttempt();

  const [index, setIndex] = useState(0);
  const [finished, setFinished] = useState(false);
  const [results, setResults] = useState<SessionResult[]>([]);
  const [boardState, setBoardState] = useState<PuzzleBoardState | null>(null);

  useEffect(() => {
    setIndex(0);
    setFinished(false);
    setResults([]);
    setBoardState(null);
  }, [concept, source]);

  const puzzles = queue.data?.puzzles ?? [];
  const puzzle = puzzles[index];
  const total = puzzles.length;
  const toSolve = results.filter((r) => r.solved).length;
  const momentsAvailable = queue.data?.moments_available ?? 0;

  const setSource = (next: "db" | "moments") => {
    const params = new URLSearchParams(searchParams);
    if (next === "moments") {
      params.set("source", "moments");
    } else {
      params.delete("source");
    }
    setSearchParams(params, { replace: false });
  };

  const handleResult = (solved: boolean) => {
    const row: SessionResult = { concept: queue.data?.concept ?? concept, solved };
    setResults((prev) => [...prev, row]);
    setFinished(true);
    recordAttempt.mutate(
      { puzzle_id: puzzle.id, concept: queue.data?.concept ?? concept, solved },
      {
        onError: (err) => push(`Could not save your attempt: ${errorMessage(err)}`, "error"),
      },
    );
  };

  const handleNext = () => {
    if (index + 1 < total) {
      setIndex((i) => i + 1);
      setFinished(false);
      setBoardState(null);
    } else {
      navigate("/train/summary", { state: { results, concept: queue.data?.concept ?? concept } });
    }
  };

  const conceptChips = ["mixed", ...(progress.data ?? []).slice(0, 5).map((p) => p.concept)];

  // Session panel: what to explain while the board is on screen.
  const sessionConcept = concept === "mixed" ? null : (queue.data?.concept ?? concept);
  const aboutKey =
    sessionConcept ??
    (puzzle
      ? (puzzle.themes.find((t) => conceptOneLiner(t) !== null) ?? puzzle.themes[0] ?? null)
      : null);
  const aboutOneLiner = aboutKey ? conceptOneLiner(aboutKey) : null;
  const aboutRecord = aboutKey
    ? (progress.data ?? []).find((p) => p.concept === aboutKey)
    : undefined;

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title={`Train: ${concept === "mixed" ? "Mixed weaknesses" : prettyTag(concept)}`}
        subtitle={
          total > 0
            ? `Puzzle ${Math.min(index + 1, total)} of ${total} · ${toSolve} solved this session`
            : "Loading your puzzle queue…"
        }
        right={
          <Link className="btn btn-secondary" to="/dashboard">
            Finish session
          </Link>
        }
      />

      {/* Quick concept switcher */}
      <div className="flex flex-wrap gap-1.5">
        {conceptChips.map((c) => (
          <button
            key={c}
            type="button"
            onClick={() => navigate(`/train?concept=${encodeURIComponent(c)}`)}
            className={`min-h-9 rounded-full border px-3 text-sm font-medium ${
              c === concept
                ? "border-emerald-500/50 bg-emerald-500/10 text-emerald-300"
                : "border-slate-700 bg-slate-900 text-slate-400 hover:text-slate-200"
            }`}
          >
            {c === "mixed" ? "Mixed" : prettyTag(c)}
          </button>
        ))}
      </div>

      {/* Where the puzzles come from — only offered when the user has moments. */}
      {momentsAvailable > 0 && (
        <div className="flex flex-wrap items-center gap-1.5" aria-label="Puzzle source">
          <span className="mr-1 text-sm text-slate-400">Puzzles:</span>
          <button
            type="button"
            onClick={() => setSource("db")}
            className={`min-h-9 rounded-full border px-3 text-sm font-medium ${
              source === "db"
                ? "border-sky-500/50 bg-sky-500/10 text-sky-300"
                : "border-slate-700 bg-slate-900 text-slate-400 hover:text-slate-200"
            }`}
          >
            Curated puzzles
          </button>
          <button
            type="button"
            onClick={() => setSource("moments")}
            className={`min-h-9 rounded-full border px-3 text-sm font-medium ${
              source === "moments"
                ? "border-amber-500/50 bg-amber-500/10 text-amber-300"
                : "border-slate-700 bg-slate-900 text-slate-400 hover:text-slate-200"
            }`}
          >
            Your moments ({momentsAvailable})
          </button>
        </div>
      )}

      {total > 0 && (
        <div className="h-1.5 w-full overflow-hidden rounded-full bg-slate-800" aria-hidden>
          <div
            className="h-full rounded-full bg-emerald-500 transition-all"
            style={{ width: `${Math.round((index / total) * 100)}%` }}
          />
        </div>
      )}

      {queue.isLoading && <LoadingBlock label="Fetching puzzles near your rating…" />}

      {queue.isError && (
        <ErrorNotice
          message={`Could not load puzzles: ${errorMessage(queue.error)}`}
          onRetry={() => queue.refetch()}
        />
      )}

      {queue.isSuccess && total === 0 && (
        <Card className="border-amber-500/30 bg-amber-500/10">
          <CardTitle className="text-amber-200">
            {source === "moments" ? "No moments for this concept yet" : "Puzzle database not installed"}
          </CardTitle>
          <p className="mt-2 text-sm text-amber-100">
            {source === "moments" ? (
              <>Analyze a few more games — your misplayed positions will show up here automatically.</>
            ) : (
              <>
                No puzzles matched this concept. In development, run{" "}
                <code className="rounded bg-slate-900 px-1 py-0.5 text-xs">
                  scripts/import_puzzles.sh
                </code>{" "}
                to install the puzzle library; in production, contact support.
              </>
            )}
          </p>
        </Card>
      )}

      {puzzle && (
        <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-center">
          <Card className="lg:w-[700px]">
            <PuzzleBoard
              key={puzzle.id}
              puzzle={puzzle}
              onResult={handleResult}
              onStateChange={setBoardState}
              onTrainConcept={(tag) => navigate(`/train?concept=${encodeURIComponent(tag)}`)}
              onTrainOwnMoments={
                source === "db" && momentsAvailable > 0 && concept !== "mixed"
                  ? () => setSource("moments")
                  : undefined
              }
              ownMoments={
                source === "db" && momentsAvailable > 0
                  ? { count: momentsAvailable, label: concept === "mixed" ? null : prettyTag(concept) }
                  : null
              }
            />

            {finished && (
              <div className="mt-4 flex justify-end">
                <button type="button" className="btn btn-primary" onClick={handleNext}>
                  {index + 1 < total ? "Next puzzle →" : "See session summary →"}
                </button>
              </div>
            )}
          </Card>

          {/* The empty stretch beside/below the board carries the coaching:
              live state, session progress, and what this concept means. */}
          <aside className="flex w-full shrink-0 flex-col gap-4 lg:w-[380px]" aria-label="Session panel">
            <Card>
              <CardTitle>This session</CardTitle>
              <p className="mt-2 text-sm text-slate-300">{sessionStatus(boardState)}</p>
              <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-1.5" aria-hidden>
                  {Array.from({ length: total }, (_, i) => {
                    const done = results[i];
                    const current = i === index;
                    return (
                      <span
                        key={i}
                        className={`h-2.5 w-2.5 rounded-full ${
                          done?.solved
                            ? "bg-emerald-500"
                            : done
                              ? "bg-red-500/70"
                              : current
                                ? "bg-slate-300"
                                : "bg-slate-700"
                        }`}
                      />
                    );
                  })}
                </div>
                <span className="text-xs text-slate-500 tabular-nums">
                  {toSolve} / {total} solved
                </span>
              </div>
              <p
                className={`mt-3 text-xs italic ${
                  source === "moments" ? "text-amber-300/90" : "text-slate-500"
                }`}
              >
                {source === "moments"
                  ? "Straight from your games — the exact moments you misplayed."
                  : "Curated puzzles, filtered near your rating."}
              </p>
            </Card>

            {aboutKey && (aboutOneLiner || aboutRecord) && (
              <Card>
                <CardTitle>About {prettyTag(aboutKey)}</CardTitle>
                {aboutOneLiner && (
                  <p className="mt-2 text-sm leading-relaxed text-slate-300">{aboutOneLiner}</p>
                )}
                {aboutRecord && (
                  <p className="mt-3 text-xs text-slate-500">
                    Your record:{" "}
                    <span className="font-semibold text-slate-300 tabular-nums">
                      {aboutRecord.solve_rate}%
                    </span>{" "}
                    · {aboutRecord.solved} solved / {aboutRecord.attempts} tried
                  </p>
                )}
              </Card>
            )}
          </aside>
        </div>
      )}

      {!puzzle && queue.isSuccess && total > 0 && (
        <EmptyState title="Queue empty" body="Try a different concept." />
      )}
    </div>
  );
}
