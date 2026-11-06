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
import { plainAIText } from "../lib/format";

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
    const readable = plainAIText(text);
    if (!replay || !moments) return [{ kind: "text" as const, text: readable }];
    return tokenizeMoveText(readable, replay, moments);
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
            onPointerEnter={(event) => { if (event.pointerType !== "touch") onPreview?.(t.ref); }}
            onPointerLeave={(event) => { if (event.pointerType !== "touch") onPreview?.(null); }}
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

/**
 * MoveText plus a typographic treatment for moment explanations: the trailing
 * "Estimated cost: … pawns." annotation is set in muted italics so the play
 * itself (and the engine's move) stays the thing you read first.
 */
export function MoveProse({ text, className = "", ...rest }: MoveTextProps) {
  const costAt = text.indexOf("Estimated cost:");
  if (costAt < 0) {
    return <MoveText text={text} className={className} {...rest} />;
  }
  return (
    <>
      <MoveText text={text.slice(0, costAt).trimEnd()} className={className} {...rest} />
      {" "}
      <em className="text-slate-400">{text.slice(costAt)}</em>
    </>
  );
}
