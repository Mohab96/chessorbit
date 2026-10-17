/** Critical-moment card for the game review page (spec §5.3). */
import type { Moment, PlayerColor } from "../api/types";
import { ConceptPillRow } from "./ConceptPill";
import { momentTypeBadgeClass, momentTypeLabel } from "../lib/concepts";
import { formatClock } from "../lib/format";

export interface MomentCardProps {
  moment: Moment;
  userColor?: PlayerColor | null;
  onShowOnBoard?: (moment: Moment) => void;
  onTrainConcept?: (tag: string) => void;
}

export function MomentCard({ moment, userColor, onShowOnBoard, onTrainConcept }: MomentCardProps) {
  const isUser = !userColor || moment.side === userColor;
  const actor = isUser ? "you played" : "opponent played";

  return (
    <article className="rounded-xl border border-slate-800 bg-slate-900/60 p-4">
      <div className="flex flex-wrap items-center gap-2 text-xs text-slate-400">
        <span className="font-medium text-slate-300">
          Move {moment.move_number} · {actor}{" "}
          <span className="font-mono text-slate-100">{moment.played_move_san ?? "—"}</span>
        </span>
        <span className={`pill ${momentTypeBadgeClass(moment.moment_type)}`}>
          {momentTypeLabel(moment.moment_type)}
        </span>
        {moment.under_time_pressure && moment.clock_seconds !== null && (
          <span className="pill border-slate-600/50 bg-slate-800 text-slate-300">
            ⏱ {formatClock(moment.clock_seconds)} left
          </span>
        )}
        <span className="ml-auto font-medium text-red-400">
          −{(moment.cp_loss / 100).toFixed(1)} pawns
        </span>
      </div>

      <h3 className="mt-2 text-base font-semibold text-slate-50">{moment.title}</h3>
      <p className="mt-1 text-sm leading-relaxed text-slate-300">{moment.explanation}</p>

      <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
        <ConceptPillRow tags={moment.concept_tags} onTagClick={onTrainConcept} />
        {onShowOnBoard && (
          <button
            type="button"
            className="btn btn-secondary min-h-9 px-3 py-1.5 text-xs"
            onClick={() => onShowOnBoard(moment)}
          >
            Show on board
          </button>
        )}
      </div>
    </article>
  );
}
