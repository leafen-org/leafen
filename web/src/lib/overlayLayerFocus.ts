import type { RefObject } from "react";
import { createFocusManager } from "@react-aria/focus";
import type { OverlayLayerOptions } from "./overlayLayer";
import { fieldFocusOnOpen, raisesKeyboard } from "./screenKind";

// How a window or menu (overlayLayer.ts) takes the focus as it opens and is
// named while it is drawn.

/**
 * A layer with nothing to focus yet — its content still coming — takes the
 * focus itself, so the page under it doesn't keep it, and gives it to its
 * first control once one comes (2026-10-28: the first run's outside address
 * window showed "살펴보는 중…" four seconds with the focus on the page).
 */
export function focusLayerItself(layer: { ref: RefObject<HTMLElement | null> }, root: HTMLElement): () => void {
  if (!root.hasAttribute("tabindex")) root.tabIndex = -1;
  // The window is read by its own title (nameByHeading), so it takes the
  // focus once that is drawn, or after a moment without one (2026-10-28:
  // drawn with the product's mark alone, it was read as "Leafen", its title
  // a tenth of a second behind).
  const nowhere = () => {
    const active = document.activeElement;
    return !active || active === document.body || active === document.documentElement;
  };
  const enter = () => { if (nowhere()) root.focus({ preventScroll: true }); };
  if (root.querySelector("h2")) enter();
  const late = window.setTimeout(enter, 800);
  // A frame later, so a view's own entry (viewEntryFocus.ts) goes first.
  let frame = 0;
  const done = () => { observer.disconnect(); window.clearTimeout(late); };
  const observer = new MutationObserver(() => {
    if (frame) return;
    frame = window.requestAnimationFrame(() => {
      frame = 0;
      if (document.activeElement !== root && !nowhere()) done();
      else if (createFocusManager(layer.ref).focusFirst({ tabbable: true })) done();
      else if (root.querySelector("h2")) enter();
    });
  });
  observer.observe(root, { childList: true, subtree: true });
  return () => {
    done();
    if (frame) window.cancelAnimationFrame(frame);
  };
}
const FIRST_CONTROL = 'input:not([type="hidden"]):not(:disabled), textarea:not(:disabled), select:not(:disabled), button:not(:disabled), a[href], [contenteditable="true"], [tabindex]';
/**
 * On a touch screen a window opens with the keyboard down, so the keyboard
 * doesn't cover what the window shows (the settings, the trash, a new token
 * window): a field it names for the focus waits for a
 * tap (fieldFocusOnOpen, screenKind.ts), and the window itself takes the
 * focus. A window for typing says so (typesOnPhone), as search.
 */
export function phoneFieldWaits(layer: { modal: boolean }, entry: OverlayLayerOptions["initialFocus"], root: HTMLElement | null, types: boolean) {
  if (!layer.modal || types || !root || fieldFocusOnOpen()) return false;
  // A window naming no field enters at its first control, a field as well
  // (2026-11-13: the new token window's name raised the iPad's keyboard).
  const field = entry === "first" || entry === "opener" || entry === undefined || !entry.current
    ? [...root.querySelectorAll<HTMLElement>(FIRST_CONTROL)].find((control) => control.tabIndex >= 0 && control.getClientRects().length > 0)
    : entry.current;
  return raisesKeyboard(field);
}
/**
 * A modal window with no name of its own is named by its heading, as
 * that comes and changes (2026-10-28: the first run's window had none, so
 * the window itself, focused while it loaded, was read as only "dialog").
 */
let layerHeadings = 0;
export function nameByHeading(root: HTMLElement) {
  const named = root.hasAttribute("data-layer-named");
  if (root.getAttribute("role") !== "dialog" || root.hasAttribute("aria-label")
    || (root.hasAttribute("aria-labelledby") && !named)) return;
  // A window's own title is its h2; an h1 above it is the product's mark.
  const heading = root.querySelector<HTMLElement>("h2") ?? root.querySelector<HTMLElement>("h1, h3, [role=heading]");
  if (!heading) {
    if (named) { root.removeAttribute("aria-labelledby"); root.removeAttribute("data-layer-named"); }
    return;
  }
  if (!heading.id) heading.id = `layer-heading-${++layerHeadings}`;
  if (root.getAttribute("aria-labelledby") !== heading.id) root.setAttribute("aria-labelledby", heading.id);
  root.setAttribute("data-layer-named", "");
}
/**
 * An update's clock a press opened its version history from leaves the focus
 * on the page as that closes, by × or Escape, so the next key rings nothing;
 * opened by the keys, the history gives the clock its focus back.
 */
export function pressedUpdateClock(opener: HTMLElement, byKeys: boolean) {
  return !byKeys && opener.matches("[data-page-update-version]");
}
