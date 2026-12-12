import type { Placement } from "@floating-ui/dom";
import type { PopoverRect, PopoverRequest } from "./popoverPlacement";

/**
 * Where the dark tip stands by the window's edges, light and dark alike: its
 * box stands flush with what it names and the drawn tip sits its gap further
 * off, and that box keeps 4px from the window's edges, the gap not counted,
 * so a tip stays under its control as long as it can (a block's "+" near the
 * window's foot keeps its tip under it, drawn past the foot by its gap). By
 * the window's side it slides to 4px from it (the page's "⋯" tip). The top
 * edge is taken alike; tips beside what they name keep the popovers' margin.
 */
export const TIP_EDGE = 4;

/**
 * How a dark tip lines up with what it names along its side: centred on it
 * (the emoji picker's "랜덤"), except under the emoji picker's groups bar,
 * where each tip starts where its button starts, 6 under its 32px button,
 * its end left free, so a row of tips doesn't cover its neighbours
 * (EmojiCatalogPanel).
 */
export const GROUP_BAR_TIP = "bottom-start" satisfies Placement;

/** What a dark tip `gap` from its anchor on `placement`'s side is placed by (usePopoverPlacement). */
export function tipRequest(anchor: PopoverRect, placement: Placement, gap: number): PopoverRequest {
  const beside = placement.startsWith("left") || placement.startsWith("right");
  return { anchor, placement, gap, options: beside ? {} : { margin: TIP_EDGE, marginY: TIP_EDGE - gap } };
}

/** Whether a tip `height` high stands under what it names at `rect` (iconTips). */
export function tipFitsBelow(rect: Pick<DOMRect, "bottom">, height: number) {
  return rect.bottom + height + TIP_EDGE <= window.innerHeight;
}

/** Whether a tip `height` high stands over what it names at `rect` (iconTips). */
export function tipFitsAbove(rect: Pick<DOMRect, "top">, height: number) {
  return rect.top - height >= TIP_EDGE;
}
