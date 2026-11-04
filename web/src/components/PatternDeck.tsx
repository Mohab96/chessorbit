/**
 * Dashboard pattern deck — the complex, cross-game insights that don't fit
 * the weakness profile. One card at a time, swappable with the arrows or the
 * progress rail; the card borrows the documentary's kickoff-card theme
 * (kicker, headline, key-value grid) and stays compact.
 */
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import type { Pattern } from "../api/types";
import { formatDate } from "../lib/weaknessFormat";

export interface PatternDeckProps {
  patterns: Pattern[];
  onTrainConcept: (tag: string) => void;
  scope?: string;
  windowLabel?: string;
}

const navButton =
  "inline-flex h-8 w-8 items-center justify-center rounded-full border border-slate-700 " +
  "bg-slate-800/80 text-base leading-none text-slate-200 transition-colors hover:bg-slate-700 " +
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-400";

const noticeStorageKey = (scope: string) => `postmortem.dashboard.pattern-notices.v1:${scope}`;

interface StoredPatternNotices {
  firstSeenAt: Record<string, string>;
}

function patternKey(pattern: Pattern): string {
  const stableHeadline = pattern.headline.replace(/\d+(?:\.\d+)?%/g, "#");
  return `${pattern.kind}:${stableHeadline}`;
}

function readStoredNotices(scope: string): StoredPatternNotices | null {
  try {
    const raw = window.localStorage.getItem(noticeStorageKey(scope));
    if (!raw) return null;
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object") return null;
    const stored = parsed as Partial<StoredPatternNotices>;
    if (
      !stored.firstSeenAt ||
      typeof stored.firstSeenAt !== "object"
    ) return null;
    return { firstSeenAt: stored.firstSeenAt };
  } catch {
    return null;
  }
}

function writeStoredNotices(scope: string, notices: StoredPatternNotices): void {
  try {
    window.localStorage.setItem(noticeStorageKey(scope), JSON.stringify(notices));
  } catch {
    // The deck still works when browser storage is unavailable.
  }
}

export function PatternDeck({ patterns, onTrainConcept, scope = "default", windowLabel = "selected period" }: PatternDeckProps) {
  const [index, setIndex] = useState(0);
  const [notices, setNotices] = useState<
    Record<string, { firstSeenAt: string; isNew: boolean }>
  >({});
  const count = patterns.length;

  // The deck can shrink or reorder between data refreshes — keep the index sane.
  useEffect(() => {
    if (count > 0 && index >= count) setIndex(count - 1);
  }, [count, index]);

  useEffect(() => {
    if (patterns.length === 0) return;
    const stored = readStoredNotices(scope);
    const now = new Date().toISOString();
    const keys = patterns.map(patternKey);
    const firstSeenAt = { ...(stored?.firstSeenAt ?? {}) };
    const addedKeys = stored ? keys.filter((key) => !firstSeenAt[key]) : [];
    for (const key of keys) firstSeenAt[key] ??= now;

    setNotices((current) => {
      const next = { ...current };
      for (const key of keys) {
        next[key] = {
          firstSeenAt: firstSeenAt[key],
          // Keep the badge through this visit; first-seen history makes it
          // an existing insight on later visits, even if it temporarily drops out.
          isNew: Boolean(current[key]?.isNew || addedKeys.includes(key)),
        };
      }
      return next;
    });
    writeStoredNotices(scope, { firstSeenAt });
  }, [patterns, scope]);

  if (count === 0) return null;
  const i = Math.min(index, count - 1);
  const p = patterns[i];
  const patternNotice = notices[patternKey(p)];
  const step = (delta: number) => setIndex((v) => (v + delta + count) % count);
  const evidence = p.evidence ?? [];

  return (
    <div>
      <div key={p.kind} className="grid gap-5 xl:grid-cols-[minmax(0,1fr)_310px] xl:gap-6">
        <div className="flex min-w-0 gap-4 sm:gap-5">
          <div className="relative hidden w-[125px] shrink-0 items-center justify-center overflow-hidden rounded-xl bg-emerald-400/[.035] xl:flex" aria-hidden="true">
            <span className="absolute left-0 top-0 h-10 w-10 bg-emerald-400/[.06]" />
            <span className="absolute right-0 top-8 h-10 w-10 bg-emerald-400/[.06]" />
            <span className="absolute bottom-0 left-9 h-10 w-10 bg-emerald-400/[.06]" />
            <span className="relative -mt-1 text-7xl text-emerald-300 drop-shadow-[0_0_22px_rgba(16,217,154,.55)]">♞</span>
          </div>
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <span aria-hidden="true" className="text-emerald-300">✦</span>
              <p className="text-sm font-semibold text-slate-100">Pattern Spotlight</p>
              <span className="rounded-full border border-slate-700 bg-slate-950/50 px-2 py-0.5 text-[11px] text-slate-400">{windowLabel}</span>
              {patternNotice?.isNew && <span className="rounded-full border border-emerald-400/30 bg-emerald-400/10 px-2 py-0.5 text-[10px] font-bold tracking-wide text-emerald-300">NEW</span>}
              <span className="ml-auto hidden text-[10px] text-slate-600 sm:inline" title="When this browser first saw this insight">First seen {formatDate(patternNotice?.firstSeenAt ?? new Date().toISOString())}</span>
            </div>
            <h2 className="mt-2 text-xl font-bold leading-tight tracking-tight text-slate-50 sm:text-[22px]">{p.headline}</h2>
            <p className="mt-1.5 max-w-4xl text-sm leading-relaxed text-slate-300">{p.finding}</p>
            {evidence.length > 0 && <dl className="mt-3 grid grid-cols-2 gap-2 2xl:grid-cols-4">
              {evidence.map((ev) => <div key={ev.label} className="min-w-0 rounded-xl border border-slate-700/80 bg-slate-950/55 px-3 py-2">
                <dt className="truncate text-[11px] text-slate-400">{ev.label}</dt><dd className="mt-0.5 truncate text-sm font-semibold text-slate-100 tabular-nums">{ev.value}</dd>
              </div>)}
            </dl>}
          </div>
        </div>

        <aside className="flex flex-col rounded-xl border border-emerald-400/15 bg-[#081a1b]/80 p-4">
          <div className="flex items-center justify-between gap-2">
            <h3 className="text-sm font-semibold text-slate-100">How to work on it</h3>
            <div className="flex items-center gap-1">
              <span className="mr-1 text-xs tabular-nums text-slate-500" aria-label="Pattern card">{i + 1} / {count}</span>
              <button type="button" aria-label="Previous pattern" className={navButton} onClick={() => step(-1)}>‹</button>
              <button type="button" aria-label="Next pattern" className={navButton} onClick={() => step(1)}>›</button>
            </div>
          </div>
          <p className="mt-3 flex-1 text-sm leading-relaxed text-slate-300">{p.action ?? "Review the games behind this pattern and practice the positions where it appeared."}</p>
          {p.cta_concept ? <button type="button" className="btn mt-4 min-h-10 w-full border border-emerald-400/15 bg-emerald-400 px-3 text-sm font-semibold text-[#06120e] hover:bg-emerald-300" onClick={() => onTrainConcept(p.cta_concept!)}>Train this pattern <span aria-hidden="true">→</span></button> : <Link className="btn mt-4 min-h-10 w-full border border-slate-700 bg-slate-800 px-3 text-sm hover:bg-slate-700" to="/games">Review recent games <span aria-hidden="true">→</span></Link>}
        </aside>
      </div>
      <div className="mt-4 flex items-center gap-1.5" aria-label="Pattern navigation">
        {patterns.map((pattern, n) => <button key={pattern.kind} type="button" title={`${pattern.headline}${notices[patternKey(pattern)]?.isNew ? " · New" : ""}`} aria-label={`Go to pattern ${n + 1}: ${pattern.headline}${notices[patternKey(pattern)]?.isNew ? " (new)" : ""}`} onClick={() => setIndex(n)} className={`h-1.5 flex-1 rounded-full transition-colors ${n === i ? "bg-emerald-400" : notices[patternKey(pattern)]?.isNew ? "bg-emerald-700 hover:bg-emerald-600" : "bg-slate-700 hover:bg-slate-600"}`} />)}
      </div>
    </div>
  );
}
