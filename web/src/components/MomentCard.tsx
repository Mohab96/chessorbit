/** Critical-moment card for the game review page (spec §5.3). */
import type { Moment, PlayerColor } from "../api/types";
import { useState } from "react";
import type { GameReplay } from "../lib/chess";
import type { MoveRef } from "../lib/moveRefs";
import { ConceptPill } from "./ConceptPill";
import { MoveText } from "./MoveText";
import { eventTypeLabel, momentTypeBadgeClass, momentTypeLabel } from "../lib/concepts";
import { formatClock } from "../lib/format";

const MOMENT_BAR: Record<string, string> = {
  tactical: "bg-red-500",
  strategic: "bg-orange-500",
  time_pressure: "bg-blue-500",
  opening: "bg-purple-500",
};

export interface MomentCardProps {
  moment: Moment;
  userColor?: PlayerColor | null;
  /** replay/moments enable the interactive move mentions inside the text */
  replay?: GameReplay;
  moments?: Moment[];
  /** hovering the played/best chips previews the whole moment */
  onPreviewMoment?: (moment: Moment | null) => void;
  /** hovering move mentions inside the explanation previews that move */
  onPreviewMove?: (ref: MoveRef | null) => void;
  /** clicking a move mention inside the explanation jumps the board there */
  onSelectMove?: (ref: MoveRef) => void;
  onShowOnBoard?: (moment: Moment) => void;
  onTrainConcept?: (tag: string) => void;
}

export function MomentCard({
  moment,
  replay,
  moments,
  onPreviewMove,
  onSelectMove,
  onShowOnBoard,
  onTrainConcept,
}: MomentCardProps) {
  const [explanationOpen, setExplanationOpen] = useState(false);
  return (
    <article className="relative overflow-hidden rounded-xl border border-slate-700/60 bg-slate-900 p-4 pb-16 pl-5">
      <span
        aria-hidden
        className={`absolute inset-y-0 left-0 w-1.5 ${MOMENT_BAR[moment.moment_type] ?? "bg-orange-500"}`}
      />

      <div className="flex flex-wrap items-center gap-2 text-sm text-slate-400">
        <span className="font-semibold text-slate-200">Move {moment.move_number}</span>
        <span className={`pill ${momentTypeBadgeClass(moment.moment_type)}`}>
          {momentTypeLabel(moment.moment_type)}
        </span>
        <span className="pill border-slate-600/50 bg-slate-800 text-slate-300">
          {eventTypeLabel(moment.event_type)}
        </span>
        {moment.under_time_pressure && moment.clock_seconds != null && (
          <span className="pill border-slate-600/50 bg-slate-800 text-slate-300">
            ⏱ {formatClock(moment.clock_seconds)} left
          </span>
        )}
        <span className={`ml-auto font-semibold tabular-nums ${moment.event_type === "success" ? "text-emerald-400" : "text-red-400"}`}>
          {moment.event_type === "success" ? "+" : "−"}{((moment.event_type === "success" ? moment.eval_impact : moment.cp_loss) / 100).toFixed(1)} pawns
        </span>
      </div>

      <h3 className="mt-2 text-lg font-semibold text-slate-50">
        <MoveText
          text={moment.title}
          replay={replay}
          moments={moments}
          onPreview={onPreviewMove}
          onSelect={onSelectMove}
        />
      </h3>
      <div className="mt-3 flex flex-wrap items-center gap-3 pr-36">
        <ConceptPill tag={moment.tag} onClick={onTrainConcept} />
        <span className="text-xs text-slate-500">{moment.severity} · {moment.responsible_player}</span>
      </div>
      <div className="mt-3">
        <button
          type="button"
          className="min-h-10 rounded-lg border border-slate-700 bg-slate-800/80 px-3 py-2 text-sm font-medium text-slate-200 hover:bg-slate-700"
          aria-expanded={explanationOpen}
          onClick={() => setExplanationOpen((open) => !open)}
        >
          {explanationOpen ? "Hide explanation" : "Explain this move"}
        </button>
        {explanationOpen && moment.commentary && (
          <p className="mt-2 rounded-lg border border-sky-500/25 bg-sky-500/5 p-3 text-sm leading-relaxed text-slate-200">
            <MoveText
              text={moment.commentary}
              replay={replay}
              moments={moments}
              onPreview={onPreviewMove}
              onSelect={onSelectMove}
            />
          </p>
        )}
        {explanationOpen && !moment.commentary && (
          <p className="mt-2 text-sm text-slate-400">A position-specific explanation is not available for this move.</p>
        )}
      </div>
      {onShowOnBoard && (
        <button
          type="button"
          className="btn btn-secondary absolute right-4 bottom-4 z-10 min-h-9 px-3 py-1.5"
          onClick={() => onShowOnBoard(moment)}
        >
          Show on board
        </button>
      )}
    </article>
  );
}
