/**
 * Dashboard pattern deck — the complex, cross-game insights that don't fit
 * the weakness profile. One card at a time, swappable with the arrows or the
 * progress rail; the card borrows the documentary's kickoff-card theme
 * (kicker, headline, key-value grid) and stays compact.
 */
import { useEffect, useState } from "react";
import type { Pattern } from "../api/types";

export interface PatternDeckProps {
  patterns: Pattern[];
  onTrainConcept: (tag: string) => void;
}

const navButton =
  "inline-flex h-8 w-8 items-center justify-center rounded-full border border-slate-700 " +
  "bg-slate-800/80 text-base leading-none text-slate-200 transition-colors hover:bg-slate-700 " +
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-400";

export function PatternDeck({ patterns, onTrainConcept }: PatternDeckProps) {
  const [index, setIndex] = useState(0);
  const count = patterns.length;

  // The deck can shrink or reorder between data refreshes — keep the index sane.
  useEffect(() => {
    if (count > 0 && index >= count) setIndex(count - 1);
  }, [count, index]);

  if (count === 0) return null;
  const i = Math.min(index, count - 1);
  const p = patterns[i];
  const step = (delta: number) => setIndex((v) => (v + delta + count) % count);
  const evidence = p.evidence ?? [];

  return (
    <div>
      <div className="flex items-center justify-between gap-2">
        <p className="text-xs font-semibold tracking-widest text-emerald-400 uppercase">
          Pattern spotlight
        </p>
        <div className="flex items-center gap-1.5">
          <span className="text-xs tabular-nums text-slate-500" aria-label="Pattern card">
            {i + 1} / {count}
          </span>
          <button
            type="button"
            aria-label="Previous pattern"
            className={navButton}
            onClick={() => step(-1)}
          >
            ‹
          </button>
          <button
            type="button"
            aria-label="Next pattern"
            className={navButton}
            onClick={() => step(1)}
          >
            ›
          </button>
        </div>
      </div>

      <div key={p.kind} className="animate-card-in">
        <h3 className="mt-1.5 text-lg font-semibold tracking-tight text-slate-50">
          {p.headline}
        </h3>
        <p className="mt-1.5 text-sm leading-relaxed text-slate-300">{p.finding}</p>

        {evidence.length > 0 && (
          <dl className="mt-3 grid grid-cols-2 gap-2">
            {evidence.map((ev, n) => (
              <div
                key={ev.label}
                className={`rounded-lg border border-emerald-500/20 bg-slate-950/50 p-2.5 ${
                  evidence.length % 2 === 1 && n === evidence.length - 1 ? "col-span-2" : ""
                }`}
              >
                <dt className="text-xs text-slate-500">{ev.label}</dt>
                <dd className="text-base font-semibold text-slate-50 tabular-nums">{ev.value}</dd>
              </div>
            ))}
          </dl>
        )}

        {p.action && (
          <div className="mt-3 rounded-lg border border-emerald-500/25 bg-emerald-500/10 p-3 text-sm text-emerald-100">
            <p className="text-xs font-semibold tracking-wide text-emerald-300 uppercase">
              How to work on it
            </p>
            <p className="mt-1 leading-relaxed">{p.action}</p>
          </div>
        )}

        {p.cta_concept && (
          <button
            type="button"
            className="btn btn-primary mt-3 min-h-9 w-full px-3 py-1.5 text-sm"
            onClick={() => onTrainConcept(p.cta_concept!)}
          >
            Train this pattern →
          </button>
        )}
      </div>

      {/* Progress rail — same idea as the documentary's card rail. */}
      <div className="mt-3.5 flex items-center gap-1">
        {patterns.map((pattern, n) => (
          <button
            key={pattern.kind}
            type="button"
            title={pattern.headline}
            aria-label={`Go to pattern ${n + 1}: ${pattern.headline}`}
            onClick={() => setIndex(n)}
            className={`h-1.5 flex-1 rounded-full transition-colors ${
              n === i ? "bg-emerald-400" : "bg-slate-700 hover:bg-slate-600"
            }`}
          />
        ))}
      </div>
    </div>
  );
}
