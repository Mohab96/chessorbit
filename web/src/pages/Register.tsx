import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useAuthConfig, useRegister } from "../api/hooks";
import { errorMessage } from "../api/errors";
import { AuthShell } from "../components/AuthShell";
import { Spinner } from "../components/ui";

export function RegisterPage() {
  const register = useRegister();
  const authConfig = useAuthConfig();
  const navigate = useNavigate();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [lichess, setLichess] = useState("");
  const [chessCom, setChessCom] = useState("");
  const [localError, setLocalError] = useState<string | null>(null);

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    setLocalError(null);
    if (password.length < 8) {
      setLocalError("Password must be at least 8 characters.");
      return;
    }
    register.mutate(
      {
        email: email.trim(), password,
        ...(lichess.trim() ? { lichess_username: lichess.trim() } : {}),
        ...(chessCom.trim() ? { chess_com_username: chessCom.trim() } : {}),
      },
      { onSuccess: () => navigate("/dashboard", { replace: true }) },
    );
  };

  const error = localError ?? (register.isError ? errorMessage(register.error) : null);

  return (
    <AuthShell>
      <form onSubmit={onSubmit} className="rounded-xl border border-slate-700/60 bg-slate-900 p-5">
        <h2 className="text-xl font-bold tracking-tight text-slate-100">Create your account</h2>

        {authConfig.data && !authConfig.data.signup_enabled && <div role="status" className="mt-3 rounded-lg border border-amber-500/30 bg-amber-500/10 p-3 text-sm text-amber-100">New registrations are temporarily paused. Please try again later.</div>}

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

        <div className="mt-4 rounded-lg border border-slate-700/70 bg-slate-950/50 p-3">
          <p className="text-sm font-medium text-slate-200">Import your game history <span className="font-normal text-slate-500">(optional)</span></p>
          <p className="mt-1 text-xs leading-relaxed text-slate-400">Connect a public username now. Postmortem will import your full history and analyze your 50 most recent eligible games.</p>
          <label className="label mt-3" htmlFor="lichess-username">Lichess username</label>
          <input id="lichess-username" className="input" value={lichess} onChange={(e) => setLichess(e.target.value)} autoComplete="off" placeholder="Your Lichess username" />
          <label className="label mt-3" htmlFor="chesscom-username">Chess.com username</label>
          <input id="chesscom-username" className="input" value={chessCom} onChange={(e) => setChessCom(e.target.value)} autoComplete="off" placeholder="Your Chess.com username" />
        </div>

        <p className="mt-3 rounded-lg border border-slate-700 bg-slate-800/60 p-2.5 text-xs text-slate-400">Use an email address you can access. Verify it after signing up to unlock game imports and AI reviews.</p>

        <button type="submit" className="btn btn-primary mt-4 w-full" disabled={register.isPending || authConfig.data?.signup_enabled === false}>
          {register.isPending ? <Spinner className="border-slate-900 border-t-slate-900/40" /> : "Register"}
        </button>

        <p className="mt-4 text-center text-xs text-slate-500">Already registered?</p>
        <Link className="btn btn-secondary mt-2 w-full" to="/login">
          Log in instead
        </Link>
      </form>
    </AuthShell>
  );
}
