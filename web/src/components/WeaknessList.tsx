/** Dashboard weakness profile (spec §5.2 B + §5.5 progress bars). */
import { useState } from "react";
import { Link } from "react-router-dom";
import type { ProgressRow, Weakness } from "../api/types";

const MEDALS = ["🥇", "🥈", "🥉"];

export interface WeaknessListProps {
  items: Weakness[];
  /** per-concept training progress, shown inline when available */
  progress?: ProgressRow[];
  onTrain: (tag: string) => void;
  /** show only the first N weaknesses by default (collapsed dashboard) */
  limit?: number;
  /** link the collapsed state to the full profile page instead of expanding */
  viewAllTo?: string;
  /** tighter rows for the compact dashboard column */
  compact?: boolean;
}

export function WeaknessList({
  items,
  progress = [],
  onTrain,
  limit,
  viewAllTo,
  compact = false,
}: WeaknessListProps) {
  const [expanded, setExpanded] = useState(false);

  if (items.length === 0) {
    return (
      <p className="rounded-lg border border-dashed border-slate-700 p-4 text-sm text-slate-500">
        Not enough analyzed moments yet — the weakness profile appears after a few games.
      </p>
    );
  }

  const collapsed = limit !== undefined && !expanded && items.length > limit;
  const visible = collapsed ? items.slice(0, limit) : items;

  const progressByConcept = new Map(progress.map((p) => [p.concept.toLowerCase(), p]));

  return (
    <div>
      <ol className="divide-y divide-slate-800">
        {visible.map((w, i) => {
          const row = progressByConcept.get(w.tag.toLowerCase());
          return (
            <li key={w.tag} className={`flex items-start gap-3 ${compact ? "py-2.5" : "py-3"}`}>
              <span className="mt-0.5 w-6 shrink-0 text-center text-base" aria-label={`Rank ${i + 1}`}>
                {MEDALS[i] ?? <span className="text-sm text-slate-400">{i + 1}.</span>}
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-baseline gap-x-2">
                  <span className="font-medium text-slate-100">{w.label}</span>
                  <span className="text-sm font-semibold text-red-400">
                    +{w.elo_cost} est. ELO
                  </span>
                  <span className="text-xs text-slate-500">
                    ({w.occurrences} moment{w.occurrences === 1 ? "" : "s"})
                  </span>
                </div>
                <p
                  className={`mt-0.5 text-slate-400 ${
                    compact ? "line-clamp-2 text-xs leading-relaxed" : "text-sm"
                  }`}
                >
                  {w.description}
                </p>
                {row && (
                  <p className="mt-1 flex items-center gap-2 text-xs text-slate-400">
                    <span
                      className="inline-block h-1.5 w-20 overflow-hidden rounded-full bg-slate-800"
                      aria-hidden
                    >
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
                    <span>
                      {row.solve_rate}% solve rate{" "}
                      {row.trend > 0 ? "· improving ↑" : row.trend < 0 ? "· slipping ↓" : ""}
                    </span>
                  </p>
                )}
              </div>
              <button
                type="button"
                className="btn btn-secondary min-h-9 shrink-0 px-3 py-1.5 text-xs"
                onClick={() => onTrain(w.tag)}
              >
                Train
              </button>
            </li>
          );
        })}
      </ol>
      {collapsed &&
        (viewAllTo ? (
          <Link
            className="btn btn-ghost mt-2 min-h-9 w-full py-1.5 text-xs"
            to={viewAllTo}
          >
            View all {items.length} weaknesses →
          </Link>
        ) : (
          <button
            type="button"
            className="btn btn-ghost mt-2 min-h-9 w-full py-1.5 text-xs"
            onClick={() => setExpanded(true)}
          >
            Show all {items.length} weaknesses ▾
          </button>
        ))}
      {expanded && limit !== undefined && items.length > limit && (
        <button
          type="button"
          className="btn btn-ghost mt-2 min-h-9 w-full py-1.5 text-xs"
          onClick={() => setExpanded(false)}
        >
          Show less ▴
        </button>
      )}
      <p className="mt-2 text-xs text-slate-500">
        Estimated ELO cost — an approximation based on your analyzed moments.
      </p>
    </div>
  );
}
