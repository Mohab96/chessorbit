import { Route, Routes, useLocation } from "react-router-dom";
import { lazy, Suspense, useEffect } from "react";
import { ErrorBoundary } from "./components/ErrorBoundary";
import { Layout } from "./components/Layout";
import { RequireAuth } from "./components/RequireAuth";
import { EmptyState, LoadingBlock } from "./components/ui";
import { trackEvent } from "./api/hooks";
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

const LandingPage = lazy(() => import("./pages/Public").then((m) => ({ default: m.LandingPage })));
const LegalPage = lazy(() => import("./pages/Public").then((m) => ({ default: m.LegalPage })));
const FeedbackPage = lazy(() => import("./pages/Public").then((m) => ({ default: m.FeedbackPage })));
const ForgotPasswordPage = lazy(() => import("./pages/AuthActions").then((m) => ({ default: m.ForgotPasswordPage })));
const ResetPasswordPage = lazy(() => import("./pages/AuthActions").then((m) => ({ default: m.ResetPasswordPage })));
const VerifyEmailPage = lazy(() => import("./pages/AuthActions").then((m) => ({ default: m.VerifyEmailPage })));
const AdminPage = lazy(() => import("./pages/Admin").then((m) => ({ default: m.AdminPage })));

function AnalyticsTracker() {
  const location = useLocation();
  useEffect(() => {
    trackEvent("page_view", location.pathname);
  }, [location.pathname]);
  return null;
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
      <Suspense fallback={<LoadingBlock label="Loading page…" />}>
      <Routes>
        <Route path="/" element={<LandingPage />} />
        <Route path="/login" element={<LoginPage />} />
        <Route path="/register" element={<RegisterPage />} />
        <Route path="/forgot-password" element={<ForgotPasswordPage />} />
        <Route path="/reset-password" element={<ResetPasswordPage />} />
        <Route path="/verify-email" element={<VerifyEmailPage />} />
        <Route path="/privacy" element={<LegalPage kind="privacy" />} />
        <Route path="/terms" element={<LegalPage kind="terms" />} />
        <Route path="/feedback" element={<FeedbackPage />} />

        {/* Full-screen documentary (auth required, no app chrome) */}
        <Route element={<RequireAuth />}>
          <Route path="/admin/*" element={<AdminPage />} />
        </Route>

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
      </Suspense>
      <AnalyticsTracker />
    </ErrorBoundary>
  );
}
