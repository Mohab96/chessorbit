import { useEffect, useId, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { errorMessage } from "../api/errors";
import { useWeaknesses } from "../api/hooks";
import type { WeaknessCategory, WeaknessProfileEntry, WeaknessWindowKey } from "../api/types";
import { MomentBoard } from "../components/MomentBoard";
import { Chip, WindowSegment } from "../components/weaknesses/Controls";
import { Card } from "../components/ui";
import { formatOpponent, formatSwing, formatWeaknessDate, trendLabel, weaknessWindowLabel } from "../lib/weaknessFormat";

const WINDOWS: Array<{ key: WeaknessWindowKey; label: string }> = [
  { key: "30d", label: "30d" },
  { key: "90d", label: "90d" },
  { key: "all", label: "All" },
];
const CATEGORIES: Array<{ key: WeaknessCategory; label: string }> = [
  { key: "all", label: "All" },
  { key: "tactical", label: "Tactical" },
  { key: "positional", label: "Positional" },
  { key: "opening", label: "Opening" },
];
const CATEGORY_CLASS: Record<Exclude<WeaknessCategory, "all">, string> = {
  tactical: "border-[#f85149]/30 bg-[#f85149]/[0.13] text-[#f85149]",
  positional: "border-[#f0b429]/30 bg-[#f0b429]/[0.13] text-[#f0b429]",
  opening: "border-[#58a6ff]/30 bg-[#58a6ff]/[0.13] text-[#58a6ff]",
};

export function WeaknessesPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set());
  const requestedWindow = searchParams.get("window");
  const requestedCategory = searchParams.get("category");
  const windowKey: WeaknessWindowKey = WINDOWS.some((x) => x.key === requestedWindow)
    ? (requestedWindow as WeaknessWindowKey)
    : "90d";
  const category: WeaknessCategory = CATEGORIES.some((x) => x.key === requestedCategory)
    ? (requestedCategory as WeaknessCategory)
    : "all";
  const profile = useWeaknesses(windowKey, category);

  useEffect(() => {
    if (requestedWindow === windowKey && requestedCategory === category) return;
    const next = new URLSearchParams(searchParams);
    next.set("window", windowKey);
    next.set("category", category);
    setSearchParams(next, { replace: true });
  }, [category, requestedCategory, requestedWindow, searchParams, setSearchParams, windowKey]);

  const updateFilter = (key: "window" | "category", value: string) => {
    const next = new URLSearchParams(searchParams);
    next.set(key, value);
    if (!next.has("window")) next.set("window", windowKey);
    if (!next.has("category")) next.set("category", category);
    setSearchParams(next);
  };

  const startSession = (items: WeaknessProfileEntry[]) => {
    const concepts = items.slice(0, 3).map((item) => item.concept);
    const params = new URLSearchParams({ concept: "mixed", count: "15", source: "moments" });
    if (concepts.length) params.set("concepts", concepts.join(","));
    navigate(`/train?${params.toString()}`);
  };

  if (profile.isLoading && !profile.data) return <WeaknessesSkeleton />;
  if (profile.isError && !profile.data) {
    return (
      <Card className="border-[#f85149]/30 bg-[#0b1220] p-5">
        <p className="text-base font-semibold text-[#e6edf3]">Couldn’t load your weaknesses</p>
        <p className="mt-1 text-sm text-[#8b949e]">{errorMessage(profile.error)}</p>
        <button type="button" className="weakness-secondary mt-3" onClick={() => profile.refetch()}>
          Retry
        </button>
      </Card>
    );
  }
  const data = profile.data;
  if (!data) return null;
  const [hero, ...rest] = data.weaknesses;
  const noGames = data.window.gamesAnalyzed === 0;

  return (
    <div className="flex min-w-0 flex-col gap-4" aria-busy={profile.isFetching}>
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0">
          <h1 className="text-2xl leading-tight font-bold text-[#e6edf3] sm:text-3xl">Weakness profile</h1>
          <p className="mt-1 text-base text-[#8b949e]">
            What keeps costing you games, ranked by impact.
          </p>
        </div>
        <button
          type="button"
          className="weakness-primary"
          onClick={() => startSession(data.weaknesses)}
          disabled={data.weaknesses.length === 0}
        >
          Start 15-min session
        </button>
      </header>

      <section className="flex flex-wrap items-center justify-between gap-3" aria-label="Weakness filters">
        <WindowSegment value={windowKey} onChange={(value) => updateFilter("window", value)} />
        <div className="flex flex-wrap gap-1.5" aria-label="Weakness category" role="group">
          {CATEGORIES.map((item) => (
            <Chip
              key={item.key}
              active={category === item.key}
              onClick={() => updateFilter("category", item.key)}
            >
              {item.label}
            </Chip>
          ))}
        </div>
        {profile.isFetching && (
          <span className="text-sm text-[#6e7b8c]" role="status" aria-live="polite">
            Updating…
          </span>
        )}
      </section>

      <div className={`flex min-w-0 flex-col gap-4 transition-opacity ${profile.isFetching ? "opacity-70" : "opacity-100"}`}>
        {!noGames && data.window.gamesAnalyzed < 20 && (
          <div className="rounded-lg border border-[#f0b429]/25 bg-[#f0b429]/[0.08] px-4 py-3 text-sm leading-relaxed text-[#d9b95c]">
            Based on only {data.window.gamesAnalyzed} games. Patterns get reliable after about 20.
          </div>
        )}

        {noGames ? (
          <div className="rounded-[14px] border border-dashed border-[#1a2535] bg-[#0b1220] p-8 text-center">
            <h2 className="text-xl font-semibold text-[#e6edf3]">Import and analyze some games to see what’s costing you ELO</h2>
            <Link className="weakness-primary mt-4" to="/games">Import games</Link>
          </div>
        ) : data.weaknesses.length === 0 ? (
          <div className="rounded-[14px] border border-[#1a2333] bg-[#0b1220] p-5 text-base text-[#8b949e]">
            No {category === "all" ? "" : `${category} `}weaknesses in this period.
          </div>
        ) : (
          <>
            {hero && (
              <HeroWeakness
                item={hero}
                windowKey={windowKey}
                onTrain={() => navigate(singleConceptTrainHref(hero.concept))}
              />
            )}
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <h2 className="text-xl font-semibold text-[#e6edf3]">All weaknesses</h2>
              <span className="text-sm text-[#6e7b8c]">Bar = impact relative to #1</span>
            </div>
            <div className="flex flex-col gap-2">
              {rest.map((item) => (
                <WeaknessRow
                  key={item.concept}
                  item={item}
                  open={expanded.has(item.concept)}
                  onToggle={() => {
                    setExpanded((current) => {
                      const next = new Set(current);
                      if (next.has(item.concept)) next.delete(item.concept);
                      else next.add(item.concept);
                      return next;
                    });
                  }}
                  onTrain={() => navigate(singleConceptTrainHref(item.concept))}
                />
              ))}
            </div>
          </>
        )}

        <p className="text-sm leading-relaxed text-[#6e7b8c]">
          Estimated ELO cost is an approximation based on your analyzed moments. Impact bars are relative to the top weakness in this view.
        </p>
      </div>
    </div>
  );
}

function singleConceptTrainHref(concept: string): string {
  const params = new URLSearchParams({ concept, count: "10", source: "moments" });
  return `/train?${params.toString()}`;
}

function HeroWeakness({ item, windowKey, onTrain }: { item: WeaknessProfileEntry; windowKey: WeaknessWindowKey; onTrain: () => void }) {
  const moment = item.worstMoment;
  const hasBoard = Boolean(moment);
  const windowLabel = weaknessWindowLabel(windowKey);
  return (
    <section className={`grid min-w-0 gap-5 rounded-[14px] border border-[#14403a] bg-[linear-gradient(135deg,#071a17_0%,#0b1220_55%)] p-5 ${hasBoard ? "grid-cols-[minmax(0,1fr)_300px] max-[760px]:grid-cols-1" : "grid-cols-1"}`}>
      <div className="min-w-0">
        <p className="text-sm font-semibold tracking-[1.5px] text-[#00c896]">BIGGEST LEAK</p>
        <div className="mt-1.5 flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <h2 className="text-3xl leading-tight font-bold text-[#e6edf3] sm:text-4xl">{item.label}</h2>
          <span className="text-lg font-semibold tabular-nums text-[#f85149]">+{item.estEloCost} est. ELO</span>
        </div>
        <p className="mt-2.5 text-base leading-relaxed text-[#9fb0c3]">{item.description}</p>
        <p className="mt-1.5 text-sm text-[#8b949e]">
          {item.gamesAffected} games affected in the last {windowLabel}.
        </p>

        <div className="mt-5 grid grid-cols-2 gap-2.5 lg:grid-cols-4">
          <HeroStat label="Moments" value={String(item.momentCount)} />
          <HeroStat label="Games affected" value={String(item.gamesAffected)} />
          <HeroStat
            label="Puzzle solve rate"
            value={item.solve ? `${Math.round(item.solve.rate * 100)}%` : "-"}
            valueClass={item.solve ? "text-[#3fb950]" : "text-[#8b949e]"}
            title="Needs at least 5 puzzle attempts"
          />
          <HeroStat
            label={`vs previous ${windowKey === "30d" ? "30d" : windowKey === "90d" ? "90d" : "period"}`}
            value={trendLabel(item.trend)}
            valueClass={trendColor(item.trend?.direction)}
            title="Mistakes per game vs the previous period"
          />
        </div>

        <div className="mt-5 flex flex-wrap gap-2.5">
          <button type="button" className="weakness-primary" onClick={onTrain}>
            Train {item.label} · 10 puzzles
          </button>
          <Link className="weakness-secondary" to={`/weaknesses/${encodeURIComponent(item.concept)}`}>
            See all {item.momentCount} moments →
          </Link>
        </div>
      </div>
      {moment && <HeroMoment moment={moment} label={item.label} />}
    </section>
  );
}

function HeroStat({ label, value, valueClass = "text-[#e6edf3]", title }: { label: string; value: string; valueClass?: string; title?: string }) {
  return (
    <div className="min-w-0 rounded-[9px] border border-[#1a2535] bg-white/[0.03] px-3 py-2.5" title={title}>
      <p className="truncate text-xs text-[#6e7b8c]">{label}</p>
      <p className={`mt-1 text-xl leading-tight font-semibold tabular-nums ${valueClass}`}>{value}</p>
    </div>
  );
}

function HeroMoment({ moment, label }: { moment: NonNullable<WeaknessProfileEntry["worstMoment"]>; label: string }) {
  const alt = `Position before move ${moment.moveNumber}: you played ${moment.playedSan}, best was ${moment.bestSan}`;
  return (
    <figure className="mx-auto flex w-full min-w-0 flex-col items-center gap-3 lg:mx-0">
      <MomentBoard
        fen={moment.fenBefore}
        playedUci={moment.playedUci}
        bestUci={moment.bestUci}
        userColor={moment.userColor}
        size={290}
        alt={alt}
      />
      <figcaption className="w-full text-center text-sm leading-relaxed text-[#8b949e]">
        <p>Worst {label.toLowerCase()}: move {moment.moveNumber} vs {formatOpponent(moment.opponent)}, {formatWeaknessDate(moment.playedAt)}</p>
        <p className="mt-1">
          You played <span className="font-mono text-[#f85149]">{moment.playedSan}</span> · best was <span className="font-mono text-[#3fb950]">{moment.bestSan}</span>
        </p>
        {moment.swing.kind === "mate" && <p className="mt-1 text-[#f85149]">{formatSwing(moment.swing)}</p>}
      </figcaption>
    </figure>
  );
}

function WeaknessRow({ item, open, onToggle, onTrain }: { item: WeaknessProfileEntry; open: boolean; onToggle: () => void; onTrain: () => void }) {
  const id = useId();
  const moment = item.worstMoment;
  return (
    <article className="min-w-0 overflow-hidden rounded-xl border border-[#1a2333] bg-[#0b1220] transition-colors hover:border-[#26364d]">
      <div className="relative grid min-w-0 grid-cols-[30px_minmax(0,1.5fr)_minmax(150px,1fr)_72px_78px_auto_20px] items-center gap-3 px-4 py-3.5 max-[760px]:grid-cols-[28px_minmax(0,1fr)_auto_20px] max-[760px]:gap-2.5">
        <button
          type="button"
          className="absolute inset-0 z-0 rounded-[10px] outline-offset-[-2px] focus-visible:outline-2 focus-visible:outline-[#00c896]"
          aria-label={`${open ? "Collapse" : "Expand"} ${item.label} weakness details`}
          aria-expanded={open}
          aria-controls={`weakness-${id}`}
          onClick={onToggle}
        />
        <span className="relative z-[1] pointer-events-none text-right text-sm tabular-nums text-[#8b949e]">{item.rank}</span>
        <div className="relative z-[1] pointer-events-none min-w-0">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <span className="text-base font-semibold text-[#e6edf3] sm:text-lg">{item.label}</span>
            <span className={`rounded-[8px] border px-2 py-0.5 text-xs font-medium ${CATEGORY_CLASS[item.category]}`}>{item.category}</span>
          </div>
          <p className="mt-1 line-clamp-2 text-sm leading-snug text-[#8b949e]">{item.description}</p>
        </div>
        <div className="relative z-[1] pointer-events-none min-w-0 max-[760px]:hidden">
          <div className="h-[7px] overflow-hidden rounded-full bg-[#161f2e]">
            <div className="h-full rounded-full bg-[linear-gradient(90deg,#f85149,#f0883e)]" style={{ width: `${Math.max(0, Math.min(100, item.impactRelative * 100))}%` }} />
          </div>
          <p className="mt-1.5 text-sm font-semibold tabular-nums text-[#f85149]">+{item.estEloCost} est. ELO</p>
        </div>
        <div className="relative z-[1] pointer-events-none text-right max-[760px]:hidden">
          <p className="text-base font-semibold tabular-nums text-[#e6edf3]">{item.momentCount}</p>
          <p className="text-xs text-[#6e7b8c]">moments</p>
        </div>
        <div className={`relative z-[1] pointer-events-none text-right text-sm font-medium tabular-nums max-[760px]:hidden ${trendColor(item.trend?.direction)}`} title="Mistakes per game vs the previous period">
          <span className="sr-only">Trend: </span>{trendLabel(item.trend)}
        </div>
        <button type="button" className="weakness-secondary relative z-20 px-3.5 max-[760px]:min-h-10" onClick={onTrain}>
          Train
        </button>
        <span className={`relative z-[1] pointer-events-none text-xl text-[#6e7b8c] transition-transform ${open ? "rotate-90" : ""}`} aria-hidden>
          ›
        </span>
      </div>

      <div id={`weakness-${id}`} hidden={!open} className="border-t border-[#151e2c] px-4 py-4 md:pl-[58px]">
        {open && (
          <div className="flex min-w-0 flex-col gap-4 rounded-xl border border-[#17202f] bg-[#080e1a] p-4 sm:flex-row sm:items-start">
            {moment && (
              <MomentBoard
                fen={moment.fenBefore}
                playedUci={moment.playedUci}
                bestUci={moment.bestUci}
                userColor={moment.userColor}
                size={140}
                alt={`Position before move ${moment.moveNumber}: you played ${moment.playedSan}, best was ${moment.bestSan}`}
              />
            )}
            <div className="min-w-0 flex-1">
              <p className="text-xs font-semibold tracking-[0.08em] text-[#6e7b8c]">WORST MOMENT</p>
              {moment ? (
                <>
                  <p className="mt-1.5 text-sm leading-relaxed text-[#9fb0c3]">Move {moment.moveNumber} as {moment.userColor} vs {formatOpponent(moment.opponent)} · {formatWeaknessDate(moment.playedAt)}</p>
                  <p className="mt-1.5 text-sm leading-relaxed text-[#9fb0c3]">
                    You played <span className="font-mono text-[#f85149]">{moment.playedSan}</span>, best was <span className="font-mono text-[#3fb950]">{moment.bestSan}</span>. {formatSwing(moment.swing)}.
                  </p>
                  <Link className="mt-2.5 inline-flex min-h-10 items-center text-sm font-medium text-[#58a6ff] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#00c896]" to={`/games/${encodeURIComponent(moment.gameId)}?ply=${moment.ply}`}>
                    Open in game →
                  </Link>
                </>
              ) : (
                <p className="mt-1.5 text-sm text-[#8b949e]">No replayable position is available.</p>
              )}
              <p className="mt-1.5 text-sm text-[#f85149] md:hidden">+{item.estEloCost} est. ELO · {item.momentCount} moments</p>
            </div>
          </div>
        )}
      </div>
    </article>
  );
}

function trendColor(direction: "worse" | "better" | "flat" | undefined): string {
  if (direction === "worse") return "text-[#f85149]";
  if (direction === "better") return "text-[#3fb950]";
  return "text-[#8b949e]";
}

function WeaknessesSkeleton() {
  return (
    <div className="flex flex-col gap-4" aria-label="Loading weakness profile" aria-busy="true">
      <div className="flex items-center justify-between gap-4">
        <div className="space-y-2"><div className="h-6 w-48 animate-pulse rounded bg-[#1a2535]" /><div className="h-3 w-72 max-w-full animate-pulse rounded bg-[#111827]" /></div>
        <div className="h-10 w-44 animate-pulse rounded-lg bg-[#1a2535]" />
      </div>
      <div className="h-10 w-full animate-pulse rounded-lg bg-[#111827]" />
      <div className="h-64 animate-pulse rounded-[14px] border border-[#1a2535] bg-[#0b1220]" />
      {[0, 1, 2].map((x) => <div key={x} className="h-[62px] animate-pulse rounded-[11px] border border-[#1a2535] bg-[#0b1220]" />)}
    </div>
  );
}
