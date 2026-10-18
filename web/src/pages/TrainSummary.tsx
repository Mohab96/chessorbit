/** Session summary (spec §5.5): solve rate, concepts, progress bars, next steps. */
import { Link, useLocation, useNavigate } from "react-router-dom";
import { useTrainProgress } from "../api/hooks";
import { Card, CardTitle, EmptyState, PageHeader } from "../components/ui";
import { prettyTag } from "../lib/concepts";
import type { SessionResult } from "./Train";

interface SummaryState {
  results?: SessionResult[];
  concept?: string;
}

export function TrainSummaryPage() {
  const location = useLocation();
  const navigate = useNavigate();
  const progress = useTrainProgress();
  const state = (location.state as SummaryState | null) ?? {};
  const results = state.results ?? [];
  const concept = state.concept ?? "mixed";

  if (results.length === 0) {
    return (
      <EmptyState
        title="No session data"
        body="Finish a training session to see your summary here."
        action={
          <Link className="btn btn-primary" to="/train">
            Start training
          </Link>
        }
      />
    );
  }

  const solved = results.filter((r) => r.solved).length;
  const rate = Math.round((solved / results.length) * 100);

  // Group by concept (a session can mix concepts).
  const byConcept = new Map<string, { attempts: number; solved: number }>();
  for (const r of results) {
    const row = byConcept.get(r.concept) ?? { attempts: 0, solved: 0 };
    row.attempts += 1;
    if (r.solved) row.solved += 1;
    byConcept.set(r.concept, row);
  }

  const progressByConcept = new Map((progress.data ?? []).map((p) => [p.concept.toLowerCase(), p]));

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title="Session summary"
        subtitle={`${results.length} puzzle${results.length === 1 ? "" : "s"} · ${solved} solved`}
      />

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <Card className="text-center">
          <p className="text-xs text-slate-400">Solve rate</p>
          <p
            className={`mt-1 text-3xl font-bold tracking-tight tabular-nums ${
              rate >= 70 ? "text-emerald-400" : rate >= 50 ? "text-amber-400" : "text-red-400"
            }`}
          >
            {rate}%
          </p>
        </Card>
        <Card className="text-center">
          <p className="text-xs text-slate-400">Solved</p>
          <p className="mt-1 text-3xl font-bold tracking-tight text-slate-100 tabular-nums">
            {solved}
            <span className="text-xl font-semibold text-slate-500">/{results.length}</span>
          </p>
        </Card>
        <Card className="text-center">
          <p className="text-xs text-slate-400">Concepts practiced</p>
          <p className="mt-1 text-3xl font-bold tracking-tight text-slate-100 tabular-nums">
            {byConcept.size}
          </p>
        </Card>
      </div>

      <Card>
        <CardTitle>By concept</CardTitle>
        <ul className="mt-3 flex flex-col gap-3">
          {[...byConcept.entries()].map(([tag, row]) => {
            const overall = progressByConcept.get(tag.toLowerCase());
            return (
              <li key={tag}>
                <div className="flex items-baseline justify-between gap-2 text-base">
                  <span className="font-semibold text-slate-100">{prettyTag(tag)}</span>
                  <span className="text-slate-400 tabular-nums">
                    {row.solved}/{row.attempts} solved
                  </span>
                </div>
                <div className="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                  <div
                    className="h-full rounded-full bg-emerald-500"
                    style={{ width: `${Math.round((row.solved / row.attempts) * 100)}%` }}
                  />
                </div>
                {overall && (
                  <p className="mt-1 text-sm text-slate-500 tabular-nums">
                    All time: {overall.solve_rate}% solve rate
                    {typeof overall.previous_rate === "number" &&
                      ` — ${overall.previous_rate}% → ${overall.solve_rate}%`}
                    {overall.trend > 0 ? " · improving ↑" : overall.trend < 0 ? " · slipping ↓" : ""}
                  </p>
                )}
              </li>
            );
          })}
        </ul>
      </Card>

      {progress.data && progress.data.length > 0 && (
        <Card>
          <CardTitle>Progress across concepts</CardTitle>
          <p className="mt-1 text-xs text-slate-500">
            Solve rates over the last 4 weeks (from your attempt history).
          </p>
          <ul className="mt-3 flex flex-col gap-2">
            {progress.data.map((row) => (
              <li key={row.concept} className="flex items-center gap-3">
                <span className="w-32 shrink-0 truncate text-sm text-slate-300">
                  {prettyTag(row.label || row.concept)}
                </span>
                <span className="h-2 flex-1 overflow-hidden rounded-full bg-slate-800">
                  <span
                    className={`block h-full ${
                      row.solve_rate >= 70
                        ? "bg-emerald-500"
                        : row.solve_rate >= 50
                          ? "bg-amber-500"
                          : "bg-red-500"
                    }`}
                    style={{ width: `${Math.min(100, row.solve_rate)}%` }}
                  />
                </span>
                <span className="w-10 shrink-0 text-right text-sm text-slate-400 tabular-nums">
                  {row.solve_rate}%
                </span>
                <span
                  className={`w-8 shrink-0 text-right text-sm tabular-nums ${
                    row.trend > 0 ? "text-emerald-400" : row.trend < 0 ? "text-red-400" : "text-slate-500"
                  }`}
                >
                  {row.trend > 0 ? `▲${row.trend}` : row.trend < 0 ? `▼${Math.abs(row.trend)}` : "—"}
                </span>
              </li>
            ))}
          </ul>
        </Card>
      )}

      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary flex-1"
          onClick={() => navigate(`/train?concept=${encodeURIComponent(concept)}`)}
        >
          Train again
        </button>
        <Link className="btn btn-secondary flex-1" to="/dashboard">
          Back to dashboard
        </Link>
      </div>
    </div>
  );
}
