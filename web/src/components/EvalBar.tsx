/**
 * Vertical evaluation bar shown beside every board.
 *
 * Fills from the bottom — the colour sitting at the bottom of the board — by
 * White win probability (so +1.0 reads as a real advantage, not a sliver).
 * The label underneath shows the score from the bottom player's view, matching
 * the app's "(your view)" convention. `evalWhite: null` = engine still
 * thinking: the bar dims and shows "…".
 */
import type { PlayerColor } from "../api/types";
import { mateDistance, scoreLabel, whiteWinPercent } from "../lib/chess";

export interface EvalBarProps {
  /** centipawns, White POV, mate-encoded like move_evals; null while pending */
  evalWhite: number | null;
  /** the colour at the bottom of the board (the bar fills from there) */
  orientation: PlayerColor;
  className?: string;
}

/** "+1.4", "-0.3", "M4" — from the bottom player's point of view. */
function barLabel(evalWhite: number, orientation: PlayerColor): string {
  const mate = mateDistance(evalWhite, orientation);
  if (mate !== null) {
    if (mate === 0) return "M";
    return mate > 0 ? `M${mate}` : `-M${Math.abs(mate)}`;
  }
  return scoreLabel(evalWhite, orientation);
}

export function EvalBar({ evalWhite, orientation, className = "" }: EvalBarProps) {
  const pending = evalWhite == null;
  const whiteP = pending ? 50 : whiteWinPercent(evalWhite);
  const bottomP = orientation === "white" ? whiteP : 100 - whiteP;
  const label = pending ? "…" : barLabel(evalWhite, orientation);
  // The container paints the colour at the *top* of the board; the fill paints
  // the colour at the bottom.
  const containerClass = orientation === "white" ? "bg-slate-700" : "bg-slate-100";
  const fillClass = orientation === "white" ? "bg-slate-100" : "bg-slate-700";

  return (
    <div className={`flex flex-col ${className}`} data-testid="eval-bar">
      <div
        role="meter"
        aria-label="Evaluation"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(bottomP)}
        aria-valuetext={pending ? "Evaluating…" : `Evaluation ${label}`}
        title={pending ? "Engine is evaluating this position…" : `Evaluation ${label} (from ${orientation}'s side)`}
        className={`relative min-h-12 flex-1 overflow-hidden rounded-md border border-slate-600/60 ${containerClass}`}
      >
        <div
          aria-hidden
          className={`absolute inset-x-0 bottom-0 transition-[height] duration-300 ${fillClass} ${
            pending ? "opacity-40" : ""
          }`}
          style={{ height: `${bottomP}%` }}
        />
        <div aria-hidden className="absolute inset-x-0 top-1/2 h-px bg-slate-500/60" />
      </div>
      <span
        data-testid="eval-bar-label"
        className="mt-1 text-center text-[11px] font-semibold text-slate-300 tabular-nums"
      >
        {label}
      </span>
    </div>
  );
}
