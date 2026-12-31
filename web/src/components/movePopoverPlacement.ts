import type { CSSProperties, RefObject } from "react";
import {
  placeAround,
  placeBeside,
  type PopoverRect,
  popoverPlacementStyle,
  popoverRectOf,
  usePopoverPlacement,
} from "@/lib/popoverPlacement";

// Where a move popover sits: under
// what opened it — the page menu's button or the block — or over it where
// there's no room below, shortened where neither side has room for all of it.

/**
 * What it hangs from; `beside`, at the start side of a menu's row;
 * `whole`, shown whole however it was opened (useMovePopoverStyle), as a page block's move window (editor/PageBlockMoveDialog.tsx);
 * `under`, whole and never over it, but moved up into the window where the room under it falls short: a row's by ⌘⇧P.
 */
export type MovePopoverAnchor = PopoverRect & { beside?: boolean; whole?: boolean; under?: boolean };

const MARGIN = 12;
const GAP = 4;
// The share of the window's height it grows to at most (useMovePopoverStyle's cap).
const WINDOW_SHARE = 0.7;

/** The anchor of an element on the page, for a popover it opens. */
export function movePopoverAnchorOf(element: Element | null | undefined): MovePopoverAnchor | null {
  return popoverRectOf(element);
}

/** The popover's place, measured again as its content changes size. */
export function useMovePopoverStyle(
  anchor: MovePopoverAnchor | null | undefined,
  popoverRef: RefObject<HTMLElement | null>,
  contentKey: unknown,
  gap = GAP,
  /**
   * The most it grows to, where it has more room; else 70% of the window's
   * height, the cap
   * its other popovers' lists keep (RowMenuPlaced.tsx).
   */
  cap?: number,
  /**
   * Shown whole: under its line where that holds it, else over it where that
   * does, else under it moved up into the window over the line (291..711
   * under a line at 392..432), not cut short over it.
   */
  whole = false,
): CSSProperties | undefined {
  // Lined up with what opened it on the left, slid back 12px in from the
  // window's edge where it would run off. The dialog that shows it is the layer over the
  // page; this is only its place.
  const place = usePopoverPlacement(popoverRef, anchor ? (size, viewport) => anchor.beside
    ? placeBeside(anchor, size, viewport, { margin: MARGIN, gap: 0, prefer: "left", cap: cap ?? viewport.height * WINDOW_SHARE })
    : placeAround(anchor, size, viewport, { margin: MARGIN, gap, minHeight: 120, cap: cap ?? viewport.height * WINDOW_SHARE,
      whole: whole || anchor.whole === true || anchor.under === true, keepSide: anchor.under },
  ) : null, [anchor, contentKey, cap, whole], undefined, false);
  return anchor ? { position: "fixed", margin: 0, ...popoverPlacementStyle(place) } : undefined;
}
