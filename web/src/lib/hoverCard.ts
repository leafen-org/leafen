import { popoverAnchorHeld, popoverRectOf } from "./popoverAnchor";
import { layerTakesEscape } from "./overlayLayer";
import type { PopoverRect } from "./popoverPlacement";

/**
 * The keys a card shown while the pointer rests on a mention (a page's, a
 * data source's, a link's, a date's, a person's name) takes: none, so
 * writing goes on under it (Escape at the caret chooses the line, a second
 * lets it go, a letter goes into the line and Backspace takes it out, the
 * card staying each time until the pointer leaves its mention). What is under
 * the card answers the key while the card stays. An Escape nothing on the
 * page answered goes to a window or menu open under the card, which the
 * layers hand Escape to from the top (overlayLayer.ts), so the card ends
 * before that hand-off when one is open (layerTakesEscape); so does a key
 * whose work took the card's mention away (a Backspace over it, a panel
 * closed). Its layer is passed over by a surface's Escape (`escapeGoesOn`),
 * so the text under it does its own Escape work.
 */
export function listenHoverCardKeys(shown: () => Element | null, end: () => void): () => void {
  // After every listener on the page has had the key and before the window's, where the layers route Escape: added
  // again as each key comes in, so it is the document's last.
  const after = (event: KeyboardEvent) => {
    const mention = shown();
    if (mention && (!mention.isConnected || event.key === "Escape" && !event.defaultPrevented && layerTakesEscape())) end();
  };
  const before = () => {
    document.removeEventListener("keydown", after);
    document.addEventListener("keydown", after);
  };
  document.addEventListener("keydown", before, true);
  return () => {
    document.removeEventListener("keydown", before, true);
    document.removeEventListener("keydown", after);
  };
}

/** A mention card's layer: Escape goes on to what holds the focus under it (listenHoverCardKeys). */
export const HOVER_CARD_LAYER = { escapeGoesOn: true } as const;

/**
 * Where a mention's card stands: where its mention was as it came, kept at
 * that spot of the mention's block, so it doesn't slide away from the
 * pointer while letters typed before its mention move the mention on under
 * it, yet goes with the block wherever the page moves it — scrolled, or its
 * column moved over as a side peek opens or closes or the sidebar folds. A
 * mention in no block, or one whose block has gone, moves only as what
 * holds it scrolls (popoverAnchorHeld).
 */
export function hoverCardAnchor(mention: Element): PopoverRect | null {
  const at = popoverRectOf(mention);
  if (!at) return null;
  const held = popoverAnchorHeld(at);
  let block = mention.closest<HTMLElement>("[data-block-id]");
  if (!block) return held;
  const id = block.dataset.blockId ?? "", from = block.getBoundingClientRect(), spot = { top: at.top, bottom: at.bottom, left: at.left, right: at.right };
  const moved = (axis: "x" | "y") => {
    // A block drawn anew is found again by its id.
    if (!block?.isConnected) block = document.querySelector<HTMLElement>(`[data-block-id="${CSS.escape(id)}"]`);
    if (!block) return null;
    const now = block.getBoundingClientRect();
    return axis === "x" ? now.left - from.left : now.top - from.top;
  };
  return {
    get contextElement() { return held.contextElement; },
    get top() { const y = moved("y"); return y === null ? held.top : spot.top + y; },
    get bottom() { const y = moved("y"); return y === null ? held.bottom : spot.bottom + y; },
    get left() { const x = moved("x"); return x === null ? held.left : spot.left + x; },
    get right() { const x = moved("x"); return x === null ? held.right : spot.right + x; },
  };
}
