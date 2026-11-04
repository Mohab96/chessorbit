/**
 * Game history table (spec §5.2 E) — sortable by date/accuracy, "Review" links.
 * Tablet/mobile (< xl): stacked cards; wide screens use the sortable table.
 */
import { Link } from "react-router-dom";
import type { Game } from "../api/types";
import type { GamesParams } from "../api/hooks";
import { ConceptPill } from "./ConceptPill";
import { Spinner } from "./ui";
import {
  formatAccuracy,
  formatDate,
  formatOpeningName,
  resultBadgeClass,
  resultLabel,
  timeClassLabel,
} from "../lib/format";

export interface GameTableProps {
  items: Game[];
  total: number;
  page: number;
  perPage: number;
  sort: NonNullable<GamesParams["sort"]>;
  loading?: boolean;
  onSortChange: (sort: NonNullable<GamesParams["sort"]>) => void;
  onPageChange: (page: number) => void;
  /** optional concept-pill click (train) */
  onTagClick?: (tag: string) => void;
  /** dashboard copy emphasizes the classified event, including successes */
  dashboardMode?: boolean;
}

function StatusCell({ game }: { game: Game }) {
  switch (game.analysis_status) {
    case "done":
      return (
        <span className="font-semibold text-slate-100 tabular-nums">
          {formatAccuracy(game.user_accuracy)}
        </span>
      );
    case "pending":
      return (
        <span className="inline-flex items-center gap-1.5 text-slate-400">
          <Spinner className="h-3 w-3" /> queued
        </span>
      );
    case "running":
      return (
        <span className="inline-flex items-center gap-1.5 text-amber-300">
          <Spinner className="h-3 w-3" /> analyzing
        </span>
      );
    case "failed":
      return <span className="text-red-400">failed</span>;
    case "skipped":
      return <span className="text-slate-500">skipped</span>;
  }
}

function ColorSquare({ color }: { color: Game["player_color"] }) {
  const isWhite = color === "white";
  return <span role="img" aria-label={isWhite ? "White" : "Black"} title={isWhite ? "White" : "Black"} className={`inline-block h-4 w-4 rounded-[4px] border shadow-sm ${isWhite ? "border-slate-400 bg-white" : "border-slate-400 bg-[#111827]"}`} />;
}

function dateSortFor(sort: GameTableProps["sort"]): NonNullable<GamesParams["sort"]> {
  return sort === "date_asc" ? "date_desc" : "date_asc";
}

function accuracySortFor(sort: GameTableProps["sort"]): NonNullable<GamesParams["sort"]> {
  return sort === "accuracy_desc" ? "accuracy_asc" : "accuracy_desc";
}

export function GameTable({
  items,
  total,
  page,
  perPage,
  sort,
  loading = false,
  onSortChange,
  onPageChange,
  onTagClick,
  dashboardMode = false,
}: GameTableProps) {
  const pageCount = Math.max(1, Math.ceil(total / perPage));
  const dateArrow = sort === "date_asc" ? "↑" : "↓";
  const accArrow = sort === "accuracy_desc" ? "↓" : "↑";

  return (
    <div className="rounded-xl border border-slate-700/60 bg-slate-900">
      {/* Mobile sort controls */}
      <div className="flex items-center gap-2 border-b border-slate-800 p-3 xl:hidden">
        <span className="text-xs text-slate-500">Sort:</span>
        <button
          type="button"
          className="btn btn-secondary min-h-9 px-3 py-1.5 text-xs"
          onClick={() => onSortChange(dateSortFor(sort))}
        >
          Date {dateArrow}
        </button>
        <button
          type="button"
          className="btn btn-secondary min-h-9 px-3 py-1.5 text-xs"
          onClick={() => onSortChange(accuracySortFor(sort))}
        >
          Accuracy {sort.startsWith("accuracy") ? accArrow : ""}
        </button>
      </div>

      {/* Desktop table */}
      <div className="hidden overflow-x-auto xl:block">
      <table className="w-full min-w-[840px] table-fixed text-left text-sm">
        <thead className="border-b border-slate-800 text-xs font-semibold tracking-wide text-slate-400 uppercase">
          <tr>
            <th className="px-3 py-2">
              <button
                type="button"
                className="inline-flex items-center gap-1 uppercase hover:text-slate-200"
                onClick={() => onSortChange(dateSortFor(sort))}
              >
                Date <span aria-hidden>{dateArrow}</span>
              </button>
            </th>
            <th className="px-3 py-2">Opponent</th>
            <th className="px-3 py-2 text-center align-middle">Color</th>
            <th className="px-3 py-2">Result</th>
            <th className="px-3 py-2">Opening</th>
            <th className="px-3 py-2">
              <button
                type="button"
                className="inline-flex items-center gap-1 uppercase hover:text-slate-200"
                onClick={() => onSortChange(accuracySortFor(sort))}
              >
                Accuracy{" "}
                <span aria-hidden>{sort.startsWith("accuracy") ? accArrow : ""}</span>
              </button>
            </th>
            <th className="px-3 py-2">{dashboardMode ? "Key insight" : "Weakness"}</th>
            <th className="px-3 py-2 text-right">Review</th>
          </tr>
        </thead>
        <tbody>
          {items.map((game) => (
            <tr key={game.id} className="border-b border-slate-800/60 last:border-0">
              <td className="px-3 py-2 whitespace-nowrap text-slate-300 tabular-nums">
                {formatDate(game.played_at)}
              </td>
              <td className="px-3 py-2 font-medium text-slate-100">
                {game.opponent_username ?? "—"}
                {game.opponent_rating !== null && (
                  <span className="ml-1.5 text-xs font-normal text-slate-500 tabular-nums">
                    ({game.opponent_rating})
                  </span>
                )}
              </td>
              <td className="px-3 py-2 text-center align-middle"><span className="inline-flex h-6 w-full items-center justify-center"><ColorSquare color={game.player_color} /></span></td>
              <td className="px-3 py-2">
                <span className={`pill ${resultBadgeClass(game.result)}`}>
                  {resultLabel(game.result)}
                </span>
              </td>
              <td className="max-w-44 truncate px-3 py-2 text-slate-300">
                {formatOpeningName(game.opening_name)}
              </td>
              <td className="px-3 py-2">
                <StatusCell game={game} />
              </td>
              <td className="px-3 py-2">
                {dashboardMode ? (
                  <KeyInsight game={game} onTagClick={onTagClick} />
                ) : game.primary_tag ? (
                  <ConceptPill tag={game.primary_tag} label={game.primary_insight ?? undefined} onClick={onTagClick} />
                ) : (
                  <span className="text-slate-500">Clean game</span>
                )}
              </td>
              <td className="px-3 py-2 text-right">
                <Link
                  className="btn btn-secondary min-h-9 px-3 py-1.5"
                  to={`/games/${game.id}`}
                >
                  Review
                </Link>
              </td>
            </tr>
          ))}
          {items.length === 0 && !loading && (
            <tr>
              <td colSpan={8} className="px-3 py-8 text-center text-slate-500">
                No games yet.
              </td>
            </tr>
          )}
        </tbody>
      </table>
      </div>

      {/* Mobile cards */}
      <ul className="divide-y divide-slate-800 xl:hidden">
        {items.map((game) => (
          <li key={game.id} className="p-3">
            <div className="flex items-center justify-between gap-2">
              <span className="text-sm text-slate-300">{formatDate(game.played_at)}</span>
              <span className={`pill ${resultBadgeClass(game.result)}`}>
                {resultLabel(game.result)}
              </span>
            </div>
            <div className="mt-1 flex items-center justify-between gap-2">
              <span className="truncate font-medium text-slate-100">
                {game.opponent_username ?? "—"}
                {game.opponent_rating !== null && (
                  <span className="ml-1 text-xs font-normal text-slate-500 tabular-nums">
                    ({game.opponent_rating})
                  </span>
                )}
              </span>
              <span className="inline-flex items-center gap-2 text-sm text-slate-400">
                <ColorSquare color={game.player_color} /> · {timeClassLabel(game.time_class)}
              </span>
            </div>
            <div className="mt-1 flex items-center justify-between gap-2 text-sm text-slate-400">
              <span className="truncate">{formatOpeningName(game.opening_name)}</span>
              <span className="shrink-0">
                <StatusCell game={game} />
              </span>
            </div>
            <div className="mt-2 flex items-center justify-between gap-2">
              {dashboardMode ? (
                <KeyInsight game={game} onTagClick={onTagClick} />
              ) : game.primary_tag ? (
                <ConceptPill tag={game.primary_tag} label={game.primary_insight ?? undefined} onClick={onTagClick} />
              ) : (
                <span className="text-xs text-slate-500">Clean game</span>
              )}
              <Link className="btn btn-secondary min-h-9 px-3 py-1.5" to={`/games/${game.id}`}>
                Review
              </Link>
            </div>
          </li>
        ))}
        {items.length === 0 && !loading && (
          <li className="px-3 py-8 text-center text-slate-500">No games yet.</li>
        )}
      </ul>

      <div className="flex items-center justify-between gap-2 border-t border-slate-800 p-3 text-sm">
        <button
          type="button"
          className="btn btn-secondary min-h-9 px-3 py-1.5"
          disabled={page <= 1}
          onClick={() => onPageChange(page - 1)}
        >
          ← Previous
        </button>
        <span className="text-sm text-slate-400 tabular-nums">
          Page {page} of {pageCount} · {total} games
          {loading ? " · updating…" : ""}
        </span>
        <button
          type="button"
          className="btn btn-secondary min-h-9 px-3 py-1.5"
          disabled={page >= pageCount}
          onClick={() => onPageChange(page + 1)}
        >
          Next →
        </button>
      </div>
    </div>
  );
}

function KeyInsight({ game, onTagClick }: { game: Game; onTagClick?: (tag: string) => void }) {
  if (!game.primary_tag || !game.primary_insight) return <span className="text-xs text-slate-500">Clean game</span>;
  const eventType = game.primary_event_type;
  const tone = eventType === "success"
    ? "border-emerald-400/20 bg-emerald-400/10 text-emerald-300"
    : eventType === "mistake" || eventType === "missed_opportunity"
      ? "border-red-400/20 bg-red-400/10 text-red-300"
      : "border-slate-700 bg-slate-800 text-slate-300";
  const className = `inline-flex max-w-full items-center truncate rounded-full border px-2.5 py-1 text-xs font-medium ${tone}`;
  if (onTagClick) return <button type="button" className={`${className} hover:brightness-125`} onClick={() => onTagClick(game.primary_tag!)}>{game.primary_insight}</button>;
  return <span className={className}>{game.primary_insight}</span>;
}
