import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { BRAND_NAME } from "../brand";
import { useRegister } from "../api/hooks";
import { errorMessage } from "../api/errors";
import { Spinner } from "../components/ui";

export function RegisterPage() {
  const register = useRegister();
  const navigate = useNavigate();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [localError, setLocalError] = useState<string | null>(null);

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    setLocalError(null);
    if (password.length < 8) {
      setLocalError("Password must be at least 8 characters.");
      return;
    }
    register.mutate(
      { email: email.trim(), password },
      { onSuccess: () => navigate("/dashboard", { replace: true }) },
    );
  };

  const error = localError ?? (register.isError ? errorMessage(register.error) : null);

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-slate-950 px-4 py-10">
      <div className="w-full max-w-sm">
        <div className="mb-6 text-center">
          <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-xl bg-emerald-500 text-2xl font-bold text-slate-950">
            ♞
          </div>
          <h1 className="mt-3 text-3xl font-extrabold tracking-tight text-slate-50">{BRAND_NAME}</h1>
          <p className="mt-1 text-sm text-slate-400">Analyze your games. Find your leaks. Train them away.</p>
        </div>

        <form onSubmit={onSubmit} className="rounded-xl border border-slate-800 bg-slate-900/60 p-5">
          <h2 className="text-xl font-bold tracking-tight text-slate-100">Create your account</h2>

          {error && (
            <p role="alert" className="mt-3 rounded-lg border border-red-500/30 bg-red-500/10 p-3 text-sm text-red-200">
              {error}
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
              Password (min 8 characters)
            </label>
            <input
              id="password"
              type="password"
              autoComplete="new-password"
              required
              minLength={8}
              className="input"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="••••••••"
            />
          </div>

          <p className="mt-3 rounded-lg border border-slate-700 bg-slate-800/60 p-2.5 text-xs text-slate-400">
            Use a real email — this MVP has no password reset yet.
          </p>

          <button type="submit" className="btn btn-primary mt-4 w-full" disabled={register.isPending}>
            {register.isPending ? <Spinner className="border-slate-900 border-t-slate-900/40" /> : "Register"}
          </button>

          <p className="mt-4 text-center text-xs text-slate-500">Already registered?</p>
          <Link className="btn btn-secondary mt-2 w-full" to="/login">
            Log in instead
          </Link>
        </form>
      </div>
    </div>
  );
}
