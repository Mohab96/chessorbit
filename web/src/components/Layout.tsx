/** App shell: sticky top bar (desktop nav) + thumb-reachable bottom tabs (mobile). */
import { NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { BRAND_NAME, BRAND_TAGLINE, NAV_ITEMS } from "../brand";
import { useMe, useLogout } from "../api/hooks";
import { isMockMode } from "../api/dataSource";
import { useToast } from "./Toast";

function NavItem({ to, label, compact = false }: { to: string; label: string; compact?: boolean }) {
  return (
    <NavLink
      to={to}
      className={({ isActive }) =>
        [
          "inline-flex items-center justify-center rounded-lg text-sm font-medium transition-colors",
          compact ? "min-h-11 min-w-16 flex-col gap-0.5 px-2 py-1 text-xs" : "min-h-10 px-3.5",
          isActive
            ? "bg-slate-800 text-emerald-300"
            : "text-slate-400 hover:bg-slate-800/60 hover:text-slate-100",
        ].join(" ")
      }
    >
      {label}
    </NavLink>
  );
}

export function Layout() {
  const me = useMe();
  const logout = useLogout();
  const navigate = useNavigate();
  const location = useLocation();
  const { push } = useToast();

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
      </header>

      <main
        key={location.pathname}
        className="container-app flex-1 py-4 pb-24 sm:py-6 sm:pb-10"
      >
        <Outlet />
      </main>

      <footer className="hidden border-t border-slate-800 px-4 py-4 text-center text-xs text-slate-600 sm:block">
        {BRAND_NAME} · {BRAND_TAGLINE}
      </footer>

      {/* Mobile bottom tabs */}
      <nav
        aria-label="Main navigation"
        className="fixed inset-x-0 bottom-0 z-30 flex items-stretch justify-around border-t border-slate-800 bg-slate-950/95 pb-[env(safe-area-inset-bottom)] backdrop-blur sm:hidden"
      >
        <NavItem to="/dashboard" label="Home" compact />
        <NavItem to="/games" label="Games" compact />
        <NavItem to="/train" label="Train" compact />
        <NavItem to="/settings" label="Settings" compact />
      </nav>
    </div>
  );
}
