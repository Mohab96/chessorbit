import { useEffect, useId, useRef, useState, type CSSProperties } from "react";
import { Chessboard } from "react-chessboard";
import type { Square } from "react-chessboard/dist/chessboard/types";
import type { PlayerColor } from "../api/types";
import { parseUci } from "../lib/chess";

export interface MomentBoardProps {
  fen: string;
  playedUci: string;
  bestUci: string;
  userColor: PlayerColor;
  size: number;
  alt: string;
  responsive?: boolean;
}

/** Static preview of the position before the user's move. */
export function MomentBoard({ fen, playedUci, bestUci, userColor, size, alt, responsive = false }: MomentBoardProps) {
  const id = useId().replace(/[^a-zA-Z0-9]/g, "");
  const rootRef = useRef<HTMLDivElement>(null);
  const [responsiveSize, setResponsiveSize] = useState(size);
  useEffect(() => {
    if (!responsive || !rootRef.current) return;
    const root = rootRef.current;
    const measure = () => {
      const width = Math.floor(root.getBoundingClientRect().width);
      if (width > 0) setResponsiveSize(width);
    };
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(measure);
    observer.observe(root);
    return () => observer.disconnect();
  }, [responsive, size]);
  const played = parseUci(playedUci);
  const best = parseUci(bestUci);
  const squareStyles: Record<string, CSSProperties> = {};
  if (played) squareStyles[played.to] = { backgroundColor: "rgba(248,81,73,.32)" };
  if (best) squareStyles[best.to] = { backgroundColor: "rgba(0,200,150,.28)" };
  const arrows = best
    ? ([[best.from as Square, best.to as Square, "#3fb950"]] as [Square, Square, string][])
    : [];

  return (
    <div
      ref={rootRef}
      role="img"
      aria-label={alt}
      className="overflow-hidden rounded-lg"
      style={responsive ? { width: "100%", aspectRatio: "1 / 1" } : { width: size, height: size }}
    >
      <Chessboard
        id={`moment-board-${id}`}
        position={fen}
        boardWidth={responsive ? responsiveSize : size}
        boardOrientation={userColor}
        arePiecesDraggable={false}
        animationDuration={0}
        customArrows={arrows}
        customSquareStyles={squareStyles}
        customBoardStyle={{ borderRadius: "8px", overflow: "hidden" }}
        customLightSquareStyle={{ backgroundColor: "#3d5167" }}
        customDarkSquareStyle={{ backgroundColor: "#2a3a4d" }}
      />
    </div>
  );
}
