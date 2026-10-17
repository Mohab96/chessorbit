import { Navigate, Route, Routes } from "react-router-dom";
import { ErrorBoundary } from "./components/ErrorBoundary";
import { Layout } from "./components/Layout";
import { RequireAuth } from "./components/RequireAuth";
import { LoadingBlock, EmptyState } from "./components/ui";
import { useMe } from "./api/hooks";
import { ApiError } from "./api/errors";
import { LoginPage } from "./pages/Login";
import { RegisterPage } from "./pages/Register";
import { DashboardPage } from "./pages/Dashboard";
import { GamesPage } from "./pages/Games";
import { GameReviewPage } from "./pages/GameReview";
import { DocumentaryPage } from "./pages/Documentary";
import { WeaknessesPage } from "./pages/Weaknesses";
import { WeaknessMomentsPage } from "./pages/WeaknessMoments";
import { TrainPage } from "./pages/Train";
import { TrainSummaryPage } from "./pages/TrainSummary";
import { SettingsPage } from "./pages/Settings";

/** `/` → /dashboard when logged in, /login otherwise (spec §8). */
function RootRedirect() {
  const me = useMe();
  if (me.isLoading) return <LoadingBlock label="Loading…" />;
  const unauthorized = me.isError && me.error instanceof ApiError && me.error.status === 401;
  if (unauthorized || me.isError) return <Navigate to="/login" replace />;
  return <Navigate to="/dashboard" replace />;
}

function NotFound() {
  return (
    <div className="mx-auto max-w-md p-6">
      <EmptyState
        title="Page not found"
        action={
          <a className="btn btn-primary" href="/dashboard">
            Back to dashboard
          </a>
        }
      />
    </div>
  );
}

export function App() {
  return (
    <ErrorBoundary>
      <Routes>
        <Route path="/" element={<RootRedirect />} />
        <Route path="/login" element={<LoginPage />} />
        <Route path="/register" element={<RegisterPage />} />

        {/* Full-screen documentary (auth required, no app chrome) */}
        <Route element={<RequireAuth />}>
          <Route path="/games/:id/documentary" element={<DocumentaryPage />} />
        </Route>

        <Route element={<RequireAuth />}>
          <Route element={<Layout />}>
            <Route path="/dashboard" element={<DashboardPage />} />
            <Route path="/games" element={<GamesPage />} />
            <Route path="/games/:id" element={<GameReviewPage />} />
            <Route path="/weaknesses" element={<WeaknessesPage />} />
            <Route path="/weaknesses/:tag" element={<WeaknessMomentsPage />} />
            <Route path="/train" element={<TrainPage />} />
            <Route path="/train/summary" element={<TrainSummaryPage />} />
            <Route path="/settings" element={<SettingsPage />} />
            <Route path="*" element={<NotFound />} />
          </Route>
        </Route>
      </Routes>
    </ErrorBoundary>
  );
}
