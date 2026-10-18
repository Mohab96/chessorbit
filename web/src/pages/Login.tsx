import { useState, type FormEvent } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";
import { BRAND_NAME, BRAND_TAGLINE } from "../brand";
import { useLogin } from "../api/hooks";
import { isMockMode } from "../api/dataSource";
import { errorMessage } from "../api/errors";
import { Spinner } from "../components/ui";

export function LoginPage() {
  const login = useLogin();
  const navigate = useNavigate();
  const location = useLocation();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");

  const from = (location.state as { from?: string } | null)?.from ?? "/dashboard";

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    login.mutate(
      { email: email.trim(), password },
      { onSuccess: () => navigate(from, { replace: true }) },
    );
  };

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-slate-950 px-4 py-10">
      <div className="w-full max-w-sm">
        <div className="mb-6 text-center">
          <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-xl bg-emerald-500 text-2xl font-bold text-slate-950">
            ♞
          </div>
          <h1 className="mt-3 text-3xl font-extrabold tracking-tight text-slate-50">{BRAND_NAME}</h1>
          <p className="mt-1 text-base text-slate-400">{BRAND_TAGLINE}</p>
        </div>

        <form
          onSubmit={onSubmit}
          className="rounded-xl border border-slate-800 bg-slate-900/60 p-5"
        >
          <h2 className="text-xl font-bold tracking-tight text-slate-100">Log in</h2>

          {login.isError && (
            <p role="alert" className="mt-3 rounded-lg border border-red-500/30 bg-red-500/10 p-3 text-sm text-red-200">
              {errorMessage(login.error)}
            </p>
          )}

          <div className="mt-4">
            <label className="label" htmlFor="email">
              Email
            </label>
            <input
              id="email"
              type="email"
              autoComplete="email"
              required
              className="input"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="you@example.com"
            />
          </div>
          <div className="mt-3">
            <label className="label" htmlFor="password">
              Password
            </label>
            <input
              id="password"
              type="password"
              autoComplete="current-password"
              required
              className="input"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="••••••••"
            />
          </div>

          <button type="submit" className="btn btn-primary mt-5 w-full" disabled={login.isPending}>
            {login.isPending ? <Spinner className="border-slate-900 border-t-slate-900/40" /> : "Log in"}
          </button>

          <p className="mt-4 text-center text-xs text-slate-500">No account yet?</p>
          <Link className="btn btn-secondary mt-2 w-full" to="/register">
            Create an account
          </Link>

          {isMockMode() && (
            <p className="mt-3 rounded-lg border border-amber-500/20 bg-amber-500/10 p-2.5 text-center text-xs text-amber-200">
              Demo mode: any email and password will sign you in.
            </p>
          )}
        </form>
      </div>
    </div>
  );
}
