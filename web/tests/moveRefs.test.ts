/**
 * Move-reference tokenizer tests.
 *
 * The interactive narrative hinges on turning prose like "9...b5" or
 * "13.Rxd7" into board-aware chips. These tests run the tokenizer over the
 * featured game's real narrative/moments and assert the resolved targets.
 */
import { describe, expect, it } from "vitest";
import { getMockDetail } from "../src/api/mockData";
import { replayGame } from "../src/lib/chess";
import { tokenizeMoveText, type MoveToken } from "../src/lib/moveRefs";

const detail = getMockDetail("g1")!;
const replay = replayGame(detail.evals);
const moments = detail.moments;

function refsOf(text: string): Extract<MoveToken, { kind: "ref" }>[] {
  return tokenizeMoveText(text, replay, moments).filter(
    (t): t is Extract<MoveToken, { kind: "ref" }> => t.kind === "ref",
  );
}

describe("tokenizeMoveText", () => {
  it("links the featured narrative to real moves", () => {
    const refs = refsOf(detail.narrative!.text);
    expect(refs.length).toBeGreaterThanOrEqual(12);

    // Every chip must point at a move that exists in the replay.
    const plies = new Set(replay.moves.map((m) => m.ply));
    for (const r of refs) {
      expect(plies.has(r.ref.ply)).toBe(true);
      expect(r.ref.san.length).toBeGreaterThan(0);
    }
  });

  it("resolves numbered black/white moves and marks the decisive ones", () => {
    const refs = refsOf(detail.narrative!.text);

    const b5 = refs.find((r) => r.text === "9...b5");
    expect(b5).toBeTruthy();
    expect(b5!.ref.ply).toBe(17);
    expect(b5!.ref.moveNumber).toBe(9);
    expect(b5!.ref.side).toBe("black");
    expect(b5!.ref.moment?.move_number).toBe(9);

    const rd8 = refs.find((r) => r.text === "12...Rd8");
    expect(rd8!.ref.ply).toBe(23);
    expect(rd8!.ref.moment?.title).toBe("Missed Qd7!");

    const rxd7 = refs.find((r) => r.text === "13.Rxd7");
    expect(rxd7!.ref.moveNumber).toBe(13);
    expect(rxd7!.ref.side).toBe("white");
    expect(rxd7!.ref.moment).toBeUndefined();
  });

  it("resolves bare SAN mentions (pawn pushes, captures, mate)", () => {
    const refs = refsOf(detail.narrative!.text);
    const nxb8 = refs.find((r) => r.text === "Nxb8");
    expect(nxb8).toBeTruthy();
    expect(nxb8!.ref.moveNumber).toBe(16);
    expect(nxb8!.ref.side).toBe("black");

    // The captured start of the game: 1.e4 e5 — pawn pushes become chips too.
    const e4 = refs.find((r) => r.text === "1.e4");
    expect(e4!.ref.ply).toBe(0);
    expect(e4!.ref.side).toBe("white");
  });

  it("keeps prose and non-moves as plain text", () => {
    const refs = refsOf("The game was balanced and calm, and nobody forced a win.");
    expect(refs).toHaveLength(0);

    // A SAN-looking token that never occurred in this game stays prose.
    const bogus = tokenizeMoveText("Then came the famous Nh7.", replay, moments);
    expect(bogus.every((t) => t.kind === "text")).toBe(true);
  });

  it("points a move range at a decisive moment inside it", () => {
    // A range covering a critical moment lands on the moment.
    const sealed = refsOf("The verdict was sealed around moves 9 to 14, when the queen fell.");
    expect(sealed).toHaveLength(1);
    expect(sealed[0].ref.moment?.move_number).toBe(9);

    // Without a moment inside, it falls back to the first move of the range.
    const early = refsOf("It went wrong around moves 2 to 4.");
    expect(early).toHaveLength(1);
    expect(early[0].ref.moveNumber).toBe(2);

    // A range beyond the end of the game stays prose (no board state to show).
    const beyond = refsOf("A rematch played out over moves 40 to 44.");
    expect(beyond).toHaveLength(0);
  });

  it("links move mentions inside a moment explanation", () => {
    const explanation = moments[1].explanation; // "…because after Rxd7 the fork on d7 wins material."
    const refs = refsOf(explanation);
    expect(refs.some((r) => r.ref.ply === 24)).toBe(true);
  });
});
