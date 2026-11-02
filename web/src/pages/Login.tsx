import { useState, type FormEvent } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";
import { useAuthConfig, useDemoLogin, useLogin } from "../api/hooks";
import { isMockMode } from "../api/dataSource";
import { errorMessage } from "../api/errors";
import { AuthShell } from "../components/AuthShell";
import { Spinner } from "../components/ui";

export function LoginPage() {
  const login = useLogin();
  const demoLogin = useDemoLogin();
  const authConfig = useAuthConfig();
  const navigate = useNavigate();
  const location = useLocation();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");

  const from = (location.state as { from?: string } | null)?.from ?? "/dashboard";
  const notice = (location.state as { notice?: string } | null)?.notice;

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    login.mutate(
      { email: email.trim(), password },
      { onSuccess: () => navigate(from, { replace: true }) },
    );
  };

  return (
    <AuthShell>
      <form
        onSubmit={onSubmit}
        className="rounded-xl border border-slate-700/60 bg-slate-900 p-5"
      >
        <h2 className="text-xl font-bold tracking-tight text-slate-100">Log in</h2>

        {notice && <p role="status" className="mt-3 rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-3 text-sm text-emerald-200">{notice}</p>}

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

        {authConfig.data?.demo_enabled && (
          <button
            type="button"
            className="btn btn-secondary mt-3 w-full"
            disabled={demoLogin.isPending}
            onClick={() => demoLogin.mutate(undefined, { onSuccess: () => navigate("/dashboard", { replace: true }) })}
          >
            {demoLogin.isPending ? "Opening demo…" : "Explore the read-only demo"}
          </button>
        )}
        {demoLogin.isError && <p role="alert" className="mt-2 text-sm text-red-300">{errorMessage(demoLogin.error)}</p>}
        <Link className="mt-3 block text-center text-xs text-slate-400 hover:text-emerald-300" to="/forgot-password">Forgot your password?</Link>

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
    </AuthShell>
  );
}
