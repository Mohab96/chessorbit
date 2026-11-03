import { useEffect, useMemo, type ReactNode } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { useConceptDetail } from "../api/hooks";
import type { MomentPhaseFilter, MomentResultFilter, WeaknessProfileMoment, WeaknessWindowKey } from "../api/types";
import { MomentBoard } from "../components/MomentBoard";
import { Chip, Pill, WindowSegment } from "../components/weaknesses/Controls";
import { Card } from "../components/ui";
import { breakdownPercentages, formatDate, formatOpponent, formatSwing } from "../lib/weaknessFormat";
import { eventTypeLabel, prettyTag } from "../lib/concepts";

const WINDOWS: WeaknessWindowKey[] = ["30d", "90d", "all"];
const PHASES: Array<{ value: Exclude<MomentPhaseFilter, "all">; label: string }> = [
  { value: "opening", label: "Opening" },
  { value: "middlegame", label: "Middlegame" },
  { value: "endgame", label: "Endgame" },
];
const RESULTS: Array<{ value: Exclude<MomentResultFilter, "draw">; label: string }> = [
  { value: "all", label: "All" },
  { value: "loss", label: "Lost" },
  { value: "win", label: "Won" },
];

export function WeaknessMomentsPage() {
  const { tag } = useParams<{ tag: string }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const windowParam = searchParams.get("window");
  const windowKey: WeaknessWindowKey = WINDOWS.includes(windowParam as WeaknessWindowKey)
    ? (windowParam as WeaknessWindowKey)
    : "90d";
  const resultParam = searchParams.get("result");
  const result: MomentResultFilter = resultParam === "loss" || resultParam === "win" ? resultParam : "all";
  const phaseParam = searchParams.get("phase");
  const phase: MomentPhaseFilter = PHASES.some((item) => item.value === phaseParam)
    ? (phaseParam as MomentPhaseFilter)
    : "all";
  const query = useConceptDetail(tag, { window: windowKey, result, phase });

  useEffect(() => {
    if (windowParam === windowKey && resultParam === result && phaseParam === phase) return;
    const next = new URLSearchParams(searchParams);
    next.set("window", windowKey);
    next.set("result", result);
    next.set("phase", phase);
    next.set("offset", "0");
    setSearchParams(next, { replace: true });
  }, [phase, phaseParam, result, resultParam, searchParams, setSearchParams, windowKey, windowParam]);

  const updateFilter = (key: "window" | "result" | "phase", value: string) => {
    const next = new URLSearchParams(searchParams);
    next.set(key, value);
    next.set("offset", "0");
    setSearchParams(next);
  };
  const clearFilters = () => {
    const next = new URLSearchParams(searchParams);
    next.set("result", "all");
    next.set("phase", "all");
    next.set("offset", "0");
    setSearchParams(next);
  };

  const firstPage = query.data?.pages[0];
  const lastPage = query.data?.pages.at(-1);
  const moments = useMemo(() => query.data?.pages.flatMap((page) => page.moments) ?? [], [query.data]);
  if (query.isLoading && !query.data) return <ConceptDetailSkeleton />;
  if (query.isError && !query.data) {
    return (
      <Card className="border-[#f85149]/30 bg-[#0b1220] p-5">
        <p className="text-base font-semibold text-[#e6edf3]">Couldn’t load these moments</p>
        <p className="mt-1 text-sm text-[#8b949e]">{query.error instanceof Error ? query.error.message : "Please try again."}</p>
        <button type="button" className="weakness-secondary mt-3" onClick={() => query.refetch()}>Retry</button>
      </Card>
    );
  }
  if (!firstPage) return null;

  const { concept, summary } = firstPage;
  const pageInfo = lastPage?.pageInfo ?? firstPage.pageInfo;
  const isFiltered = result !== "all" || phase !== "all";
  const noMomentsInWindow = summary.momentCount === 0;
  const noFilteredMoments = !noMomentsInWindow && pageInfo.totalMatching === 0;
  const trainParams = new URLSearchParams({ concept: concept.slug, source: "moments", count: "10" });

  return (
    <div className="flex min-w-0 flex-col gap-4" aria-busy={query.isFetching}>
      <Link className="inline-flex min-h-10 w-fit items-center rounded-lg px-2 text-sm text-[#8b949e] hover:bg-[#111827] hover:text-[#e6edf3] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#00c896]" to={`/weaknesses?window=${windowKey}`}>
        ← All weaknesses
      </Link>

      <header className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 max-w-[720px]">
          <h1 className="text-3xl leading-tight font-bold text-[#e6edf3] sm:text-4xl">{concept.label}</h1>
          <p className="mt-2 text-base leading-relaxed text-[#8b949e]">{concept.description}</p>
        </div>
        <div className="flex flex-col items-start gap-1.5">
          <Link className="weakness-primary" to={`/train?${trainParams.toString()}`}>
            Drill 10 of your mistakes
          </Link>
          <span className="text-sm text-[#6e7b8c]">Puzzles built from your own games</span>
        </div>
      </header>

      <SummaryStrip summary={summary} />
      <div className="grid min-w-0 grid-cols-2 gap-3 max-[640px]:grid-cols-1">
        <BreakdownCard
          title="When it happens"
          labels={["Opening", "Middlegame", "Endgame"]}
          values={[summary.byPhase.opening, summary.byPhase.middlegame, summary.byPhase.endgame]}
          colors={["#58a6ff", "#f0b429", "#f85149"]}
        />
        <BreakdownCard
          title="Which color"
          labels={["White", "Black"]}
          values={[summary.byColor.white, summary.byColor.black]}
          colors={["#e6edf3", "#566274"]}
        />
      </div>

      <section className="flex min-w-0 flex-wrap items-center justify-between gap-3 rounded-xl border border-[#1a2333] bg-[#0b1220] p-3" aria-label="Moment filters">
        <div className="flex flex-wrap items-center gap-2">
          <WindowSegment value={windowKey} onChange={(value) => updateFilter("window", value)} />
          <div className="flex flex-wrap gap-1.5" aria-label="Result" role="group">
            {RESULTS.map((item) => <Chip key={item.value} active={result === item.value} onClick={() => updateFilter("result", item.value)}>{item.label}</Chip>)}
          </div>
          <div className="flex flex-wrap gap-1.5" aria-label="Phase" role="group">
            {[{ value: "all", label: "All" }, ...PHASES].map((item) => (
              <Chip key={item.value} active={phase === item.value} onClick={() => updateFilter("phase", item.value)}>{item.label}</Chip>
            ))}
          </div>
        </div>
        <span className="text-sm tabular-nums text-[#8b949e]" aria-live="polite">
          Showing {moments.length} of {pageInfo.totalMatching}
          {query.isFetching && <span className="ml-2 text-[#6e7b8c]">Updating…</span>}
        </span>
      </section>

      {(query.isError || query.isFetchNextPageError) && query.data && (
        <div className="rounded-xl border border-[#f85149]/30 bg-[#0b1220] p-4" role="alert">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <span className="text-sm text-[#f0a09a]">Couldn’t update these moments.</span>
            <button type="button" className="weakness-secondary" onClick={() => query.refetch()}>Retry</button>
          </div>
        </div>
      )}

      {noMomentsInWindow ? (
        <EmptyPanel>No {concept.label} mistakes in this period.</EmptyPanel>
      ) : noFilteredMoments ? (
        <EmptyPanel>
          <p>No moments match these filters.</p>
          {isFiltered && <button type="button" className="weakness-secondary mt-3" onClick={clearFilters}>Clear filters</button>}
        </EmptyPanel>
      ) : (
        <>
          <div className={`grid min-w-0 auto-rows-fr grid-cols-1 items-stretch gap-4 transition-opacity xl:grid-cols-2 2xl:grid-cols-3 ${query.isFetching ? "opacity-70" : "opacity-100"}`}>
            {moments.map((moment) => <ConceptMomentCard key={moment.id} moment={moment} conceptLabel={concept.label} />)}
            {query.isFetchingNextPage && Array.from({ length: 3 }, (_, i) => <MomentCardSkeleton key={`next-${i}`} />)}
          </div>
          {pageInfo.hasMore && (
            <button
              type="button"
              className="weakness-secondary mx-auto min-h-10 px-4"
              disabled={query.isFetchingNextPage}
              onClick={() => query.fetchNextPage()}
            >
              {query.isFetchingNextPage ? "Loading…" : `Show ${Math.max(0, pageInfo.totalMatching - moments.length)} more`}
            </button>
          )}
        </>
      )}
    </div>
  );
}

function SummaryStrip({ summary }: { summary: NonNullable<ReturnType<typeof useConceptDetail>["data"]>["pages"][number]["summary"] }) {
  return (
    <div className="grid grid-cols-4 gap-2 max-[700px]:grid-cols-2">
      <SummaryStat label="Moments" value={String(summary.momentCount)} />
      <SummaryStat label="Games affected" value={String(summary.gamesAffected)} />
      <SummaryStat label="Est. ELO cost" value={`+${summary.estEloCost}`} color="text-[#f85149]" />
      <SummaryStat label="Puzzle solve rate" value={summary.solve ? `${Math.round(summary.solve.rate * 100)}%` : "-"} color={summary.solve ? "text-[#3fb950]" : "text-[#8b949e]"} title={summary.solve ? undefined : "Needs at least 5 puzzle attempts"} />
    </div>
  );
}

function SummaryStat({ label, value, color = "text-[#e6edf3]", title }: { label: string; value: string; color?: string; title?: string }) {
  return (
    <div className="min-w-0 rounded-xl border border-[#1a2333] bg-[#0b1220] px-4 py-3.5" title={title}>
      <p className="truncate text-xs text-[#6e7b8c]">{label}</p>
      <p className={`mt-1 text-2xl leading-tight font-semibold tabular-nums ${color}`}>{value}</p>
    </div>
  );
}

function BreakdownCard({ title, labels, values, colors }: { title: string; labels: string[]; values: number[]; colors: string[] }) {
  const total = values.reduce((sum, value) => sum + value, 0);
  if (total === 0) return null;
  const percents = breakdownPercentages(values);
  return (
    <Card className="min-w-0 border-[#1a2333] bg-[#0b1220] p-4">
      <h2 className="text-sm font-medium text-[#8b949e]">{title}</h2>
      <div className="mt-3 flex h-2.5 gap-[2px] overflow-hidden rounded-full" role="img" aria-label={`${title}: ${labels.map((label, i) => `${label} ${percents[i]}%`).join(", ")}`}>
        {values.map((value, index) => value > 0 && (
          <span key={labels[index]} style={{ flexGrow: value, flexBasis: 0, backgroundColor: colors[index] }} />
        ))}
      </div>
      <div className="mt-2.5 flex flex-wrap gap-x-4 gap-y-1.5">
        {labels.map((label, index) => (
          <span key={label} className="inline-flex items-center gap-1.5 text-xs text-[#8b949e]">
            <span className="h-2 w-2 rounded-full" style={{ backgroundColor: colors[index] }} />
            {label} {percents[index]}%
          </span>
        ))}
      </div>
    </Card>
  );
}

function ConceptMomentCard({ moment, conceptLabel }: { moment: WeaknessProfileMoment; conceptLabel: string }) {
  const resultPill = moment.result === "loss" ? <Pill tone="loss">Lost</Pill>
    : moment.result === "win" ? <Pill tone="win">Won</Pill>
      : <Pill tone="draw">Draw</Pill>;
  const alt = `Position before move ${moment.moveNumber}: you played ${moment.playedSan}, best was ${moment.bestSan}`;
  return (
    <article className="grid h-full min-h-[680px] min-w-0 grid-cols-1 overflow-hidden rounded-xl border border-[#1a2333] bg-[#0b1220] transition-colors hover:border-[#2a3b52] sm:min-h-[430px] sm:grid-cols-[190px_minmax(0,1fr)]">
      <div className="flex flex-col gap-2.5 border-b border-[#162132] bg-[#080e1a] p-3.5 sm:border-b-0 sm:border-r">
        <MomentBoard fen={moment.fenBefore} playedUci={moment.playedUci} bestUci={moment.bestUci} userColor={moment.userColor} size={190} alt={alt} responsive />
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-base font-semibold text-[#e6edf3]">Move {moment.moveNumber}</span>
          {resultPill}
        </div>
        <p className="text-sm text-[#8b949e]">{capitalize(moment.userColor)} · {capitalize(moment.phase)}</p>
      </div>

      <div className="flex min-w-0 flex-col p-4">
        <h2 className="line-clamp-2 text-lg font-semibold leading-snug text-[#e6edf3]">{moment.headline}</h2>
        <div className="flex flex-wrap items-start justify-between gap-2">
          <p className="min-w-0 text-sm leading-relaxed text-[#8b949e]">
            vs <span className="font-medium text-[#e6edf3]">{formatOpponent(moment.opponent)}</span>
            <span className="mx-1.5 text-[#3d4c60]">·</span>
            {formatDate(moment.playedAt)}
          </p>
          <span className="shrink-0 rounded-lg border border-[#f85149]/25 bg-[#f85149]/10 px-2.5 py-1 text-base font-semibold tabular-nums text-[#f85149]">
            {formatSwing(moment.swing, "Mate in")}
          </span>
        </div>

        <dl className="mt-3 grid grid-cols-[auto_minmax(0,1fr)] items-baseline gap-x-4 gap-y-1.5 rounded-lg border border-[#162132] bg-[#080e1a] px-3 py-2.5 text-sm">
          <dt className="text-[#6e7b8c]">You played</dt>
          <dd className="truncate text-right font-mono font-semibold text-[#f85149]">{moment.playedSan}</dd>
          <dt className="text-[#6e7b8c]">Best was</dt>
          <dd className="truncate text-right font-mono font-semibold text-[#3fb950]">{moment.bestSan}</dd>
        </dl>

        <div className="mt-3 flex flex-wrap items-center gap-2" aria-label="Moment event">
          <Pill tone="primary">{prettyTag(moment.tag || conceptLabel)}</Pill>
          <Pill tone={moment.eventType === "missed_opportunity" ? "draw" : "loss"}>{eventTypeLabel(moment.eventType)}</Pill>
        </div>

        <div className="mt-3 flex flex-wrap items-center justify-between gap-3 border-t border-[#162132] pt-3">
          <Link className="weakness-secondary min-h-10 px-3.5" to={`/games/${encodeURIComponent(moment.gameId)}?ply=${moment.ply}`}>Open in game</Link>
          <Link className="inline-flex min-h-10 items-center text-sm font-medium text-[#58a6ff] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#00c896]" to={`/train?moment=${encodeURIComponent(moment.id)}`}>Practice this →</Link>
        </div>
      </div>
    </article>
  );
}

function capitalize(value: string): string {
  return value.charAt(0).toUpperCase() + value.slice(1);
}

function EmptyPanel({ children }: { children: ReactNode }) {
  return <Card className="border-[#1a2333] bg-[#0b1220] p-6 text-center text-base text-[#8b949e]">{children}</Card>;
}

function ConceptDetailSkeleton() {
  return (
    <div className="flex flex-col gap-4" aria-label="Loading concept moments" aria-busy="true">
      <div className="h-9 w-36 animate-pulse rounded bg-[#111827]" />
      <div className="h-20 animate-pulse rounded-xl bg-[#0b1220]" />
      <div className="grid grid-cols-4 gap-2 max-[700px]:grid-cols-2">{[0, 1, 2, 3].map((i) => <div key={i} className="h-20 animate-pulse rounded-xl bg-[#0b1220]" />)}</div>
      <div className="grid grid-cols-2 gap-3 max-[640px]:grid-cols-1">{[0, 1].map((i) => <div key={i} className="h-20 animate-pulse rounded-xl bg-[#0b1220]" />)}</div>
      <div className="h-14 animate-pulse rounded-xl bg-[#0b1220]" />
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2 2xl:grid-cols-3">{Array.from({ length: 6 }, (_, i) => <MomentCardSkeleton key={i} />)}</div>
    </div>
  );
}

function MomentCardSkeleton() {
  return <div className="h-[230px] animate-pulse rounded-xl border border-[#1a2333] bg-[#0b1220]" />;
}
