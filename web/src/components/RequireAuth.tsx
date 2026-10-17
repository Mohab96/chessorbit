/** Route guard: unauthenticated users land on /login (spec §8). */
import { Navigate, Outlet, useLocation } from "react-router-dom";
import { useMe } from "../api/hooks";
import { ApiError } from "../api/errors";
import { ErrorNotice, LoadingBlock } from "./ui";

export function RequireAuth() {
  const me = useMe();
  const location = useLocation();

  if (me.isLoading) {
    return <LoadingBlock label="Checking your session…" />;
  }

  if (me.isError) {
    const err = me.error;
    const unauthorized = err instanceof ApiError && err.status === 401;
    if (unauthorized) {
      return <Navigate to="/login" replace state={{ from: location.pathname }} />;
    }
    return (
      <div className="mx-auto max-w-md p-6">
        <ErrorNotice
          message={err instanceof Error ? err.message : "Could not load your profile"}
          onRetry={() => me.refetch()}
        />
      </div>
    );
  }

  return <Outlet />;
}
