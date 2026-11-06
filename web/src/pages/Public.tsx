import { useEffect, useState, type FormEvent } from "react";
import { Link, useLocation } from "react-router-dom";
import { useMe, useSubmitFeedback } from "../api/hooks";
import { errorMessage } from "../api/errors";
import { BRAND_NAME, BRAND_TAGLINE } from "../brand";
import { ThemeToggle } from "../components/ThemeToggle";
import { Layout } from "../components/Layout";
import { BrandMark } from "../components/BrandMark";

function PublicHeader() {
  const me = useMe();
  return (
    <header className="relative z-10 border-b border-slate-800/80 bg-slate-950/70 backdrop-blur">
      <div className="mx-auto flex max-w-7xl items-center justify-between px-5 py-4 sm:px-8">
        <Link to="/" className="flex items-center gap-3">
          <BrandMark className="h-12 w-12" />
          <span><strong className="block text-base text-white">{BRAND_NAME}</strong><span className="text-xs text-slate-400">{BRAND_TAGLINE}</span></span>
        </Link>
        <nav className="flex items-center gap-2 sm:gap-4" aria-label="Public navigation">
          <ThemeToggle />
          <a className="hidden text-sm text-slate-300 hover:text-white sm:inline" href="#how-it-works">How it works</a>
          {me.isLoading ? <span className="px-3 text-xs text-slate-500" role="status">Checking session…</span> : me.data ? (
            <Link className="btn btn-primary min-h-10 px-3 text-xs sm:text-sm" to="/dashboard">Go to my account</Link>
          ) : (
            <><Link className="btn btn-ghost min-h-10 px-3 text-xs sm:text-sm" to="/login">Log in</Link><Link className="btn btn-primary min-h-10 px-3 text-xs sm:text-sm" to="/register">Create account</Link></>
          )}
        </nav>
      </div>
    </header>
  );
}

function PublicFooter() {
  return (
    <footer className="border-t border-slate-800 px-5 py-7 text-sm text-slate-500 sm:px-8">
      <div className="mx-auto flex max-w-7xl flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <p>{BRAND_NAME} · {BRAND_TAGLINE}</p>
        <nav className="flex flex-wrap gap-x-5 gap-y-2" aria-label="Legal and help">
          <Link className="hover:text-slate-200" to="/privacy">Privacy</Link>
          <Link className="hover:text-slate-200" to="/terms">Terms</Link>
          <Link className="hover:text-slate-200" to="/feedback">Feedback</Link>
        </nav>
        <p>Game data © their respective platforms · Not affiliated with Lichess or Chess.com</p>
      </div>
    </footer>
  );
}

export function LandingPage() {
  const me = useMe();
  const [brandFocus, setBrandFocus] = useState<"chess" | "orbit">("chess");
  const [brandProgress, setBrandProgress] = useState(50);
  return (
    <div className="min-h-screen bg-slate-950 text-slate-100" onPointerMove={(event) => {
      if (event.pointerType === "touch") return;
      event.currentTarget.style.setProperty("--pointer-x", `${event.clientX}px`);
      event.currentTarget.style.setProperty("--pointer-y", `${event.clientY}px`);
    }}>
      <div aria-hidden="true" className="pointer-events-none fixed inset-0 z-30 opacity-80 mix-blend-screen" style={{ backgroundImage: "radial-gradient(480px circle at var(--pointer-x, 50vw) var(--pointer-y, 35vh), rgba(45, 212, 191, 0.14), transparent 72%)" }} />
      <PublicHeader />
      <main>
        <section className="relative overflow-hidden px-5 pb-20 pt-16 sm:px-8 sm:pb-28 sm:pt-24">
          <div aria-hidden className="pointer-events-none absolute inset-0 bg-[radial-gradient(700px_440px_at_76%_20%,rgba(16,185,129,0.16),transparent_65%),radial-gradient(620px_380px_at_5%_75%,rgba(14,165,233,0.08),transparent_65%)]" />
          <div className="relative mx-auto grid max-w-7xl items-center gap-14 lg:grid-cols-[1.02fr_.98fr]">
            <div>
              <div className="inline-flex items-center gap-2 rounded-full border border-emerald-400/20 bg-emerald-400/5 px-3 py-1.5 text-xs font-semibold text-emerald-200"><span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />YOUR GAMES, WITH THE STORY INCLUDED</div>
              <h1 className="mt-5 whitespace-nowrap bg-clip-text text-[clamp(2.5rem,12.5vw,3.75rem)] font-black leading-[.92] tracking-[-.065em] text-transparent transition-[background-position] duration-150 ease-out sm:text-7xl lg:text-8xl xl:text-9xl" style={{ backgroundImage: "linear-gradient(90deg, #f8fafc 38%, #00c896 50%, #f8fafc 62%)", backgroundSize: "200% 100%", backgroundPosition: `${100 - brandProgress}% 0` }} onPointerMove={(event) => {
                if (event.pointerType === "touch") return;
                const bounds = event.currentTarget.getBoundingClientRect();
                const progress = Math.max(0, Math.min(100, ((event.clientX - bounds.left) / bounds.width) * 100));
                setBrandProgress(progress);
                setBrandFocus(progress < 50 ? "chess" : "orbit");
              }} onPointerLeave={() => { setBrandFocus("chess"); setBrandProgress(50); }}>
                ChessOrbit
              </h1>
              <p className="mt-3 min-h-5 text-xs font-semibold uppercase tracking-[.16em] text-emerald-200/80" aria-live="polite">
                {brandFocus === "chess" ? "Chess: understand the turning point." : "Orbit: connect patterns across your games."}
              </p>
              <p className="mt-5 max-w-xl text-2xl font-bold leading-tight tracking-tight text-slate-100 sm:text-3xl">Don’t just see the blunder. <span className="text-slate-400">Understand the game.</span></p>
              <p className="mt-4 max-w-xl text-lg leading-relaxed text-slate-300">Your chess games, turned into a clear account of what shifted, why it mattered, and what to practice next.</p>
              <div className="mt-8 flex flex-col gap-3 sm:flex-row">
                {me.isLoading ? <span className="btn btn-primary cursor-wait px-5 opacity-70">Checking your account…</span> : <Link className="btn btn-primary px-5" to={me.data ? "/dashboard" : "/register"}>{me.data ? "Go to my account" : "Create your account"} <span aria-hidden>→</span></Link>}
              </div>
              <p className="mt-4 text-xs text-slate-500">Free during beta · Import from Lichess or Chess.com · No card required</p>
            </div>
            <div className="relative mx-auto w-full max-w-xl">
              <div aria-hidden className="absolute -inset-5 rounded-[2rem] bg-emerald-400/10 blur-2xl" />
              <div className="relative overflow-hidden rounded-2xl border border-slate-700/80 bg-slate-900/95 shadow-2xl shadow-black/50">
                <div className="flex items-center justify-between border-b border-slate-800 px-5 py-4">
                  <div><p className="text-xs font-medium uppercase tracking-[.15em] text-slate-500">Game diagnosis</p><h2 className="mt-1 font-semibold text-white">The moment the position changed</h2></div>
                  <span className="rounded-full border border-red-400/25 bg-red-400/10 px-2.5 py-1 text-xs font-semibold text-red-200">LOSS · 0–1</span>
                </div>
                <div className="p-5 sm:p-6">
                  <div className="rounded-xl border border-slate-800 bg-slate-950/70 p-4">
                    <div className="mb-4 flex items-center justify-between text-xs text-slate-500"><span>POSITION EVALUATION</span><span>Move 1 — 34</span></div>
                    <svg viewBox="0 0 600 150" className="h-32 w-full" role="img" aria-label="Example evaluation line showing a decisive shift">
                      <defs><linearGradient id="lineFill" x1="0" x2="1"><stop offset="0" stopColor="#34d399" /><stop offset=".56" stopColor="#34d399" /><stop offset=".7" stopColor="#fb7185" /><stop offset="1" stopColor="#fb7185" /></linearGradient></defs>
                      <path d="M0 75H600" stroke="#334155" strokeDasharray="5 6" />
                      <path d="M0 67 C55 61 68 72 110 62 S171 66 205 53 S264 68 302 59 S350 60 382 50 S418 78 447 92 S489 126 520 116 S566 134 600 130" fill="none" stroke="url(#lineFill)" strokeWidth="4" strokeLinecap="round" />
                      <circle cx="447" cy="92" r="7" fill="#fb7185" stroke="#0f172a" strokeWidth="4" />
                      <text x="430" y="72" fill="#fda4af" fontSize="12" fontFamily="monospace">Move 23</text>
                    </svg>
                    <div className="flex justify-between text-[11px] text-slate-600"><span>Opening</span><span>Middlegame</span><span>Endgame</span></div>
                  </div>
                  <div className="mt-4 rounded-xl border border-red-400/20 bg-red-400/[.06] p-4">
                    <div className="flex items-center gap-2 text-sm font-semibold text-red-100"><span className="h-2 w-2 rounded-full bg-red-400" />The turning point · 23…?</div>
                    <p className="mt-2 text-sm leading-relaxed text-slate-300">A loose piece gave your opponent the tempo they needed to take over. The review connects that moment to the pattern, then turns it into practice.</p>
                    <div className="mt-3 flex flex-wrap gap-2"><span className="pill border-red-400/20 bg-red-400/10 text-red-200">Hanging piece</span><span className="pill border-slate-700 bg-slate-800 text-slate-300">+ exact position to train</span></div>
                  </div>
                </div>
                <div className="flex items-center gap-2 border-t border-slate-800 px-5 py-3 text-xs text-slate-500"><BrandMark className="h-5 w-5 rounded-md" /> Analysis grounded in engine evaluations and your own moves.</div>
              </div>
            </div>
          </div>
        </section>

        <section id="how-it-works" className="border-y border-slate-800/80 bg-slate-900/35 px-5 py-16 sm:px-8 sm:py-20">
          <div className="mx-auto max-w-7xl">
            <div className="max-w-2xl"><p className="text-xs font-semibold uppercase tracking-[.18em] text-emerald-300">A useful review, end to end</p><h2 className="mt-3 text-3xl font-bold text-white sm:text-4xl">From game played to idea learned.</h2><p className="mt-4 text-slate-400">Engine precision finds the turning points. Plain language connects them to a decision you can make next time.</p></div>
            <div className="mt-10 grid gap-4 md:grid-cols-3">
              {[
                ["01", "Bring your games", "Connect a Lichess or Chess.com username, or upload a PGN. Your review starts from your actual games."],
                ["02", "See what decided it", "Follow the evaluation, key moments, and phase accuracy in a move-by-move review or guided documentary."],
                ["03", "Practice the pattern", "Your recurring concepts become a weakness profile and a focused puzzle session."],
              ].map(([number, title, body]) => <article key={number} className="rounded-2xl border border-slate-800 bg-slate-950/70 p-6"><span className="font-mono text-sm text-emerald-300">{number}</span><h3 className="mt-5 text-xl font-semibold text-white">{title}</h3><p className="mt-3 leading-relaxed text-slate-400">{body}</p></article>)}
            </div>
          </div>
        </section>

        <section className="px-5 py-16 sm:px-8 sm:py-20">
          <div className="mx-auto grid max-w-7xl gap-8 lg:grid-cols-[.85fr_1.15fr] lg:items-center">
            <div><p className="text-xs font-semibold uppercase tracking-[.18em] text-sky-300">Beyond engine numbers</p><h2 className="mt-3 text-3xl font-bold text-white sm:text-4xl">A review you can learn from.</h2><p className="mt-4 leading-relaxed text-slate-400">Move quality and evaluation are the evidence. The narrative and concepts help you interpret that evidence, while the board keeps every explanation tied to a real position.</p><Link className="btn btn-secondary mt-6" to="/register">Start with your games</Link></div>
            <div className="grid gap-3 sm:grid-cols-2">
              {[["Game story", "Understand the turning point in context."], ["Critical moments", "See the move, the alternative, and the cost."], ["Weakness profile", "Spot patterns that repeat across games."], ["Targeted training", "Practice your concepts and exact missed positions."]].map(([title, body]) => <div key={title} className="rounded-xl border border-slate-800 bg-slate-900/70 p-5"><span className="text-emerald-300">✳</span><h3 className="mt-3 font-semibold text-white">{title}</h3><p className="mt-1 text-sm leading-relaxed text-slate-400">{body}</p></div>)}
            </div>
          </div>
        </section>

        <section className="px-5 pb-20 sm:px-8 sm:pb-24"><div className="mx-auto max-w-7xl rounded-3xl border border-emerald-400/20 bg-[radial-gradient(700px_320px_at_85%_50%,rgba(16,185,129,0.12),transparent_70%)] bg-slate-900/70 px-6 py-10 text-center sm:px-12 sm:py-14"><p className="text-xs font-semibold uppercase tracking-[.18em] text-emerald-300">Your next game can teach you something</p><h2 className="mx-auto mt-3 max-w-2xl text-3xl font-bold text-white sm:text-4xl">Find the story behind your result.</h2><p className="mx-auto mt-4 max-w-xl text-slate-400">Create an account and turn the games you already play into a clearer training plan.</p><Link className="btn btn-primary mt-7 px-6" to="/register">Create your free account</Link></div></section>
      </main>
      <PublicFooter />
    </div>
  );
}

const LEGAL: Record<string, { title: string; updated: string; sections: Array<[string, string]> }> = {
  privacy: {
    title: "Privacy policy",
    updated: "November 1, 2026",
    sections: [
      ["Information you provide", "ChessOrbit stores your email address, password hash, connected chess usernames and their public profile image URL, imported or uploaded PGNs, game analysis, and training activity. Do not upload information you do not have permission to share."],
      ["How the service uses it", "The service uses account and game data to provide game imports, engine analysis, narratives when enabled, training, account security, and support. Operational events are first-party and do not include third-party advertising identifiers."],
      ["Security and product metrics", "For account security and abuse prevention, the service records the IP address and browser user-agent associated with signup and authentication events. It also stores page paths and basic product events for service analytics. The analytics endpoint does not store request IP addresses, and the app does not use third-party advertising trackers."],
      ["Chess platforms, AI, and email providers", "When you request a sync, the service contacts the selected chess platform using its public data interface. If an operator configures an AI narrative provider, structured game-analysis data may be sent to that provider to generate explanations. Engine analysis does not require an AI provider. Verification, reset, and operator notification emails are delivered through the email provider configured by the operator."],
      ["Cookies and security", "ChessOrbit uses a session cookie to keep you signed in. The cookie is HttpOnly and is not used for advertising. Passwords are stored as one-way password hashes; session and reset tokens are protected by the server."],
      ["Retention and deletion", "Account data is retained while the account exists. Deleting your account removes the profile, games, analysis, narratives, training records, feedback entries, email-delivery records, analytics events, and linked security events. Administrative audit records may remain with direct email identifiers removed. Database backups, when enabled by the operator, expire according to the configured backup-retention period; deleted records may remain in backups until then."],
      ["Your choices and contact", "You can update connected usernames, stop using the service, or delete your account in Settings. For privacy questions or a data request, use the in-app feedback form."],
      ["Changes", "This policy may change as the service develops. The updated date above identifies the current version; material changes will be communicated through the app where practical."],
    ],
  },
  terms: {
    title: "Terms of service",
    updated: "November 1, 2026",
    sections: [
      ["Using ChessOrbit", "ChessOrbit provides chess-game imports, engine analysis, explanations, and training tools. The service is experimental and may change, pause, or become unavailable."],
      ["Your account and content", "Keep your sign-in details secure and provide an email address you control. You retain responsibility for the games and other content you submit, including having the right to submit it."],
      ["Fair use", "Do not abuse the service, attempt unauthorized access, interfere with other users, or use automated requests to overload the systems. Accounts may be restricted when needed to protect the service or its users."],
      ["Analysis limitations", "Chess engine evaluations and generated explanations can be incomplete or wrong. Use them as study aids, not as guaranteed outcomes or professional advice. Review the board and position yourself."],
      ["Third-party services", "Lichess, Chess.com, and any configured AI or email provider operate under their own terms and privacy policies. ChessOrbit does not control their availability or processing."],
      ["Availability and liability", "The service is provided as available, without a promise of uninterrupted operation or error-free analysis. To the extent permitted by applicable law, the operator is not liable for indirect losses arising from use of the service."],
      ["Changes and contact", "These terms may be updated as the product changes. Questions about the service can be sent through the in-app feedback form."],
    ],
  },
};

export function LegalPage({ kind }: { kind: "privacy" | "terms" }) {
  const page = LEGAL[kind];
  return <div className="min-h-screen bg-slate-950"><PublicHeader /><main className="mx-auto max-w-3xl px-5 py-12 sm:px-8 sm:py-16"><Link className="text-sm text-emerald-300 hover:text-emerald-200" to="/">← Home</Link><p className="mt-8 text-xs font-semibold uppercase tracking-[.18em] text-emerald-300">{BRAND_NAME} · Updated {page.updated}</p><h1 className="mt-3 text-4xl font-bold text-white">{page.title}</h1><div className="mt-8 space-y-7">{page.sections.map(([title, body]) => <section key={title}><h2 className="text-lg font-semibold text-slate-100">{title}</h2><p className="mt-2 leading-relaxed text-slate-400">{body}</p></section>)}</div></main><PublicFooter /></div>;
}

export function FeedbackPage() {
  const location = useLocation();
  const me = useMe();
  const submit = useSubmitFeedback();
  const [email, setEmail] = useState("");
  const [message, setMessage] = useState("");
  const [sent, setSent] = useState(false);
  useEffect(() => {
    if (me.data?.email && !email) setEmail(me.data.email);
  }, [email, me.data?.email]);

  const onSubmit = (event: FormEvent) => {
    event.preventDefault();
    submit.mutate({ email: email.trim() || undefined, message: message.trim(), page: location.state?.from ?? location.pathname }, { onSuccess: () => { setSent(true); setMessage(""); }, });
  };
  const form = sent ? (
    <div role="status" className="mt-7 rounded-xl border border-emerald-400/25 bg-emerald-400/10 p-5 text-emerald-100">
      Thanks — your feedback has been sent.
    </div>
  ) : (
    <form onSubmit={onSubmit} className="mt-7 space-y-4 rounded-2xl border border-slate-800 bg-slate-900/70 p-5">
      <label className="block">
        <span className="label">Email (optional)</span>
        <input className="input" type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@example.com" />
      </label>
      <label className="block">
        <span className="label">Message</span>
        <textarea className="input min-h-40 resize-y" required minLength={5} maxLength={5000} value={message} onChange={(e) => setMessage(e.target.value)} placeholder="What happened, or what would you like to see?" />
      </label>
      {submit.isError && <p role="alert" className="text-sm text-red-300">{errorMessage(submit.error)}</p>}
      <div className="flex items-center justify-between gap-3">
        <span className="text-xs text-slate-500">{message.length}/5000 characters</span>
        <button className="btn btn-primary" disabled={submit.isPending || message.trim().length < 5}>
          {submit.isPending ? "Sending…" : "Send feedback"}
        </button>
      </div>
    </form>
  );

  if (me.isLoading && !me.data) {
    return <main className="grid min-h-screen place-items-center bg-slate-950 text-slate-300">Checking your session…</main>;
  }
  if (me.data) {
    return (
      <Layout>
        <div className="mx-auto max-w-xl py-3 sm:py-8">
          <Link className="text-sm text-emerald-300" to="/dashboard">← Back to ChessOrbit</Link>
          <h1 className="mt-7 text-3xl font-bold text-white">Send feedback</h1>
          <p className="mt-2 text-slate-400">Report a problem, share an idea, or tell us what would make your reviews more useful.</p>
          <p className="mt-3 text-sm text-slate-500">Signed in as {me.data.email}</p>
          {form}
        </div>
      </Layout>
    );
  }
  return <div className="min-h-screen bg-slate-950"><PublicHeader /><main className="mx-auto max-w-xl px-5 py-12 sm:px-8 sm:py-16"><Link className="text-sm text-emerald-300" to="/">← Home</Link><h1 className="mt-7 text-3xl font-bold text-white">Send feedback</h1><p className="mt-2 text-slate-400">Report a problem, share an idea, or tell us what would make your reviews more useful.</p>{form}</main><PublicFooter /></div>;
}
