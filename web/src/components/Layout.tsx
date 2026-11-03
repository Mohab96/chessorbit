/** App shell: sticky top bar (desktop nav) + thumb-reachable bottom tabs (mobile). */
import { Link, NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { useLayoutEffect } from "react";
import type { ReactNode } from "react";
import { BRAND_NAME, BRAND_TAGLINE, NAV_ITEMS } from "../brand";
import { useMe, useLogout, useAuthConfig, useResendVerification } from "../api/hooks";
import { isMockMode } from "../api/dataSource";
import { useToast } from "./Toast";
import { ThemeToggle } from "./ThemeToggle";

function NavItem({ to, label, compact = false }: { to: string; label: string; compact?: boolean }) {
  const mobileIcon: Record<string, string> = {
    "/dashboard": "⌂",
    "/games": "▤",
    "/weaknesses": "◈",
    "/train": "♞",
    "/settings": "⚙",
  };
  return (
    <NavLink
      to={to}
      className={({ isActive }) =>
        [
          "inline-flex items-center justify-center rounded-lg text-sm font-medium transition-colors",
          compact ? "min-h-12 w-full min-w-0 flex-1 flex-col gap-0.5 overflow-hidden px-0.5 py-1 text-[10px] leading-tight" : "min-h-10 px-3.5",
          isActive
            ? "bg-slate-800 text-emerald-300"
            : "text-slate-400 hover:bg-slate-800/60 hover:text-slate-100",
        ].join(" ")
      }
    >
      {compact && <span aria-hidden="true" className="text-base leading-none">{mobileIcon[to]}</span>}
      <span className={compact ? "max-w-full truncate" : undefined}>{compact && to === "/weaknesses" ? "Weakness" : label}</span>
    </NavLink>
  );
}

export function Layout({ children }: { children?: ReactNode } = {}) {
  const me = useMe();
  const authConfig = useAuthConfig();
  const resend = useResendVerification();
  const logout = useLogout();
  const navigate = useNavigate();
  const location = useLocation();
  const { push } = useToast();

  useLayoutEffect(() => {
    window.scrollTo({ top: 0, left: 0, behavior: "auto" });
  }, [location.pathname]);

  const handleLogout = () => {
    logout.mutate(undefined, {
      onSuccess: () => navigate("/login", { replace: true }),
      onError: (err) => push(err instanceof Error ? err.message : "Logout failed", "error"),
    });
  };

  return (
    <div className="flex min-h-full flex-col">
      <header className="sticky top-0 z-30 border-b border-slate-800 bg-slate-950/90 backdrop-blur">
        <div className="container-app flex w-full items-center gap-3 py-2.5">
          <NavLink to="/dashboard" className="flex min-w-0 items-center gap-2">
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-emerald-500 text-base font-bold text-slate-950">
              ♞
            </span>
            <span className="min-w-0">
              <span className="block truncate text-base font-bold tracking-tight text-slate-50">
                {BRAND_NAME}
              </span>
              <span className="hidden truncate text-xs text-slate-500 sm:block">
                {BRAND_TAGLINE}
              </span>
            </span>
          </NavLink>

          <nav className="ml-4 hidden items-center gap-1 sm:flex" aria-label="Main navigation">
            {NAV_ITEMS.map((item) => (
              <NavItem key={item.to} to={item.to} label={item.label} />
            ))}
          </nav>

          <div className="ml-auto flex items-center gap-2">
            <Link className="btn btn-secondary min-h-9 px-2.5 py-1.5 text-xs" to="/feedback">
              Feedback
            </Link>
            <ThemeToggle />
            {me.data?.is_admin && <NavLink className="btn btn-ghost min-h-9 px-2.5 py-1.5 text-xs" to="/admin">Admin</NavLink>}
            <span className="hidden max-w-48 truncate text-xs text-slate-500 md:block">
              {me.data?.email}
            </span>
            <button
              type="button"
              className="btn btn-ghost min-h-9 px-2.5 py-1.5 text-xs"
              onClick={handleLogout}
              disabled={logout.isPending}
            >
              {logout.isPending ? "…" : "Log out"}
            </button>
          </div>
        </div>
        {isMockMode() && (
          <div className="border-t border-amber-500/20 bg-amber-500/10 px-4 py-1 text-center text-xs text-amber-200">
            Demo mode — backend offline, showing built-in sample data
          </div>
        )}
        {authConfig.data?.maintenance_mode && (
          <div role="status" className="border-t border-amber-500/20 bg-amber-500/10 px-4 py-1 text-center text-xs text-amber-100">Maintenance mode is active. Some features may be unavailable.</div>
        )}
        {me.data?.is_demo && (
          <div role="status" className="flex flex-wrap items-center justify-center gap-2 border-t border-sky-500/20 bg-sky-500/10 px-4 py-2 text-center text-xs text-sky-100">You’re exploring the read-only demo.<Link className="font-semibold underline underline-offset-2" to="/register">Create an account to import your own games</Link></div>
        )}
        {authConfig.data?.require_email_verification && me.data && !me.data.email_verified && !me.data.is_demo && (
          <div role="status" className="flex flex-wrap items-center justify-center gap-2 border-t border-amber-500/20 bg-amber-500/10 px-4 py-2 text-center text-xs text-amber-100">Verify your email to unlock game imports and AI reviews.<button type="button" className="font-semibold underline underline-offset-2 disabled:opacity-50" onClick={() => resend.mutate()} disabled={resend.isPending}>{resend.isPending ? "Sending…" : "Resend verification email"}</button>{resend.isError && <span>{resend.error instanceof Error ? resend.error.message : "Could not send email."}</span>}{resend.isSuccess && <span>{resend.data?.already_verified ? "Already verified." : "Email sent."}</span>}</div>
        )}
      </header>

      <main
        key={location.pathname}
        className="container-app flex-1 py-4 pb-24 sm:py-6 sm:pb-10"
      >
        {children ?? <Outlet />}
      </main>

      <footer className="hidden border-t border-slate-800 px-4 py-4 text-center text-xs text-slate-600 sm:block">
        {BRAND_NAME} · {BRAND_TAGLINE} · <Link className="hover:text-slate-300" to="/privacy">Privacy</Link> · <Link className="hover:text-slate-300" to="/terms">Terms</Link> · <Link className="hover:text-slate-300" to="/feedback">Feedback</Link>
      </footer>

      {/* Mobile bottom tabs */}
      <nav
        aria-label="Main navigation"
        className="fixed inset-x-0 bottom-0 z-30 flex items-stretch justify-around border-t border-slate-800 bg-slate-950/95 pb-[env(safe-area-inset-bottom)] backdrop-blur sm:hidden"
      >
        <NavItem to="/dashboard" label="Home" compact />
        <NavItem to="/games" label="Games" compact />
        <NavItem to="/weaknesses" label="Weaknesses" compact />
        <NavItem to="/train" label="Train" compact />
        <NavItem to="/settings" label="Settings" compact />
      </nav>
    </div>
  );
}
