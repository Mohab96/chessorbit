/** TanStack Query hooks — the only way components talk to the API. */
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "./client";
import type {
  Dashboard,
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
} from "./types";

export const qk = {
  me: ["me"] as const,
  games: (params: GamesParams) => ["games", params] as const,
  game: (id: string) => ["game", id] as const,
  dashboard: ["dashboard"] as const,
  trainQueue: (concept: string, count: number, source: TrainSource) =>
    ["trainQueue", concept, count, source] as const,
  trainProgress: ["trainProgress"] as const,
  weaknesses: ["weaknesses"] as const,
  weaknessMoments: (tag: string) => ["weaknessMoments", tag] as const,
  engineEval: (fen: string) => ["engineEval", fen] as const,
};

export interface GamesParams {
  page?: number;
  per_page?: number;
  sort?: "date_desc" | "date_asc" | "accuracy_desc" | "accuracy_asc";
  result?: string;
  status?: string;
}

function gamesQueryString(params: GamesParams): string {
  const qs = new URLSearchParams();
  qs.set("page", String(params.page ?? 1));
  qs.set("per_page", String(params.per_page ?? 20));
  qs.set("sort", params.sort ?? "date_desc");
  if (params.result) qs.set("result", params.result);
  if (params.status) qs.set("status", params.status);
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
    mutationFn: (creds: { email: string; password: string }) =>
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
    onSuccess: (user) => qc.setQueryData(qk.me, user),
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
      qc.invalidateQueries({ queryKey: qk.dashboard });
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
      qc.invalidateQueries({ queryKey: qk.dashboard });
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

export function useDashboard() {
  return useQuery({
    queryKey: qk.dashboard,
    queryFn: () => api.get<Dashboard>("/api/dashboard"),
  });
}

/** Full weakness profile (the dashboard shows only the top few). */
export function useWeaknesses() {
  return useQuery({
    queryKey: qk.weaknesses,
    queryFn: () => api.get<WeaknessProfile>("/api/weaknesses"),
  });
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

// ---------------------------------------------------------------------------
// Training
// ---------------------------------------------------------------------------

export function useTrainQueue(concept: string, count = 10, source: TrainSource = "db") {
  return useQuery({
    queryKey: qk.trainQueue(concept, count, source),
    queryFn: () =>
      api.get<TrainQueue>(
        `/api/train/queue?concept=${encodeURIComponent(concept)}&count=${count}&source=${source}`,
      ),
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
