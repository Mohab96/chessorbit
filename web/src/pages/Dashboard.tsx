import { useMemo, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { useDashboard, useGames, useMe, useTrainProgress, type GamesParams } from "../api/hooks";
import { errorMessage } from "../api/errors";
import type { DashboardWindow, Weakness } from "../api/types";
import { GameTable } from "../components/GameTable";
import { PatternDeck } from "../components/PatternDeck";
import { WeaknessList } from "../components/WeaknessList";
import { Card, CardTitle, ErrorNotice, LoadingBlock } from "../components/ui";
import { accuracyTextClass } from "../lib/concepts";
import { formatDelta } from "../lib/format";

type GameFilter = "all" | "win" | "loss" | "draw";

const iconPaths: Record<string, string> = {
  games: "M6 7h12v10H6zM9 7V4h6v3M9 17v3h6v-3M3 10v4M21 10v4",
  trophy: "M8 21h8m-4-4v4M7 4h10v5a5 5 0 0 1-10 0V4Zm0 2H4v2a4 4 0 0 0 4 4m9-6h3v2a4 4 0 0 1-4 4",
  target: "M12 3v2m0 14v2m9-9h-2M5 12H3m15.36-6.36-1.42 1.42M7.06 16.94l-1.42 1.42m12.72 0-1.42-1.42M7.06 7.06 5.64 5.64M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0Zm4 0a8 8 0 1 1-16 0 8 8 0 0 1 16 0Z",
  elo: "M4 19V9m5 10V5m5 14v-7m5 7V3M2 19h20",
  calendar: "M7 3v3m10-3v3M4 8h16M5 5h14a1 1 0 0 1 1 1v13H4V6a1 1 0 0 1 1-1Z",
  spark: "m12 3 1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8L12 3Zm7 13 .8 2.2L22 19l-2.2.8L19 22l-.8-2.2L16 19l2.2-.8L19 16Z",
};

function Icon({ name, className = "h-5 w-5" }: { name: string; className?: string }) {
  return <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className={className}><path d={iconPaths[name]} /></svg>;
}

function MetricCard({
  label, value, delta, deltaSuffix = "", hint, icon, tint = "emerald",
}: {
  label: string; value: string; delta?: number | null; deltaSuffix?: string; hint?: string; icon: string; tint?: "emerald" | "red" | "blue" | "amber";
}) {
  const tintClass = {
    emerald: "bg-emerald-400/10 text-emerald-300",
    red: "bg-red-400/10 text-red-300",
    blue: "bg-sky-400/10 text-sky-300",
    amber: "bg-amber-400/10 text-amber-300",
  }[tint];
  const positive = (delta ?? 0) > 0;
  const negative = (delta ?? 0) < 0;
  return (
    <Card className="min-w-0 p-3.5 sm:p-4">
      <div className="flex items-start gap-3">
        <span className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-xl ${tintClass}`}><Icon name={icon} /></span>
        <div className="min-w-0 flex-1">
          <p className="text-sm font-medium text-slate-300">{label}</p>
          <p className="mt-0.5 truncate text-[27px] font-bold leading-tight tracking-tight text-slate-50 tabular-nums">{value}</p>
          <div className="mt-1 flex flex-wrap items-center gap-x-2 text-xs">
            {delta != null && <span className={`font-semibold tabular-nums ${positive ? "text-emerald-300" : negative ? "text-red-300" : "text-slate-400"}`}>
              {positive ? "▲" : negative ? "▼" : "·"} {formatDelta(delta, deltaSuffix)}
            </span>}
            {hint && <span className="text-slate-500">{hint}</span>}
          </div>
        </div>
      </div>
    </Card>
  );
}

function PhaseRow({ label, value }: { label: string; value: number | null }) {
  const color = value === null ? "bg-slate-600" : value >= 75 ? "bg-emerald-400" : value >= 60 ? "bg-amber-400" : "bg-red-400";
  return (
    <div className="flex items-center gap-2.5">
      <span className="w-[92px] shrink-0 text-sm text-slate-300">{label}</span>
      <span className="h-2 min-w-0 flex-1 overflow-hidden rounded-full bg-slate-800" aria-hidden>
        <span className={`block h-full rounded-full transition-[width] ${color}`} style={{ width: value === null ? "0%" : `${Math.min(100, Math.max(0, value))}%` }} />
      </span>
      <span className={`w-12 shrink-0 text-right text-sm font-semibold tabular-nums ${value === null ? "text-slate-500" : accuracyTextClass(value)}`}>{value === null ? "—" : `${value.toFixed(1)}%`}</span>
    </div>
  );
}

function phaseInsight(phases: { opening: number | null; middlegame: number | null; endgame: number | null }): string {
  const entries = ([
    ["opening", phases.opening], ["middlegame", phases.middlegame], ["endgame", phases.endgame],
  ] as Array<[string, number | null]>).filter((entry): entry is [string, number] => entry[1] !== null);
  if (entries.length < 2) return "More analyzed games are needed to compare your phases.";
  const sorted = [...entries].sort((a, b) => a[1] - b[1]);
  const low = sorted[0];
  const high = sorted[sorted.length - 1];
  return high[1] - low[1] < 5
    ? "Your accuracy is fairly consistent across the three phases."
    : `Your ${low[0]} accuracy is ${(high[1] - low[1]).toFixed(0)} points below your ${high[0]}.`;
}

function TrendChart({ points, periodLabel }: { points: Array<{ date: string; accuracy: number }>; periodLabel: string }) {
  const formatted = useMemo(() => points.map((point) => ({
    ...point,
    shortDate: new Date(`${point.date}T00:00:00`).toLocaleDateString(undefined, { month: "short", day: "numeric" }),
  })), [points]);
  return (
    <Card className="min-w-0 p-4">
      <div className="flex items-start justify-between gap-2">
        <div><CardTitle>Performance Trend</CardTitle><p className="mt-1 text-xs text-slate-500">Daily average accuracy · {periodLabel}</p></div>
        <span className="rounded-xl border border-emerald-400/15 bg-emerald-400/10 px-3 py-1.5 text-center">
          <strong className="block text-sm text-emerald-300 tabular-nums">{points.length ? `${points[points.length - 1].accuracy.toFixed(1)}%` : "—"}</strong>
          <span className="text-[10px] text-slate-500">latest</span>
        </span>
      </div>
      {formatted.length < 2 ? (
        <div className="mt-4 flex h-[150px] items-center justify-center rounded-lg border border-dashed border-slate-800 px-5 text-center text-sm text-slate-500">A trend appears after analyzed games on at least two different days.</div>
      ) : (
        <div className="mt-2 h-[160px] w-full" role="img" aria-label={`Daily accuracy trend · ${periodLabel}`}>
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart data={formatted} margin={{ top: 8, right: 4, bottom: 0, left: -15 }}>
              <defs><linearGradient id="dashboardAccuracyFill" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor="#10d99a" stopOpacity={0.25} /><stop offset="100%" stopColor="#10d99a" stopOpacity={0.01} /></linearGradient></defs>
              <CartesianGrid stroke="#182332" strokeDasharray="3 4" vertical={false} />
              <XAxis dataKey="shortDate" tick={{ fill: "#738198", fontSize: 10 }} axisLine={{ stroke: "#253246" }} tickLine={false} minTickGap={28} />
              <YAxis domain={[40, 100]} ticks={[40, 50, 60, 70, 80, 90, 100]} tickFormatter={(value: number) => `${value}%`} tick={{ fill: "#738198", fontSize: 10 }} axisLine={false} tickLine={false} />
              <Tooltip contentStyle={{ background: "#0b1420", border: "1px solid #26364a", borderRadius: 10, color: "#e6edf3", fontSize: 12 }} labelStyle={{ color: "#8b949e" }} formatter={(value) => [`${Number(value).toFixed(1)}%`, "Accuracy"]} labelFormatter={(_, payload) => payload?.[0]?.payload?.date ?? ""} />
              <Area type="monotone" dataKey="accuracy" stroke="#10d99a" strokeWidth={2.5} fill="url(#dashboardAccuracyFill)" dot={false} activeDot={{ r: 4, fill: "#10d99a", stroke: "#07120f", strokeWidth: 2 }} />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      )}
    </Card>
  );
}

function SelectRange({ value, onChange }: { value: DashboardWindow; onChange: (next: DashboardWindow) => void }) {
  return (
    <label className="group relative flex min-h-11 min-w-[178px] items-center gap-2.5 rounded-xl border border-slate-700/80 bg-slate-900/80 px-3.5 text-sm text-slate-200 shadow-sm transition duration-200 hover:border-emerald-500/50 hover:shadow-[0_0_22px_rgba(0,200,150,0.10)] focus-within:border-emerald-500/70 focus-within:ring-2 focus-within:ring-emerald-500/20">
      <span className="flex h-7 w-7 items-center justify-center rounded-lg bg-emerald-500/10 text-emerald-400 transition-colors group-hover:bg-emerald-500/15"><Icon name="calendar" className="h-4 w-4" /></span>
      <span className="sr-only">Dashboard date range</span>
      <select value={value} onChange={(event) => onChange(event.target.value as DashboardWindow)} className="min-h-10 min-w-0 flex-1 cursor-pointer appearance-none bg-transparent pr-5 font-medium text-slate-100 outline-none">
        <option value="30d">Last 30 days</option><option value="90d">Last 90 days</option>
        <option value="all">All time</option>
      </select>
      <span aria-hidden className="pointer-events-none absolute right-3 text-[10px] text-slate-400 transition-transform duration-200 group-hover:translate-y-0.5">⌄</span>
    </label>
  );
}

function ResultFilters({ value, onChange }: { value: GameFilter; onChange: (next: GameFilter) => void }) {
  const options: Array<[GameFilter, string]> = [["all", "All games"], ["win", "Wins"], ["loss", "Losses"], ["draw", "Draws"]];
  return <div className="flex max-w-full overflow-x-auto rounded-xl border border-slate-800 bg-slate-900/80 p-1" role="group" aria-label="Filter recent games by result">
    {options.map(([key, label]) => <button type="button" key={key} aria-pressed={value === key} onClick={() => onChange(key)} className={`min-h-8 shrink-0 rounded-lg px-3 text-xs font-medium transition-colors ${value === key ? "bg-emerald-400/15 text-emerald-200 shadow-sm" : "text-slate-400 hover:text-slate-100"}`}>{label}</button>)}
  </div>;
}

export function DashboardPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const rawWindow = searchParams.get("window");
  const windowKey: DashboardWindow = rawWindow === "90d" || rawWindow === "all" ? rawWindow : "30d";
  const days = windowKey === "all" ? 0 : windowKey === "90d" ? 90 : 30;
  const periodLabel = windowKey === "all" ? "all time" : `last ${days} days`;
  const rawResult = searchParams.get("result") ?? "all";
  const resultFilter: GameFilter = rawResult === "win" || rawResult === "loss" || rawResult === "draw" ? rawResult : "all";
  const dashboard = useDashboard(windowKey);
  const me = useMe();
  const progress = useTrainProgress();
  const [page, setPage] = useState(1);
  const [sort, setSort] = useState<NonNullable<GamesParams["sort"]>>("date_desc");
  const games = useGames({ page, per_page: 5, sort, result: resultFilter === "all" ? undefined : resultFilter, window_days: windowKey === "all" ? undefined : days });

  const trainConcept = (tag: string) => navigate(`/train?concept=${encodeURIComponent(tag)}`);
  const setWindow = (next: DashboardWindow) => {
    const params = new URLSearchParams(searchParams);
    params.set("window", next);
    setSearchParams(params);
    setPage(1);
  };
  const setResult = (next: GameFilter) => {
    const params = new URLSearchParams(searchParams);
    if (next === "all") params.delete("result"); else params.set("result", next);
    setSearchParams(params);
    setPage(1);
  };

  if (dashboard.isLoading) return <LoadingBlock label="Loading your dashboard…" />;
  if (dashboard.isError) return <ErrorNotice message={`Could not load the dashboard: ${errorMessage(dashboard.error)}`} onRetry={() => dashboard.refetch()} />;
  const data = dashboard.data;
  if (!data) return null;
  const noGames = data.stats.games_analyzed === 0;
  const previousGames = data.stats.games_previous ?? 0;
  const gameChangePct = previousGames > 0 && data.stats.games_delta != null ? (data.stats.games_delta / previousGames) * 100 : null;

  return (
    <div className={`flex min-w-0 flex-col gap-4 transition-opacity ${dashboard.isFetching ? "opacity-[.78]" : "opacity-100"}`}>
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0">
          <h1 className="text-[26px] font-bold leading-tight tracking-tight text-slate-50">Dashboard</h1>
          <p className="mt-1 text-sm text-slate-400">Your chess progress and key insights at a glance.</p>
        </div>
        <div className="ml-auto flex flex-wrap items-center justify-end gap-2">
          <SelectRange value={windowKey} onChange={setWindow} />
          <Link className="btn min-h-10 border border-emerald-400/20 bg-emerald-400 px-3.5 text-sm font-semibold text-[#06120e] hover:bg-emerald-300" to="/games">
            <Icon name="games" className="h-4 w-4" />Import games
          </Link>
          <Link to="/settings" title={me.data?.email ?? "Profile settings"} aria-label="Open account settings" className="relative flex h-10 w-10 items-center justify-center overflow-hidden rounded-full border border-slate-700 bg-slate-900 text-sky-300 transition hover:border-emerald-400/60">
            <span className="flex h-7 w-7 items-center justify-center rounded-full bg-slate-800"><svg viewBox="0 0 24 24" className="h-5 w-5" fill="currentColor" aria-hidden="true"><path d="M12 12a4.1 4.1 0 1 0 0-8.2A4.1 4.1 0 0 0 12 12Zm0 2c-4.25 0-7.7 2.35-7.7 5.25V21h15.4v-1.75C19.7 16.35 16.25 14 12 14Z" /></svg></span>
            {me.data?.profile_image_url && <img src={me.data.profile_image_url} alt="" referrerPolicy="no-referrer" className="absolute inset-0 h-full w-full object-cover" onError={(event) => { event.currentTarget.style.display = "none"; }} />}
          </Link>
        </div>
      </header>

      {noGames && <Card className="border-emerald-400/20 bg-emerald-400/[.04]">
        <h2 className="text-base font-semibold text-slate-50">Connect your chess account</h2>
        <p className="mt-1 text-sm text-slate-300">No games have been analyzed in this period. Connect Lichess or chess.com to bring in your games.</p>
        <Link className="btn btn-primary mt-3" to="/settings#accounts">Connect an account</Link>
      </Card>}

      <section aria-label="Performance summary" className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <MetricCard label="Games Analyzed" value={String(data.stats.games_analyzed)} delta={gameChangePct} deltaSuffix="%" hint={windowKey === "all" ? "all analyzed games" : `${formatDelta(data.stats.games_delta ?? 0)} games vs previous period`} icon="games" />
        <MetricCard label="Win Rate" value={`${data.stats.win_rate.toFixed(1)}%`} delta={data.stats.win_rate_delta} deltaSuffix=" pp" hint={windowKey === "all" ? "across all games" : "vs previous period"} icon="trophy" tint="blue" />
        <MetricCard label="Average Accuracy" value={data.stats.avg_accuracy != null ? `${data.stats.avg_accuracy.toFixed(1)}%` : "—"} delta={data.stats.accuracy_delta} deltaSuffix=" pp" hint={windowKey === "all" ? "across all games" : "vs previous period"} icon="target" tint="amber" />
        <MetricCard label="ELO Change" value={data.stats.elo_change != null ? `${data.stats.elo_change > 0 ? "+" : ""}${data.stats.elo_change}` : "—"} hint={data.stats.elo_change == null ? "Not enough rating history" : "First to last rated game"} icon="elo" tint="red" />
      </section>

      <section aria-label="Performance analytics" className="grid min-w-0 grid-cols-1 gap-3 xl:grid-cols-[1.35fr_1fr_1fr]">
        <TrendChart points={data.trend ?? []} periodLabel={periodLabel} />
        <Card className="min-w-0 p-4">
          <CardTitle>Accuracy by Game Phase</CardTitle>
          <div className="mt-4 flex flex-col gap-4">
            <PhaseRow label="Opening" value={data.phase_accuracy.opening} />
            <PhaseRow label="Middlegame" value={data.phase_accuracy.middlegame} />
            <PhaseRow label="Endgame" value={data.phase_accuracy.endgame} />
          </div>
          <p className="mt-4 rounded-xl border border-slate-700/80 bg-slate-950/50 px-3 py-2.5 text-xs leading-relaxed text-slate-300">
            <span className="mr-2 text-emerald-300">ⓘ</span>{phaseInsight(data.phase_accuracy)}
          </p>
        </Card>
        <Card className="min-w-0 p-4">
          <div className="mb-1 flex items-center justify-between gap-2"><CardTitle>Weaknesses</CardTitle><Link className="text-xs font-medium text-slate-300 hover:text-emerald-300" to={`/weaknesses?window=${windowKey}`}>View all →</Link></div>
          <WeaknessList items={(data.weaknesses as Weakness[]).slice(0, 3)} progress={progress.data} onTrain={trainConcept} compact />
        </Card>
      </section>

      <section aria-label="Pattern spotlight">
        <Card className="pattern-spotlight-card border-emerald-400/20 bg-[linear-gradient(110deg,rgba(4,24,24,.98),rgba(10,16,29,.98)_48%,rgba(11,18,32,.98))] p-4 sm:p-5">
          {data.patterns.length > 0 ? <PatternDeck patterns={data.patterns} onTrainConcept={trainConcept} scope={me.data?.id ?? "unknown-user"} windowLabel={periodLabel} /> : (
            <div className="flex min-h-[125px] flex-col items-center justify-center text-center">
              <span className="mb-2 flex h-10 w-10 items-center justify-center rounded-xl bg-emerald-400/10 text-emerald-300"><Icon name="spark" /></span>
              <h2 className="text-base font-semibold text-slate-100">Pattern Spotlight</h2>
              <p className="mt-1 max-w-lg text-sm text-slate-400">{data.pattern_status === "unavailable" ? "Personalized pattern coaching is unavailable right now. Your measured game statistics and weaknesses remain available." : `No recurring pattern stands out for ${periodLabel}. More analyzed games may provide enough evidence to surface one.`}</p>
            </div>
          )}
        </Card>
      </section>

      <section aria-label="Recent games">
        <div className="mb-2 flex flex-wrap items-center justify-between gap-3">
          <h2 className="text-lg font-semibold tracking-tight text-slate-100">Recent Games</h2>
          <div className="flex flex-wrap items-center gap-2"><ResultFilters value={resultFilter} onChange={setResult} /><Link className="whitespace-nowrap text-xs font-medium text-slate-300 hover:text-emerald-300" to="/games">View all games →</Link></div>
        </div>
        {games.isError && <ErrorNotice className="mb-3" message={`Could not load games: ${errorMessage(games.error)}`} onRetry={() => games.refetch()} />}
        <GameTable
          items={games.data?.items ?? []}
          total={games.data?.total ?? 0}
          page={games.data?.page ?? page}
          perPage={games.data?.per_page ?? 5}
          sort={sort}
          loading={games.isFetching}
          dashboardMode
          onSortChange={(next) => { setSort(next); setPage(1); }}
          onPageChange={setPage}
          onTagClick={trainConcept}
        />
      </section>
    </div>
  );
}
