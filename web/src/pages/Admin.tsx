import { useEffect, useState, type FormEvent } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api/client";
import { useMe } from "../api/hooks";
import { errorMessage } from "../api/errors";
import { LoadingBlock } from "../components/ui";
import type { AdminAbuseFlag, AdminAlert, AdminAuditEntry, AdminEmail, AdminFeedback, GameExpansionRequest, AdminJob, AdminJobEvent, AdminLLMCheck, AdminLoadTest, AdminOverview, AdminSeriesPoint, AdminSettings, AdminUser, MetricSample } from "../api/types";

const NAV = ["overview", "users", "game-requests", "analytics", "monitoring", "loadtests", "feedback", "abuse", "settings", "audit"] as const;
const TITLES: Record<string, string> = { overview: "Overview", users: "Users", "game-requests": "Game requests", analytics: "Analytics", monitoring: "Monitoring", loadtests: "Load tests", feedback: "Feedback", abuse: "Abuse signals", settings: "Settings", audit: "Audit log" };

function useAdminQuery<T>(path: string, key: string, options: { enabled?: boolean; interval?: number } = {}) {
  return useQuery({ queryKey: ["admin", key], queryFn: () => api.get<T>(path), enabled: options.enabled ?? true, refetchInterval: options.interval });
}

function Panel({ title, children, action }: { title: string; children: React.ReactNode; action?: React.ReactNode }) {
  return <section className="overflow-hidden rounded-xl border border-slate-800 bg-slate-900/70"><div className="flex items-center justify-between gap-3 border-b border-slate-800 px-4 py-3"><h2 className="font-semibold text-slate-100">{title}</h2>{action}</div><div className="p-4">{children}</div></section>;
}

function Stat({ label, value, detail }: { label: string; value: React.ReactNode; detail?: string }) {
  return <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-4"><p className="text-xs font-medium uppercase tracking-wide text-slate-500">{label}</p><p className="mt-2 text-2xl font-bold text-white">{value}</p>{detail && <p className="mt-1 text-xs text-slate-500">{detail}</p>}</div>;
}

function ErrorText({ error }: { error: unknown }) { return error ? <p role="alert" className="rounded-lg border border-red-500/20 bg-red-500/10 p-3 text-sm text-red-200">{errorMessage(error)}</p> : null; }

function MiniChart({ points, valueKey, label }: { points: Array<Record<string, unknown>>; valueKey: string; label: string }) {
  const values = points.map((p) => Number(p[valueKey] ?? 0));
  const max = Math.max(1, ...values);
  if (!values.length) return <p className="text-sm text-slate-500">No samples yet. Charts populate as the service receives activity.</p>;
  return <div role="img" aria-label={label} className="flex h-36 items-end gap-1 border-b border-l border-slate-700 px-2 pb-1">{values.map((v, i) => <div key={i} title={`${String(points[i].date ?? points[i].sampled_at ?? "")}: ${v}`} className="min-w-1 flex-1 rounded-t bg-emerald-400/70 hover:bg-emerald-300" style={{ height: `${Math.max(3, (v / max) * 100)}%` }} />)}</div>;
}

function Overview() {
  const q = useAdminQuery<AdminOverview>("/api/admin/overview", "overview");
  if (q.isLoading) return <LoadingBlock label="Loading admin overview…" />;
  if (q.isError || !q.data) return <ErrorText error={q.error} />;
  const d = q.data;
  const health = d.health as Record<string, unknown>;
  const worker = health.worker as Record<string, unknown> | undefined;
  const cards: Array<[string, number | string, string?]> = [["Users", d.counts.users_total ?? 0, `${d.counts.active_users_24h ?? 0} active today`], ["Games", d.counts.games_total ?? 0, `${d.counts.games_24h ?? 0} imported today`], ["Pending jobs", d.counts.queue_pending ?? 0, `${d.counts.queue_running ?? 0} running`], ["Failed jobs", d.counts.queue_failed ?? 0, `${d.failed_jobs_1h} in the last hour`]];
  return <div className="space-y-5"><div className="grid grid-cols-2 gap-3 xl:grid-cols-4">{cards.map(([name, value, detail]) => <Stat key={name} label={name} value={value} detail={detail} />)}</div><div className="grid gap-4 xl:grid-cols-2"><Panel title="Service health"><dl className="grid grid-cols-2 gap-3 text-sm">{[["Database", health.db], ["Stockfish", health.stockfish ? "available" : "unavailable"], ["Narrative provider", health.llm_configured ? health.llm_provider : "not configured"], ["Email provider", health.email_provider], ["Worker", worker?.status ?? "unknown"], ["Version", health.version]].map(([k, v]) => <div key={String(k)} className="rounded-lg bg-slate-950/70 p-3"><dt className="text-xs text-slate-500">{String(k)}</dt><dd className="mt-1 font-medium text-slate-200">{String(v ?? "—")}</dd></div>)}</dl></Panel><Panel title="Needs attention"><div className="space-y-3">{d.alerts.length === 0 && <p className="text-sm text-slate-500">No open system alerts.</p>}{d.alerts.map((a) => <div key={a.id} className="rounded-lg border border-amber-500/20 bg-amber-500/5 p-3"><div className="flex justify-between gap-2"><strong className="text-sm text-amber-100">{a.kind.replaceAll("_", " ")}</strong><span className="text-xs text-amber-300">{a.severity}</span></div><p className="mt-1 text-sm text-slate-300">{a.message}</p></div>)}<div className="flex flex-wrap gap-2 text-xs text-slate-400"><span>{d.open.abuse_flags} abuse flags</span><span>·</span><span>{d.open.feedback} open feedback</span><span>·</span><span>{d.open.alerts} alerts</span></div></div></Panel></div><Panel title="Recent signups"><RowsTable headers={["Email", "Joined", "Status", "Games"]} rows={d.recent_users.map((u) => [u.email, date(u.created_at), u.banned ? "Banned" : u.email_verified ? "Verified" : "Unverified", String(u.games)])} empty="No accounts yet." /></Panel></div>;
}

function RowsTable({ headers, rows, empty }: { headers: string[]; rows: React.ReactNode[][]; empty: string }) {
  if (!rows.length) return <p className="text-sm text-slate-500">{empty}</p>;
  return <div className="overflow-x-auto overscroll-x-contain [-webkit-overflow-scrolling:touch]"><table className="w-full min-w-[560px] text-left text-sm"><thead><tr className="text-xs uppercase tracking-wide text-slate-500">{headers.map((h) => <th key={h} className="px-3 py-2 font-medium">{h}</th>)}</tr></thead><tbody>{rows.map((cells, i) => <tr key={i} className="border-t border-slate-800 text-slate-300">{cells.map((c, j) => <td key={j} className="px-3 py-3 align-top">{c}</td>)}</tr>)}</tbody></table></div>;
}

function date(s?: string | null) { return s ? new Date(s).toLocaleString() : "—"; }

function LLMHealthBanner() {
  const q = useQuery({
    queryKey: ["admin", "llm-check"],
    queryFn: () => api.post<AdminLLMCheck>("/api/admin/llm/check"),
    staleTime: 5 * 60_000,
    refetchOnWindowFocus: false,
    retry: false,
  });
  const statusClass = q.isError || (q.data && !q.data.working)
    ? "border-red-500/40 bg-red-500/10"
    : q.data?.working
      ? "border-emerald-500/40 bg-emerald-500/10"
      : "border-amber-500/40 bg-amber-500/10";
  const headline = q.isLoading
    ? "CHECKING CONFIGURED LLM PROVIDERS…"
    : q.isError
      ? "LLM PROVIDER CHECK FAILED"
      : !q.data?.configured
        ? "NO LLM API KEY CONFIGURED"
        : q.data.working
          ? `LLM API WORKING: ${q.data.working_provider.toUpperCase()}`
          : "NO WORKING LLM API KEY";
  return <section role={q.data?.working ? "status" : "alert"} className={`rounded-xl border p-4 ${statusClass}`}>
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div><p className="text-lg font-black tracking-wide text-slate-100">{headline}</p><p className="mt-1 text-sm text-slate-300">{q.isError ? errorMessage(q.error) : q.data?.working ? `Narrative generation verified using ${q.data.working_provider}.` : q.data?.configured ? `Checked providers in order; configured runtime: ${q.data.active_provider || "automatic"}.` : "Add a provider API key to the server environment."}</p></div>
      <button type="button" className="btn btn-secondary min-h-9 text-xs" disabled={q.isFetching} onClick={() => void q.refetch()}>{q.isFetching ? "Checking…" : "Check providers"}</button>
    </div>
    {q.data?.providers.length ? <div className="mt-3 space-y-1 border-t border-slate-700/60 pt-3">{q.data.providers.map((provider) => <p key={provider.provider} className="break-words text-xs text-slate-300"><strong className="uppercase text-slate-100">{provider.provider}</strong> · {provider.model} · <strong className={provider.status === "working" ? "text-emerald-300" : "text-red-300"}>{provider.status.replaceAll("_", " ")}</strong>{provider.message && <span> — {provider.message}</span>}</p>)}</div> : null}
  </section>;
}

function UsersPage() {
  const qc = useQueryClient();
  const [analysisMessage, setAnalysisMessage] = useState("");
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState("");
  const [page, setPage] = useState(1);
  const url = `/api/admin/users?q=${encodeURIComponent(search)}&status=${encodeURIComponent(status)}&page=${page}&per_page=25`;
  const q = useAdminQuery<{ items: AdminUser[]; total: number; page: number; per_page: number }>(url, `users-${search}-${status}-${page}`);
  const action = useMutation({ mutationFn: ({ id, verb, reason }: { id: string; verb: string; reason?: string }) => api.patch(`/api/admin/users/${id}`, { action: verb, reason }), onSuccess: () => qc.invalidateQueries({ queryKey: ["admin"] }) });
  const remove = useMutation({ mutationFn: (id: string) => api.del(`/api/admin/users/${id}`), onSuccess: () => qc.invalidateQueries({ queryKey: ["admin"] }) });
  const analyzeAll = useMutation({ mutationFn: (id: string) => api.post<{ queued: number; already_active: number }>(`/api/admin/users/${id}/analyze-all`), onSuccess: (result) => { qc.invalidateQueries({ queryKey: ["admin"] }); qc.invalidateQueries({ queryKey: ["games"] }); setAnalysisMessage(`Queued ${result.queued} games; ${result.already_active} already had analysis in progress.`); }, });
  const users = q.data?.items ?? [];
  const cells = users.map((u) => [<><strong className="text-slate-100">{u.email}</strong><span className="mt-1 block text-xs text-slate-500">{u.id.slice(0, 8)} · {u.is_demo ? "demo" : u.is_admin ? "admin" : "user"}</span></>, <>{date(u.created_at)}<span className="mt-1 block text-xs text-slate-500">Seen {date(u.last_seen_at)}</span><span className="mt-1 block text-xs text-slate-600">Signup IP {u.signup_ip ?? "—"} · Last IP {u.last_login_ip ?? "—"}</span></>, <>{u.banned ? <span className="text-red-300">Banned</span> : u.email_verified ? <span className="text-emerald-300">Verified</span> : <span className="text-amber-300">Unverified</span>}<span className="mt-1 block text-xs text-slate-500">{u.games} games</span></>, <div className="flex min-w-52 flex-wrap gap-1">{u.games > 0 && <button className="btn btn-secondary min-h-8 px-2 py-1 text-xs" disabled={analyzeAll.isPending} onClick={() => { if (window.confirm(`Queue analysis for all ${u.games} games belonging to ${u.email}?`)) analyzeAll.mutate(u.id); }}>{analyzeAll.isPending ? "Queueing…" : "Analyze all games"}</button>}{u.is_demo ? <span className="text-xs text-slate-500">Protected demo</span> : <><button className="btn btn-secondary min-h-8 px-2 py-1 text-xs" onClick={() => action.mutate({ id: u.id, verb: u.banned ? "unban" : "ban" })}>{u.banned ? "Unban" : "Ban"}</button>{!u.email_verified && <button className="btn btn-secondary min-h-8 px-2 py-1 text-xs" onClick={() => action.mutate({ id: u.id, verb: "verify" })}>Verify</button>}<button className="btn btn-secondary min-h-8 px-2 py-1 text-xs" onClick={() => action.mutate({ id: u.id, verb: u.is_admin ? "demote" : "promote" })}>{u.is_admin ? "Demote" : "Promote"}</button><button className="btn btn-secondary min-h-8 px-2 py-1 text-xs" onClick={() => action.mutate({ id: u.id, verb: "send_reset" })}>Reset email</button><button className="btn btn-danger min-h-8 px-2 py-1 text-xs" onClick={() => { if (window.confirm(`Delete ${u.email} and all associated data?`)) remove.mutate(u.id); }}>Delete</button></>}</div>]);
  return <div className="space-y-4"><div className="flex flex-col gap-2 sm:flex-row"><input className="input sm:max-w-sm" aria-label="Search users" placeholder="Search email or username" value={search} onChange={(e) => { setPage(1); setSearch(e.target.value); }} /><select className="input sm:max-w-48" aria-label="Filter user status" value={status} onChange={(e) => { setPage(1); setStatus(e.target.value); }}><option value="">All accounts</option>{["active", "banned", "unverified", "admin", "demo"].map((s) => <option key={s} value={s}>{s}</option>)}</select></div><ErrorText error={q.error || action.error || remove.error || analyzeAll.error} />{analysisMessage && <p role="status" className="rounded-lg border border-emerald-500/25 bg-emerald-500/10 p-3 text-sm text-emerald-200">{analysisMessage}</p>}<Panel title={`${q.data?.total ?? 0} accounts`}><RowsTable headers={["Account", "Activity", "State", "Actions"]} rows={cells} empty="No matching accounts." /></Panel><div className="flex items-center justify-between text-sm text-slate-400"><span>Page {page} of {Math.max(1, Math.ceil((q.data?.total ?? 0) / 25))}</span><div className="flex gap-2"><button className="btn btn-secondary min-h-9" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>Previous</button><button className="btn btn-secondary min-h-9" disabled={page * 25 >= (q.data?.total ?? 0)} onClick={() => setPage((p) => p + 1)}>Next</button></div></div></div>;
}

function GameExpansionRequestsPage() {
  const qc = useQueryClient();
  const q = useAdminQuery<{ items: GameExpansionRequest[] }>("/api/admin/game-expansion-requests", "game-expansion-requests", { interval: 15_000 });
  const review = useMutation({
    mutationFn: ({ id, decision }: { id: string; decision: "approved" | "rejected" }) => api.post<GameExpansionRequest>(`/api/admin/game-expansion-requests/${id}/review`, { decision }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["admin", "game-expansion-requests"] }),
  });
  const rows = (q.data?.items ?? []).map((request) => [
    <><strong className="text-slate-100">{request.email}</strong><span className="mt-1 block text-xs text-slate-500">{date(request.created_at)}</span></>,
    request.source === "chess_com" ? "chess.com" : "Lichess",
    `${request.game_limit} older games`,
    <span className={request.status === "pending" ? "text-amber-300" : request.status === "approved" ? "text-emerald-300" : "text-slate-400"}>{request.status}</span>,
    request.status === "pending" ? <div className="flex gap-2"><button className="btn btn-primary min-h-8 px-2 py-1 text-xs" disabled={review.isPending} onClick={() => review.mutate({ id: request.id, decision: "approved" })}>Approve & queue</button><button className="btn btn-secondary min-h-8 px-2 py-1 text-xs" disabled={review.isPending} onClick={() => review.mutate({ id: request.id, decision: "rejected" })}>Reject</button></div> : "—",
  ]);
  return <div className="space-y-4"><ErrorText error={q.error || review.error} /><Panel title="Older-game analysis requests"><p className="mb-3 text-sm text-slate-400">Approving queues an import and analysis of up to 200 older games for the selected platform.</p><RowsTable headers={["User", "Platform", "Requested", "Status", "Decision"]} rows={rows} empty="No game expansion requests." /></Panel></div>;
}

function AnalyticsPage() {
  const [days, setDays] = useState(30);
  const q = useAdminQuery<{ points: AdminSeriesPoint[]; totals: AdminSeriesPoint; funnel: Record<string, number>; top_events: Array<{ name: string; count: number }>; top_pages: Array<{ name: string; count: number }>; open_feedback: number }>(`/api/admin/analytics?days=${days}`, `analytics-${days}`);
  if (q.isLoading) return <LoadingBlock label="Loading product analytics…" />;
  if (q.isError || !q.data) return <ErrorText error={q.error} />;
  const d = q.data;
  return <div className="space-y-4"><div className="flex justify-end"><select className="input max-w-40" aria-label="Analytics period" value={days} onChange={(e) => setDays(Number(e.target.value))}><option value={7}>7 days</option><option value={30}>30 days</option><option value={90}>90 days</option></select></div><div className="grid grid-cols-2 gap-3 xl:grid-cols-4"><Stat label="Signups" value={d.totals.signups} /><Stat label="Peak active users" value={d.totals.active_users} /><Stat label="Games imported" value={d.totals.games} /><Stat label="Page views" value={d.totals.page_views} /></div><div className="grid gap-4 lg:grid-cols-2"><Panel title="Games and analysis"><MiniChart points={d.points as unknown as Array<Record<string, unknown>>} valueKey="games" label="Games imported by day" /></Panel><Panel title="Daily active users"><MiniChart points={d.points as unknown as Array<Record<string, unknown>>} valueKey="active_users" label="Daily active users" /></Panel><Panel title="Activity funnel"><RowsTable headers={["Milestone", "Count"]} rows={Object.entries(d.funnel).map(([k, v]) => [k.replaceAll("_", " "), String(v)])} empty="No funnel data yet." /></Panel><Panel title="Most used events"><RowsTable headers={["Event", "Count"]} rows={(d.top_events ?? []).map((x) => [x.name, String(x.count)])} empty="No event data yet." /></Panel><Panel title="Most visited pages"><RowsTable headers={["Page", "Views"]} rows={(d.top_pages ?? []).map((x) => [x.name, String(x.count)])} empty="No page view data yet." /></Panel><Panel title="Support inbox"><p className="text-2xl font-bold text-white">{d.open_feedback}</p><Link className="link mt-2 inline-block text-sm" to="/admin/feedback">Open feedback inbox →</Link></Panel></div></div>;
}

function MonitoringPage() {
  const [hours, setHours] = useState(24);
  const [showReadAlerts, setShowReadAlerts] = useState(false);
  const qc = useQueryClient();
  const q = useAdminQuery<{ health: Record<string, unknown>; latest: MetricSample | null; series: MetricSample[]; http: { total_requests: number; total_errors: number; avg_ms: number; max_ms: number; routes: Array<{ method: string; route: string; count: number; errors: number; avg_ms: number; max_ms: number }> }; alerts: AdminAlert[]; jobs: AdminJob[]; job_events: AdminJobEvent[]; emails: AdminEmail[]; failed_jobs: number }>(`/api/admin/monitoring?hours=${hours}`, `monitoring-${hours}`, { interval: 15_000 });
  const resolve = useMutation({ mutationFn: (id: string) => api.post(`/api/admin/alerts/${id}/resolve`), onSuccess: () => qc.invalidateQueries({ queryKey: ["admin"] }) });
  const markRead = useMutation({ mutationFn: (id: string) => api.post(`/api/admin/alerts/${id}/read`), onSuccess: () => qc.invalidateQueries({ queryKey: ["admin"] }) });
  const restart = useMutation({ mutationFn: (id: number) => api.post(`/api/admin/jobs/${id}/restart`), onSuccess: () => qc.invalidateQueries({ queryKey: ["admin"] }) });
  if (q.isLoading) return <LoadingBlock label="Loading monitoring…" />;
  if (q.isError || !q.data) return <ErrorText error={q.error} />;
  const d = q.data; const m = d.latest;
  const series = d.series ?? [];
  const alerts = d.alerts ?? [];
  const jobs = d.jobs ?? [];
  const jobEvents = d.job_events ?? [];
  const jobsAvailable = Array.isArray(d.jobs);
  const firstDiskSample = series.find((sample) => sample.disk_free_bytes > 0);
  const diskDelta = m && firstDiskSample ? m.disk_free_bytes - firstDiskSample.disk_free_bytes : null;
  const diskTrend = diskDelta === null ? null : diskDelta > 0 ? `Increased by ${(diskDelta / 1024 ** 3).toFixed(1)} GB since period start` : diskDelta < 0 ? `Decreased by ${(-diskDelta / 1024 ** 3).toFixed(1)} GB since period start` : "No change since period start";
  const visibleAlerts = alerts.filter((alert) => showReadAlerts || !alert.is_read);
  return <div className="space-y-4">
    <div className="flex justify-end"><select className="input max-w-40" aria-label="Monitoring period" value={hours} onChange={(e) => setHours(Number(e.target.value))}><option value={1}>Last hour</option><option value={24}>24 hours</option><option value={168}>7 days</option></select></div>
    <ErrorText error={resolve.error || markRead.error || restart.error} />
    <div className="grid grid-cols-2 gap-3 xl:grid-cols-4"><Stat label="Requests" value={d.http.total_requests} detail={`${d.http.total_errors} server errors`} /><Stat label="Average latency" value={`${d.http.avg_ms} ms`} detail={`Peak ${d.http.max_ms} ms`} /><Stat label="Queue" value={`${m?.queue_pending ?? 0} pending`} detail={`${m?.queue_running ?? 0} running · ${d.failed_jobs} failed in period`} /><div className="rounded-xl border border-slate-800 bg-slate-900/70 p-4"><p className="text-xs font-medium uppercase tracking-wide text-slate-500">Disk available</p><p className="mt-2 text-2xl font-bold text-white">{m ? `${(m.disk_free_bytes / 1024 ** 3).toFixed(1)} GB` : "—"}</p><p className="mt-1 text-xs text-slate-500">{m ? <><span className={m.disk_free_bytes < 2 * 1024 ** 3 ? "font-semibold text-amber-300" : "font-semibold text-emerald-300"}>{m.disk_free_bytes < 2 * 1024 ** 3 ? "Low · below 2 GB" : "Healthy"}</span>{diskTrend && <> · {diskTrend}</>} · sampled {date(m.sampled_at)}</> : "Waiting for first sample"}</p></div></div>
    <div className="grid gap-4 lg:grid-cols-2">
      <Panel title="Request volume"><MiniChart points={series as unknown as Array<Record<string, unknown>>} valueKey="http_requests" label="Requests per monitoring sample" /></Panel>
      <Panel title="Server errors"><MiniChart points={series as unknown as Array<Record<string, unknown>>} valueKey="http_5xx" label="Server errors per monitoring sample" /></Panel>
      <Panel title="Worker and runtime"><div className="grid grid-cols-2 gap-3 text-sm">{[["Active users", m?.active_users_24h ?? 0], ["Oldest queued", `${Math.round((m?.oldest_pending_seconds ?? 0) / 60)} min`], ["Goroutines", m?.goroutines ?? 0], ["LLM tokens today", m?.llm_tokens_24h ?? 0]].map(([k, v]) => <div key={String(k)} className="rounded-lg bg-slate-950 p-3"><p className="text-xs text-slate-500">{k}</p><p className="mt-1 font-semibold text-slate-100">{v}</p></div>)}</div></Panel>
      <Panel title="HTTP routes"><RowsTable headers={["Route", "Calls", "5xx", "Avg / max"]} rows={d.http.routes.map((r) => [`${r.method} ${r.route}`, String(r.count), String(r.errors), `${r.avg_ms} / ${r.max_ms} ms`])} empty="No request samples yet." /></Panel>
      <Panel title={`Open alerts · ${alerts.filter((alert) => !alert.is_read).length} unread`} action={<button className="btn btn-ghost min-h-8 px-2 text-xs" onClick={() => setShowReadAlerts((value) => !value)}>{showReadAlerts ? "Hide read" : "Show read"}</button>}><RowsTable headers={["Alert", "Severity", "Started", "Action"]} rows={visibleAlerts.map((a) => [a.message, a.severity, date(a.created_at), <div className="flex gap-1">{!a.is_read && <button className="btn btn-secondary min-h-8 px-2 text-xs" disabled={markRead.isPending} onClick={() => markRead.mutate(a.id)}>Mark read</button>}<button className="btn btn-ghost min-h-8 px-2 text-xs" disabled={resolve.isPending} onClick={() => resolve.mutate(a.id)}>Resolve</button></div>])} empty={showReadAlerts ? "No current alerts." : "No unread alerts."} /></Panel>
      <Panel title={`Pending, running, and failed jobs · ${jobsAvailable ? jobs.length : "unavailable"}`}><RowsTable headers={["ID", "Job", "Details", "Status", "Attempts", "Created", "Action"]} rows={jobs.map((job) => [String(job.id), job.type.replaceAll("_", " "), <span className="block max-w-48 truncate font-mono text-xs" title={JSON.stringify(job.payload)}>{JSON.stringify(job.payload)}{job.error && <span className="block font-sans text-red-300" title={job.error}>{job.error}</span>}</span>, <span className={job.stalled || job.status === "failed" ? "font-semibold text-amber-300" : ""}>{job.status}{job.stalled ? " · stalled" : ""}</span>, `${job.attempts}/${job.max_attempts}`, date(job.created_at), job.status === "failed" || job.stalled ? <button className="btn btn-secondary min-h-8 px-2 text-xs" disabled={restart.isPending} onClick={() => restart.mutate(job.id)}>Restart</button> : "—"])} empty={jobsAvailable ? "No pending, running, or failed jobs." : "Restart the API to load job monitoring and manual restart controls."} /></Panel>
      <Panel title="Recent worker logs"><RowsTable headers={["Time", "Job", "Event", "Attempt", "Message"]} rows={jobEvents.map((event) => [date(event.created_at), `#${event.job_id} · ${event.job_type.replaceAll("_", " ")}`, <span className={event.event === "failed" ? "font-semibold text-red-300" : ""}>{event.event}</span>, String(event.attempts), <span className="block max-w-xl whitespace-pre-wrap break-words text-xs" title={event.message}>{event.message}</span>])} empty="No worker events recorded yet. Restart the worker to begin recording job logs." /></Panel>
      <Panel title="Recent email delivery"><RowsTable headers={["Recipient", "Type", "Status", "Time"]} rows={d.emails.map((e) => [e.to_email, e.kind, e.status, date(e.created_at)])} empty="No email activity." /></Panel>
    </div>
  </div>;
}

function LoadTestsPage() {
  const qc = useQueryClient(); const [games, setGames] = useState(5); const [selected, setSelected] = useState("");
  const list = useAdminQuery<{ items: AdminLoadTest[] }>("/api/admin/loadtests", "loadtests", { interval: 5000 });
  const detail = useQuery({ queryKey: ["admin", "loadtest", selected], queryFn: () => api.get<AdminLoadTest>(`/api/admin/loadtests/${selected}`), enabled: Boolean(selected), refetchInterval: (q) => (q.state.data as AdminLoadTest | undefined)?.status === "running" ? 2000 : false });
  const start = useMutation({ mutationFn: () => api.post<AdminLoadTest>("/api/admin/loadtests", { games }), onSuccess: (test) => { setSelected(test.id); qc.invalidateQueries({ queryKey: ["admin", "loadtests"] }); } });
  const remove = useMutation({ mutationFn: (id: string) => api.del(`/api/admin/loadtests/${id}`), onSuccess: () => { setSelected(""); qc.invalidateQueries({ queryKey: ["admin", "loadtests"] }); } });
  const submit = (e: FormEvent) => { e.preventDefault(); start.mutate(); };
  const test = detail.data; const summary = test?.summary ?? {};
  return <div className="space-y-4"><Panel title="Start an analysis load test"><form onSubmit={submit} className="flex flex-col gap-3 sm:flex-row sm:items-end"><label className="block"><span className="label">Fixture games (1–20)</span><input className="input w-40" type="number" min={1} max={20} value={games} onChange={(e) => setGames(Number(e.target.value))} /></label><button className="btn btn-primary" disabled={start.isPending}>{start.isPending ? "Queueing…" : "Run test"}</button><p className="max-w-xl text-xs text-slate-500">Queues fixture games through the real background analysis worker. Results include queue and engine run times.</p></form><ErrorText error={start.error || detail.error || remove.error} /></Panel><div className="grid gap-4 lg:grid-cols-[.8fr_1.2fr]"><Panel title="Recent reports"><div className="space-y-2">{(list.data?.items ?? []).map((item) => <button key={item.id} className={`w-full rounded-lg border p-3 text-left ${selected === item.id ? "border-emerald-500/50 bg-emerald-500/5" : "border-slate-800 bg-slate-950/60"}`} onClick={() => setSelected(item.id)}><span className="flex justify-between gap-2"><strong className="text-sm text-slate-100">{item.requested_games} games · {item.status}</strong><span className="text-xs text-slate-500">{date(item.started_at)}</span></span><span className="mt-1 block text-xs text-slate-500">{item.id.slice(0, 8)}</span></button>)}{!list.data?.items.length && <p className="text-sm text-slate-500">No load tests have run.</p>}</div></Panel><Panel title={test ? `Report · ${test.status}` : "Test report"} action={test && test.status !== "running" ? <button className="btn btn-danger min-h-8 px-2 text-xs" onClick={() => remove.mutate(test.id)}>Delete report</button> : null}>{!test ? <p className="text-sm text-slate-500">Choose a report or start a test. A running report refreshes automatically.</p> : <><div className="grid grid-cols-2 gap-3 sm:grid-cols-4">{[["Completed", summary.done ?? 0], ["Failed", summary.failed ?? 0], ["P50 run", `${summary.p50_ms ?? 0} ms`], ["P95 run", `${summary.p95_ms ?? 0} ms`], ["Average queue", `${summary.avg_queue_ms ?? 0} ms`], ["Wall time", `${summary.wall_ms ?? 0} ms`]].map(([k, v]) => <div key={String(k)} className="rounded-lg bg-slate-950 p-3"><p className="text-xs text-slate-500">{k}</p><p className="mt-1 font-semibold text-slate-100">{v}</p></div>)}</div><div className="mt-4"><p className="mb-2 text-xs font-medium uppercase tracking-wide text-slate-500">Per-game analysis time</p><MiniChart points={(test.games ?? []) as unknown as Array<Record<string, unknown>>} valueKey="run_ms" label="Analysis milliseconds for each test game" /></div><div className="mt-4"><RowsTable headers={["Game", "Job", "Queue", "Analysis", "Error"]} rows={(test.games ?? []).map((g) => [g.game_id.slice(0, 8), g.job_status, g.queue_ms == null ? "—" : `${g.queue_ms} ms`, g.run_ms == null ? "—" : `${g.run_ms} ms`, g.error ?? "—"])} empty="Waiting for job results…" /></div></>}</Panel></div></div>;
}

function FeedbackAdminPage() {
  const qc = useQueryClient(); const [status, setStatus] = useState("open");
  const q = useAdminQuery<{ items: AdminFeedback[] }>(`/api/admin/feedback?status=${status}`, `feedback-${status}`);
  const update = useMutation({ mutationFn: ({ id, value }: { id: string; value: string }) => api.patch(`/api/admin/feedback/${id}`, { status: value }), onSuccess: () => qc.invalidateQueries({ queryKey: ["admin"] }) });
  return <div className="space-y-4">
    <div className="flex justify-end"><select className="input max-w-40" aria-label="Feedback status" value={status} onChange={(e) => setStatus(e.target.value)}>{["open", "read", "closed", ""].map((s) => <option key={s} value={s}>{s || "all"}</option>)}</select></div>
    <ErrorText error={q.error || update.error} />
    <div className="space-y-3">{(q.data?.items ?? []).map((f) => {
      const context = f.context ?? {};
      const isAnalysisReport = f.kind === "analysis_report";
      return <article key={f.id} className="rounded-xl border border-slate-800 bg-slate-900/70 p-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              {isAnalysisReport && <span className="pill border-amber-500/25 bg-amber-500/10 text-amber-200">Chess analysis report</span>}
              <p className="text-xs text-slate-500">{f.email || "No reply address"} · {f.page || "unknown page"} · {date(f.created_at)}</p>
            </div>
            {isAnalysisReport && <div className="mt-3 rounded-lg border border-amber-500/20 bg-amber-500/5 p-3 text-sm">
              <p className="font-medium text-slate-100">Game {String(context.game_id ?? "—")} · Move {String(context.move_number ?? "—")}: <span className="font-mono">{String(context.played_san ?? "—")}</span>{context.best_san ? <> · best <span className="font-mono">{String(context.best_san)}</span></> : null}</p>
              <p className="mt-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Reported explanation</p>
              <p className="mt-1 whitespace-pre-wrap text-slate-200">{String(context.explanation ?? "—")}</p>
              {typeof context.game_pgn === "string" && <details className="mt-3"><summary className="cursor-pointer text-xs font-medium text-sky-300">Inspect original game PGN</summary><pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap rounded bg-slate-950 p-3 text-xs text-slate-400">{context.game_pgn}</pre></details>}
            </div>}
            <p className="mt-3 whitespace-pre-wrap text-sm leading-relaxed text-slate-200">{f.message}</p>
          </div>
          <select className="input max-w-32" aria-label={`Status for feedback ${f.id}`} value={f.status} onChange={(e) => update.mutate({ id: f.id, value: e.target.value })}><option value="open">open</option><option value="read">read</option><option value="closed">closed</option></select>
        </div>
      </article>;
    })}{q.data?.items.length === 0 && <p className="rounded-xl border border-slate-800 p-5 text-sm text-slate-500">No feedback in this view.</p>}</div>
  </div>;
}

function AbusePage() {
  const qc = useQueryClient(); const [status, setStatus] = useState("open");
  const q = useAdminQuery<{ items: AdminAbuseFlag[]; settings: AdminSettings }>(`/api/admin/abuse?status=${status}`, `abuse-${status}`);
  const update = useMutation({ mutationFn: ({ id, value }: { id: string; value: string }) => api.patch(`/api/admin/abuse/${id}`, { status: value }), onSuccess: () => qc.invalidateQueries({ queryKey: ["admin"] }) });
  return <div className="space-y-4"><div className="flex justify-end"><select className="input max-w-40" aria-label="Abuse status" value={status} onChange={(e) => setStatus(e.target.value)}><option value="open">open</option><option value="resolved">resolved</option><option value="dismissed">dismissed</option><option value="">all</option></select></div><ErrorText error={q.error || update.error} /><Panel title="Automatic account protection"><p className="text-sm text-slate-400">Auto-ban is {q.data?.settings.auto_ban_enabled ? "enabled" : "disabled"}. The configured threshold is {q.data?.settings.auto_ban_same_ip_accounts ?? "—"} accounts in {q.data?.settings.auto_ban_window_hours ?? "—"} hours.</p><Link className="link mt-2 inline-block text-sm" to="/admin/settings">Adjust protection settings →</Link></Panel><div className="space-y-3">{(q.data?.items ?? []).map((f) => <article key={f.id} className="rounded-xl border border-slate-800 bg-slate-900/70 p-4"><div className="flex flex-wrap justify-between gap-3"><div><div className="flex items-center gap-2"><strong className="text-slate-100">{f.kind.replaceAll("_", " ")}</strong><span className="pill border-amber-500/20 bg-amber-500/5 text-amber-200">{f.severity}</span></div><p className="mt-1 text-sm text-slate-400">{f.email ?? f.user_id ?? "Unknown account"} · {date(f.created_at)}</p><pre className="mt-3 max-w-full overflow-x-auto rounded-lg bg-slate-950 p-3 text-xs text-slate-400">{JSON.stringify(f.details, null, 2)}</pre></div><div className="flex gap-2"><button className="btn btn-secondary min-h-9 text-xs" onClick={() => update.mutate({ id: f.id, value: "resolved" })}>Resolve</button><button className="btn btn-ghost min-h-9 text-xs" onClick={() => update.mutate({ id: f.id, value: "dismissed" })}>Dismiss</button></div></div></article>)}{q.data?.items.length === 0 && <p className="rounded-xl border border-slate-800 p-5 text-sm text-slate-500">No signals in this view.</p>}</div></div>;
}

function SettingsPage() {
  const qc = useQueryClient(); const q = useAdminQuery<AdminSettings>("/api/admin/settings", "settings");
  const save = useMutation({ mutationFn: (patch: Partial<AdminSettings>) => api.patch<AdminSettings>("/api/admin/settings", patch), onSuccess: () => qc.invalidateQueries({ queryKey: ["admin"] }) });
  if (q.isLoading) return <LoadingBlock label="Loading service settings…" />;
  if (q.isError || !q.data) return <ErrorText error={q.error} />;
  const s = q.data;
  const toggles: Array<[keyof AdminSettings, string, string]> = [["signup_enabled", "Public signup", "Allow new accounts to register."], ["demo_enabled", "Demo account", "Allow visitors to open the read-only sample account."], ["auto_ban_enabled", "Automatic abuse protection", "Apply the configured same-IP account threshold."], ["llm_enabled", "AI narratives", "Allow narrative generation when a provider is configured."], ["maintenance_mode", "Maintenance mode", "Pause regular app API requests while admins retain access."]];
  return <div className="space-y-4"><ErrorText error={save.error} /><Panel title="Service controls"><div className="divide-y divide-slate-800">{toggles.map(([key, title, desc]) => <label key={key} className="flex cursor-pointer items-center justify-between gap-4 py-4 first:pt-0 last:pb-0"><span><strong className="block text-sm text-slate-100">{title}</strong><span className="mt-1 block text-xs text-slate-500">{desc}</span></span><input aria-label={title} className="h-5 w-5 accent-emerald-400" type="checkbox" checked={Boolean(s[key])} disabled={save.isPending} onChange={(e) => save.mutate({ [key]: e.target.checked } as Partial<AdminSettings>)} /></label>)}</div></Panel><Panel title="Limits"><div className="grid gap-4 sm:grid-cols-3">{([["auto_ban_same_ip_accounts", "Same-IP account threshold", 2, 100], ["auto_ban_window_hours", "Abuse window (hours)", 1, 168], ["import_daily_limit", "Daily import limit (0 = unlimited)", 0, 10000]] as const).map(([key, label, min, max]) => <label key={key}><span className="label">{label}</span><input key={`${key}-${s[key]}`} className="input" type="number" min={min} max={max} defaultValue={s[key]} onBlur={(e) => { const value = Number(e.currentTarget.value); if (value !== s[key] && value >= min && value <= max) save.mutate({ [key]: value } as Partial<AdminSettings>); else e.currentTarget.value = String(s[key]); }} /></label>)}</div></Panel><Panel title="Email delivery"><p className="text-sm text-slate-400">Current provider: <strong className="text-slate-200">{(q.data as AdminSettings & { email_provider?: string }).email_provider ?? "configured on server"}</strong>. Provider keys and sender credentials are managed through server environment variables.</p></Panel></div>;
}

function AuditPage() {
  const q = useAdminQuery<{ items: AdminAuditEntry[] }>("/api/admin/audit?limit=200", "audit");
  return <><ErrorText error={q.error} /><Panel title="Recent administrative actions"><RowsTable headers={["When", "Admin", "Action", "Target", "Details"]} rows={(q.data?.items ?? []).map((a) => [date(a.created_at), a.admin_email ?? "system", a.action, a.target_email ?? "—", <span className="block max-w-64 truncate font-mono text-xs">{JSON.stringify(a.metadata)}</span>])} empty="No admin actions recorded." /></Panel></>;
}

export function AdminPage() {
  const me = useMe(); const location = useLocation(); const navigate = useNavigate();
  const [testEmailError, setTestEmailError] = useState("");
  const path = location.pathname.split("/").filter(Boolean)[1] ?? "overview";
  const page = NAV.includes(path as (typeof NAV)[number]) ? path : "overview";
  const sendTest = useMutation({ mutationFn: () => api.post("/api/admin/test-email"), onError: (e) => setTestEmailError(errorMessage(e)), onSuccess: () => setTestEmailError("") });
  useEffect(() => { if (me.isSuccess && !me.data.is_admin) navigate("/dashboard", { replace: true }); }, [me.data, me.isSuccess, navigate]);
  if (me.isLoading) return <LoadingBlock label="Checking admin access…" />;
  if (me.isError) return <div className="p-6"><ErrorText error={me.error} /></div>;
  if (!me.data?.is_admin) return <LoadingBlock label="Redirecting…" />;
  const content: Record<string, React.ReactNode> = { overview: <Overview />, users: <UsersPage />, "game-requests": <GameExpansionRequestsPage />, analytics: <AnalyticsPage />, monitoring: <MonitoringPage />, loadtests: <LoadTestsPage />, feedback: <FeedbackAdminPage />, abuse: <AbusePage />, settings: <SettingsPage />, audit: <AuditPage /> };
  return <div className="space-y-5"><header className="flex flex-wrap items-end justify-between gap-3"><div><p className="text-xs font-semibold uppercase tracking-[.18em] text-emerald-300">ChessOrbit · Admin</p><h1 className="mt-1 text-2xl font-bold text-white">{TITLES[page]}</h1><p className="mt-1 text-sm text-slate-400">Account operations, service health, and product feedback.</p></div><div className="flex items-center gap-3"><span className="hidden text-xs text-slate-500 sm:block">{me.data?.email}</span><button className="btn btn-secondary min-h-9 text-xs" onClick={() => sendTest.mutate()} disabled={sendTest.isPending}>{sendTest.isPending ? "Sending…" : "Send test email"}</button></div></header>{testEmailError && <ErrorText error={testEmailError} />}<LLMHealthBanner /><nav aria-label="Admin navigation" className="flex gap-1 overflow-x-auto rounded-xl border border-slate-800 bg-slate-900/70 p-1">{NAV.map((item) => <Link key={item} to={`/admin/${item}`} className={`whitespace-nowrap rounded-lg px-3 py-2 text-sm transition-colors ${item === page ? "bg-emerald-400/10 font-semibold text-emerald-200" : "text-slate-400 hover:bg-slate-800 hover:text-slate-100"}`}>{TITLES[item]}</Link>)}</nav><div className="min-w-0">{content[page]}</div></div>;
}
