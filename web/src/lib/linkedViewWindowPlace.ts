import { placeAround, popoverRectAt, type PopoverPlacement, type PopoverRequest, type PopoverSize, type PopoverViewport } from "./popoverPlacement";
import { inlineStartX } from "./readingDirection";

/**
 * The windows that make a linked view — its source panel ("새 데이터베이스"),
 * its "새 보기" and the view settings a chosen view opens — stand one after
 * another where the one before stood, as one window whose screens change: on
 * the same side of the database's top row, its foot where the last one's was
 * over the row or its top where it was under it, the page never scrolled for
 * them; one too tall for that side moves into the window whole on it, and
 * the "⚙" button reads pressed meanwhile.
 */
export type LinkedViewWindowPlace = { side: "above" | "below"; edge: number; left: number };

// One making goes on at a time, so the last window's place is the one kept,
// a short while: the next opens once the link or the chosen view is saved,
// the source panel's block replaced by the linked view's own by then.
const KEPT_FOR = 30_000;
let kept: (LinkedViewWindowPlace & { at: number }) | null = null;

/** Keeps where a window making a linked view stands now, for the one after it. */
export function keepLinkedViewWindowPlace(element: HTMLElement | null, placement: PopoverPlacement | null) {
  if (!element || !placement || (placement.side !== "above" && placement.side !== "below")) return;
  const rect = element.getBoundingClientRect();
  // `left` is where it starts: its right where the screen reads from the right.
  kept = { side: placement.side, edge: placement.side === "above" ? rect.bottom : rect.top, left: inlineStartX(rect, 0, element), at: Date.now() };
}

/** Where the last window making a linked view stood, while it is fresh. */
export function linkedViewWindowPlace(): LinkedViewWindowPlace | null {
  if (!kept || Date.now() - kept.at > KEPT_FOR) return null;
  return { side: kept.side, edge: kept.edge, left: kept.left };
}

export function forgetLinkedViewWindowPlace() {
  kept = null;
}

/**
 * The next window, where the last stood. The view settings and a new view's
 * window stand there no taller than `cap`, four fifths of the window as
 * anywhere (toolbarListFit), scrolling inside ("+ 새 표 보기"'s "새 보기" and
 * a picked view's "설정 보기" alike).
 */
export function placeAtLinkedViewWindow(place: LinkedViewWindowPlace, size: PopoverSize, viewport: PopoverViewport, cap?: number): PopoverRequest {
  return placeAround(popoverRectAt({ top: place.edge, bottom: place.edge, left: place.left }), size, viewport,
    { prefer: place.side, align: "start", gap: 0, margin: 12, whole: true, holdSide: true, cap });
}
