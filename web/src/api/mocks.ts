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
} from "./mockData";
import type {
  Dashboard,
  Game,
  GameDetail,
  Paginated,
  ProgressRow,
  Puzzle,
  TrainQueue,
  User,
  WeaknessMoments,
  WeaknessProfile,
} from "./types";

// ---------------------------------------------------------------------------
// Mutable mock state
// ---------------------------------------------------------------------------

let currentUser: User | null = { ...MOCK_USER };
let games: Game[] = mockGames.map((g) => ({ ...g }));
let progress: ProgressRow[] = mockProgress.map((p) => ({ ...p }));
const runningSince: Record<string, number> = {};
let uploadedCount = 0;

if (import.meta.env.DEV) {
  // Expose a reset hook for manual testing in the console.
  (window as unknown as Record<string, unknown>).__postmortemMockReset = () => {
    currentUser = { ...MOCK_USER };
    games = mockGames.map((g) => ({ ...g }));
    progress = mockProgress.map((p) => ({ ...p }));
    uploadedCount = 0;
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

  const isAuthRoute = p === "/api/auth/login" || p === "/api/auth/register";

  // ---- auth -------------------------------------------------------------
  if (method === "POST" && p === "/api/auth/login") {
    const email = String(body.email ?? "");
    if (!email || !String(body.password ?? "")) {
      throw new ApiError(400, "email and password are required");
    }
    currentUser = { ...MOCK_USER, email };
    return { user: currentUser } as T;
  }
  if (method === "POST" && p === "/api/auth/register") {
    const email = String(body.email ?? "");
    const password = String(body.password ?? "");
    if (!email.includes("@")) throw new ApiError(400, "enter a valid email address");
    if (password.length < 8) throw new ApiError(400, "password must be at least 8 characters");
    currentUser = { ...MOCK_USER, id: "u-new", email, lichess_username: null };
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

  // ---- user -------------------------------------------------------------
  if (p === "/api/user/me" && method === "GET") {
    return requireUser() as unknown as T;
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
    return {
      window_days: mockDashboard.window_days,
      weaknesses: mockWeaknesses,
    } satisfies WeaknessProfile as unknown as T;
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
