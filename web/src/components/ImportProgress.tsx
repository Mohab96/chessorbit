/** Import/analysis progress banner (spec §5.6: pending rows + auto-refresh). */
import type { Game } from "../api/types";
import { Spinner } from "./ui";

export function ImportProgress({ games }: { games: Game[] }) {
  const pending = games.filter((g) => g.analysis_status === "pending").length;
  const running = games.filter((g) => g.analysis_status === "running").length;
  const failed = games.filter((g) => g.analysis_status === "failed").length;

  if (pending === 0 && running === 0 && failed === 0) return null;

  return (
    <div className="flex flex-col gap-2 text-sm">
      {(pending > 0 || running > 0) && (
        <div className="flex items-center gap-2 rounded-lg border border-sky-500/25 bg-sky-500/10 px-3 py-2 text-sky-200">
          <Spinner className="border-sky-300/40 border-t-sky-100" />
          <span>
            {pending + running} game{pending + running === 1 ? "" : "s"} analyzing — this page
            refreshes automatically. Usually done within an hour.
          </span>
        </div>
      )}
      {failed > 0 && (
        <div className="rounded-lg border border-red-500/25 bg-red-500/10 px-3 py-2 text-red-200">
          {failed} game{failed === 1 ? "" : "s"} failed to analyze — open the game and press Retry.
        </div>
      )}
    </div>
  );
}
