import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { mockWeaknessProfile } from "../src/api/mockData";
import type { WeaknessProfile } from "../src/api/types";

const state = vi.hoisted(() => ({ result: undefined as unknown as Record<string, unknown> }));
vi.mock("../src/api/hooks", () => ({ useWeaknesses: () => state.result }));

import { WeaknessesPage } from "../src/pages/Weaknesses";

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/weaknesses?window=90d&category=all"]}>
      <WeaknessesPage />
    </MemoryRouter>,
  );
}

function response(overrides: Partial<WeaknessProfile> = {}) {
  return { ...mockWeaknessProfile, ...overrides };
}

beforeEach(() => {
  state.result = {
    data: response(),
    isLoading: false,
    isError: false,
    isFetching: false,
    error: null,
    refetch: vi.fn(),
  };
});

describe("WeaknessesPage", () => {
  it("shows the current view's hero and rows collapsed until expanded", () => {
    renderPage();
    expect(screen.getByText("BIGGEST LEAK")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Pin" })).toBeTruthy();
    const row = screen.getByRole("button", { name: "Expand Rook activation weakness details" });
    expect(row.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(row);
    expect(row.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getAllByText("WORST MOMENT").length).toBeGreaterThan(0);
  });

  it("shows profile distributions and successful concepts separately from weaknesses", () => {
    renderPage();
    expect(screen.getByRole("img", { name: /Mistakes by category:/ })).toBeTruthy();
    expect(screen.getByRole("img", { name: /Strengths by concept:/ })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Strengths" })).toBeTruthy();
    expect(screen.getByText("6 successes")).toBeTruthy();
  });

  it("renders loading and retryable error states", () => {
    state.result = { isLoading: true, isError: false, data: undefined, isFetching: true, refetch: vi.fn() };
    const { rerender } = renderPage();
    expect(screen.getByLabelText("Loading weakness profile")).toBeTruthy();
    state.result = { isLoading: false, isError: true, data: undefined, isFetching: false, error: new Error("offline"), refetch: vi.fn() };
    rerender(<MemoryRouter initialEntries={["/weaknesses"]}><WeaknessesPage /></MemoryRouter>);
    expect(screen.getByText("Couldn’t load your weaknesses")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Retry" })).toBeTruthy();
  });

  it("distinguishes no analyzed games, filtered-empty, and small-sample states", () => {
    state.result = { data: response({ window: { ...mockWeaknessProfile.window, gamesAnalyzed: 0 }, weaknesses: [] }), isLoading: false, isError: false, isFetching: false, refetch: vi.fn() };
    const { rerender } = renderPage();
    expect(screen.getByText(/Import and analyze some games/)).toBeTruthy();

    state.result = { data: response({ window: { ...mockWeaknessProfile.window, gamesAnalyzed: 8 }, weaknesses: [] }), isLoading: false, isError: false, isFetching: false, refetch: vi.fn() };
    rerender(<MemoryRouter key="opening" initialEntries={["/weaknesses?window=90d&category=opening"]}><WeaknessesPage /></MemoryRouter>);
    expect(screen.getByText("No opening weaknesses in this period.")).toBeTruthy();

    state.result = { data: response({ window: { ...mockWeaknessProfile.window, gamesAnalyzed: 8 } }), isLoading: false, isError: false, isFetching: false, refetch: vi.fn() };
    rerender(<MemoryRouter key="small" initialEntries={["/weaknesses"]}><WeaknessesPage /></MemoryRouter>);
    expect(screen.getByText(/Based on only 8 games\. Patterns get reliable after about 20\./)).toBeTruthy();
  });
});
