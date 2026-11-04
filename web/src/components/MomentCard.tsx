/** Critical-moment card for the game review page (spec §5.3). */
import type { Moment, PlayerColor } from "../api/types";
import { useGameMoveExplanation } from "../api/hooks";
import type { GameReplay } from "../lib/chess";
import type { MoveRef } from "../lib/moveRefs";
import { ConceptPill } from "./ConceptPill";
import { AnalysisReportButton } from "./AnalysisReportButton";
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
  gameId: string;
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
  gameId,
  moment,
  replay,
  moments,
  onPreviewMove,
  onSelectMove,
  onShowOnBoard,
  onTrainConcept,
}: MomentCardProps) {
  const explanation = useGameMoveExplanation(gameId, moment.ply);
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
      <div className="mt-3 rounded-lg border border-sky-500/20 bg-sky-500/5 p-3 text-sm leading-relaxed text-slate-200" aria-live="polite">
        {explanation.data?.explanation && (
          <MoveText
            text={explanation.data.explanation}
            replay={replay}
            moments={moments}
            onPreview={onPreviewMove}
            onSelect={onSelectMove}
            className="line-clamp-3"
          />
        )}
        {explanation.isPending && <span className="text-slate-400">Generating a position-specific coach explanation…</span>}
        {explanation.isError && (
          <div className="flex flex-wrap items-center justify-between gap-2 text-amber-200">
            <span>The coach could not explain this move right now.</span>
            <button type="button" className="underline underline-offset-2" onClick={() => void explanation.refetch()}>
              Retry explanation
            </button>
          </div>
        )}
        {explanation.data?.explanation && <AnalysisReportButton gameId={gameId} ply={moment.ply} explanation={explanation.data.explanation} />}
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
