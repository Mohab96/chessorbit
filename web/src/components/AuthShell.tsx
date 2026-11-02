/**
 * Split-screen shell for the auth pages: the product pitch on the left, the
 * form on the right. Below `lg` the pitch collapses away and the form leads
 * under a compact brand header.
 */
import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { BRAND_NAME, BRAND_TAGLINE } from "../brand";
import { ThemeToggle } from "./ThemeToggle";

const PITCH = [
  {
    title: "Every game, reviewed",
    body: "Stockfish grades each move; the coach writes what went wrong and what it cost you in pawns.",
  },
  {
    title: "Documentary mode",
    body: "Replay the game like a film — it pauses on the moments that decided it, with the story behind each one.",
  },
  {
    title: "Weaknesses become training",
    body: "Your worst patterns turn into puzzles, including the exact positions from your own games.",
  },
];

export function AuthShell({ children }: { children: ReactNode }) {
  return (
    <div className="relative flex min-h-screen bg-slate-950">
      <ThemeToggle className="absolute right-4 top-4 z-20 lg:right-8 lg:top-8" />
      {/* Pitch */}
      <aside className="relative hidden w-1/2 flex-col justify-center overflow-hidden border-r border-slate-800/80 px-12 lg:flex xl:px-20">
        <div
          aria-hidden
          className="pointer-events-none absolute inset-0 bg-[radial-gradient(760px_420px_at_8%_-4%,rgba(16,185,129,0.16),transparent_62%)]"
        />
        <div className="relative max-w-md">
          <div className="flex items-center gap-3">
            <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-emerald-500 text-2xl font-bold text-slate-950">
              ♞
            </div>
            <div>
              <p className="text-lg font-bold tracking-tight text-slate-50">{BRAND_NAME}</p>
              <p className="text-sm text-slate-400">{BRAND_TAGLINE}</p>
            </div>
          </div>

          <h2 className="mt-12 text-2xl font-semibold tracking-tight text-slate-100 xl:text-3xl">
            Turn your games into a training plan.
          </h2>

          <ul className="mt-8 flex flex-col gap-5">
            {PITCH.map((item) => (
              <li key={item.title} className="flex gap-3">
                <span
                  aria-hidden
                  className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-emerald-500/15 text-[11px] font-bold text-emerald-300"
                >
                  ✓
                </span>
                <div>
                  <p className="text-sm font-semibold text-slate-100">{item.title}</p>
                  <p className="mt-0.5 text-sm leading-relaxed text-slate-400">{item.body}</p>
                </div>
              </li>
            ))}
          </ul>
        </div>
      </aside>

      {/* Form */}
      <main className="flex w-full flex-col items-center justify-center px-4 py-10 lg:w-1/2">
        <div className="w-full max-w-sm">
          <div className="mb-6 text-center lg:hidden">
            <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-xl bg-emerald-500 text-2xl font-bold text-slate-950">
              ♞
            </div>
            <h1 className="mt-3 text-3xl font-bold tracking-tight text-slate-50">{BRAND_NAME}</h1>
            <p className="mt-1 text-base text-slate-400">{BRAND_TAGLINE}</p>
          </div>
          {children}
          <nav className="mt-5 flex flex-wrap justify-center gap-x-4 gap-y-2 text-xs text-slate-500" aria-label="Information">
            <Link className="hover:text-slate-300" to="/">Home</Link>
            <Link className="hover:text-slate-300" to="/privacy">Privacy</Link>
            <Link className="hover:text-slate-300" to="/terms">Terms</Link>
            <Link className="hover:text-slate-300" to="/feedback">Feedback</Link>
          </nav>
        </div>
      </main>
    </div>
  );
}
