/** One of the user's critical moments, with game context and a deep link. */
import { Link } from "react-router-dom";
import type { MomentItem } from "../api/types";
import { eventTypeLabel, prettyTag } from "../lib/concepts";
import { formatDate, resultBadgeClass, resultLabel } from "../lib/format";

export function MomentRow({ item }: { item: MomentItem }) {
  return (
    <li className="flex flex-col gap-1 py-3">
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-slate-400">
        <span className="font-semibold text-slate-200">Move {item.move_number}</span>
        <span className="pill border-slate-700 bg-slate-800 text-slate-300">{eventTypeLabel(item.event_type)}</span>
        <span aria-hidden>·</span>
        <span>
          as {item.side}
          {item.opponent ? ` vs ${item.opponent}` : ""}
        </span>
        {item.result && (
          <span className={`pill ${resultBadgeClass(item.result)}`}>{resultLabel(item.result)}</span>
        )}
        {item.played_at && (
          <>
            <span aria-hidden>·</span>
            <span>{formatDate(item.played_at)}</span>
          </>
        )}
      </div>
      <p className="text-sm leading-relaxed text-slate-300">
        You played <span className="font-mono font-semibold text-red-300">{item.played_move_san}</span>
        {item.best_move_san && (
          <>
            {" "}
            — <span className="font-mono font-semibold text-emerald-300">{item.best_move_san}</span> was
            the move
          </>
        )}{" "}
        <span className="text-slate-500 italic">· cost {(item.cp_loss / 100).toFixed(1)} pawns</span>
      </p>
      {item.explanation && (
        <p className="line-clamp-2 text-sm leading-relaxed text-slate-400">{item.explanation}</p>
      )}
      <div className="mt-0.5 flex flex-wrap items-center gap-3 text-sm">
        <Link
          className="font-medium text-sky-300 hover:text-sky-200"
          to={`/games/${item.game_id}?ply=${item.ply}`}
        >
          Open in game →
        </Link>
        <span className="text-slate-500">{prettyTag(item.tag)} · {item.severity}</span>
      </div>
    </li>
  );
}
