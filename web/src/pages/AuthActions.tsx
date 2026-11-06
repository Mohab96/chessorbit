import { useState, type FormEvent } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { useForgotPassword, useResetPassword, useVerifyEmail } from "../api/hooks";
import { errorMessage } from "../api/errors";
import { AuthShell } from "../components/AuthShell";

export function ForgotPasswordPage() {
  const request = useForgotPassword();
  const [email, setEmail] = useState("");
  const submit = (event: FormEvent) => { event.preventDefault(); request.mutate(email.trim()); };
  return <AuthShell><form onSubmit={submit} className="rounded-xl border border-slate-700/60 bg-slate-900 p-5"><h1 className="text-xl font-bold text-slate-100">Reset your password</h1><p className="mt-2 text-sm text-slate-400">Enter your account email. If it exists, we’ll send a reset link.</p>{request.isSuccess ? <p role="status" className="mt-4 rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-3 text-sm text-emerald-200">If an account matches that address, a password reset email is on its way.</p> : <><label className="label mt-5" htmlFor="reset-email">Email</label><input id="reset-email" className="input" type="email" required autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@example.com" />{request.isError && <p role="alert" className="mt-3 text-sm text-red-300">{errorMessage(request.error)}</p>}<button className="btn btn-primary mt-4 w-full" disabled={request.isPending}>{request.isPending ? "Sending…" : "Send reset link"}</button></>}<Link className="btn btn-secondary mt-3 w-full" to="/login">Back to log in</Link></form></AuthShell>;
}

export function ResetPasswordPage() {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const reset = useResetPassword();
  const token = params.get("token") ?? "";
  const [password, setPassword] = useState("");
  const submit = (event: FormEvent) => { event.preventDefault(); reset.mutate({ token, password }, { onSuccess: () => navigate("/login", { replace: true, state: { notice: "Password changed. Log in with your new password." } }) }); };
  return <AuthShell><form onSubmit={submit} className="rounded-xl border border-slate-700/60 bg-slate-900 p-5"><h1 className="text-xl font-bold text-slate-100">Choose a new password</h1>{!token && <p role="alert" className="mt-3 text-sm text-red-300">This reset link is missing its token. Request a new one.</p>}<label className="label mt-5" htmlFor="new-password">New password</label><input id="new-password" className="input" type="password" required minLength={8} autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="At least 8 characters" />{reset.isError && <p role="alert" className="mt-3 text-sm text-red-300">{errorMessage(reset.error)}</p>}<button className="btn btn-primary mt-4 w-full" disabled={!token || reset.isPending}>{reset.isPending ? "Updating…" : "Update password"}</button><Link className="btn btn-secondary mt-3 w-full" to="/login">Back to log in</Link></form></AuthShell>;
}

export function VerifyEmailPage() {
  const [params] = useSearchParams();
  const verify = useVerifyEmail();
  const token = params.get("token") ?? "";
  const run = () => verify.mutate(token);
  return <AuthShell><div className="rounded-xl border border-slate-700/60 bg-slate-900 p-5"><h1 className="text-xl font-bold text-slate-100">Verify your email</h1>{verify.isSuccess ? <p role="status" className="mt-3 text-sm text-emerald-200">Your email is verified. You can continue using ChessOrbit.</p> : <><p className="mt-2 text-sm text-slate-400">Confirm the address associated with your account to finish verification.</p>{verify.isError && <p role="alert" className="mt-3 text-sm text-red-300">{errorMessage(verify.error)}</p>}<button type="button" className="btn btn-primary mt-5 w-full" onClick={run} disabled={!token || verify.isPending}>{verify.isPending ? "Verifying…" : "Verify email"}</button>{!token && <p className="mt-3 text-xs text-slate-500">Open the verification link from your email, or request another from Settings.</p>}</>}<Link className="btn btn-secondary mt-3 w-full" to="/login">Go to log in</Link></div></AuthShell>;
}
