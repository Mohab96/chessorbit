/**
 * Story beats for documentary mode.
 *
 * Instead of one long narration box, the story is a deck of cards:
 * a kickoff card, one card per narrative paragraph (chapter), and one
 * card per critical moment — ordered by the ply at which each becomes
 * relevant during playback.
 */
import type { Moment } from "../api/types";
import { phaseRange } from "./format";

export interface StoryBeat {
  id: string;
  kind: "intro" | "text" | "moment";
  /** short label for the progress rail / passed-card chips */
  title: string;
  /** the card becomes active once cursor >= atPly */
  atPly: number;
  /** narration sentences (text beats only) */
  lines: string[];
  moment?: Moment;
}

const CHAPTERS = ["The opening", "The middlegame", "The endgame"];

export function buildStoryBeats(
  narrativeText: string | undefined,
  evals: { ply: number; phase: "opening" | "middlegame" | "endgame" }[],
  moments: Moment[],
): StoryBeat[] {
  const beats: StoryBeat[] = [];
  beats.push({ id: "intro", kind: "intro", title: "Kickoff", atPly: 0, lines: [] });

  const paragraphs = (narrativeText ?? "")
    .split(/\n{2,}/)
    .map((p) => p.trim())
    .filter(Boolean);

  if (paragraphs.length > 0) {
    const { openingEnd, endgameStart, lastPly } = phaseRange(evals);
    const ranges: Array<[number, number]> = [
      [0, Math.max(1, openingEnd)],
      [Math.max(1, openingEnd), Math.max(openingEnd + 1, endgameStart)],
      [Math.max(openingEnd + 1, endgameStart), Math.max(endgameStart + 1, lastPly)],
    ];

    // Distribute paragraphs over their chapter range so cards advance evenly.
    const totals = new Map<number, number>();
    paragraphs.forEach((_, pi) => {
      const idx = Math.min(pi, ranges.length - 1);
      totals.set(idx, (totals.get(idx) ?? 0) + 1);
    });
    const counters = new Map<number, number>();

    paragraphs.forEach((paragraph, pi) => {
      const idx = Math.min(pi, ranges.length - 1);
      const [start, end] = ranges[idx];
      const total = totals.get(idx) ?? 1;
      const n = counters.get(idx) ?? 0;
      counters.set(idx, n + 1);
      const span = Math.max(1, end - start);
      let atPl = start + Math.round((span * n) / total);
      // The kickoff card owns ply 0 — the first chapter starts after move 1.
      if (atPl <= 0) atPl = 1;

      beats.push({
        id: `text-${pi}`,
        kind: "text",
        title: CHAPTERS[idx],
        atPly: atPl,
        lines: paragraph
          .split(/(?<=[.!?])\s+/)
          .map((s) => s.trim())
          .filter(Boolean),
      });
    });
  }

  for (const m of moments) {
    beats.push({
      id: `moment-${m.ply}`,
      kind: "moment",
      title: `Move ${m.move_number} · turning point`,
      atPly: m.ply,
      lines: [],
      moment: m,
    });
  }

  const rank = (b: StoryBeat) => (b.kind === "intro" ? 0 : b.kind === "text" ? 1 : 2);
  return beats.sort((a, b) => a.atPly - b.atPly || rank(a) - rank(b));
}
