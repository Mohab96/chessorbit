/**
 * Move-quality classification from centipawn loss — the chess-annotation
 * glyphs (?? ? ?! ✓ ★) shown on the destination square of the move that just
 * played, everywhere a board replays a game.
 *
 * Thresholds line up with the analysis pipeline: >= 100 cp is exactly the
 * "critical moment" bar, so anything that earns a ? here also earns a moment
 * card.
 */
export type MoveQualityKind = "blunder" | "mistake" | "inaccuracy" | "good" | "best";

export interface MoveQuality {
  kind: MoveQualityKind;
  /** the annotation glyph rendered in the badge */
  glyph: string;
  label: string;
  /** tailwind classes for the badge chip */
  className: string;
}

const QUALITIES: Record<MoveQualityKind, MoveQuality> = {
  blunder: {
    kind: "blunder",
    glyph: "??",
    label: "Blunder",
    className: "bg-red-500 text-white",
  },
  mistake: {
    kind: "mistake",
    glyph: "?",
    label: "Mistake",
    className: "bg-orange-500 text-slate-950",
  },
  inaccuracy: {
    kind: "inaccuracy",
    glyph: "?!",
    label: "Inaccuracy",
    className: "bg-amber-400 text-slate-950",
  },
  best: {
    kind: "best",
    glyph: "★",
    label: "Best move",
    className: "bg-emerald-500 text-slate-950",
  },
  good: {
    kind: "good",
    glyph: "✓",
    label: "Good move",
    className: "bg-emerald-600/90 text-white",
  },
};

export function classifyCpLoss(cpLoss: number | null | undefined): MoveQuality | null {
  if (cpLoss == null) return null;
  if (cpLoss >= 300) return QUALITIES.blunder;
  if (cpLoss >= 100) return QUALITIES.mistake;
  if (cpLoss >= 50) return QUALITIES.inaccuracy;
  if (cpLoss === 0) return QUALITIES.best;
  return QUALITIES.good;
}
