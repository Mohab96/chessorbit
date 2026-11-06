/** TanStack Query hooks — the only way components talk to the API. */
import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, apiFetch } from "./client";
import type {
  Dashboard,
  DashboardWindow,
  AuthConfig,
  EngineEval,
  Game,
  GameDetail,
  GameExpansionRequest,
  GameSource,
  Paginated,
  ProgressRow,
  TrainQueue,
  TrainSource,
  User,
  WeaknessMoments,
  WeaknessProfile,
  WeaknessCategory,
  WeaknessWindowKey,
  ConceptDetailResponse,
  MomentPhaseFilter,
  MomentResultFilter,
} from "./types";

export const qk = {
  me: ["me"] as const,
  games: (params: GamesParams) => ["games", params] as const,
  game: (id: string) => ["game", id] as const,
  dashboard: (window: DashboardWindow) => ["dashboard", window] as const,
  trainQueue: (concept: string, count: number, source: TrainSource, concepts?: string | null, moment?: string | null) =>
    ["trainQueue", concept, count, source, concepts ?? "", moment ?? ""] as const,
  trainProgress: ["trainProgress"] as const,
  weaknesses: (window: WeaknessWindowKey, category: WeaknessCategory) => ["weaknesses", window, category] as const,
  weaknessMoments: (tag: string) => ["weaknessMoments", tag] as const,
  conceptDetail: (concept: string, window: WeaknessWindowKey, result: MomentResultFilter, phase: MomentPhaseFilter) =>
    ["conceptDetail", concept, window, result, phase] as const,
  engineEval: (fen: string) => ["engineEval", fen] as const,
  gameMoveExplanation: (gameId: string, ply: number) => ["gameMoveExplanation", gameId, ply] as const,
};

export interface GamesParams {
  page?: number;
  per_page?: number;
  sort?: "date_desc" | "date_asc" | "accuracy_desc" | "accuracy_asc";
  result?: string;
  status?: string;
  opponent?: string;
  color?: "white" | "black";
  opening?: string;
  window_days?: number;
}

function gamesQueryString(params: GamesParams): string {
  const qs = new URLSearchParams();
  qs.set("page", String(params.page ?? 1));
  qs.set("per_page", String(params.per_page ?? 20));
  qs.set("sort", params.sort ?? "date_desc");
  if (params.result) qs.set("result", params.result);
  if (params.status) qs.set("status", params.status);
  if (params.opponent) qs.set("opponent", params.opponent);
  if (params.color) qs.set("color", params.color);
  if (params.opening) qs.set("opening", params.opening);
  if (params.window_days) qs.set("window_days", String(params.window_days));
  return qs.toString();
}

// ---------------------------------------------------------------------------
// Auth / user
// ---------------------------------------------------------------------------

export function useMe() {
  return useQuery({
    queryKey: qk.me,
    queryFn: () => api.get<User>("/api/user/me"),
    retry: false,
    staleTime: 30_000,
  });
}

export function useAuthConfig() {
  return useQuery({
    queryKey: ["authConfig"],
    queryFn: () => api.get<AuthConfig>("/api/auth/config"),
    staleTime: 60_000,
    retry: false,
  });
}

export function useLogin() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (creds: { email: string; password: string }) =>
      api.post<{ user: User }>("/api/auth/login", creds),
    onSuccess: () => qc.invalidateQueries({ queryKey: qk.me }),
  });
}

export function useRegister() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (creds: { email: string; password: string; lichess_username?: string; chess_com_username?: string }) =>
      api.post<{ user: User }>("/api/auth/register", creds),
    onSuccess: () => qc.invalidateQueries({ queryKey: qk.me }),
  });
}

export function useDemoLogin() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.post<User>("/api/auth/demo"),
    onSuccess: () => qc.invalidateQueries({ queryKey: qk.me }),
  });
}

export function useVerifyEmail() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (token: string) => api.post<{ verified: boolean }>("/api/auth/verify-email", { token }),
    onSuccess: () => qc.invalidateQueries({ queryKey: qk.me }),
  });
}

export function useResendVerification() {
  return useMutation({ mutationFn: () => api.post<{ sent: boolean; already_verified?: boolean }>("/api/auth/resend-verification") });
}

export function useForgotPassword() {
  return useMutation({ mutationFn: (email: string) => api.post<{ ok: boolean }>("/api/auth/forgot-password", { email }) });
}

export function useResetPassword() {
  return useMutation({ mutationFn: (input: { token: string; password: string }) => api.post<{ reset: boolean }>("/api/auth/reset-password", input) });
}

export function useSubmitFeedback() {
  return useMutation({ mutationFn: (input: { email?: string; message: string; page: string }) => api.post<{ ok: boolean }>("/api/feedback", input) });
}

export function trackEvent(name: string, path: string, props?: Record<string, unknown>) {
  void api.post<void>("/api/events", { name, path, props }).catch(() => undefined);
}

export function useLogout() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.post<Record<string, never>>("/api/auth/logout"),
    onSuccess: () => {
      qc.clear();
    },
  });
}

export function useUpdateMe() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (patch: {
      lichess_username?: string | null;
      chess_com_username?: string | null;
      time_classes?: string[];
    }) => api.patch<User>("/api/user/me", patch),
    onSuccess: (user) => {
      qc.setQueryData(qk.me, user);
      qc.invalidateQueries({ queryKey: ["games"] });
      qc.invalidateQueries({ queryKey: ["dashboard"] });
      qc.invalidateQueries({ queryKey: ["weaknesses"] });
    },
  });
}

export function useUploadProfileImage() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (form: FormData) => apiFetch<{ uploaded: boolean }>("/api/user/me/profile-image", { method: "PUT", body: form }),
    onSuccess: () => qc.invalidateQueries({ queryKey: qk.me }),
  });
}

export function useDeleteProfileImage() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.del<void>("/api/user/me/profile-image"),
    onSuccess: () => qc.invalidateQueries({ queryKey: qk.me }),
  });
}

export function useDeleteAccount() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (confirm: string) => api.del<{ deleted: boolean }>("/api/user/me", { confirm }),
    onSuccess: () => qc.clear(),
  });
}

// ---------------------------------------------------------------------------
// Games
// ---------------------------------------------------------------------------

export function useGames(params: GamesParams) {
  return useQuery({
    queryKey: qk.games(params),
    queryFn: () => api.get<Paginated<Game>>(`/api/games?${gamesQueryString(params)}`),
    placeholderData: keepPreviousData,
    refetchInterval: (query) => {
      const data = query.state.data as Paginated<Game> | undefined;
      const busy = data?.items.some(
        (g) => g.analysis_status === "pending" || g.analysis_status === "running",
      );
      return busy ? 5000 : false;
    },
  });
}

export function useGame(id: string | undefined, enabled = true) {
  return useQuery({
    queryKey: qk.game(id ?? ""),
    queryFn: () => api.get<GameDetail>(`/api/games/${id}`),
    enabled: Boolean(id) && enabled,
    // Poll every 5s while the analysis is still running (spec §5.3).
    refetchInterval: (query) => {
      const data = query.state.data as GameDetail | undefined;
      const status = data?.game.analysis_status;
      return status === "pending" || status === "running" ? 5000 : false;
    },
  });
}

export function useImportGames() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { source: Exclude<GameSource, "manual">; username: string }) =>
      api.post<{ queued: boolean }>("/api/games/import", input),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["games"] });
      qc.invalidateQueries({ queryKey: qk.me });
      qc.invalidateQueries({ queryKey: ["dashboard"] });
    },
  });
}

export function useGameExpansionRequests() {
  return useQuery({
    queryKey: ["gameExpansionRequests"],
    queryFn: () => api.get<{ items: GameExpansionRequest[] }>("/api/games/expansion-requests"),
  });
}

export function useRequestGameExpansion() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (source: Exclude<GameSource, "manual">) =>
      api.post<GameExpansionRequest>("/api/games/expansion-requests", { source }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["gameExpansionRequests"] }),
  });
}

export function useUploadPgn() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (pgn: string) =>
      api.post<{ imported: number; game_ids: string[] }>("/api/games/upload", { pgn }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["games"] });
      qc.invalidateQueries({ queryKey: ["dashboard"] });
    },
  });
}

export function useRetryAnalysis(gameId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.post<{ queued: boolean }>(`/api/games/${gameId}/retry`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: qk.game(gameId) });
      qc.invalidateQueries({ queryKey: ["games"] });
    },
  });
}

export function useRegenerateNarrative(gameId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () =>
      api.post<{ queued: boolean }>(`/api/games/${gameId}/regenerate-narrative`),
    onSuccess: () => qc.invalidateQueries({ queryKey: qk.game(gameId) }),
  });
}

// ---------------------------------------------------------------------------
// Dashboard
// ---------------------------------------------------------------------------

export function useDashboard(window: DashboardWindow = "30d") {
  return useQuery({
    queryKey: qk.dashboard(window),
    queryFn: () => api.get<Dashboard>(`/api/dashboard?window=${window}`),
    placeholderData: keepPreviousData,
  });
}

/** Full weakness profile (the dashboard shows only the top few). */
export function useWeaknesses(window: WeaknessWindowKey = "90d", category: WeaknessCategory = "all") {
  return useQuery({
    queryKey: qk.weaknesses(window, category),
    queryFn: async () => {
      const payload = await api.get<unknown>(`/api/weaknesses?window=${window}&category=${category}`);
      if (!isWeaknessProfile(payload)) {
        throw new Error("The weaknesses API returned an incompatible response. Restart the backend and retry.");
      }
      return payload;
    },
    placeholderData: keepPreviousData,
  });
}

function isWeaknessProfile(value: unknown): value is WeaknessProfile {
  if (!value || typeof value !== "object") return false;
  const profile = value as Partial<WeaknessProfile>;
  const windowInfo = profile.window;
  if (
    !windowInfo ||
    !["30d", "90d", "all"].includes(windowInfo.key) ||
    typeof windowInfo.gamesAnalyzed !== "number" ||
    !Number.isFinite(windowInfo.gamesAnalyzed) ||
    !Array.isArray(profile.weaknesses)
  ) return false;

  return profile.weaknesses.every((item) =>
    Boolean(item) &&
    typeof item.concept === "string" &&
    typeof item.label === "string" &&
    typeof item.category === "string" &&
    typeof item.estEloCost === "number" &&
    typeof item.momentCount === "number" &&
    typeof item.gamesAffected === "number",
  );
}

/** Every moment behind one weakness — the "see those 152 moments" drill-down. */
export function useWeaknessMoments(tag: string | undefined, limit = 50, offset = 0) {
  return useQuery({
    queryKey: [...qk.weaknessMoments(tag ?? ""), limit, offset] as const,
    enabled: Boolean(tag),
    queryFn: () =>
      api.get<WeaknessMoments>(
        `/api/weaknesses/${encodeURIComponent(tag ?? "")}/moments?limit=${limit}&offset=${offset}`,
      ),
  });
}

export function useConceptDetail(
  concept: string | undefined,
  filters: { window: WeaknessWindowKey; result: MomentResultFilter; phase: MomentPhaseFilter },
) {
  return useInfiniteQuery({
    queryKey: qk.conceptDetail(concept ?? "", filters.window, filters.result, filters.phase),
    enabled: Boolean(concept),
    initialPageParam: 0,
    queryFn: ({ pageParam }) => {
      const params = new URLSearchParams({
        window: filters.window,
        result: filters.result,
        phase: filters.phase,
        offset: String(pageParam),
        limit: "12",
      });
      return api.get<ConceptDetailResponse>(`/api/weaknesses/${encodeURIComponent(concept ?? "")}?${params}`);
    },
    getNextPageParam: (lastPage) =>
      lastPage.pageInfo.hasMore ? lastPage.pageInfo.offset + lastPage.pageInfo.limit : undefined,
    placeholderData: keepPreviousData,
  });
}

// ---------------------------------------------------------------------------
// Training
// ---------------------------------------------------------------------------

export function useTrainQueue(concept: string, count = 10, source: TrainSource = "db") {
  const pageParams = new URLSearchParams(typeof window === "undefined" ? "" : window.location.search);
  const concepts = pageParams.get("concepts");
  const moment = pageParams.get("moment");
  const requestedCount = Number(pageParams.get("count"));
  const effectiveCount = concepts && Number.isInteger(requestedCount) && requestedCount > 0 ? requestedCount : count;
  return useQuery({
    queryKey: qk.trainQueue(concept, effectiveCount, source, concepts, moment),
    queryFn: () => {
      const params = new URLSearchParams({ concept, count: String(effectiveCount), source });
      if (concepts) params.set("concepts", concepts);
      if (moment) params.set("moment", moment);
      return api.get<TrainQueue>(`/api/train/queue?${params.toString()}`);
    },
    staleTime: Infinity,
    retry: 1,
  });
}

export function useRecordAttempt() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { puzzle_id: string; concept: string; solved: boolean }) =>
      api.post<void>("/api/train/attempt", input),
    onSuccess: () => qc.invalidateQueries({ queryKey: qk.trainProgress }),
  });
}

export function useExplainPuzzle() {
  return useMutation({
    mutationFn: (input: { puzzle_id: string; played_uci?: string; move_index?: number }) =>
      api.post<{ explanation: string }>("/api/train/explain", input),
  });
}

export function useExplainGameMove() {
  return useMutation({
    mutationFn: (input: { game_id: string; ply: number }) =>
      api.post<{ explanation: string }>("/api/games/explain-move", input),
  });
}

export function useReportGameAnalysis() {
  return useMutation({
    mutationFn: (input: { game_id: string; ply: number; explanation: string; comments?: string; position_fen?: string; played_uci?: string }) =>
      api.post<{ ok: boolean }>("/api/games/report-analysis", input),
  });
}

export function useExplainPosition() {
  return useMutation({
    mutationFn: (input: { fen: string; played_uci: string }) =>
      api.post<{ explanation: string }>("/api/moves/explain", input),
  });
}

export function useGameMoveExplanation(gameId: string, ply: number, enabled = true) {
  return useQuery({
    queryKey: qk.gameMoveExplanation(gameId, ply),
    queryFn: () => api.post<{ explanation: string }>("/api/games/explain-move", { game_id: gameId, ply }),
    enabled: Boolean(gameId) && Number.isInteger(ply) && ply >= 0 && enabled,
    staleTime: Infinity,
    retry: false,
  });
}

export function useTrainProgress() {
  return useQuery({
    queryKey: qk.trainProgress,
    queryFn: () => api.get<ProgressRow[]>("/api/train/progress"),
    retry: false,
  });
}

// ---------------------------------------------------------------------------
// Engine (board explorer)
// ---------------------------------------------------------------------------

/** Live evaluation of one position. `null` fen keeps the query idle. */
export function useEngineEval(fen: string | null) {
  return useQuery({
    queryKey: qk.engineEval(fen ?? ""),
    queryFn: () => api.get<EngineEval>(`/api/engine/eval?fen=${encodeURIComponent(fen ?? "")}`),
    enabled: Boolean(fen),
    // A position's verdict never changes — cache it for the session.
    staleTime: Infinity,
    gcTime: 10 * 60_000,
    retry: false,
  });
}
