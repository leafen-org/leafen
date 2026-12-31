import { graphWireBounds } from "@/contentGraphWire.generated";
import type { TextSpan } from "./types";

/**
 * A paste puts at most this many characters in a rich text field — a title,
 * a text cell, a caption — and drops the rest, so a huge paste can't stall
 * the page (characters, not UTF-16 units).
 */
export const PASTE_CHARACTERS = 100_000;

/** Text's first characters (code points, as the server counts runes), at most `count`. */
export function firstCharacters(text: string, count: number) {
  if (text.length <= count) return text;
  const characters = Array.from(text);
  return characters.length <= count ? text : characters.slice(0, count).join("");
}

/** Pasted text as a rich text field takes it: its first PASTE_CHARACTERS. */
export function clippedPaste(text: string) {
  return firstCharacters(text, PASTE_CHARACTERS);
}

/**
 * Spans' first characters, at most `count`, each span keeping its marks; a
 * mention or an equation that doesn't fit whole is left out.
 */
export function firstSpanCharacters(spans: readonly TextSpan[], count: number): TextSpan[] {
  const kept: TextSpan[] = [];
  let left = count;
  for (const span of spans) {
    const characters = Array.from(span.text);
    if (characters.length <= left) {
      kept.push(span);
      left -= characters.length;
      continue;
    }
    if (left > 0 && !span.mention && !span.equation) kept.push({ ...span, text: characters.slice(0, left).join("") });
    break;
  }
  return kept;
}

/**
 * Whether a field holding `max` characters takes `text` beside the words
 * around where it goes. A character takes at most two UTF-16 units, so what is
 * far too long isn't spread to count it.
 */
export function fitsField(around: string, text: string, max: number) {
  return around.length + text.length <= 2 * max && Array.from(around).length + Array.from(text).length <= max;
}

/**
 * Whether a field holding at most `max` characters (code points, as the
 * server counts runes) takes `next`, `before` being what it held: a change
 * that passes the bound is refused where it is typed — a page's title, a
 * caption, a text cell, a database's description — rather than written and
 * refused by the server, and one that leaves a field already past it no
 * longer than it was is taken.
 */
export function fieldTakes(next: string, max: number, before: () => string) {
  if (next.length <= max) return true;
  const count = Array.from(next).length;
  return count <= max || count <= Array.from(before()).length;
}

const encoder = new TextEncoder();

/** What a text's spans take: its pieces, what stands beside its words as they are sent, and its bytes in all (counted where they are many). */
function spansTake(spans: readonly TextSpan[]) {
  const sent = JSON.stringify(spans);
  return { pieces: spans.length, beside: sent.length - spans.reduce((sum, span) => sum + span.text.length, 0),
    bytes: sent.length * 3 <= SPANS_MOST.bytes ? 0 : encoder.encode(sent).length };
}

/**
 * The most of each: a change of formatting, a mention, a date and an equation
 * each begin a piece (graphWireBounds.textPieces), marks, links and mentions
 * take at most twice the characters of the words (graphRichTextFits, which
 * counts less of them), and all of it leaves room for the words and the rest
 * of a request in what the server takes of one.
 */
const SPANS_MOST = { pieces: graphWireBounds.textPieces, beside: 2 * graphWireBounds.textCharacters, bytes: 1_000_000 };

/**
 * Whether a title, a text value or a caption is kept in its spans, `before`
 * being those it held: a change past what one takes is refused where it is
 * made, as one past the characters is (fieldTakes), and a paste says so,
 * rather than shown and refused as it is saved, to be gone at the next
 * reload.
 */
export function spansTaken(next: readonly TextSpan[], before: () => readonly TextSpan[] = () => []) {
  const takes = spansTake(next), past = (Object.keys(SPANS_MOST) as (keyof typeof SPANS_MOST)[]).filter((what) => takes[what] > SPANS_MOST[what]);
  if (!past.length) return true;
  const was = spansTake(before());
  return past.every((what) => takes[what] <= was[what]);
}
