/**
 * Move-quality classification from centipawn loss — the chess-annotation
 * icons shown on the destination square of the move that just played,
 * everywhere a board replays a game.
 *
 * Thresholds line up with the analysis pipeline: >= 100 cp is exactly the
 * "critical moment" bar, so anything that earns a ? here also earns a moment
 * card.
 */
export type MoveQualityKind = "blunder" | "mistake" | "inaccuracy" | "good" | "best";

export interface MoveQuality {
  kind: MoveQualityKind;
  /** Icon rendered on the destination square. */
  icon: MoveQualityKind;
  /** Chess annotation retained for text summaries and compatibility. */
  glyph: string;
  label: string;
}

const QUALITIES: Record<MoveQualityKind, MoveQuality> = {
  blunder: {
    kind: "blunder",
    icon: "blunder",
    glyph: "??",
    label: "Blunder",
  },
  mistake: {
    kind: "mistake",
    icon: "mistake",
    glyph: "?",
    label: "Mistake",
  },
  inaccuracy: {
    kind: "inaccuracy",
    icon: "inaccuracy",
    glyph: "?!",
    label: "Inaccuracy",
  },
  best: {
    kind: "best",
    icon: "best",
    glyph: "★",
    label: "Best move",
  },
  good: {
    kind: "good",
    icon: "good",
    glyph: "✓",
    label: "Good move",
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
