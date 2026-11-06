/**
 * In-memory mock backend. Serves the exact same JSON contracts as the Go API
 * (spec §7) so every page is fully viewable without the backend running.
 */
import { ApiError } from "./errors";
import {
  MOCK_USER,
  getMockDetail,
  mockDashboard,
  mockEngineEval,
  mockGames,
  mockMomentCounts,
  mockMomentPuzzles,
  mockProgress,
  mockPuzzles,
  mockWeaknessMoments,
  mockWeaknesses,
  mockWeaknessProfile,
} from "./mockData";
import type {
  Dashboard,
  ConceptDetailResponse,
  Game,
  GameDetail,
  Paginated,
  ProgressRow,
  Puzzle,
  TrainQueue,
  User,
  WeaknessMoments,
  WeaknessProfile,
  WeaknessProfileMoment,
  WeaknessCategory,
} from "./types";

// ---------------------------------------------------------------------------
// Mutable mock state
// ---------------------------------------------------------------------------

// The built-in offline account represents an already verified demo profile;
// registration and login flows still create their own verification states.
let currentUser: User | null = { ...MOCK_USER, email_verified: true };
let games: Game[] = mockGames.map((g) => ({ ...g }));
let progress: ProgressRow[] = mockProgress.map((p) => ({ ...p }));
const runningSince: Record<string, number> = {};
let uploadedCount = 0;
let mockFeedback: Array<Record<string, unknown>> = [];
let mockExpansionRequests: Array<Record<string, unknown>> = [];
const mockUsers = [
  { id: "u1", email: "you@example.com", created_at: "2026-08-01T12:00:00Z", email_verified: true, banned: false, is_admin: true, is_demo: false, games: 6 },
  { id: "u2", email: "new-player@example.com", created_at: "2026-10-20T12:00:00Z", email_verified: false, banned: false, is_admin: false, is_demo: false, games: 0 },
  { id: "u3", email: "demo@chessorbit.local", created_at: "2026-08-01T12:00:00Z", email_verified: true, banned: false, is_admin: false, is_demo: true, games: 3 },
];
const mockSettings = { signup_enabled: true, require_email_verification: false, demo_enabled: true, auto_ban_enabled: true, auto_ban_same_ip_accounts: 5, auto_ban_window_hours: 24, import_daily_limit: 0, llm_enabled: true, maintenance_mode: false };

if (import.meta.env.DEV) {
  // Expose a reset hook for manual testing in the console.
  (window as unknown as Record<string, unknown>).__chessorbitMockReset = () => {
    currentUser = { ...MOCK_USER, email_verified: true };
    games = mockGames.map((g) => ({ ...g }));
    progress = mockProgress.map((p) => ({ ...p }));
    uploadedCount = 0;
    mockFeedback = [];
    mockExpansionRequests = [];
    Object.keys(runningSince).forEach((k) => delete runningSince[k]);
  };
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function requireUser(): User {
  if (!currentUser) throw new ApiError(401, "unauthorized");
  return currentUser;
}

function jsonBody(init?: RequestInit): Record<string, unknown> {
  if (!init || typeof init.body !== "string" || init.body.length === 0) return {};
  try {
    return JSON.parse(init.body) as Record<string, unknown>;
  } catch {
    return {};
  }
}

function findGame(id: string): Game {
  const game = games.find((g) => g.id === id);
  if (!game) throw new ApiError(404, "game not found");
  return game;
}

/** Failed -> running -> (after a few seconds of polling) done. */
function tickGame(id: string): void {
  const game = findGame(id);
  if (game.analysis_status === "running" && runningSince[id]) {
    if (Date.now() - runningSince[id] > 6000) {
      game.analysis_status = "done";
      delete runningSince[id];
      const detail = getMockDetail(id);
      if (detail) {
        game.user_accuracy = detail.game.user_accuracy;
        game.acc_opening = detail.game.acc_opening;
        game.acc_middlegame = detail.game.acc_middlegame;
        game.acc_endgame = detail.game.acc_endgame;
        game.num_moves = detail.game.num_moves;
        game.primary_tag = detail.game.primary_tag;
        game.primary_event_type = detail.game.primary_event_type;
        game.primary_insight = detail.game.primary_insight;
      }
    }
  }
}

function detailFor(id: string): GameDetail {
  const game = findGame(id);
  tickGame(id);
  const payload = getMockDetail(id);
  if (payload) return { ...payload, game };
  if (game.analysis_status === "done") {
    // Retried games have no bespoke analysis — borrow the Italian game's
    // payload as stand-in demo data with the real game metadata.
    const fallback = getMockDetail("g3");
    if (fallback) return { ...fallback, game };
  }
  return { game, narrative: null, evals: [], moments: [] };
}

function sortGames(items: Game[], sort: string): Game[] {
  const copy = [...items];
  const acc = (g: Game) => g.user_accuracy ?? -1;
  const date = (g: Game) => new Date(g.played_at).getTime();
  switch (sort) {
    case "date_asc":
      return copy.sort((a, b) => date(a) - date(b));
    case "accuracy_desc":
      return copy.sort((a, b) => acc(b) - acc(a));
    case "accuracy_asc":
      return copy.sort((a, b) => acc(a) - acc(b));
    case "date_desc":
    default:
      return copy.sort((a, b) => date(b) - date(a));
  }
}

function queueFor(concept: string, count: number): Puzzle[] {
  const pool = mockPuzzles;
  if (pool.length === 0) return [];
  // Rotate the pool by concept so different concepts start with different puzzles.
  let offset = 0;
  for (const ch of concept) offset = (offset * 31 + ch.charCodeAt(0)) % pool.length;
  const out: Puzzle[] = [];
  for (let i = 0; i < Math.min(count, pool.length); i += 1) {
    out.push({ ...pool[(offset + i) % pool.length] });
  }
  return out;
}

// ---------------------------------------------------------------------------
// Router
// ---------------------------------------------------------------------------

export async function mockRequest<T>(path: string, init?: RequestInit): Promise<T> {
  await delay(120 + Math.floor(Math.random() * 160));
  const method = (init?.method ?? "GET").toUpperCase();
  const url = new URL(path, "http://mock.invalid");
  const p = url.pathname;
  const body = jsonBody(init);

  const isAuthRoute = p === "/api/auth/login" || p === "/api/auth/register" || p === "/api/auth/demo";

  if (method === "GET" && p === "/api/auth/config") return { signup_enabled: true, require_email_verification: true, demo_enabled: true, maintenance_mode: false, email_provider: "mock" } as T;
  if (method === "POST" && p === "/api/events") return undefined as T;
  if (method === "POST" && p === "/api/feedback") {
    mockFeedback.unshift({ id: `feedback-${Date.now()}`, email: body.email ?? currentUser?.email ?? null, message: body.message, page: body.page, status: "open", created_at: new Date().toISOString(), updated_at: new Date().toISOString() });
    return { ok: true } as T;
  }
  if (method === "POST" && p === "/api/games/report-analysis") {
    mockFeedback.unshift({
      id: `feedback-${Date.now()}`,
      email: currentUser?.email ?? null,
      message: body.comments || "The player flagged this explanation as potentially incorrect.",
      page: `/games/${body.game_id}`,
      kind: "analysis_report",
      context: { game_id: body.game_id, ply: body.ply, explanation: body.explanation, comments: body.comments ?? "", position_fen: body.position_fen, played_uci: body.played_uci },
      status: "open",
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
    });
    return { ok: true } as T;
  }
  if (method === "POST" && p === "/api/auth/demo") {
    currentUser = { ...MOCK_USER, id: "u-demo", email: "demo@chessorbit.local", is_demo: true, is_admin: false };
    return currentUser as unknown as T;
  }
  if (method === "POST" && p === "/api/auth/verify-email") {
    if (currentUser) currentUser.email_verified = true;
    return { verified: true } as T;
  }
  if (method === "POST" && p === "/api/auth/forgot-password") return { ok: true } as T;
  if (method === "POST" && p === "/api/auth/reset-password") return { reset: true } as T;

  // ---- auth -------------------------------------------------------------
  if (method === "POST" && p === "/api/auth/login") {
    const email = String(body.email ?? "");
    if (!email || !String(body.password ?? "")) {
      throw new ApiError(400, "email and password are required");
    }
    currentUser = email.toLowerCase() === "admin@chessorbit.local"
      ? { ...MOCK_USER, email, is_admin: true, email_verified: true }
      : { ...MOCK_USER, email, is_admin: false, is_demo: false };
    return { user: currentUser } as T;
  }
  if (method === "POST" && p === "/api/auth/register") {
    const email = String(body.email ?? "");
    const password = String(body.password ?? "");
    if (!email.includes("@")) throw new ApiError(400, "enter a valid email address");
    if (password.length < 8) throw new ApiError(400, "password must be at least 8 characters");
    currentUser = { ...MOCK_USER, id: "u-new", email, lichess_username: null, is_admin: false, is_demo: false, email_verified: false };
    return { user: currentUser } as T;
  }
  if (method === "POST" && p === "/api/auth/logout") {
    currentUser = null;
    return {} as T;
  }

  if (p === "/api/healthz" || p === "/healthz") {
    return { ok: true, mode: "mock", engine: "mock-stockfish", db: "mock" } as T;
  }

  if (!currentUser && !isAuthRoute) throw new ApiError(401, "unauthorized");

  if (currentUser && !currentUser.email_verified && !currentUser.is_admin && !currentUser.is_demo &&
      (p === "/api/dashboard" || p === "/api/games" || p.startsWith("/api/games/"))) {
    throw new ApiError(403, "email_not_verified: verify your email to use imports and AI reviews");
  }

  if (currentUser?.is_demo && method !== "GET" && p !== "/api/auth/logout") {
    throw new ApiError(403, "demo_read_only: the demo is read-only — create a free account to make changes");
  }
  if (method === "POST" && p === "/api/auth/resend-verification") return { sent: true } as T;

  if (p.startsWith("/api/admin/")) {
    if (!currentUser?.is_admin) throw new ApiError(403, "admin access required");
    if (p === "/api/admin/overview" && method === "GET") return {
      counts: { users_total: mockUsers.length, active_users_24h: 2, signups_24h: 1, games_24h: 2, games_total: 6, queue_pending: 1, queue_running: 1, queue_failed: 0 },
      open: { abuse_flags: 1, alerts: 0, feedback: mockFeedback.filter((f) => f.status === "open").length },
      health: { db: "ok", stockfish: true, llm_configured: true, llm_provider: "mock", email_provider: "mock", worker: { status: "ok" }, version: "mock" },
      recent_users: mockUsers.slice(0, 3), alerts: [], failed_jobs_1h: 0, settings: mockSettings,
    } as T;
    if (p === "/api/admin/users" && method === "GET") {
      const q = (url.searchParams.get("q") ?? "").toLowerCase(); const status = url.searchParams.get("status") ?? "";
      let filtered = mockUsers.filter((u) => u.email.includes(q));
      if (status === "banned") filtered = filtered.filter((u) => u.banned);
      if (status === "unverified") filtered = filtered.filter((u) => !u.email_verified);
      if (status === "admin") filtered = filtered.filter((u) => u.is_admin);
      if (status === "demo") filtered = filtered.filter((u) => u.is_demo);
      if (status === "active") filtered = filtered.filter((u) => !u.banned);
      return { items: filtered, total: filtered.length, page: 1, per_page: 25 } as T;
    }
    if (p === "/api/admin/game-expansion-requests" && method === "GET") return { items: mockExpansionRequests.map((request) => ({ ...request })) } as T;
    const expansionReview = p.match(/^\/api\/admin\/game-expansion-requests\/([^/]+)\/review$/);
    if (expansionReview && method === "POST") {
      const request = mockExpansionRequests.find((item) => item.id === expansionReview[1]);
      if (request) request.status = body.decision;
      return { ...(request ?? {}), status: body.decision } as T;
    }
    if (p === "/api/admin/settings" && method === "GET") return { ...mockSettings, email_provider: "mock" } as T;
    if (p === "/api/admin/settings" && method === "PATCH") { Object.assign(mockSettings, body); return { ...mockSettings, email_provider: "mock" } as T; }
    if (p === "/api/admin/timeseries" || p === "/api/admin/analytics") {
      const points = Array.from({ length: 14 }, (_, i) => ({ date: new Date(Date.now() - (13 - i) * 86400000).toISOString().slice(0, 10), signups: i % 4 === 0 ? 1 : 0, active_users: 2 + i % 3, games: i % 3, analyses: i % 3, train_attempts: i % 2, doc_views: i % 2, page_views: 7 + i }));
      if (p.endsWith("timeseries")) return { days: 14, points } as T;
      return { days: 14, points, totals: points.reduce((a, x) => ({ signups: a.signups + x.signups, active_users: Math.max(a.active_users, x.active_users), games: a.games + x.games, analyses: a.analyses + x.analyses, train_attempts: a.train_attempts + x.train_attempts, doc_views: a.doc_views + x.doc_views, page_views: a.page_views + x.page_views, date: x.date }), { signups: 0, active_users: 0, games: 0, analyses: 0, train_attempts: 0, doc_views: 0, page_views: 0, date: "" }), funnel: { users: 3, verified: 2, with_games: 2, with_analyses: 2, with_narrative: 1, trained: 1 }, top_events: [{ name: "page_view", count: 96 }, { name: "documentary_open", count: 7 }], top_pages: [{ name: "/dashboard", count: 30 }, { name: "/games", count: 18 }], open_feedback: mockFeedback.filter((f) => f.status === "open").length } as T;
    }
    if (p === "/api/admin/monitoring") return { hours: 24, health: { db: "ok", stockfish: true, llm_configured: true, llm_provider: "mock", email_provider: "mock", worker: { status: "ok" } }, latest: { sampled_at: new Date().toISOString(), active_users_24h: 2, queue_pending: 1, queue_running: 1, queue_failed: 0, oldest_pending_seconds: 12, users_total: 3, games_total: 6, db_bytes: 1048576, heap_bytes: 2097152, disk_free_bytes: 8589934592, goroutines: 18, http_requests: 43, http_5xx: 0, http_avg_ms: 38, llm_tokens_24h: 2200 }, series: [], http: { total_requests: 430, total_errors: 0, avg_ms: 38, max_ms: 181, routes: [] }, alerts: [], emails: [], failed_jobs: 0 } as T;
    if (p === "/api/admin/feedback" && method === "GET") return { items: mockFeedback.filter((f) => !url.searchParams.get("status") || f.status === url.searchParams.get("status")) } as T;
    if (p.startsWith("/api/admin/feedback/") && method === "PATCH") { const f = mockFeedback.find((x) => x.id === p.split("/").pop()); if (f) Object.assign(f, { status: body.status }); return { ok: true } as T; }
    if (p === "/api/admin/abuse" && method === "GET") return { items: [{ id: "abuse-1", email: "new-player@example.com", kind: "same_ip_accounts", severity: "warning", details: { accounts: 2, window_hours: 24 }, status: "open", created_at: new Date().toISOString() }].filter((x) => !url.searchParams.get("status") || x.status === url.searchParams.get("status")), settings: mockSettings } as T;
    if (p.startsWith("/api/admin/abuse/") && method === "PATCH") return { ok: true } as T;
    if (p === "/api/admin/audit" && method === "GET") return { items: [] } as T;
    if (p === "/api/admin/emails" && method === "GET") return { provider: "mock", items: [] } as T;
    if (p === "/api/admin/alerts" && method === "GET") return { items: [] } as T;
    if (p === "/api/admin/test-email" && method === "POST") return { ok: true } as T;
    if (p === "/api/admin/loadtests" && method === "GET") return { items: [] } as T;
    if (p === "/api/admin/loadtests" && method === "POST") return { id: `load-${Date.now()}`, status: "running", requested_games: body.games, fixture_count: 3, started_at: new Date().toISOString(), games: [] } as T;
    const loadTestMatch = p.match(/^\/api\/admin\/loadtests\/([^/]+)$/);
    if (loadTestMatch && method === "GET") return { id: loadTestMatch[1], status: "done", requested_games: 5, fixture_count: 3, started_at: new Date().toISOString(), finished_at: new Date().toISOString(), summary: { total: 5, done: 5, failed: 0, p50_ms: 1400, p95_ms: 2800, avg_ms: 1600, avg_queue_ms: 120, wall_ms: 3400 }, games: [] } as T;
    if (loadTestMatch && method === "DELETE") return { ok: true } as T;
    const userAction = p.match(/^\/api\/admin\/users\/([^/]+)$/);
    if (userAction && method === "PATCH") { const u = mockUsers.find((x) => x.id === userAction[1]); if (u && body.action === "ban") u.banned = true; if (u && body.action === "unban") u.banned = false; if (u && body.action === "verify") u.email_verified = true; if (u && body.action === "promote") u.is_admin = true; if (u && body.action === "demote") u.is_admin = false; return { ok: true } as T; }
    if (userAction && method === "DELETE") { const i = mockUsers.findIndex((x) => x.id === userAction[1]); if (i >= 0) mockUsers.splice(i, 1); return { ok: true } as T; }
    throw new ApiError(404, `mock: no handler for ${method} ${p}`);
  }

  // ---- user -------------------------------------------------------------
  if (p === "/api/user/me" && method === "GET") {
    return requireUser() as unknown as T;
  }
  if (p === "/api/user/me/profile-image" && method === "PUT") {
    const user = requireUser();
    user.has_custom_profile_image = true;
    user.profile_image_url = "/api/user/me/profile-image";
    return { uploaded: true } as T;
  }
  if (p === "/api/user/me/profile-image" && method === "DELETE") {
    const user = requireUser();
    user.has_custom_profile_image = false;
    user.profile_image_url = null;
    return undefined as T;
  }
  if (p === "/api/user/me" && method === "PATCH") {
    const user = requireUser();
    if (typeof body.lichess_username === "string")
      user.lichess_username = body.lichess_username.trim() || null;
    if (typeof body.chess_com_username === "string")
      user.chess_com_username = body.chess_com_username.trim() || null;
    if (Array.isArray(body.time_classes)) user.time_classes = body.time_classes as string[];
    return user as unknown as T;
  }
  if (p === "/api/user/me" && method === "DELETE") {
    const confirm = String(body.confirm ?? "");
    if (confirm !== "DELETE") throw new ApiError(400, 'type "DELETE" to confirm');
    currentUser = null;
    games = [];
    return { deleted: true } as T;
  }

  // ---- engine ------------------------------------------------------------
  if (p === "/api/engine/eval" && method === "GET") {
    requireUser();
    const fen = url.searchParams.get("fen") ?? "";
    try {
      return mockEngineEval(fen) as T;
    } catch {
      throw new ApiError(400, "invalid fen");
    }
  }

  // ---- games ------------------------------------------------------------
  if (p === "/api/games" && method === "GET") {
    requireUser();
    const page = Math.max(1, Number(url.searchParams.get("page") ?? 1));
    const perPage = Math.min(100, Math.max(1, Number(url.searchParams.get("per_page") ?? 20)));
    const sort = url.searchParams.get("sort") ?? "date_desc";
    const resultFilter = url.searchParams.get("result");
    const statusFilter = url.searchParams.get("status");
    games.forEach((g) => tickGame(g.id));
    let items = sortGames(games, sort);
    if (resultFilter) items = items.filter((g) => g.result === resultFilter);
    if (statusFilter) items = items.filter((g) => g.analysis_status === statusFilter);
    const total = items.length;
    const start = (page - 1) * perPage;
    const pageItems = items.slice(start, start + perPage);
    return { items: pageItems, total, page, per_page: perPage } satisfies Paginated<Game> as unknown as T;
  }

  const detailMatch = p.match(/^\/api\/games\/([^/]+)$/);
  if (detailMatch && method === "GET") {
    requireUser();
    return detailFor(decodeURIComponent(detailMatch[1])) as unknown as T;
  }

  const retryMatch = p.match(/^\/api\/games\/([^/]+)\/retry$/);
  if (retryMatch && method === "POST") {
    requireUser();
    const game = findGame(decodeURIComponent(retryMatch[1]));
    game.analysis_status = "running";
    game.analysis_error = null;
    runningSince[game.id] = Date.now();
    return { queued: true } as T;
  }

  const regenMatch = p.match(/^\/api\/games\/([^/]+)\/regenerate-narrative$/);
  if (regenMatch && method === "POST") {
    requireUser();
    findGame(decodeURIComponent(regenMatch[1]));
    return { queued: true } as T;
  }

  if (p === "/api/games/import" && method === "POST") {
    const user = requireUser();
    const source = String(body.source ?? "");
    if (source !== "lichess" && source !== "chess_com") {
      throw new ApiError(400, "source must be lichess or chess_com");
    }
    if (typeof body.username === "string" && source === "lichess") {
      user.lichess_username = body.username.trim();
    }
    if (typeof body.username === "string" && source === "chess_com") {
      user.chess_com_username = body.username.trim();
    }
    return { queued: true, source } as T;
  }

  if (p === "/api/games/expansion-requests" && method === "GET") {
    requireUser();
    return { items: mockExpansionRequests.map((request) => ({ ...request })) } as T;
  }
  if (p === "/api/games/expansion-requests" && method === "POST") {
    const user = requireUser();
    const source = String(body.source ?? "");
    if (source !== "lichess" && source !== "chess_com") throw new ApiError(400, "source must be lichess or chess_com");
    const existing = mockExpansionRequests.find((request) => request.source === source && request.status === "pending");
    if (existing) throw new ApiError(409, "you already have a pending request for this platform");
    const request = { id: `expansion-${Date.now()}`, user_id: user.id, email: user.email, source, game_limit: 200, status: "pending", created_at: new Date().toISOString() };
    mockExpansionRequests.unshift(request);
    return { ...request } as T;
  }

  if (p === "/api/games/upload" && method === "POST") {
    requireUser();
    const pgn = String(body.pgn ?? "");
    if (pgn.trim().length === 0) throw new ApiError(400, "no PGN provided");
    uploadedCount += 1;
    const id = `g-upload-${uploadedCount}`;
    const now = new Date().toISOString();
    games.push({
      id,
      source: "manual",
      result: null,
      player_color: "white",
      opponent_username: "unknown",
      user_rating: null,
      opponent_rating: null,
      opening_name: "Uploaded game",
      eco_code: null,
      time_class: "unknown",
      time_control: null,
      played_at: now,
      num_moves: null,
      analysis_status: "pending",
      user_accuracy: null,
      acc_opening: null,
      acc_middlegame: null,
      acc_endgame: null,
      primary_tag: null,
    });
    return { imported: 1, game_ids: [id] } as T;
  }

  // ---- dashboard ---------------------------------------------------------
  if (p === "/api/dashboard" && method === "GET") {
    requireUser();
    games.forEach((g) => tickGame(g.id));
    return mockDashboard satisfies Dashboard as unknown as T;
  }

  // ---- weaknesses (full profile + moment drill-down) ---------------------
  if (p === "/api/weaknesses" && method === "GET") {
    requireUser();
    const windowKey = (url.searchParams.get("window") || "90d") as WeaknessProfile["window"]["key"];
    const category = (url.searchParams.get("category") || "all") as WeaknessCategory;
    const weaknesses = mockWeaknessProfile.weaknesses
      .filter((item) => category === "all" || item.category === category)
      .sort((a, b) => b.estEloCost - a.estEloCost)
      .map((item, index, items) => ({
        ...item,
        rank: index + 1,
        impactRelative: items[0]?.estEloCost ? item.estEloCost / items[0].estEloCost : 0,
      }));
    return {
      ...mockWeaknessProfile,
      window: { ...mockWeaknessProfile.window, key: windowKey },
      weaknesses,
    } satisfies WeaknessProfile as unknown as T;
  }

  const conceptDetailMatch = p.match(/^\/api\/weaknesses\/([^/]+)$/);
  if (conceptDetailMatch && method === "GET") {
    requireUser();
    const concept = decodeURIComponent(conceptDetailMatch[1]);
    const weakness = mockWeaknessProfile.weaknesses.find((item) => item.concept === concept);
    if (!weakness) throw new ApiError(404, "unknown concept");
    const fallbackMoment = mockWeaknessProfile.weaknesses.find((item) => item.worstMoment)?.worstMoment;
    const source = weakness.worstMoment ?? fallbackMoment;
    if (!source) throw new ApiError(500, "missing mock moment");
    const rows: WeaknessProfileMoment[] = Array.from({ length: weakness.momentCount }, (_, index) => {
      const playedAt = new Date(Date.UTC(2026, 9, 8 + (index % 24), 12 + index % 10)).toISOString();
      return {
        ...source,
        id: `mock-${concept}-${index}`,
        gameId: index % 2 === 0 ? "g1" : "g3",
        ply: 17 + index * 2,
        moveNumber: 9 + index,
        result: (["loss", "win", "draw"] as const)[index % 3],
        playedAt,
        phase: (["opening", "middlegame", "endgame"] as const)[index % 3],
        tag: concept.replaceAll("_", " "),
        eventType: "mistake",
        responsiblePlayer: "user",
        severity: "mistake",
        evalImpact: Math.round(Math.abs(source.swing.kind === "cp" ? source.swing.pawns : 10) * 100),
      };
    });
    const result = url.searchParams.get("result") || "all";
    const phase = url.searchParams.get("phase") || "all";
    const allWindowMoments = rows;
    const filtered = allWindowMoments.filter((item) =>
      (result === "all" || item.result === result) && (phase === "all" || item.phase === phase),
    );
    filtered.sort((a, b) => Math.abs(b.swing.kind === "cp" ? b.swing.pawns : 10) - Math.abs(a.swing.kind === "cp" ? a.swing.pawns : 10) || b.playedAt.localeCompare(a.playedAt));
    const limit = Math.min(100, Math.max(1, Number(url.searchParams.get("limit") || 12)));
    const offset = Math.max(0, Number(url.searchParams.get("offset") || 0));
    const windowKey = (url.searchParams.get("window") || "90d") as WeaknessProfile["window"]["key"];
    const matchingRows = filtered.slice(offset, offset + limit);
    const countBy = (selector: (item: WeaknessProfileMoment) => string) => allWindowMoments.reduce<Record<string, number>>((out, item) => {
      const key = selector(item);
      out[key] = (out[key] ?? 0) + 1;
      return out;
    }, {});
    return {
      concept: { slug: concept, label: weakness.label, category: weakness.category, description: weakness.description },
      window: { key: windowKey, from: windowKey === "all" ? null : "2026-08-05T00:00:00Z", to: new Date().toISOString() },
      summary: {
        momentCount: weakness.momentCount,
        mistakeCount: weakness.mistakeCount,
        missedCount: weakness.missedCount,
        gamesAffected: weakness.gamesAffected,
        estEloCost: weakness.estEloCost,
        solve: weakness.solve,
        byPhase: { opening: countBy((item) => item.phase).opening ?? 0, middlegame: countBy((item) => item.phase).middlegame ?? 0, endgame: countBy((item) => item.phase).endgame ?? 0 },
        byColor: { white: countBy((item) => item.userColor).white ?? 0, black: countBy((item) => item.userColor).black ?? 0 },
      },
      moments: matchingRows,
      pageInfo: { offset, limit, totalMatching: filtered.length, hasMore: offset + matchingRows.length < filtered.length },
    } satisfies ConceptDetailResponse as unknown as T;
  }

  const momentsMatch = p.match(/^\/api\/weaknesses\/([^/]+)\/moments$/);
  if (momentsMatch && method === "GET") {
    requireUser();
    const tag = decodeURIComponent(momentsMatch[1]).toLowerCase();
    const meta = mockWeaknesses.find((w) => w.tag.toLowerCase() === tag);
    if (!meta) throw new ApiError(404, "unknown weakness");
    const items = mockWeaknessMoments[tag] ?? [];
    return {
      tag: meta.tag,
      label: meta.label,
      description: meta.description,
      total: mockMomentCounts[tag] ?? items.length,
      items,
    } satisfies WeaknessMoments as unknown as T;
  }

  // ---- training ----------------------------------------------------------
  if (p === "/api/train/queue" && method === "GET") {
    requireUser();
    const concept = url.searchParams.get("concept") || "mixed";
    const count = Math.min(20, Math.max(1, Number(url.searchParams.get("count") ?? 10)));
    const source = url.searchParams.get("source") === "moments" ? "moments" : "db";
    const momentsAvailable = mockMomentCounts[concept] ?? mockMomentCounts.mixed;
    const momentID = url.searchParams.get("moment");
    if (momentID) {
      const moment = mockWeaknessProfile.weaknesses.map((item) => item.worstMoment).find((item) => item?.id === momentID);
      if (!moment) throw new ApiError(404, "unknown moment");
      const puzzle: Puzzle = {
        id: `moment:${moment.gameId}:${moment.ply}`,
        fen: moment.fenBefore,
        solution_uci: [moment.bestUci],
        user_moves: [0],
        rating: 1450,
        themes: [moment.tag],
        appeared_in: {
          game_id: moment.gameId,
          opponent: moment.opponent.name,
          result: moment.result,
          move_number: moment.moveNumber,
          ply: moment.ply,
          played_move_san: moment.playedSan,
          best_move_san: moment.bestSan,
          cp_loss: Math.round(Math.abs(moment.swing.kind === "cp" ? moment.swing.pawns : 10) * 100),
          title: `${moment.tag}: ${moment.playedSan}`,
        },
      };
      return { concept: "mixed", source: "moments", moments_available: 1, puzzles: [puzzle] } satisfies TrainQueue as unknown as T;
    }
    if (source === "moments") {
      let picks = mockMomentPuzzles;
      if (concept !== "mixed") {
        const themed = picks.filter((pz) => pz.themes.includes(concept));
        if (themed.length > 0) picks = themed;
      }
      return {
        concept,
        source: "moments",
        moments_available: momentsAvailable,
        puzzles: picks.slice(0, count),
      } satisfies TrainQueue as unknown as T;
    }
    const puzzles = queueFor(concept, count);
    return {
      concept,
      source: "db",
      moments_available: momentsAvailable,
      puzzles,
    } satisfies TrainQueue as unknown as T;
  }

  if (p === "/api/train/attempt" && method === "POST") {
    requireUser();
    const concept = String(body.concept ?? "mixed");
    const solved = Boolean(body.solved);
    let row = progress.find((r) => r.concept === concept);
    if (!row) {
      row = { concept, label: concept, attempts: 0, solved: 0, solve_rate: 0, trend: 0 };
      progress.push(row);
    }
    row.attempts += 1;
    if (solved) row.solved += 1;
    row.solve_rate = Math.round((row.solved / row.attempts) * 100);
    return {} as T;
  }

  if (p === "/api/train/progress" && method === "GET") {
    requireUser();
    return progress.map((r) => ({ ...r })) as unknown as T;
  }

  throw new ApiError(404, `mock: no handler for ${method} ${p}`);
}
