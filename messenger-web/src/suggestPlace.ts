// Where the box's list stands: at the mark that opened it ("@", ":", "#"),
// over its line — under it where there is no room above — and within the
// window. On a phone it is as wide as the box, over it (marks in suggest.css).
import { sidesOf } from "@leafen/shared-web/readingSides";
import type { CSSProperties } from "react";

import { narrow } from "./phone";

// How high a list grows before it scrolls, one of its lines, and its ends.
const TALLEST = 220;
const LINE = 32;
const ENDS = 16;
// Its first letters stand over the mark: how far before it the list begins, and how far off its line.
const BEFORE = 17;
const OFF = 7;
const EDGE = 20;

/** The mark's own box, `typed` letters before the caret; null where the caret is in no words. */
function markBox(typed: number): DOMRect | null {
  const selection = window.getSelection();
  const node = selection?.anchorNode;
  const at = (selection?.anchorOffset ?? 0) - typed;
  if (!node || node.nodeType !== Node.TEXT_NODE || at < 1) return null;
  const range = document.createRange();
  range.setStart(node, at - 1);
  range.setEnd(node, at);
  const box = range.getBoundingClientRect();
  return box.height > 0 ? box : null;
}

/** Where a list so wide begins, its end kept within the window. */
export const startOf = (start: number, width: number) => Math.max(8, Math.min(start, window.innerWidth - width - EDGE));

/** The place of a list of so many lines, so wide, or as wide as its lines up to `most`; undefined where it keeps the box's width. */
export function suggestPlace(typed: number, lines: number, width: number, most = width): CSSProperties | undefined {
  const mark = narrow() ? null : markBox(typed);
  if (!mark) return undefined;
  const height = Math.min(TALLEST, lines * LINE + ENDS);
  const above = mark.top - OFF - height >= 8 || mark.top > window.innerHeight - mark.bottom;
  return {
    position: "fixed",
    insetInlineStart: startOf(sidesOf(mark).start - BEFORE, width),
    insetInlineEnd: "auto",
    ...(most > width ? { width: "max-content", minWidth: width, maxWidth: most } : { width }),
    ...(above ? { bottom: window.innerHeight - mark.top + OFF, maxHeight: Math.min(TALLEST, mark.top - OFF - 8) } : { top: mark.bottom + OFF, bottom: "auto" }),
  };
}
