import { describe, expect, it } from "vitest";
import { breakdownPercentages, formatOpponent, formatSwing, formatWeaknessDate } from "../src/lib/weaknessFormat";

describe("weakness formatting", () => {
  it("formats centipawn and mate swings without displaying the mate sentinel", () => {
    expect(formatSwing({ kind: "cp", pawns: -2.4 })).toBe("−2.4 pawns");
    expect(formatSwing({ kind: "cp", pawns: 1.2 })).toBe("1.2 pawns");
    expect(formatSwing({ kind: "mate", movesToMate: 3 })).toBe("Missed mate in 3");
    expect(formatSwing({ kind: "cp", pawns: -9.9 })).not.toContain("10.0");
    expect(formatSwing({ kind: "cp", pawns: 10 })).toBe("9.9 pawns");
  });

  it("uses Anonymous for missing names and omits the year for current dates", () => {
    expect(formatOpponent({ name: null, rating: 1400 })).toBe("Anonymous");
    expect(formatOpponent({ name: "player", rating: null })).toBe("player");
    expect(formatWeaknessDate("2026-09-26T18:02:00Z", new Date("2026-11-03T00:00:00Z"))).toBe("Sep 26");
    expect(formatWeaknessDate("2025-09-26T18:02:00Z", new Date("2026-11-03T00:00:00Z"))).toBe("Sep 26, 2025");
  });

  it("rounds breakdown percentages to a 100 percent total with largest remainders", () => {
    expect(breakdownPercentages([1, 1, 1])).toEqual([34, 33, 33]);
    expect(breakdownPercentages([0, 0, 0])).toEqual([0, 0, 0]);
    expect(breakdownPercentages([2, 3, 5]).reduce((sum, value) => sum + value, 0)).toBe(100);
  });
});
