/** Full weakness profile: every pattern, with the moments behind it. */
import { Link, useNavigate } from "react-router-dom";
import { errorMessage } from "../api/errors";
import { useTrainProgress, useWeaknesses } from "../api/hooks";
import { Card, CardTitle, ErrorNotice, LoadingBlock, PageHeader } from "../components/ui";
import { MomentRow } from "../components/MomentRow";
import { accuracyTextClass, tagFamily } from "../lib/concepts";

const FAMILY_LABEL: Record<string, string> = {
  tactical: "Tactical",
  positional: "Positional",
  opening: "Opening",
  time: "Time",
  pattern: "Pattern",
  neutral: "Concept",
};

const MEDALS = ["🥇", "🥈", "🥉"];

export function WeaknessesPage() {
  const navigate = useNavigate();
  const profile = useWeaknesses();
  const progress = useTrainProgress();

  const trainConcept = (tag: string) => navigate(`/train?concept=${encodeURIComponent(tag)}`);

  if (profile.isLoading) return <LoadingBlock label="Loading your weakness profile…" />;
  if (profile.isError) {
    return (
      <ErrorNotice
        message={`Could not load your weaknesses: ${errorMessage(profile.error)}`}
        onRetry={() => profile.refetch()}
      />
    );
  }
  const data = profile.data;
  if (!data) return null;

  const progressByConcept = new Map((progress.data ?? []).map((p) => [p.concept.toLowerCase(), p]));

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title="Weakness profile"
        subtitle={`Every pattern from your last ${data.window_days} days — and the exact moments behind it`}
        right={
          <button type="button" className="btn btn-primary" onClick={() => trainConcept("mixed")}>
            Train everything
          </button>
        }
      />

      {data.weaknesses.length === 0 ? (
        <Card>
          <p className="text-sm text-slate-400">
            No weaknesses detected yet — import and analyze a few games and this page will fill in.
          </p>
        </Card>
      ) : (
        <div className="grid gap-3 lg:grid-cols-2">
          {data.weaknesses.map((w, i) => {
            const row = progressByConcept.get(w.tag.toLowerCase());
            return (
              <Card key={w.tag} className="flex flex-col gap-2">
                <div className="flex items-start gap-3">
                  <span className="mt-0.5 w-6 shrink-0 text-center text-base" aria-label={`Rank ${i + 1}`}>
                    {MEDALS[i] ?? <span className="text-sm text-slate-400">{i + 1}.</span>}
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-baseline gap-x-2">
                      <span className="text-base font-semibold text-slate-50">{w.label}</span>
                      <span className="text-sm font-semibold text-red-400 tabular-nums">
                        +{w.elo_cost} est. ELO
                      </span>
                      <span className="text-xs text-slate-500">
                        {w.occurrences} moment{w.occurrences === 1 ? "" : "s"} ·{" "}
                        {FAMILY_LABEL[tagFamily(w.tag)] ?? "Concept"}
                      </span>
                    </div>
                    <p className="mt-1 text-base leading-relaxed text-slate-300">{w.description}</p>
                    {row && (
                      <p className="mt-1 flex items-center gap-2 text-sm text-slate-400 tabular-nums">
                        <span className={`font-semibold ${accuracyTextClass(row.solve_rate)}`}>
                          {row.solve_rate}%
                        </span>
                        <span>
                          solve rate ({row.solved}/{row.attempts})
                          {row.trend > 0 ? " · improving ↑" : row.trend < 0 ? " · slipping ↓" : ""}
                        </span>
                      </p>
                    )}
                  </div>
                </div>

                {w.example && (
                  <div className="rounded-xl border border-slate-800 bg-slate-900/50 px-3">
                    <p className="pt-2 text-xs font-semibold tracking-wide text-slate-400 uppercase">
                      Worst moment
                    </p>
                    <ol>
                      <MomentRow item={w.example} />
                    </ol>
                  </div>
                )}

                <div className="mt-auto flex flex-wrap items-center gap-2 pt-1">
                  <button
                    type="button"
                    className="btn btn-secondary min-h-9 px-3 py-1.5"
                    onClick={() => trainConcept(w.tag)}
                  >
                    Train {w.label.toLowerCase()}
                  </button>
                  <Link
                    className="btn btn-ghost min-h-9 px-3 py-1.5"
                    to={`/weaknesses/${encodeURIComponent(w.tag)}`}
                  >
                    See all {w.occurrences} moments →
                  </Link>
                </div>
              </Card>
            );
          })}
        </div>
      )}

      <Card className="text-sm text-slate-500">
        <CardTitle className="text-base text-slate-200">How this works</CardTitle>
        <p className="mt-1.5 leading-relaxed">
          Every critical moment in your games is tagged with the concept it broke (a pin, a hanging
          piece, time pressure…). The list above ranks those tags by how much they likely cost you in
          rating. Open any weakness to replay the actual moments, or train them as puzzles.
        </p>
      </Card>
    </div>
  );
}
