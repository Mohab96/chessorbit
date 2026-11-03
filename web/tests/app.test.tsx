/**
 * Page smoke tests — every route must render fully from mock data
 * (no backend, no network). Also covers the documentary state machine.
 */
import { describe, expect, it } from "vitest";
import { render, screen, act, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { App } from "../src/App";
import { ToastProvider } from "../src/components/Toast";
import { __setDataModeForTests } from "../src/api/dataSource";
import { mockDashboard } from "../src/api/mockData";

function renderApp(route: string) {
  __setDataModeForTests("mock");
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <MemoryRouter initialEntries={[route]}>
          <App />
        </MemoryRouter>
      </ToastProvider>
    </QueryClientProvider>,
  );
}

describe("pages render offline with mock data", () => {
  it("login page", async () => {
    renderApp("/login");
    expect(await screen.findByRole("heading", { name: "Log in" })).toBeTruthy();
    expect(screen.getAllByText(/Demo mode/i).length).toBeGreaterThan(0);
    // the split-screen pitch tells a new user what the app does
    expect(screen.getByText("Every game, reviewed")).toBeTruthy();
    expect(screen.getByText("Documentary mode")).toBeTruthy();
    expect(screen.getByText("Weaknesses become training")).toBeTruthy();
  });

  it("dashboard shows metrics, weakness profile and history", async () => {
    renderApp("/dashboard");
    expect(await screen.findByRole("heading", { name: "Dashboard" })).toBeTruthy();
    expect(await screen.findByText("Weakness profile")).toBeTruthy();
    expect((await screen.findAllByText("Pin")).length).toBeGreaterThan(0);
    expect(await screen.findByText("+38 est. ELO")).toBeTruthy();
    expect(await screen.findByText(/Your accuracy drops under 3 minutes/)).toBeTruthy();
    // the pattern deck leads with its strongest card: numbers + a drill
    expect(await screen.findByText("Under pressure")).toBeTruthy();
    expect(await screen.findByText("How to work on it")).toBeTruthy();
    expect(await screen.findByText("1 / 5")).toBeTruthy();
    // ...and cards swap one at a time, never as a wall of insights
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Next pattern" }));
    });
    expect(await screen.findByText(/64% as White, 41% as Black/)).toBeTruthy();
    expect(screen.queryByText("Under pressure")).toBeNull();
    // the third card is subtle by design: no stats, no "how to work on it"
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /Go to pattern 3:/ }));
    });
    expect(await screen.findByText("Your games have a danger window")).toBeTruthy();
    expect(screen.queryByText("How to work on it")).toBeNull();
    expect(screen.queryByRole("button", { name: /Train this pattern/ })).toBeNull();
    // weaknesses are capped at three and link to the full profile
    expect(screen.getAllByRole("button", { name: "Train" }).length).toBe(3);
    expect(await screen.findByText("View all")).toBeTruthy();
    expect(await screen.findByText(/View all 6 weaknesses/)).toBeTruthy();
    // history table contains the featured game's opponent
    expect((await screen.findAllByText("bob")).length).toBeGreaterThan(0);
  });

  it("weaknesses page prioritizes the biggest leak and expands ranked moments", async () => {
    renderApp("/weaknesses");
    expect(await screen.findByRole("heading", { name: "Weakness profile" })).toBeTruthy();
    expect(await screen.findByText("BIGGEST LEAK")).toBeTruthy();
    expect(await screen.findByText("+38 est. ELO")).toBeTruthy();
    expect(await screen.findByRole("link", { name: /See all 9 moments/ })).toBeTruthy();
    const expand = await screen.findByRole("button", { name: "Expand Rook activation weakness details" });
    await act(async () => fireEvent.click(expand));
    expect(await screen.findByText("WORST MOMENT")).toBeTruthy();
    const links = await screen.findAllByRole("link", { name: "Open in game →" });
    expect(links.some((a) => (a.getAttribute("href") ?? "").includes("?ply="))).toBe(true);
  });

  it("keeps the hero inside the currently selected category", async () => {
    renderApp("/weaknesses?window=90d&category=positional");
    expect(await screen.findByText("BIGGEST LEAK")).toBeTruthy();
    expect(await screen.findByRole("heading", { name: "Rook activation" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Positional" }).getAttribute("aria-pressed")).toBe("true");
  });

  it("concept detail shows primary-tag moments, breakdowns and filters", async () => {
    renderApp("/weaknesses/pin");
    expect(await screen.findByRole("heading", { name: "Pin" })).toBeTruthy();
    expect(await screen.findByText("9")).toBeTruthy();
    expect(await screen.findByText("When it happens")).toBeTruthy();
    expect(await screen.findByText("Which color")).toBeTruthy();
    expect((await screen.findAllByText("Rd8")).length).toBeGreaterThan(0);
    expect(await screen.findByRole("link", { name: "Drill 10 of your mistakes" })).toBeTruthy();
    const links = await screen.findAllByRole("link", { name: "Open in game" });
    expect(links.some((a) => (a.getAttribute("href") ?? "").includes("?ply="))).toBe(true);
    expect(await screen.findAllByRole("link", { name: "Practice this →" })).toHaveLength(9);
  });

  it("shows the filtered-empty state and can clear the filters", async () => {
    renderApp("/weaknesses/pin?window=90d&result=win&phase=opening");
    expect(await screen.findByText("No moments match these filters.")).toBeTruthy();
    expect(screen.getByText("9")).toBeTruthy(); // summary stays window-wide while the list is filtered
    await act(async () => fireEvent.click(screen.getByRole("button", { name: "Clear filters" })));
    expect(await screen.findAllByRole("link", { name: "Open in game" })).toHaveLength(9);
  });

  it("dashboard survives a fresh account with all-null metrics", async () => {
    // Replicates the live payload a just-registered user gets: no games means
    // null deltas, null phase accuracies, null ELO change, no weaknesses and
    // an empty pattern deck. This crashed with "Cannot read properties of null
    // (reading 'toFixed')" inside formatDelta before the guards were added.
    const saved = structuredClone(mockDashboard);
    mockDashboard.stats = {
      games_analyzed: 0,
      games_delta: 0,
      win_rate: 0,
      win_rate_delta: 0,
      avg_accuracy: null,
      accuracy_delta: null,
      elo_change: null,
    };
    mockDashboard.phase_accuracy = { opening: null, middlegame: null, endgame: null };
    mockDashboard.weaknesses = [];
    mockDashboard.patterns = [];
    try {
      renderApp("/dashboard");
      expect(await screen.findByRole("heading", { name: "Dashboard" })).toBeTruthy();
      expect(await screen.findByText("Connect your chess account")).toBeTruthy();
      expect(await screen.findByText(/Not enough analyzed moments yet/)).toBeTruthy();
      expect((await screen.findAllByText("—")).length).toBeGreaterThan(0);
      expect(screen.queryByText(/Something broke on this page/)).toBeNull();
    } finally {
      Object.assign(mockDashboard, saved);
    }
  });

  it("games page shows import forms and the history table", async () => {
    renderApp("/games");
    expect(await screen.findByRole("heading", { name: "Games" })).toBeTruthy();
    expect(await screen.findByText("Import games")).toBeTruthy();
    expect(await screen.findByText("Upload a PGN")).toBeTruthy();
    expect((await screen.findAllByText("Review")).length).toBeGreaterThan(0);
  });

  it("game review shows header, diagnosis, moments and eval curve", async () => {
    renderApp("/games/g1");
    expect(await screen.findByText(/bob vs You/)).toBeTruthy();
    expect(await screen.findByText(/Philidor Defence/)).toBeTruthy();
    expect(await screen.findByText("Game diagnosis")).toBeTruthy();
    // The diagnosis opens as a single paragraph — the eval curve stays in view.
    expect(screen.queryByText(/The turning point came when you pushed/)).toBeNull();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /Read more/ }));
    });
    expect(screen.getByText(/The turning point came when you pushed/)).toBeTruthy();
    expect(await screen.findByText("Key moments in this game")).toBeTruthy();
    expect(await screen.findByText("Missed Qd7!")).toBeTruthy();
    expect(await screen.findByText("Eval curve")).toBeTruthy();
    expect(await screen.findByText(/Watch documentary/)).toBeTruthy();
    // Key moments is the single home for this game's decisive mistakes now — the
    // old "Your mistakes in this game" block duplicated it and is gone.
    expect(screen.queryByText("Your mistakes in this game")).toBeNull();
    expect(screen.queryByText("Concepts in this game")).toBeNull();
    // The documentary commentary is documentary-only: the review stays a summary.
    expect(screen.queryByText("Commentary")).toBeNull();
    expect(screen.queryByText(/left holding the door by itself/)).toBeNull();
    expect(screen.queryByText(/in one shrug/)).toBeNull();
  });

  it("game review deep link ?ply=23 lands on that moment", async () => {
    renderApp("/games/g1?ply=23");
    expect(await screen.findByText(/bob vs You/)).toBeTruthy();
    // The board banner frames move 12 at the deep-linked position.
    expect((await screen.findAllByText(/Move 12: you played/)).length).toBe(1);
  });

  it("game review paints the eval bar and the blunder badge on the moved piece", async () => {
    renderApp("/games/g1?ply=24");
    expect(await screen.findByText(/bob vs You/)).toBeTruthy();
    // Vertical eval bar beside the board, labelled from the user's (Black) side.
    expect(await screen.findByRole("meter", { name: "Evaluation" })).toBeTruthy();
    expect(screen.getByTestId("eval-bar-label").textContent).toBe("-7.0");
    // Move 12 ...Rd8 (ply 23, 380 cp lost) is a blunder: ?? rides on d8.
    const badge = await screen.findByTestId("badge-d8");
    expect(badge.textContent).toBe("??");
  });

  it("the board accepts moves and explores a new line with live engine evals", async () => {
    const { container } = renderApp("/games/g1");
    expect(await screen.findByText(/bob vs You/)).toBeTruthy();
    const square = (name: string) => {
      const el = container.querySelector(`[data-square="${name}"]`);
      if (!el) throw new Error(`square ${name} not rendered`);
      return el as HTMLElement;
    };

    // Play 1.e4 — a line of our own, branched from the start position.
    fireEvent.click(square("e2"));
    fireEvent.click(square("e4"));
    expect(await screen.findByText("Exploring a new line")).toBeTruthy();

    // The explored move gets a live engine verdict stamped on its square.
    const badge = await screen.findByTestId("badge-e4", {}, { timeout: 3000 });
    expect(["★", "✓", "?!", "?", "??"]).toContain(badge.textContent);
    await waitFor(() => expect(screen.getByTestId("eval-bar-label").textContent).not.toBe("…"), {
      timeout: 3000,
    });

    // Back to the game drops the line and its annotations.
    fireEvent.click(screen.getByRole("button", { name: /Back to game/ }));
    await waitFor(() => expect(screen.queryByText("Exploring a new line")).toBeNull());
    expect(screen.queryByTestId("badge-e4")).toBeNull();
  });

  it("pending game shows the analyzing state", async () => {
    renderApp("/games/g5");
    expect(await screen.findByText(/Analyzing…/)).toBeTruthy();
  });

  it("failed game shows the retry state", async () => {
    renderApp("/games/g4");
    expect(await screen.findByText("Analysis failed")).toBeTruthy();
    expect(await screen.findByRole("button", { name: /Retry analysis/ })).toBeTruthy();
  });

  it("train queue renders the first puzzle", async () => {
    renderApp("/train?concept=fork");
    expect(await screen.findByText("Find the best move — White to play")).toBeTruthy();
    expect(await screen.findByText(/Puzzle 1 of 10/)).toBeTruthy();
    // neutral provenance for curated puzzles — no third-party branding
    expect(await screen.findByText(/Curated puzzles, filtered near your rating/)).toBeTruthy();
    expect(screen.queryByText(/Lichess/)).toBeNull();
    // the session panel mirrors the board and explains the concept being trained
    expect(await screen.findByText("This session")).toBeTruthy();
    expect(await screen.findByText("Your move — find the best continuation.")).toBeTruthy();
    expect(await screen.findByRole("heading", { name: /^About / })).toBeTruthy();
    // the user has moments for this concept, so the source switch is offered
    expect(await screen.findByRole("button", { name: "Your moments (5)" })).toBeTruthy();
    expect(await screen.findByRole("button", { name: "Curated puzzles" })).toBeTruthy();
    // every board carries the eval bar — the puzzle gets a live score too
    await waitFor(() => expect(screen.getByTestId("eval-bar-label").textContent).not.toBe("…"), {
      timeout: 3000,
    });
  });

  it("train page can draw from the user's own moments", async () => {
    renderApp("/train?concept=pin&source=moments");
    expect(
      await screen.findByText(/Straight from your games — the exact moments you misplayed/),
    ).toBeTruthy();
    expect(await screen.findByRole("button", { name: "Your moments (9)" })).toBeTruthy();
    expect(await screen.findByText("Find the best move — Black to play")).toBeTruthy();
  });

  it("settings renders account fields", async () => {
    renderApp("/settings");
    expect(await screen.findByText("Chess accounts")).toBeTruthy();
    expect(await screen.findByText(/Signed in as you@example.com/)).toBeTruthy();
    expect(await screen.findByText("Danger zone")).toBeTruthy();
  });

  it("train summary without session state shows an empty state", async () => {
    renderApp("/train/summary");
    expect(await screen.findByText("No session data")).toBeTruthy();
  });
});

describe("documentary playback", () => {
  it("pauses at a critical moment when playback reaches it, and Continue resumes", async () => {
    renderApp("/games/g1/documentary");
    expect(await screen.findByText("Documentary mode")).toBeTruthy();
    // the eval bar is part of every board surface, documentary included
    expect(await screen.findByRole("meter", { name: "Evaluation" })).toBeTruthy();

    // Scrub to just before 9...b5 (ply 17) — the first critical moment.
    const scrubber = await screen.findByLabelText("Documentary progress");
    await act(async () => {
      fireEvent.change(scrubber, { target: { value: "17" } });
    });

    expect(await screen.findByText(/Critical moment — Move 9/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Continue" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Train this" })).toBeTruthy();
    // the moment explanation mentions the best move (arrow target)
    expect(screen.getAllByText(/Be7/).length).toBeGreaterThan(0);
    // the paused card tells the story of the moment — documentary only
    expect(screen.getByText("Commentary")).toBeTruthy();
    expect(screen.getByText(/left holding the door by itself/)).toBeTruthy();
    // 9...b5 is not on the board yet — its verdict badge must not be visible
    expect(screen.queryByTestId("badge-b5")).toBeNull();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    });
    expect(screen.queryByText(/Critical moment — Move 9/)).toBeNull();
    // ...now the move has played and its verdict appears (9...b5, 160 cp → ?)
    expect((await screen.findByTestId("badge-b5")).textContent).toBe("?");
  }, 30000);

  it("renders the end screen with the weakness-profile CTA", async () => {
    renderApp("/games/g1/documentary");
    const scrubber = (await screen.findByLabelText("Documentary progress")) as HTMLInputElement;
    // Jump to the final position — the end screen appears shortly after.
    await act(async () => {
      fireEvent.change(scrubber, { target: { value: scrubber.max } });
    });
    expect(
      await screen.findByRole("button", { name: /See your weakness profile/ }, { timeout: 4000 }),
    ).toBeTruthy();
  }, 30000);

  it("scrubbing onto a moment while paused surfaces its card", async () => {
    renderApp("/games/g1/documentary");
    expect(await screen.findByText("Documentary mode")).toBeTruthy();

    // Pause first: the playback loop can no longer auto-pause, so the seek
    // itself must show the moment card.
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Pause" }));
    });
    const scrubber = await screen.findByLabelText("Documentary progress");
    await act(async () => {
      fireEvent.change(scrubber, { target: { value: "17" } });
    });

    expect(await screen.findByText(/Critical moment — Move 9/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Continue" })).toBeTruthy();
  }, 30000);

  it("Escape quits documentary mode back to the review", async () => {
    renderApp("/games/g1/documentary");
    expect(await screen.findByText("Documentary mode")).toBeTruthy();

    await act(async () => {
      fireEvent.keyDown(window, { key: "Escape" });
    });

    // Back on the review page, film left behind.
    expect(await screen.findByText("Game diagnosis")).toBeTruthy();
    expect(screen.queryByText("Documentary mode")).toBeNull();
  }, 30000);

  it("skip-to-next-moment lands paused on the first critical moment", async () => {
    renderApp("/games/g1/documentary");
    expect(await screen.findByText("Documentary mode")).toBeTruthy();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Skip to next moment" }));
    });

    expect(await screen.findByText(/Critical moment — Move 9/)).toBeTruthy();
    // The footer play control doubles as "continue" while paused at a moment.
    const continueBtn = screen.getByRole("button", { name: "Continue playback" });
    await act(async () => {
      fireEvent.click(continueBtn);
    });
    expect(screen.queryByText(/Critical moment — Move 9/)).toBeNull();
  }, 30000);
});
