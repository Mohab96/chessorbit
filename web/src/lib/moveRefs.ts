/**
 * Move-reference parsing.
 *
 * Turns prose (the narrative, moment explanations) into tokens where every
 * mention of a move that actually occurs in this game — "move 12", "9...b5",
 * "13.Rxd7", "Nxb8" — becomes an interactive chip: hover previews it on the
 * board, click jumps there. Mentions that don't match a real move stay prose.
 */
import type { Moment, PlayerColor } from "../api/types";
import type { GameReplay, PlyMove } from "./chess";

export interface MoveRef {
  /** position BEFORE the referenced move is played */
  ply: number;
  /** canonical SAN from the game itself (not necessarily the prose spelling) */
  san: string;
  moveNumber: number;
  side: PlayerColor;
  /** set when the reference points at one of the game's critical moments */
  moment?: Moment;
}

export type MoveToken =
  | { kind: "text"; text: string }
  | { kind: "ref"; text: string; ref: MoveRef };

/** SAN-ish shapes: castling, piece moves, pawn captures, pawn pushes. */
const SAN_CORE =
  "O-O-O|O-O|0-0-0|0-0" +
  "|[KQRBN][a-h]?[1-8]?x?[a-h][1-8](?:=[QRBN])?[+#]?" +
  "|[a-h]x[a-h][1-8](?:=[QRBN])?[+#]?" +
  "|[a-h][1-8](?:=[QRBN])?[+#]?";

const REF_RE = new RegExp(
  [
    // "moves 12 to 15" / "moves 12-15"
    String.raw`\bmoves\s+(?<r1>\d{1,3})\s*(?:to|[-–—])\s*(?<r2>\d{1,3})\b`,
    // "12...Nf3" (black's move; the SAN is optional)
    String.raw`\b(?<bn>\d{1,3})\s*\.{3}\s*(?<bs>${SAN_CORE})?`,
    // "12.Nf3" / "12. Nf3" (white's move)
    String.raw`\b(?<wn>\d{1,3})\.\s*(?<ws>${SAN_CORE})`,
    // "move 12" (optionally followed by the move itself)
    String.raw`\b(?:move|Move)\s+(?<mn>\d{1,3})(?:\s+(?<ms>${SAN_CORE}))?`,
    // bare SAN mention
    String.raw`(?<![\w])(?<san>${SAN_CORE})(?![\w])`,
  ].join("|"),
  "gi",
);

function normSan(s: string): string {
  return s
    .trim()
    .toLowerCase()
    .replace(/0/g, "o")
    .replace(/[+#!?]+$/, "");
}

export function tokenizeMoveText(
  text: string,
  replay: GameReplay,
  moments: Moment[],
): MoveToken[] {
  if (!text) return [];

  const byPly = new Map<number, PlyMove>(replay.moves.map((m) => [m.ply, m]));
  const bySan = new Map<string, number[]>();
  for (const m of replay.moves) {
    const key = normSan(m.san);
    const list = bySan.get(key);
    if (list) list.push(m.ply);
    else bySan.set(key, [m.ply]);
  }
  const momentByPly = new Map<number, Moment>();
  const momentByMoveNumber = new Map<number, Moment>();
  for (const m of moments) {
    momentByPly.set(m.ply, m);
    if (!momentByMoveNumber.has(m.move_number)) momentByMoveNumber.set(m.move_number, m);
  }

  const tokens: MoveToken[] = [];
  let lastPly = -1;
  let lastIndex = 0;

  const refForPly = (ply: number): MoveRef | null => {
    const mv = byPly.get(ply);
    if (!mv) return null;
    return {
      ply,
      san: mv.san,
      moveNumber: Math.floor(ply / 2) + 1,
      side: ply % 2 === 0 ? "white" : "black",
      moment: momentByPly.get(ply),
    };
  };

  const refForSan = (raw: string | undefined): MoveRef | null => {
    if (!raw) return null;
    const plies = bySan.get(normSan(raw));
    if (!plies || plies.length === 0) return null;
    // Repeated SAN (e.g. a knight hopping back and forth): take the next
    // occurrence after the previously linked move, else the first one.
    const ply = plies.find((p) => p > lastPly) ?? plies[0];
    return refForPly(ply);
  };

  for (const match of text.matchAll(REF_RE)) {
    const g = match.groups ?? {};
    const index = match.index ?? 0;
    let ref: MoveRef | null = null;
    let chip = match[0];

    if (g.r1) {
      const n1 = Number(g.r1);
      const n2 = Number(g.r2);
      // "the moves around 18 to 22" — prefer a decisive moment in the range.
      const moment = moments.find((m) => m.move_number >= n1 && m.move_number <= n2);
      ref = moment ? refForPly(moment.ply) : refForPly((n1 - 1) * 2);
    } else if (g.bn) {
      ref = refForPly((Number(g.bn) - 1) * 2 + 1) ?? refForSan(g.bs);
    } else if (g.wn) {
      ref = refForPly((Number(g.wn) - 1) * 2) ?? refForSan(g.ws);
    } else if (g.mn) {
      const moment = momentByMoveNumber.get(Number(g.mn));
      ref = moment
        ? refForPly(moment.ply)
        : refForSan(g.ms) ?? refForPly((Number(g.mn) - 1) * 2);
    } else if (g.san) {
      ref = refForSan(g.san);
    }

    if (!ref) {
      tokens.push({ kind: "text", text: text.slice(lastIndex, index + chip.length) });
      lastIndex = index + match[0].length;
      continue;
    }

    tokens.push({ kind: "text", text: text.slice(lastIndex, index) });
    chip = chip.replace(/\s+$/, "");
    tokens.push({ kind: "ref", text: chip, ref });
    lastPly = ref.ply;
    lastIndex = index + match[0].length;
  }

  tokens.push({ kind: "text", text: text.slice(lastIndex) });
  return tokens.filter((t) => t.kind === "ref" || t.text.length > 0);
}
