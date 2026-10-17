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
import { useDashboard, useGames, useTrainProgress } from "../src/api/hooks";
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
      pattern: null,
    });

    const { result } = renderWithClient(() => useDashboard());
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data?.stats.avg_accuracy).toBeNull();
    expect(result.current.data?.stats.accuracy_delta).toBeNull();
    expect(result.current.data?.stats.elo_change).toBeNull();
    expect(result.current.data?.phase_accuracy.endgame).toBeNull();
    expect(result.current.data?.stats.win_rate).toBe(70);
  });
});
