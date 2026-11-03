/** Concept tag -> family mapping (spec §8: pills color-coded by family). */
import type { MomentType } from "../api/types";

export type ConceptFamily = "tactical" | "positional" | "opening" | "time" | "pattern" | "neutral";

const FAMILY_BY_TAG: Record<string, ConceptFamily> = {
  // tactical
  fork: "tactical",
  pin: "tactical",
  pins: "tactical",
  skewer: "tactical",
  "discovered attack": "tactical",
  discoveredattack: "tactical",
  "hanging piece": "tactical",
  hangingpiece: "tactical",
  "back rank weakness": "tactical",
  backrankmate: "tactical",
  "missed mate": "tactical",
  matein1: "tactical",
  matein2: "tactical",
  matein3: "tactical",
  deflection: "tactical",
  doubleattack: "tactical",
  "double attack": "tactical",
  promotion: "tactical",
  // positional
  "king safety": "positional",
  kingsideattack: "positional",
  attackingf2f7: "positional",
  exposedking: "positional",
  outpost: "positional",
  knightendgame: "positional",
  "pawns: isolated": "positional",
  "pawns: doubled": "positional",
  "pawns: backward": "positional",
  isolatedpawn: "positional",
  doubledpawns: "positional",
  "pawn structure": "positional",
  "trapped piece": "positional",
  "rook activation": "positional",
  rookendgame: "positional",
  bishopendgame: "positional",
  pawnendgame: "positional",
  endgame: "positional",
  middlegame: "positional",
  // pattern (game-level)
  "opposite-color bishops": "pattern",
  "bishop pair": "pattern",
  // opening
  "tempo loss": "opening",
  "development lag": "opening",
  opening: "opening",
  // time
  "time pressure": "time",
  time_pressure: "time",
};

export function tagFamily(tag: string): ConceptFamily {
  const key = tag.trim().toLowerCase();
  return FAMILY_BY_TAG[key] ?? "neutral";
}

export function normalizeTag(tag: string): string {
  return tag.trim().toLowerCase();
}

export function prettyTag(tag: string): string {
  const t = tag.trim();
  if (!t) return t;
  if (FAMILY_BY_TAG[t.toLowerCase()]) {
    // Title-case known tags, preserving ":" segments.
    return t
      .split(":")
      .map((seg) => {
        const s = seg.trim();
        return s.length > 0 ? s[0].toUpperCase() + s.slice(1) : s;
      })
      .join(": ");
  }
  // camelCase puzzle themes -> "Camel case"
  const spaced = t.replace(/([a-z])([A-Z])/g, "$1 $2").replace(/_/g, " ");
  return spaced[0].toUpperCase() + spaced.slice(1);
}

export function eventTypeLabel(eventType: "success" | "mistake" | "missed_opportunity"): string {
  switch (eventType) {
    case "success": return "Tactical success";
    case "missed_opportunity": return "Missed opportunity";
    default: return "Mistake";
  }
}

/** Full Tailwind class strings (kept literal for the Tailwind scanner). */
const PILL_CLASS_BY_FAMILY: Record<ConceptFamily, string> = {
  tactical: "border-red-500/30 bg-red-500/10 text-red-300",
  positional: "border-amber-500/30 bg-amber-500/10 text-amber-300",
  opening: "border-blue-500/30 bg-blue-500/10 text-blue-300",
  time: "border-purple-500/30 bg-purple-500/10 text-purple-300",
  pattern: "border-teal-500/30 bg-teal-500/10 text-teal-300",
  neutral: "border-slate-500/40 bg-slate-500/10 text-slate-300",
};

export function pillClass(tag: string): string {
  return PILL_CLASS_BY_FAMILY[tagFamily(tag)];
}

const TYPE_LABEL: Record<MomentType, string> = {
  tactical: "Tactical",
  strategic: "Strategic",
  opening: "Opening",
  time_pressure: "Time pressure",
};

const TYPE_BADGE_CLASS: Record<MomentType, string> = {
  tactical: "border-red-500/30 bg-red-500/10 text-red-300",
  strategic: "border-orange-500/30 bg-orange-500/10 text-orange-300",
  opening: "border-blue-500/30 bg-blue-500/10 text-blue-300",
  time_pressure: "border-blue-500/30 bg-blue-500/10 text-blue-300",
};

export function momentTypeLabel(t: MomentType): string {
  return TYPE_LABEL[t] ?? t;
}

export function momentTypeBadgeClass(t: MomentType): string {
  return TYPE_BADGE_CLASS[t] ?? TYPE_BADGE_CLASS.strategic;
}

/** Dot colors on the eval curve (documentary legend too). */
export function momentTypeDotColor(t: MomentType): string {
  switch (t) {
    case "tactical":
      return "#ef4444"; // red-500
    case "strategic":
      return "#f97316"; // orange-500
    case "time_pressure":
      return "#3b82f6"; // blue-500
    case "opening":
      return "#a855f7"; // purple-500
    default:
      return "#f97316";
  }
}

/** Accuracy bar color thresholds (spec §5.2 C): green >75, amber 60-75, red <60. */
export function accuracyColorClass(value: number): string {
  if (value > 75) return "bg-emerald-500";
  if (value >= 60) return "bg-amber-500";
  return "bg-red-500";
}

export function accuracyTextClass(value: number): string {
  if (value > 75) return "text-emerald-400";
  if (value >= 60) return "text-amber-400";
  return "text-red-400";
}

/** One-line concept explanations (used on the puzzle success panel). */
const ONE_LINERS: Record<string, string> = {
  fork: "A fork attacks two pieces at once, and the forking piece can safely capture at least one on its next turn.",
  pin: "A pinned piece can't move without exposing something more valuable behind it.",
  skewer: "A skewer attacks a valuable piece so it must move, exposing a lesser one behind it.",
  "discovered attack": "Move one piece to unleash the attack of another hiding behind it.",
  discoveredattack: "Move one piece to unleash the attack of another hiding behind it.",
  "hanging piece": "An undefended piece can simply be captured — always count defenders.",
  hangingpiece: "An undefended piece can simply be captured — always count defenders.",
  backrankmate: "A king trapped behind its own pawns by a rook on the back rank is mated.",
  "back rank weakness": "A king with no escape square on the back rank is a mating target.",
  matein1: "Look for a forcing check that leaves the king with no legal reply.",
  matein2: "Set up a forced mate: a check, a forced reply, then the finishing blow.",
  deflection: "Deflect the defender so the square or piece it guards becomes undefended.",
  doubleattack: "Attack two targets at once so the opponent cannot defend both.",
  promotion: "A passed pawn that reaches the last rank becomes a queen — ride it home.",
  endgame: "In the endgame the king is a fighting piece — activate it and push passed pawns.",
  middlegame: "Improve your worst-placed piece; small edges compound.",
  opening: "Develop quickly, fight for the centre, castle early.",
};

export function conceptOneLiner(tag: string): string | null {
  return ONE_LINERS[tag.trim().toLowerCase()] ?? null;
}
