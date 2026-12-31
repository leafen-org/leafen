import { type RefObject, useLayoutEffect } from "react";
import { holdHoverUntilPointerMoves } from "./pointerHover";

/**
 * The page area (pageArea.module.css) stacks on its own, so the browser keeps
 * its painting as one piece while something outside it changes: each block
 * of a page is a piece of the stacking of its own (position: relative, some
 * 120,000 on a page of 30,000 lines), and in the window's own stacking the
 * browser went through them all again at every paint anywhere — a menu, a
 * toast, a hover in the sidebar (2026-12-07, a page of 30,000 lines at CPU
 * ×4: Paint 110–130 ms each; under 2 ms so).
 *
 * Stacked so, whatever the page draws lies under all that lies beside or over
 * it: the sidebar, the band above the page, a window or menu drawn on the
 * body. What it draws to float out over those — a window, menu or tip drawn
 * in the page rather than on the body, a screen over the whole window, a
 * drag's copy where the browser has no top layer for it, the choosing box
 * carried past the page — holds the page area in the window's own stacking
 * while it does (data-page-floats on the body), so it lies over them as
 * before.
 * Letting go of it, or taking it again, has the browser go through the page
 * once (some 0.5 s at CPU ×4 on that page): most of these never come on such
 * a page, and the menus mostly are drawn on the body. A box a page opens
 * often, the find bar at the window's corner, is drawn on the body instead
 * (floatHost).
 */
const holders = new Set<object>();
const PAGE = "[data-app-main]";

function sync() {
  document.body.toggleAttribute("data-page-floats", holders.size > 0);
}

/**
 * Where a box that the page drawn at `inPage` opens over the window is drawn:
 * the body, beside the page area, when the page is drawn in it — there the box
 * lies over the sidebar and the panel docked beside the page while the page
 * area keeps its own stacking, as no hold changes it (a find bar held it on a
 * page of 30,000 lines: some 130 ms more at each open and 100 at each close,
 * on a modest laptop's processor). The band above the page (--topbar-height) is the
 * window's own, set on the root and the body, so a box there stands under it
 * as it did in the page area. A published site's stands in the site's own
 * frame, whose colours it keeps (its light or dark is the site's). Null, in
 * its place, for a page drawn elsewhere (a peek's).
 */
export function floatHost(inPage: Element | null | undefined): HTMLElement | null {
  const area = inPage?.closest(PAGE);
  return area ? area.closest<HTMLElement>("[data-site-slug]") ?? document.body : null;
}

/** Holds the page area in the window's own stacking until the returned call. */
export function holdPageFloat(): () => void {
  const owner = {};
  holders.add(owner);
  sync();
  return () => { if (holders.delete(owner)) sync(); };
}

/** Holds it while `element`, drawn in the page area, floats out of it; nothing for one drawn elsewhere (a peek's, the body's). */
export function floatOutOfPage(element: Element | null | undefined): (() => void) | undefined {
  return element?.closest(PAGE) ? holdPageFloat() : undefined;
}

/** Holds it while `active` and the element at `ref` is drawn in the page area. */
export function usePageFloat(ref: RefObject<Element | null>, active: boolean) {
  useLayoutEffect(() => (active ? floatOutOfPage(ref.current) : undefined), [active, ref]);
}

// What makes a box stack on its own, its parts kept inside it whatever their z-index.
function stacksOnItsOwn(style: CSSStyleDeclaration) {
  return (style.position !== "static" && style.zIndex !== "auto") || style.position === "fixed" || style.position === "sticky"
    || Number(style.opacity) < 1 || style.transform !== "none" || style.filter !== "none" || style.isolation === "isolate"
    || /paint|layout|strict|content/.test(style.contain) || /transform|opacity|filter|z-index/.test(style.willChange);
}

/**
 * Holds it while a drag's see-through copy of a row (dragReorderLine.ts),
 * laid beside the row so its list's styles reach it, is in the page — where
 * the browser has no popovers to lay it in the top layer — unless
 * something between it and the page area already stacks on its own under
 * z-index 1 or less (a block's), which keeps the copy in it as before. It is
 * let go once the copy is gone: taken out of its list, or found gone as the
 * pointer comes up.
 */
export function holdWhileCarried(copy: HTMLElement) {
  const area = copy.closest(PAGE);
  if (!area) return;
  let outer: Element | null = null;
  for (let at = copy.parentElement; at && at !== area; at = at.parentElement) if (stacksOnItsOwn(getComputedStyle(at))) outer = at;
  if (outer && !(Number(getComputedStyle(outer).zIndex) > 1)) return;
  const release = holdPageFloat(), parent = copy.parentElement;
  const done = () => { if (copy.isConnected) return; release(); watch.disconnect(); window.removeEventListener("pointerup", later, true); window.removeEventListener("pointercancel", later, true); };
  const later = () => window.setTimeout(done, 0);
  const watch = new MutationObserver(done);
  if (parent) watch.observe(parent, { childList: true });
  window.addEventListener("pointerup", later, true);
  window.addEventListener("pointercancel", later, true);
}

/** The page area's box, read once a mark carried across the window starts: a mark reaching past it floats out. */
export function pageBox(element: Element | null | undefined): DOMRect | null {
  return element?.closest(PAGE)?.getBoundingClientRect() ?? null;
}

const LAYERS = {};
let chosenOpen = false;
let layerOpen = false;
let layersDrawn: ReadonlyArray<Element | null | undefined> = [];
// The parts whose styles stand over an open layer (overOpenLayers).
const overParts = new Set<Element>();

/**
 * A part that stands over the windows, menus and tips while any is open — the
 * toasts' layer — as a ref: it carries `data-over-layer` meanwhile, till its
 * element goes, for its styles. The body's own mark (data-layer-open) is for
 * the code alone: asked of it over the toasts, every element of the page was
 * gone through for them as the first layer opened and the last closed — each
 * tip too — some 25 ms on a page of 30,000 lines at CPU ×2.
 */
export function overOpenLayers(part: Element | null) {
  if (!part) return undefined;
  overParts.add(part);
  part.toggleAttribute("data-over-layer", layerOpen);
  return () => { overParts.delete(part); };
}

/**
 * The windows, menus and tips open now (overlayLayer.ts): the body says
 * whether any is (data-layer-open), so do the parts over them
 * (overOpenLayers), and one drawn in the page area rather
 * than on the body holds it — over the sidebar, over a window drawn on the
 * body before it, as it lay. `chosen`: whether a window, menu or picker is
 * among them (a tip is not); the last of those gone, what a pointer brings
 * out under it waits for the pointer to move (holdHoverUntilPointerMoves).
 */
export function markOpenLayers(drawn: ReadonlyArray<Element | null | undefined>, chosen = drawn.length > 0) {
  if (chosenOpen && !chosen) holdHoverUntilPointerMoves("closed", layersDrawn);
  chosenOpen = chosen;
  layersDrawn = drawn;
  if (layerOpen !== drawn.length > 0) {
    layerOpen = drawn.length > 0;
    for (const part of overParts) part.toggleAttribute("data-over-layer", layerOpen);
  }
  document.body.toggleAttribute("data-layer-open", layerOpen);
  const inPage = drawn.some((element) => element?.isConnected && element.closest(PAGE) !== null);
  if (inPage === holders.has(LAYERS)) return;
  if (inPage) holders.add(LAYERS); else holders.delete(LAYERS);
  sync();
}
