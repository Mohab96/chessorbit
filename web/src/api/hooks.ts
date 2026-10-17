/** TanStack Query hooks — the only way components talk to the API. */
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "./client";
import type {
  Dashboard,
  Game,
  GameDetail,
  GameSource,
  Moment,
  Paginated,
  ProgressRow,
  TrainQueue,
  User,
} from "./types";

export const qk = {
  me: ["me"] as const,
  games: (params: GamesParams) => ["games", params] as const,
  game: (id: string) => ["game", id] as const,
  dashboard: ["dashboard"] as const,
  trainQueue: (concept: string, count: number) => ["trainQueue", concept, count] as const,
  trainProgress: ["trainProgress"] as const,
  conceptMoment: (concept: string) => ["conceptMoment", concept] as const,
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

// ---------------------------------------------------------------------------
// Training
// ---------------------------------------------------------------------------

export function useTrainQueue(concept: string, count = 10) {
  return useQuery({
    queryKey: qk.trainQueue(concept, count),
    queryFn: () =>
      api.get<TrainQueue>(`/api/train/queue?concept=${encodeURIComponent(concept)}&count=${count}`),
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

/** Finds the user's most recent critical moment tagged with `concept`. */
export interface ConceptMomentHit {
  game: Game;
  moment: Moment;
}

export function useConceptMoment(concept: string | undefined) {
  return useQuery({
    queryKey: qk.conceptMoment(concept ?? ""),
    enabled: Boolean(concept) && concept !== "mixed",
    retry: false,
    staleTime: 5 * 60_000,
    queryFn: async (): Promise<ConceptMomentHit | null> => {
      const wanted = (concept ?? "").toLowerCase();
      const list = await api.get<Paginated<Game>>(
        `/api/games?${gamesQueryString({ per_page: 10, sort: "date_desc" })}`,
      );
      for (const game of list.items) {
        if (game.analysis_status !== "done") continue;
        let detail: GameDetail;
        try {
          detail = await api.get<GameDetail>(`/api/games/${game.id}`);
        } catch {
          continue;
        }
        const moment = detail.moments.find((m) => {
          const tags = [m.primary_tag, ...m.concept_tags].filter(Boolean) as string[];
          return tags.some((t) => t.toLowerCase() === wanted);
        });
        if (moment) return { game, moment };
      }
      return null;
    },
  });
}
