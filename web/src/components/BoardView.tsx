/**
 * Thin wrapper over react-chessboard v4 (position/arrows/square styles),
 * sized mobile-first: min(container width, maxWidth) — no horizontal scroll.
 */
import { useEffect, useId, useRef, useState } from "react";
import { Chessboard } from "react-chessboard";
import type { Square } from "react-chessboard/dist/chessboard/types";

export interface BoardArrow {
  from: string;
  to: string;
  color?: string;
}

/** A small feedback icon anchored to the piece that just moved. */
export interface BoardBadge {
  icon: "blunder" | "mistake" | "inaccuracy" | "good" | "best";
  glyph: string;
  title?: string;
}

function QualityIcon({ kind, size }: { kind: BoardBadge["icon"]; size: number }) {
  return (
    <img
      src={`/chesscom-move-icons/${kind}.png`}
      alt=""
      draggable={false}
      width={size}
      height={size}
      className="block select-none"
      style={{ width: size, height: size }}
    />
  );
}

export interface BoardViewProps {
  fen: string;
  /** "white" | "black" — board orientation; defaults to "white" */
  orientation?: "white" | "black";
  /** allow dragging; defaults to false (view-only) */
  interactive?: boolean;
  arrows?: BoardArrow[];
  /** square -> css color, e.g. { f6: "rgba(239,68,68,.45)" } */
  highlightSquares?: Record<string, string>;
  /** square -> badge chip rendered over that square */
  badges?: Record<string, BoardBadge>;
  onMove?: (from: string, to: string, promotion?: string) => boolean;
  onSquareClick?: (square: string) => void;
  maxWidth?: number;
  animationDuration?: number;
  className?: string;
}

function useContainerWidth<T extends HTMLElement>(maxWidth: number) {
  const ref = useRef<T | null>(null);
  const [width, setWidth] = useState<number>(Math.min(maxWidth, 320));

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => {
      const w = el.clientWidth;
      if (w > 0) setWidth(Math.min(w, maxWidth));
    };
    measure();
    if (typeof ResizeObserver !== "undefined") {
      const ro = new ResizeObserver(measure);
      ro.observe(el);
      return () => ro.disconnect();
    }
    window.addEventListener("resize", measure);
    return () => window.removeEventListener("resize", measure);
  }, [maxWidth]);

  return { ref, width };
}

function needsPromotion(piece: string | undefined, to: string): boolean {
  if (!piece) return false;
  return (piece === "wP" && to[1] === "8") || (piece === "bP" && to[1] === "1");
}

export function BoardView({
  fen,
  orientation = "white",
  interactive = false,
  arrows = [],
  highlightSquares = {},
  badges = {},
  onMove,
  onSquareClick,
  maxWidth = 560,
  animationDuration = 250,
  className = "",
}: BoardViewProps) {
  const { ref, width } = useContainerWidth<HTMLDivElement>(maxWidth);
  const boardId = `board-${useId().replace(/[^a-zA-Z0-9]/g, "")}`;

  const squareStyles: Record<string, Record<string, string>> = {};
  for (const [square, color] of Object.entries(highlightSquares)) {
    squareStyles[square] = { backgroundColor: color };
  }

  const customArrows = arrows.map((a) => [
    a.from as Square,
    a.to as Square,
    a.color ?? "#22c55e",
  ]) as [Square, Square, string][];

  const cell = width / 8;
  const badgeSize = 20;
  const badgeEntries = Object.entries(badges).filter(([sq]) => /^[a-h][1-8]$/.test(sq));

  return (
    <div ref={ref} className={`w-full ${className}`} data-testid="board-view">
      <div className="relative" style={{ width, height: width }}>
        <Chessboard
          id={boardId}
          position={fen}
          boardOrientation={orientation}
          boardWidth={width}
          arePiecesDraggable={interactive}
          animationDuration={animationDuration}
          customArrows={customArrows}
          customSquareStyles={squareStyles}
          customBoardStyle={{ borderRadius: "10px", overflow: "hidden" }}
          customLightSquareStyle={{ backgroundColor: "#94a3b8" }}
          customDarkSquareStyle={{ backgroundColor: "#475569" }}
          onPieceDrop={(sourceSquare, targetSquare, piece) => {
            if (!onMove || !interactive) return false;
            const promotion = needsPromotion(piece, targetSquare) ? "q" : undefined;
            return onMove(sourceSquare, targetSquare, promotion);
          }}
          onSquareClick={(square) => {
            if (onSquareClick) onSquareClick(square);
          }}
        />
        {badgeEntries.length > 0 && (
          <div aria-hidden className="pointer-events-none absolute inset-0">
            {badgeEntries.map(([square, badge]) => {
              const file = square.charCodeAt(0) - 97;
              const rank = Number(square[1]) - 1;
              const col = orientation === "white" ? file : 7 - file;
              const row = orientation === "white" ? 7 - rank : rank;
              return (
                <span
                  key={square}
                  data-testid={`badge-${square}`}
                  title={badge.title}
                  aria-label={badge.title}
                  className="move-badge pointer-events-none absolute z-20 block"
                  style={{
                    left: col * cell + cell - badgeSize - 2,
                    top: row * cell + 2,
                    width: badgeSize,
                    height: badgeSize,
                    fontSize: Math.round(badgeSize * 0.52),
                    lineHeight: 1,
                  }}
                >
                  <QualityIcon kind={badge.icon} size={badgeSize} />
                  <span className="sr-only">{badge.glyph}</span>
                </span>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
