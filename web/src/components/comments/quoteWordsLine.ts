import { commentQuoteCell, type CommentTextPlace } from "./commentQuotePlaces";
import { pendingCommentRange, placeField } from "./pendingCommentMark";

/** The field a discussion's words stand in — a block's text or its caption — and how far below its first line theirs begins. */
export type QuoteWordsLine = { field: HTMLElement; drop: number };

/**
 * Where a discussion's words begin as drawn: the field holding them and the
 * drop from that field's first line to the line they begin on, a card on
 * them standing by that line (commentBlockElement wordsTop). A cell's words
 * have none: their card stands by the row.
 */
export function quoteWordsLine(place: CommentTextPlace | null): QuoteWordsLine | null {
  if (!place || place.end <= place.start || commentQuoteCell(place.field) !== null) return null;
  const field = placeField(place);
  if (!(field instanceof HTMLElement)) return null;
  const first = pendingCommentRange({ ...place, start: 0, end: 1 })?.getClientRects()[0];
  const words = pendingCommentRange({ ...place, end: place.start + 1 })?.getClientRects()[0];
  return { field, drop: first && words ? Math.max(0, words.top - first.top) : 0 };
}
