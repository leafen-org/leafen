import { type RefObject, useLayoutEffect } from "react";

/**
 * The page area (AppShell's .main) stacks on its own, so the browser keeps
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
 * in the page rather than on the body, a screen over the whole window, the
 * find bar at the window's corner, a drag's copy where the browser has no
 * top layer for it, the choosing box carried past the page — holds the page
 * area in the window's own stacking while it does (data-page-floats on the
 * body), so it lies over them as before.
 * Letting go of it, or taking it again, has the browser go through the page
 * once (some 0.5 s at CPU ×4 on that page): most of these never come on such
 * a page, and the menus mostly are drawn on the body.
 */
const holders = new Set<object>();
const PAGE = "[data-app-main]";

function sync() {
  document.body.toggleAttribute("data-page-floats", holders.size > 0);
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
/**
 * The windows, menus and tips open now (overlayLayer.ts): the body says
 * whether any is (data-layer-open), and one drawn in the page area rather
 * than on the body holds it — over the sidebar, over a window drawn on the
 * body before it, as it lay.
 */
export function markOpenLayers(drawn: ReadonlyArray<Element | null | undefined>) {
  document.body.toggleAttribute("data-layer-open", drawn.length > 0);
  const inPage = drawn.some((element) => element?.isConnected && element.closest(PAGE) !== null);
  if (inPage === holders.has(LAYERS)) return;
  if (inPage) holders.add(LAYERS); else holders.delete(LAYERS);
  sync();
}
