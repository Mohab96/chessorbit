import { useMemo, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useDashboard, useGames, useTrainProgress, type GamesParams } from "../api/hooks";
import { errorMessage } from "../api/errors";
import { GameTable } from "../components/GameTable";
import { WeaknessList } from "../components/WeaknessList";
import { Card, CardTitle, ErrorNotice, LoadingBlock, PageHeader } from "../components/ui";
import { accuracyTextClass } from "../lib/concepts";
import { formatDelta } from "../lib/format";

function MetricCard({
  label,
  value,
  delta,
  deltaSuffix = "",
  hint,
}: {
  label: string;
  value: string;
  delta?: number | null;
  deltaSuffix?: string;
  hint?: string;
}) {
  const positive = (delta ?? 0) > 0;
  const negative = (delta ?? 0) < 0;
  return (
    <Card className="p-3.5">
      <p className="text-xs text-slate-400">{label}</p>
      <p className="mt-1 text-3xl font-bold tracking-tight text-slate-50 tabular-nums">{value}</p>
      <div className="mt-1 flex items-center gap-2">
        {delta != null && (
          <span
            className={`text-xs font-semibold ${
              positive ? "text-emerald-400" : negative ? "text-red-400" : "text-slate-400"
            }`}
          >
            {positive ? "▲" : negative ? "▼" : "■"} {formatDelta(delta, deltaSuffix)}
          </span>
        )}
        {hint && <span className="text-xs text-slate-500 italic">{hint}</span>}
      </div>
    </Card>
  );
}

function PhaseRow({ label, value }: { label: string; value: number | null }) {
  return (
    <div className="flex items-center gap-3">
      <span className="w-24 shrink-0 text-sm text-slate-300">{label}</span>
      <span className="h-2 min-w-0 flex-1 overflow-hidden rounded-full bg-slate-800" aria-hidden>
        <span
          className={`block h-full rounded-full ${
            value === null
              ? "bg-slate-600"
              : value > 75
                ? "bg-emerald-500"
                : value >= 60
                  ? "bg-amber-500"
                  : "bg-red-500"
          }`}
          style={{ width: value === null ? "0%" : `${Math.min(100, Math.max(0, value))}%` }}
        />
      </span>
      <span
        className={`w-16 shrink-0 text-right text-base font-bold tabular-nums ${
          value === null ? "text-slate-500" : accuracyTextClass(value)
        }`}
      >
        {value === null ? "—" : `${value.toFixed(1)}%`}
      </span>
    </div>
  );
}

function phaseInsight(phases: {
  opening: number | null;
  middlegame: number | null;
  endgame: number | null;
}): string {
  const entries = (
    [
      ["opening", phases.opening],
      ["middlegame", phases.middlegame],
      ["endgame", phases.endgame],
    ] as Array<[string, number | null]>
  ).filter((e): e is [string, number] => e[1] !== null && e[1] > 0);
  if (entries.length < 2) return "";
  const sorted = [...entries].sort((a, b) => a[1] - b[1]);
  const lowest = sorted[0];
  const highest = sorted[sorted.length - 1];
  if (highest[1] - lowest[1] < 5) {
    return "You're consistent across all three phases.";
  }
  return `Your ${lowest[0]} is ${(highest[1] - lowest[1]).toFixed(0)} points below your ${highest[0]}.`;
}

export function DashboardPage() {
  const navigate = useNavigate();
  const dashboard = useDashboard();
  const progress = useTrainProgress();
  const [page, setPage] = useState(1);
  const [sort, setSort] = useState<NonNullable<GamesParams["sort"]>>("date_desc");
  const games = useGames({ page, per_page: 10, sort });

  const trainConcept = (tag: string) => navigate(`/train?concept=${encodeURIComponent(tag)}`);

  const insight = useMemo(
    () => (dashboard.data ? phaseInsight(dashboard.data.phase_accuracy) : ""),
    [dashboard.data],
  );

  if (dashboard.isLoading) return <LoadingBlock label="Loading your dashboard…" />;
  if (dashboard.isError) {
    return (
      <ErrorNotice
        message={`Could not load the dashboard: ${errorMessage(dashboard.error)}`}
        onRetry={() => dashboard.refetch()}
      />
    );
  }
  const data = dashboard.data;
  if (!data) return null;

  const noGames = data.stats.games_analyzed === 0;

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title="Dashboard"
        subtitle={`Your last ${data.window_days} days at a glance`}
        right={
          <Link className="btn btn-secondary text-sm" to="/games">
            Import games
          </Link>
        }
      />

      {noGames && (
        <Card className="border-emerald-500/30 bg-emerald-500/5">
          <h2 className="text-base font-semibold text-slate-50">Connect your chess account</h2>
          <p className="mt-1 text-sm text-slate-300">
            No games yet. Add your Lichess or chess.com username and we'll analyze your last 50
            games in the background — usually within an hour.
          </p>
          <Link className="btn btn-primary mt-3" to="/settings">
            Connect an account
          </Link>
        </Card>
      )}

      {/* A. Metric cards */}
      <section aria-label="Metrics" className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <MetricCard
          label={`Games analyzed (${data.window_days}d)`}
          value={String(data.stats.games_analyzed)}
          delta={data.stats.games_delta}
          hint="vs previous window"
        />
        <MetricCard
          label="Win rate"
          value={`${data.stats.win_rate.toFixed(1)}%`}
          delta={data.stats.win_rate_delta}
          deltaSuffix=" pts"
          hint="vs previous window"
        />
        <MetricCard
          label="Average accuracy"
          value={data.stats.avg_accuracy != null ? `${data.stats.avg_accuracy.toFixed(1)}%` : "—"}
          delta={data.stats.accuracy_delta}
          deltaSuffix=" pts"
          hint="vs previous window"
        />
        <MetricCard
          label="ELO change"
          value={data.stats.elo_change != null ? formatDelta(data.stats.elo_change) : "—"}
          hint="first vs last game"
        />
      </section>

      {/*
        B–E: compact multi-category columns — phases/pattern/history stack on
        the left, the (top-5) weakness profile shares the top on the right, so
        several analytics are visible at first glance on wide screens.
      */}
      <div className="flex flex-col gap-4 xl:flex-row xl:items-start">
        <div className="flex min-w-0 flex-1 flex-col gap-4">
          {/* Accuracy by phase */}
          <section aria-label="Accuracy by phase">
            <Card>
              <CardTitle>Accuracy by phase</CardTitle>
              <div className="mt-3 flex flex-col gap-2.5">
                <PhaseRow label="Opening" value={data.phase_accuracy.opening} />
                <PhaseRow label="Middlegame" value={data.phase_accuracy.middlegame} />
                <PhaseRow label="Endgame" value={data.phase_accuracy.endgame} />
              </div>
              {insight && <p className="mt-3 text-sm text-slate-400 italic">{insight}</p>}
            </Card>
          </section>

          {/* Pattern spotlight */}
          {data.pattern && (
            <section aria-label="Pattern spotlight">
              <Card className="border-emerald-500/25 bg-emerald-500/5">
                <div className="flex items-center justify-between gap-2">
                  <CardTitle className="text-emerald-300">Pattern spotlight</CardTitle>
                  <span className="text-xs font-semibold tracking-wide text-emerald-400/70 uppercase">
                    from your games
                  </span>
                </div>
                <h2 className="mt-2 text-xl font-bold tracking-tight text-slate-50">
                  {data.pattern.headline}
                </h2>
                <p className="mt-1 text-base leading-relaxed text-slate-300">
                  {data.pattern.finding}
                </p>
                {data.pattern.evidence.length > 0 && (
                  <dl className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-3">
                    {data.pattern.evidence.map((ev) => (
                      <div
                        key={ev.label}
                        className="rounded-lg border border-emerald-500/20 bg-slate-900/40 px-2.5 py-1.5"
                      >
                        <dt className="text-xs text-slate-400">{ev.label}</dt>
                        <dd className="text-base font-semibold text-slate-100 tabular-nums">
                          {ev.value}
                        </dd>
                      </div>
                    ))}
                  </dl>
                )}
                <div className="mt-3 rounded-lg bg-slate-900/50 p-3">
                  <p className="text-xs font-semibold tracking-wide text-slate-400 uppercase">
                    Why it matters
                  </p>
                  <p className="mt-1 text-sm leading-relaxed text-slate-300">{data.pattern.why}</p>
                  <p className="mt-2 text-xs font-semibold tracking-wide text-slate-400 uppercase">
                    How to work on it
                  </p>
                  <p className="mt-1 text-sm leading-relaxed text-slate-300">{data.pattern.action}</p>
                </div>
                {data.pattern.cta_concept && (
                  <button
                    type="button"
                    className="btn btn-primary mt-3 min-h-9 px-3 py-1.5"
                    onClick={() => trainConcept(data.pattern!.cta_concept!)}
                  >
                    Train this pattern
                  </button>
                )}
              </Card>
            </section>
          )}

          {/* Game history */}
          <section aria-label="Game history">
            <div className="mb-2 flex items-center justify-between">
              <CardTitle>Game history</CardTitle>
              <Link className="btn btn-secondary min-h-8 px-2.5 py-1 text-sm" to="/games">
                All games
              </Link>
            </div>
            {games.isError && (
              <ErrorNotice
                className="mb-3"
                message={`Could not load games: ${errorMessage(games.error)}`}
                onRetry={() => games.refetch()}
              />
            )}
            <GameTable
              items={games.data?.items ?? []}
              total={games.data?.total ?? 0}
              page={games.data?.page ?? page}
              perPage={games.data?.per_page ?? 10}
              sort={sort}
              loading={games.isFetching}
              onSortChange={(s) => {
                setSort(s);
                setPage(1);
              }}
              onPageChange={setPage}
              onTagClick={trainConcept}
            />
          </section>
        </div>

        {/* Weakness profile (top 5 on the dashboard; the rest live on /weaknesses) */}
        <div className="flex flex-col gap-4 xl:w-[400px] xl:shrink-0">
          <section aria-label="Weakness profile">
            <Card>
              <div className="mb-1 flex items-center justify-between gap-2">
                <CardTitle>Weakness profile</CardTitle>
                <Link className="btn btn-secondary min-h-8 px-2.5 py-1 text-sm" to="/weaknesses">
                  View all
                </Link>
              </div>
              <WeaknessList
                items={data.weaknesses}
                progress={progress.data}
                onTrain={trainConcept}
                limit={5}
                viewAllTo="/weaknesses"
                compact
              />
            </Card>
          </section>
        </div>
      </div>
    </div>
  );
}
