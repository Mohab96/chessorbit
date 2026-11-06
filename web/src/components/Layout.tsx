/** Shared app shell with a fixed desktop sidebar and thumb-reachable mobile tabs. */
import { Link, NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { useLayoutEffect } from "react";
import type { ReactNode } from "react";
import { BRAND_NAME, BRAND_TAGLINE, NAV_ITEMS } from "../brand";
import { useMe, useLogout, useAuthConfig, useResendVerification } from "../api/hooks";
import { isMockMode } from "../api/dataSource";
import { useToast } from "./Toast";
import { ThemeToggle } from "./ThemeToggle";
import { BrandMark } from "./BrandMark";

const navIcons: Record<string, string> = {
  "/dashboard": "M3 10.5 12 3l9 7.5M5 9v12h14V9M9 21v-7h6v7",
  "/games": "M6 7h12v10H6zM9 7V4h6v3M9 17v3h6v-3M3 10v4M21 10v4",
  "/weaknesses": "M12 3 21 12 12 21 3 12 12 3Zm0 5v8m-4-4h8",
  "/train": "M7 4 3 8l4 4M17 4l4 4-4 4M7 20l5-5 5 5M12 15V4",
  "/settings": "M12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7Zm0-6v2m0 15v2m9-9h-2M5 12H3m15.36-6.36-1.42 1.42M7.06 16.94l-1.42 1.42m12.72 0-1.42-1.42M7.06 7.06 5.64 5.64",
  "/feedback": "M4 5h16v11H8l-4 4V5Zm4 4h8m-8 4h5",
  "/admin": "M12 3 20 6v5c0 5-3.4 8.3-8 10-4.6-1.7-8-5-8-10V6l8-3Zm-3 9 2 2 4-4",
};

function Icon({ path, className = "" }: { path: string; className?: string }) {
  return (
    <svg aria-hidden="true" className={className} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
      <path d={path} />
    </svg>
  );
}

function NavItem({ to, label, compact = false }: { to: string; label: string; compact?: boolean }) {
  return (
    <NavLink
      to={to}
      className={({ isActive }) => [
        "group flex items-center rounded-xl font-medium transition-colors",
        compact ? "min-h-12 min-w-0 flex-1 flex-col justify-center gap-1 px-1 text-[11px]" : "min-h-11 gap-3 px-3 text-sm",
        isActive
          ? "border border-emerald-400/25 bg-emerald-400/10 text-emerald-300 shadow-[inset_0_0_18px_rgba(16,185,129,.05)]"
          : "border border-transparent text-slate-400 hover:bg-slate-800/70 hover:text-slate-100",
      ].join(" ")}
    >
      <Icon path={navIcons[to] ?? navIcons["/dashboard"]} className={compact ? "h-5 w-5" : "h-[18px] w-[18px]"} />
      <span className={compact ? "max-w-full truncate" : undefined}>{label}</span>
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
  const sidebarItems = [
    ...NAV_ITEMS,
    { to: "/feedback", label: "Feedback" },
  ];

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
    <div className="min-h-full md:flex">
      <aside className="fixed inset-y-0 left-0 z-40 hidden w-[212px] flex-col border-r border-slate-800/90 bg-[#080d17] px-3 py-5 md:flex">
        <Link to="/" aria-label={`${BRAND_NAME} home`} className="mb-9 flex items-center gap-2.5 px-2.5">
          <BrandMark className="h-11 w-11" />
          <span className="text-[17px] font-bold tracking-tight text-slate-100">{BRAND_NAME}</span>
        </Link>
        <nav className="flex flex-col gap-1.5" aria-label="Main navigation">
          {sidebarItems.map((item) => <NavItem key={item.to} to={item.to} label={item.label} />)}
        </nav>
        <div className="mt-auto border-t border-slate-800 pt-4">
          <ThemeToggle className="min-h-11 w-full justify-start rounded-xl border border-transparent px-3 text-sm text-slate-400 hover:bg-slate-800/70 hover:text-slate-100" />
          {me.data?.is_admin && <div className="mt-1"><NavItem to="/admin" label="Admin" /></div>}
          <div className="mt-1 flex min-h-11 items-center gap-2 rounded-xl px-3 transition-colors hover:bg-slate-800/70">
            <Link to="/settings" className="flex min-w-0 flex-1 items-center gap-3 text-sm text-slate-400 hover:text-slate-100" title="Account settings">
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-slate-700 bg-slate-800 text-sm font-semibold text-emerald-200">
              {me.data?.email?.charAt(0).toUpperCase() ?? "P"}
            </span>
            <span className="min-w-0 truncate">{me.data?.email ?? BRAND_TAGLINE}</span>
            </Link>
            <button type="button" className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg text-slate-500 transition-colors hover:bg-slate-700 hover:text-slate-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-400" onClick={handleLogout} disabled={logout.isPending} aria-label="Log out" title="Log out">
              {logout.isPending ? "…" : "↗"}
            </button>
          </div>
        </div>
      </aside>

      <div className="flex min-h-full min-w-0 flex-1 flex-col md:ml-[212px]">
        <div className="flex min-h-14 items-center justify-between gap-2 border-b border-slate-800 bg-[#080d17] px-3 py-2 md:hidden">
          <Link to="/" aria-label={`${BRAND_NAME} home`} className="flex min-w-0 shrink items-center gap-1.5 whitespace-nowrap font-bold text-slate-100"><BrandMark className="h-8 w-8 shrink-0" /><span className="text-[15px]">{BRAND_NAME}</span></Link>
          <div className="flex shrink-0 items-center gap-1">
            <Link to="/settings" aria-label="Profile settings" className="relative flex h-9 w-9 items-center justify-center overflow-hidden rounded-full border border-slate-700 bg-slate-800 text-xs font-semibold text-emerald-200">{me.data?.email?.charAt(0).toUpperCase() ?? "C"}{me.data?.profile_image_url && <img src={me.data.profile_image_url} alt="" referrerPolicy="no-referrer" className="absolute inset-0 h-full w-full object-cover" onError={(event) => { event.currentTarget.style.display = "none"; }} />}</Link>
            <Link to="/feedback" aria-label="Send feedback" title="Feedback" className="flex h-9 w-9 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-800 hover:text-slate-100"><Icon path={navIcons["/feedback"]} className="h-5 w-5" /></Link>
            <ThemeToggle compact className="min-h-9 h-9 w-9 gap-0 px-0" />
            <button type="button" className="btn btn-ghost min-h-9 h-9 w-9 px-0" onClick={handleLogout} disabled={logout.isPending} aria-label="Log out" title="Log out">{logout.isPending ? "…" : <svg aria-hidden="true" viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M10 17l5-5-5-5M15 12H3M13 3h5a3 3 0 0 1 3 3v12a3 3 0 0 1-3 3h-5" /></svg>}</button>
          </div>
        </div>

        {(isMockMode() || authConfig.data?.maintenance_mode || (me.data?.is_demo) || (authConfig.data?.require_email_verification && me.data && !me.data.email_verified && !me.data.is_demo)) && (
          <div className="space-y-1">
            {isMockMode() && <div className="border-b border-amber-500/20 bg-amber-500/10 px-4 py-1 text-center text-xs text-amber-200">Demo mode — backend offline, showing built-in sample data</div>}
            {authConfig.data?.maintenance_mode && <div role="status" className="border-b border-amber-500/20 bg-amber-500/10 px-4 py-1 text-center text-xs text-amber-100">Maintenance mode is active. Some features may be unavailable.</div>}
            {me.data?.is_demo && <div role="status" className="flex flex-wrap items-center justify-center gap-2 border-b border-sky-500/20 bg-sky-500/10 px-4 py-2 text-center text-xs text-sky-100">You’re exploring the read-only demo.<Link className="font-semibold underline underline-offset-2" to="/register">Create an account to import your own games</Link></div>}
            {authConfig.data?.require_email_verification && me.data && !me.data.email_verified && !me.data.is_demo && <div role="status" className="flex flex-wrap items-center justify-center gap-2 border-b border-amber-500/20 bg-amber-500/10 px-4 py-2 text-center text-xs text-amber-100">Verify your email to unlock game imports and AI reviews.<button type="button" className="font-semibold underline underline-offset-2 disabled:opacity-50" onClick={() => resend.mutate()} disabled={resend.isPending}>{resend.isPending ? "Sending…" : "Resend verification email"}</button>{resend.isError && <span>{resend.error instanceof Error ? resend.error.message : "Could not send email."}</span>}{resend.isSuccess && <span>{resend.data?.already_verified ? "Already verified." : "Email sent."}</span>}</div>}
          </div>
        )}

        <main key={location.pathname} className="container-app mx-auto w-full max-w-[1720px] flex-1 py-4 pb-[calc(5rem_+_env(safe-area-inset-bottom))] sm:py-6 md:pb-10">
          {children ?? <Outlet />}
        </main>
        <footer className="hidden border-t border-slate-800 px-4 py-4 text-center text-xs text-slate-600 md:block">
          {BRAND_NAME} · {BRAND_TAGLINE} · <Link className="hover:text-slate-300" to="/privacy">Privacy</Link> · <Link className="hover:text-slate-300" to="/terms">Terms</Link>
        </footer>
      </div>

      <nav aria-label="Main navigation" className="fixed inset-x-0 bottom-0 z-50 flex items-stretch justify-around border-t border-slate-800 bg-slate-950/95 pb-[env(safe-area-inset-bottom)] backdrop-blur md:hidden">
        {NAV_ITEMS.map((item) => <NavItem key={item.to} to={item.to} label={item.label} compact />)}
        {me.data?.is_admin && <NavItem to="/admin" label="Admin" compact />}
      </nav>
    </div>
  );
}
