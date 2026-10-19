/**
 * Feature tests for the annotation layer: the ??/?/?! /✓/★ badge stamped on
 * the piece that just moved, and the eval-bar math behind it.
 */
import { describe, expect, it } from "vitest";
import type { MoveEval } from "../src/api/types";
import { cpLossBetween, moverOfPly, positionEvalWhite, whiteWinPercent } from "../src/lib/chess";
import { lastMoveCpLoss, type ExploreLine } from "../src/lib/exploration";
import { classifyCpLoss } from "../src/lib/moveQuality";

describe("classifyCpLoss", () => {
  it("maps centipawn loss to the chess annotation glyphs", () => {
    expect(classifyCpLoss(null)).toBeNull();
    expect(classifyCpLoss(0)?.glyph).toBe("★");
    expect(classifyCpLoss(0)?.label).toBe("Best move");
    expect(classifyCpLoss(49)?.glyph).toBe("✓");
    expect(classifyCpLoss(50)?.glyph).toBe("?!");
    expect(classifyCpLoss(99)?.glyph).toBe("?!");
    expect(classifyCpLoss(100)?.glyph).toBe("?");
    expect(classifyCpLoss(299)?.glyph).toBe("?");
    expect(classifyCpLoss(300)?.glyph).toBe("??");
    expect(classifyCpLoss(1000)?.glyph).toBe("??");
  });

  it("keeps the ? bar aligned with the analysis pipeline's critical-moment threshold", () => {
    // 100 cp is CriticalCPThreshold: anything that earns a ? earns a moment card.
    expect(classifyCpLoss(100)?.kind).toBe("mistake");
    expect(classifyCpLoss(99)?.kind).toBe("inaccuracy");
  });
});

function ev(ply: number, before: number, after: number | undefined, cpLoss: number): MoveEval {
  return {
    ply,
    move_san: ply % 2 === 0 ? "e4" : "e5",
    side: ply % 2 === 0 ? "white" : "black",
    eval_white: before,
    eval_white_after: after,
    cp_loss: cpLoss,
    phase: "middlegame",
    accuracy: 100,
  };
}

describe("positionEvalWhite", () => {
  const evals = [ev(0, 25, 30, 0), ev(1, 30, 10, 20)];

  it("reads the eval of the position after N plies", () => {
    expect(positionEvalWhite(evals, 0)).toBe(25);
    expect(positionEvalWhite(evals, 1)).toBe(30);
    expect(positionEvalWhite(evals, 2)).toBe(10);
  });

  it("handles empty payloads and legacy rows without eval_white_after", () => {
    expect(positionEvalWhite([], 3)).toBeNull();
    expect(positionEvalWhite([ev(0, 25, undefined, 0)], 1)).toBe(25);
  });
});

describe("lastMoveCpLoss / cpLossBetween", () => {
  it("computes cp loss from White-POV evals for either mover", () => {
    expect(cpLossBetween(20, -180, true)).toBe(200);
    expect(cpLossBetween(100, 400, false)).toBe(300);
    // improving move -> no negative losses
    expect(cpLossBetween(100, 300, true)).toBe(0);
    // mate swings saturate at the backend's cap
    expect(cpLossBetween(300, -9990, true)).toBe(1000);
    expect(cpLossBetween(null, 0, true)).toBeNull();
  });

  it("scores the last explored move of a line", () => {
    const line: ExploreLine = {
      basePly: 0,
      baseFen: "start",
      baseEvalWhite: 20,
      moves: [
        { san: "e4", from: "e2", to: "e4", fenAfter: "f1", evalWhiteAfter: -180 },
        { san: "e5", from: "e7", to: "e5", fenAfter: "f2", evalWhiteAfter: -160 },
      ],
    };
    // black's ...e5 gained 20 for black? no: loss = -1 * (before - after) = -1 * (-180 + 160) = 20
    expect(lastMoveCpLoss(line)).toBe(20);
    expect(lastMoveCpLoss({ ...line, moves: line.moves.slice(0, 1) })).toBe(200);
    expect(lastMoveCpLoss(null)).toBeNull();
    expect(lastMoveCpLoss({ ...line, moves: [{ ...line.moves[0], evalWhiteAfter: null }] })).toBeNull();
  });
});

describe("eval bar math", () => {
  it("converts centipawns to a win probability with mate at the ends", () => {
    expect(whiteWinPercent(0)).toBe(50);
    expect(whiteWinPercent(9990)).toBe(100);
    expect(whiteWinPercent(-9990)).toBe(0);
    expect(whiteWinPercent(300)).toBeGreaterThan(70);
    expect(whiteWinPercent(-300)).toBeLessThan(30);
  });

  it("alternates the mover per ply", () => {
    expect(moverOfPly(0)).toBe("white");
    expect(moverOfPly(1)).toBe("black");
    expect(moverOfPly(24)).toBe("white");
  });
});
