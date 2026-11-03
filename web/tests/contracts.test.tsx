/**
 * Wire-contract regression tests.
 *
 * The page smoke tests run entirely in mock mode, so they can only prove the
 * app agrees with its own mocks — not with the Go API. These tests replay the
 * exact payload envelopes captured from the running backend through the real
 * hooks, so frontend/backend contract drift fails fast.
 *
 * Regression origin: `/api/games` returned `{games, total}` while the hooks
 * expected `{items, ...}`, crashing the dashboard with
 * "Cannot read properties of undefined (reading 'some')" inside the
 * `refetchInterval` callback of `useGames`.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { renderHook, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  useDashboard,
  useGames,
  useTrainProgress,
  useTrainQueue,
  useWeaknesses,
  useWeaknessMoments,
  useConceptDetail,
} from "../src/api/hooks";
import { __setDataModeForTests } from "../src/api/dataSource";

function stubJson(payload: unknown) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify(payload), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
    ),
  );
}

function renderWithClient<T>(hook: () => T) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return renderHook(hook, {
    wrapper: ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  });
}

beforeEach(() => {
  __setDataModeForTests("live");
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("API wire contracts (captured from the real Go backend)", () => {
  it("useGames consumes the {items,total,page,per_page} envelope", async () => {
    stubJson({
      items: [
        {
          id: "73b93d83-e2d1-4684-b4bc-eab47063cf1e",
          source: "manual",
          result: "win",
          player_color: "white",
          opponent_username: "Unknown",
          user_rating: null,
          opponent_rating: null,
          opening_name: "Italian Game",
          eco_code: "C50",
          time_class: "blitz",
          time_control: "600+0",
          played_at: "2026-10-10T12:00:00Z",
          num_moves: 33,
          analysis_status: "done",
          analysis_error: null,
          user_accuracy: 97.18,
          acc_opening: 99.1,
          acc_middlegame: 96.4,
          acc_endgame: null,
          primary_tag: "hanging piece",
        },
      ],
      total: 1,
      page: 1,
      per_page: 10,
    });

    const { result } = renderWithClient(() => useGames({ page: 1, per_page: 10 }));
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data?.items).toHaveLength(1);
    expect(result.current.data?.page).toBe(1);
    expect(result.current.data?.per_page).toBe(10);
  });

  it("useTrainProgress consumes the bare-array progress envelope", async () => {
    stubJson([
      {
        concept: "hanging piece",
        label: "Hanging piece",
        attempts: 12,
        solved: 9,
        solve_rate: 75,
        trend: 8,
        previous_rate: 67,
      },
    ]);

    const { result } = renderWithClient(() => useTrainProgress());
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(Array.isArray(result.current.data)).toBe(true);
    expect(result.current.data?.[0].solve_rate).toBe(75);
  });

  it("useDashboard tolerates null deltas and a missing endgame phase", async () => {
    stubJson({
      window_days: 30,
      stats: {
        games_analyzed: 3,
        games_delta: 3,
        win_rate: 70,
        win_rate_delta: 70,
        avg_accuracy: null,
        accuracy_delta: null,
        elo_change: null,
      },
      weaknesses: [],
      phase_accuracy: { opening: 90.6, middlegame: 99.8, endgame: null },
      patterns: [
        {
          kind: "danger_window",
          headline: "Your games have a danger window",
          finding: "Your serious mistakes cluster in moves 21–30.",
        },
      ],
    });

    const { result } = renderWithClient(() => useDashboard());
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data?.stats.avg_accuracy).toBeNull();
    expect(result.current.data?.stats.accuracy_delta).toBeNull();
    expect(result.current.data?.stats.elo_change).toBeNull();
    expect(result.current.data?.phase_accuracy.endgame).toBeNull();
    expect(result.current.data?.stats.win_rate).toBe(70);
    // the deck tolerates cards without evidence, action or CTA
    expect(result.current.data?.patterns[0].evidence).toBeUndefined();
  });

  it("useWeaknesses consumes the filtered primary-tag profile envelope", async () => {
    stubJson({
      window: { key: "90d", from: "2026-08-05T00:00:00Z", to: "2026-11-03T00:00:00Z", gamesAnalyzed: 12 },
      weaknesses: [
        {
          concept: "fork",
          label: "Fork",
          category: "tactical",
          description: "One move attacks two valuable pieces at once.",
          rank: 1,
          estEloCost: 124,
          impactRelative: 1,
          momentCount: 152,
          gamesAffected: 18,
          trend: null,
          solve: null,
          worstMoment: {
            id: "m_123",
            gameId: "686045e3-0225-443b-bc00-efe5f33f1bbb",
            ply: 31,
            moveNumber: 16,
            userColor: "black",
            opponent: { name: "horihoron", rating: 1231 },
            result: "loss",
            playedAt: "2026-09-26T17:31:02Z",
            phase: "middlegame",
            fenBefore: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
            playedSan: "axb5",
            playedUci: "a7b5",
            bestSan: "Qxe5",
            bestUci: "d6e5",
            swing: { kind: "mate", movesToMate: 3 },
            primaryTag: "fork",
            tags: ["fork"],
          },
        },
      ],
    });

    const { result } = renderWithClient(() => useWeaknesses("90d", "all"));
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data?.window.gamesAnalyzed).toBe(12);
    expect(result.current.data?.weaknesses[0].momentCount).toBe(152);
    expect(result.current.data?.weaknesses[0].worstMoment?.ply).toBe(31);
    expect(result.current.data?.weaknesses[0].worstMoment?.swing).toEqual({ kind: "mate", movesToMate: 3 });
    expect(result.current.data?.weaknesses[0].worstMoment?.gameId).toBe(
      "686045e3-0225-443b-bc00-efe5f33f1bbb",
    );
  });

  it("rejects a legacy weaknesses payload with a clear API-version error", async () => {
    stubJson({ window_days: 30, weaknesses: [] });
    const { result } = renderWithClient(() => useWeaknesses());
    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.error?.message).toMatch(/incompatible response/i);
  });

  it("useWeaknessMoments consumes the moment drill-down envelope", async () => {
    stubJson({
      tag: "fork",
      label: "Fork",
      description: "One move attacks two valuable pieces at the same time.",
      total: 152,
      items: [
        {
          game_id: "cf7f9de4-ca9a-42bd-b71a-d00ee5b9474c",
          opponent: "kengupich",
          result: "loss",
          player_color: "black",
          played_at: "2026-09-25T23:17:42Z",
          ply: 47,
          move_number: 24,
          side: "black",
          played_move_san: "Bxa1",
          best_move_san: "Qg5",
          cp_loss: 1000,
          phase: "middlegame",
          title: "Missed Qg5!",
          explanation:
            "You played Bxa1. Qg5 was stronger — one move attacks two valuable pieces at the same time. Estimated cost: 10.0 pawns.",
          primary_tag: "fork",
        },
      ],
    });

    const { result } = renderWithClient(() => useWeaknessMoments("fork", 3, 0));
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data?.tag).toBe("fork");
    expect(result.current.data?.total).toBe(152);
    expect(result.current.data?.items[0].played_move_san).toBe("Bxa1");
  });

  it("useConceptDetail requests the filtered paginated endpoint", async () => {
    stubJson({
      concept: { slug: "fork", label: "Fork", category: "tactical", description: "A fork." },
      window: { key: "90d", from: "2026-08-05T00:00:00Z", to: "2026-11-03T00:00:00Z" },
      summary: {
        momentCount: 1, gamesAffected: 1, estEloCost: 5, solve: null,
        byPhase: { opening: 0, middlegame: 1, endgame: 0 }, byColor: { white: 0, black: 1 },
      },
      moments: [],
      pageInfo: { offset: 0, limit: 12, totalMatching: 0, hasMore: false },
    });
    const { result } = renderWithClient(() => useConceptDetail("fork", { window: "90d", result: "loss", phase: "middlegame" }));
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data?.pages[0].summary.momentCount).toBe(1);
    const request = vi.mocked(fetch).mock.calls[0][0];
    expect(String(request)).toContain("/api/weaknesses/fork?");
    expect(String(request)).toContain("result=loss");
    expect(String(request)).toContain("phase=middlegame");
  });

  it("useTrainQueue consumes source, moments_available and moment provenance", async () => {
    stubJson({
      concept: "fork",
      source: "moments",
      moments_available: 152,
      puzzles: [
        {
          id: "moment:08c2c3a7-aa3f-4428-8540-afcbd84be390:60",
          fen: "2r3k1/6pp/3R1p2/1p2p1N1/2b1P3/P3P2P/1P4P1/3R3K w - - 0 31",
          solution_uci: ["d6d8"],
          rating: 1261,
          themes: ["missed mate", "fork", "king safety"],
          user_moves: [0],
          appeared_in: {
            game_id: "08c2c3a7-aa3f-4428-8540-afcbd84be390",
            opponent: "PathanTalha",
            result: "draw",
            move_number: 31,
            ply: 60,
            played_move_san: "Nf3",
            best_move_san: "Rd8+",
            cp_loss: 1000,
            title: "Missed mate in 2!",
          },
        },
      ],
    });

    const { result } = renderWithClient(() => useTrainQueue("fork", 3, "moments"));
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data?.source).toBe("moments");
    expect(result.current.data?.moments_available).toBe(152);
    expect(result.current.data?.puzzles[0].appeared_in?.game_id).toBe(
      "08c2c3a7-aa3f-4428-8540-afcbd84be390",
    );
    expect(result.current.data?.puzzles[0].appeared_in?.ply).toBe(60);
  });

  it("useTrainQueue requests a single position by moment id", async () => {
    stubJson({ concept: "fork", source: "moments", moments_available: 1, puzzles: [] });
    const previousURL = `${window.location.pathname}${window.location.search}`;
    window.history.replaceState({}, "", "/train?moment=moment-123");

    const { result } = renderWithClient(() => useTrainQueue("fork", 10, "moments"));
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(String(vi.mocked(fetch).mock.calls[0][0])).toContain("moment=moment-123");
    window.history.replaceState({}, "", previousURL);
  });
});
