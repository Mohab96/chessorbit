import type { PlayerColor } from "../api/types";
import type { ExploreBestMove, ExploreLine } from "../lib/exploration";
import { scoreLabel } from "../lib/chess";
import { AnalysisReportButton } from "./AnalysisReportButton";
import { plainAIText } from "../lib/format";

export function VariationPanel({
  line,
  gameId,
  reportPly,
  evalWhite,
  bestMove,
  evalPending,
  evalFailed,
  userColor,
  onPlayBest,
  onBack,
  className = "",
  backLabel = "Back to game",
  onExplainMove,
  explanation,
  explanationPending = false,
  explanationError = false,
}: {
  line: ExploreLine;
  gameId?: string;
  reportPly?: number;
  evalWhite: number | null;
  bestMove: ExploreBestMove | null;
  evalPending: boolean;
  evalFailed: boolean;
  userColor: PlayerColor;
  onPlayBest: (move: ExploreBestMove) => void;
  onBack: () => void;
  className?: string;
  backLabel?: string;
  onExplainMove?: (fen: string, uci: string) => void;
  explanation?: string;
  explanationPending?: boolean;
  explanationError?: boolean;
}) {
  const last = line.moves.at(-1);
  const beforeLast = line.moves.length > 1 ? line.moves[line.moves.length - 2].fenAfter : line.baseFen;
  return (
    <div className={`flex w-full flex-wrap items-center gap-x-3 gap-y-2 rounded-lg border border-violet-500/40 bg-violet-500/10 px-3 py-2 text-sm text-violet-100 ${className}`}>
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1">
        <span className="font-semibold">Exploring a new line</span>
        <span className="min-w-0 truncate font-mono text-violet-200/90" title={`Explored moves: ${line.moves.map((move) => move.san).join(" ")}`}>
          {line.moves.map((move) => move.san).join(" ")}
        </span>
      </div>
      <span className="text-xs font-medium tabular-nums text-slate-100">
        Position after this move: {evalWhite == null ? (evalPending ? "evaluating…" : "—") : `${scoreLabel(evalWhite, userColor)} (your view)`}
      </span>
      {bestMove && (
        <span className="flex items-center gap-2 text-xs text-emerald-200">
          Best continuation: <span className="font-mono font-normal" title={`Best continuation: ${bestMove.san}`}>{bestMove.san}</span>
          <button
            type="button"
            className="min-h-8 rounded-md border border-emerald-400/30 bg-emerald-400/10 px-2 font-semibold text-emerald-100 hover:bg-emerald-400/20 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-400"
            onClick={() => onPlayBest(bestMove)}
          >
            Play it
          </button>
        </span>
      )}
      {last && onExplainMove && <button type="button" className="min-h-8 rounded-md border border-slate-700 bg-slate-800 px-2 font-semibold text-slate-200 hover:bg-slate-700" disabled={explanationPending} onClick={() => onExplainMove(beforeLast, last.uci)}>{explanationPending ? "Explaining…" : "Explain this move"}</button>}
      {evalFailed && <span className="text-xs text-amber-300">Engine unavailable for this position.</span>}
      {explanationError && <span className="w-full text-xs text-amber-200">A move explanation is unavailable right now.</span>}
      {explanation && <div className="w-full rounded-md border border-slate-700 bg-slate-950/70 px-3 py-2 text-sm leading-6 text-slate-200" aria-live="polite"><p className="line-clamp-3">{plainAIText(explanation)}</p>{gameId && reportPly != null && last && <AnalysisReportButton gameId={gameId} ply={reportPly} explanation={plainAIText(explanation)} positionFen={beforeLast} playedUci={last.uci} />}</div>}
      <button
        type="button"
        className="btn btn-secondary ml-auto min-h-8 px-2.5 py-1 text-xs"
        onClick={onBack}
      >
        ← {backLabel}
      </button>
    </div>
  );
}
