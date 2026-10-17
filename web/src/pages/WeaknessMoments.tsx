/** Every moment behind one weakness — the "see those 152 moments" drill-down. */
import { Link, useNavigate, useParams } from "react-router-dom";
import { errorMessage } from "../api/errors";
import { useWeaknessMoments } from "../api/hooks";
import { MomentRow } from "../components/MomentRow";
import { Card, EmptyState, ErrorNotice, LoadingBlock, PageHeader } from "../components/ui";

export function WeaknessMomentsPage() {
  const { tag } = useParams<{ tag: string }>();
  const navigate = useNavigate();
  const moments = useWeaknessMoments(tag, 100, 0);

  if (moments.isLoading) return <LoadingBlock label="Loading your moments…" />;
  if (moments.isError) {
    const notFound = (moments.error as { status?: number })?.status === 404;
    return notFound ? (
      <EmptyState
        title="Unknown weakness"
        body="That concept is not part of your profile."
        action={
          <Link className="btn btn-primary" to="/weaknesses">
            Back to the profile
          </Link>
        }
      />
    ) : (
      <ErrorNotice
        message={`Could not load these moments: ${errorMessage(moments.error)}`}
        onRetry={() => moments.refetch()}
      />
    );
  }
  const data = moments.data;
  if (!data) {
    return <LoadingBlock label="Loading your moments…" />;
  }

  return (
    <div className="flex flex-col gap-4">
      <div>
        <Link className="btn btn-ghost min-h-9 px-2.5 py-1 text-sm" to="/weaknesses">
          ← All weaknesses
        </Link>
      </div>
      <PageHeader
        title={data.label}
        subtitle={
          <>
            {data.description}{" "}
            <span className="text-slate-400">
              {data.total} moment{data.total === 1 ? "" : "s"} in your analyzed games.
            </span>
          </>
        }
        right={
          data.total > 0 ? (
            <button
              type="button"
              className="btn btn-primary text-xs"
              onClick={() =>
                navigate(`/train?concept=${encodeURIComponent(data.tag)}&source=moments`)
              }
            >
              Train these {Math.min(data.total, 10)} positions
            </button>
          ) : undefined
        }
      />

      {data.items.length === 0 ? (
        <Card>
          <p className="text-sm text-slate-400">
            No moments stored for this weakness yet — analyze more games and check back.
          </p>
        </Card>
      ) : (
        <>
          <Card>
            <ol className="divide-y divide-slate-800">
              {data.items.map((item) => (
                <MomentRow key={`${item.game_id}:${item.ply}`} item={item} />
              ))}
            </ol>
          </Card>
          {data.items.length < data.total && (
            <p className="text-center text-xs text-slate-500">
              Showing the {data.items.length} most recent of {data.total} moments.
            </p>
          )}
        </>
      )}
    </div>
  );
}
