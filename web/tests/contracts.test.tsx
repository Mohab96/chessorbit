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

  it("useWeaknesses consumes the full profile envelope incl. the example moment", async () => {
    stubJson({
      window_days: 30,
      weaknesses: [
        {
          rank: 1,
          tag: "fork",
          label: "Fork",
          occurrences: 152,
          elo_cost: 124,
          description: "One move attacks two valuable pieces at the same time.",
          train_theme: "fork",
          example: {
            game_id: "686045e3-0225-443b-bc00-efe5f33f1bbb",
            opponent: "horihoron",
            result: "loss",
            player_color: "black",
            played_at: "2026-09-26T17:31:02Z",
            ply: 31,
            move_number: 16,
            side: "black",
            played_move_san: "axb5",
            best_move_san: "Qxe5",
            cp_loss: 1000,
            phase: "middlegame",
            title: "Missed Qxe5!",
            explanation:
              "You played axb5. Qxe5 was stronger — one move attacks two valuable pieces at the same time. Estimated cost: 10.0 pawns.",
            primary_tag: "fork",
          },
        },
      ],
    });

    const { result } = renderWithClient(() => useWeaknesses());
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data?.weaknesses[0].occurrences).toBe(152);
    expect(result.current.data?.weaknesses[0].example?.ply).toBe(31);
    expect(result.current.data?.weaknesses[0].example?.game_id).toBe(
      "686045e3-0225-443b-bc00-efe5f33f1bbb",
    );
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
});
