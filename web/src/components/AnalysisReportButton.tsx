import { useState } from "react";
import { useReportGameAnalysis } from "../api/hooks";

export function AnalysisReportButton({
  gameId,
  ply,
  explanation,
  positionFen,
  playedUci,
}: {
  gameId: string;
  ply: number;
  explanation: string;
  positionFen?: string;
  playedUci?: string;
}) {
  const [open, setOpen] = useState(false);
  const [comments, setComments] = useState("");
  const report = useReportGameAnalysis();

  if (report.isSuccess) {
    return <p role="status" className="text-xs text-emerald-300">Report sent to the ChessOrbit admins. Thank you.</p>;
  }

  return <div className="mt-2">
    {!open ? <button type="button" className="min-h-9 rounded-md px-2 text-xs font-medium text-amber-300 underline decoration-amber-300/40 underline-offset-2 hover:bg-amber-400/10 hover:text-amber-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-400" onClick={() => setOpen(true)}>
      Report incorrect analysis
    </button> : <form className="space-y-2 rounded-lg border border-amber-500/20 bg-slate-950/50 p-3" onSubmit={(event) => {
      event.preventDefault();
      report.mutate({
        game_id: gameId,
        ply,
        explanation,
        comments: comments.trim(),
        ...(positionFen && playedUci ? { position_fen: positionFen, played_uci: playedUci } : {}),
      });
    }}>
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div><p className="text-sm font-medium text-slate-100">Report a chess-analysis problem</p><p className="mt-1 text-xs text-slate-400">Admins receive the game, this move, the explanation, and your comment.</p></div>
        <button type="button" className="min-h-9 rounded px-2 text-xs text-slate-400 hover:bg-slate-800 hover:text-white" onClick={() => setOpen(false)}>Cancel</button>
      </div>
      <label className="block text-xs font-medium text-slate-300" htmlFor={`analysis-report-${gameId}-${ply}`}>What seems wrong? <span className="font-normal text-slate-500">(optional)</span></label>
      <textarea id={`analysis-report-${gameId}-${ply}`} className="input min-h-20 resize-y text-sm" maxLength={3000} value={comments} onChange={(event) => setComments(event.target.value)} placeholder="Tell us what the analysis missed or got wrong…" />
      {report.isError && <p role="alert" className="text-xs text-red-300">Could not submit the report. Please try again.</p>}
      <button type="submit" className="btn btn-secondary min-h-9 px-3 py-1.5 text-xs" disabled={report.isPending}>{report.isPending ? "Sending report…" : "Send report to admins"}</button>
    </form>}
  </div>;
}
