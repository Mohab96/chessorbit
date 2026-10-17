/**
 * MoveText — prose with interactive move mentions.
 *
 * Every chip previews its move on the board (hover/focus) and jumps there
 * (click/tap). Used by the game narrative, moment explanations and the
 * documentary story cards.
 */
import { Fragment, useMemo } from "react";
import type { Moment } from "../api/types";
import type { GameReplay } from "../lib/chess";
import { tokenizeMoveText, type MoveRef } from "../lib/moveRefs";

export interface MoveTextProps {
  text: string;
  replay?: GameReplay;
  moments?: Moment[];
  /** hover/focus preview; null when the pointer leaves */
  onPreview?: (ref: MoveRef | null) => void;
  /** click/tap — jump the board to this move */
  onSelect?: (ref: MoveRef) => void;
  className?: string;
}

export function MoveText({
  text,
  replay,
  moments,
  onPreview,
  onSelect,
  className = "",
}: MoveTextProps) {
  const tokens = useMemo(() => {
    if (!replay || !moments) return [{ kind: "text" as const, text }];
    return tokenizeMoveText(text, replay, moments);
  }, [text, replay, moments]);

  return (
    <span className={className}>
      {tokens.map((t, i) =>
        t.kind === "text" ? (
          <Fragment key={i}>{t.text}</Fragment>
        ) : (
          <button
            key={i}
            type="button"
            className={`move-ref ${t.ref.moment ? "move-ref-moment" : ""}`}
            title={
              t.ref.moment
                ? `Critical moment — preview move ${t.ref.moveNumber} on the board`
                : `Show ${t.ref.san} (move ${t.ref.moveNumber}) on the board`
            }
            onMouseEnter={() => onPreview?.(t.ref)}
            onMouseLeave={() => onPreview?.(null)}
            onFocus={() => onPreview?.(t.ref)}
            onBlur={() => onPreview?.(null)}
            onClick={() => onSelect?.(t.ref)}
          >
            {t.text}
          </button>
        ),
      )}
    </span>
  );
}
