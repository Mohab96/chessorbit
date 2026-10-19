/**
 * PuzzleBoard behavior (spec §12): the user answers only at their indexed
 * moves; a correct move advances the line and reports success, while legal but
 * wrong moves flash and consume the single retry before "Show solution"
 * auto-plays the rest and reports a failure.
 */
import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { PuzzleBoard } from "../src/components/PuzzleBoard";
import type { Puzzle } from "../src/api/types";

// White to play: the rook on a1 is the only piece that can move to a8, where
// it delivers back-rank mate. The solver must play a1a8.
function makePuzzle(overrides: Partial<Puzzle> = {}): Puzzle {
  return {
    id: "test1",
    fen: "6k1/5ppp/8/8/8/8/5PPP/R5K1 w - - 0 1",
    solution_uci: ["a1a8"],
    rating: 1200,
    themes: ["backRankMate"],
    user_moves: [0],
    ...overrides,
  };
}

function renderBoard(puzzle: Puzzle) {
  const onResult = vi.fn();
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  });
  const utils = render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <PuzzleBoard puzzle={puzzle} onResult={onResult} />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  const square = (name: string): HTMLElement => {
    const el = utils.container.querySelector(`[data-square="${name}"]`);
    if (!el) throw new Error(`square ${name} not rendered`);
    return el as HTMLElement;
  };
  return { onResult, square };
}

describe("PuzzleBoard", () => {
  it("a correct move advances the line and reports success", async () => {
    const { onResult, square } = renderBoard(makePuzzle());

    expect(screen.getByText(/Find the best move — White to play/)).toBeTruthy();

    fireEvent.click(square("a1"));
    fireEvent.click(square("a8"));

    await waitFor(() => expect(onResult).toHaveBeenCalledWith(true));
    expect(screen.getByText("Solved! 🎉")).toBeTruthy();
    // db puzzles get neutral provenance — no third-party branding
    expect(screen.getByText(/A fresh position matched to your rating/)).toBeTruthy();
    expect(screen.queryByText(/Lichess/)).toBeNull();
  });

  it("moment puzzles link back to the exact position in the user's game", async () => {
    const { onResult, square } = renderBoard(
      makePuzzle({
        id: "moment:g1:23",
        themes: ["pin"],
        appeared_in: {
          game_id: "g1",
          opponent: "bob",
          result: "loss",
          move_number: 12,
          ply: 23,
          played_move_san: "Rd8",
          best_move_san: "a6",
          cp_loss: 380,
          title: "Pin: Rd8",
        },
      }),
    );

    fireEvent.click(square("a1"));
    fireEvent.click(square("a8"));

    await waitFor(() => expect(onResult).toHaveBeenCalledWith(true));
    expect(screen.getByText("This one came from your game")).toBeTruthy();
    expect(screen.getByText(/vs bob — move 12/)).toBeTruthy();
    const open = screen.getByRole("link", { name: "Open in game →" });
    expect(open.getAttribute("href")).toBe("/games/g1?ply=23");
  });

  it("legal but wrong moves consume the retry and then show the solution", async () => {
    const { onResult, square } = renderBoard(makePuzzle());

    // a1-a2 is legal but not the solution.
    fireEvent.click(square("a1"));
    fireEvent.click(square("a2"));
    await screen.findByText(/one retry left/);

    // Second wrong attempt: a1-a3. The rook is still on a1, so a2 is empty.
    fireEvent.click(square("a1"));
    fireEvent.click(square("a3"));
    await screen.findByText(/out of retries/);

    fireEvent.click(screen.getByRole("button", { name: "Show solution" }));

    // The line auto-plays after ~900 ms, then the board reports a failure.
    await waitFor(() => expect(onResult).toHaveBeenCalledWith(false), { timeout: 3000 });
    expect(screen.getAllByText(/Solution shown/).length).toBeGreaterThan(0);
  });
});
