/**
 * Click-to-move input for analysis boards: pick up a piece, see its legal
 * destinations, play on the second click (dragging is handled by BoardView
 * itself). Shared by the game review and the documentary so both get the same
 * "every move is playable" behaviour.
 */
import { Chess } from "chess.js";
import type { Square } from "chess.js";
import { useEffect, useMemo, useState } from "react";

export interface BoardInput {
  onSquareClick: (square: string) => void;
  /** selection + legal-target highlights to merge into the board */
  highlights: Record<string, string>;
}

export function useBoardInput(opts: {
  fen: string;
  interactive: boolean;
  onPlay: (from: string, to: string, promotion?: string) => boolean;
  /** called when a piece of the side to move is picked up (e.g. pause playback) */
  onSelect?: () => void;
}): BoardInput {
  const { fen, interactive, onPlay, onSelect } = opts;
  const [selected, setSelected] = useState<string | null>(null);

  // Any position change (stepping, playback, exploring) drops the selection.
  useEffect(() => {
    setSelected(null);
  }, [fen]);

  const highlights = useMemo(() => {
    const out: Record<string, string> = {};
    if (!selected) return out;
    out[selected] = "rgba(52,211,153,0.45)";
    try {
      const chess = new Chess(fen);
      for (const mv of chess.moves({ square: selected as Square, verbose: true })) {
        out[mv.to] = chess.get(mv.to as Square)
          ? "rgba(52,211,153,0.32)"
          : "rgba(52,211,153,0.16)";
      }
    } catch {
      /* invalid fen — no move hints */
    }
    return out;
  }, [selected, fen]);

  const onSquareClick = (square: string) => {
    if (!interactive) return;
    if (selected && selected !== square && onPlay(selected, square)) {
      setSelected(null);
      return;
    }
    if (selected === square) {
      setSelected(null);
      return;
    }
    try {
      const chess = new Chess(fen);
      const piece = chess.get(square as Square);
      if (piece && piece.color === chess.turn()) {
        onSelect?.();
        setSelected(square);
        return;
      }
    } catch {
      /* ignore */
    }
    setSelected(null);
  };

  return { onSquareClick, highlights };
}
