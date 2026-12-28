import type { RefObject } from "react";
import { watchPageSize } from "../page/pageSizeWatch";

/** The page's scroll area a page's outline goes by, from a place inside it. */
export const outlineScope = (place: RefObject<HTMLElement | null>) => place.current?.closest<HTMLElement>("[data-page-scroll]") ?? null;

/** The body holding the page's blocks in its scroll area. */
export const outlineBody = (scope: HTMLElement | null) => scope?.querySelector<HTMLElement>('[role="region"][data-editor-page]') ?? null;

/**
 * Calls `read` after each frame the page scrolled in, or its window or its
 * body changed size in, is drawn — once a frame, and once as it starts: where
 * the blocks stand is read with the page laid out by then. Read as the frame
 * began, it laid out every line changed since the last frame first.
 */
export function followOutlinePage(scope: HTMLElement | null, read: () => void) {
  let frame = 0, drawn = 0;
  const update = () => {
    if (frame || drawn) return;
    frame = window.requestAnimationFrame(() => {
      frame = 0;
      drawn = window.setTimeout(() => { drawn = 0; read(); });
    });
  };
  update();
  window.addEventListener("scroll", update, { passive: true, capture: true });
  window.addEventListener("resize", update);
  // Blocks drawn after the page opened, or a line growing over a heading,
  // move the headings with no scroll: a page read before its blocks were
  // drawn showed its first heading until it was scrolled.
  const body = outlineBody(scope);
  const unwatch = body ? watchPageSize(body, update) : undefined;
  return {
    update,
    stop: () => {
      window.cancelAnimationFrame(frame);
      window.clearTimeout(drawn);
      window.removeEventListener("scroll", update, { capture: true });
      window.removeEventListener("resize", update);
      unwatch?.();
    },
  };
}

/**
 * How many of `count` blocks standing one under another have their top at
 * `line` or over it, halved for: `topOf` reads one block's top, undefined for
 * one not drawn (yet), which is passed over.
 */
export function blocksReaching(line: number, count: number, topOf: (index: number) => number | undefined) {
  let low = 0, high = count;
  while (low < high) {
    const middle = (low + high) >> 1;
    let at = middle;
    let top = topOf(at);
    while (top === undefined && ++at < high) top = topOf(at);
    if (top !== undefined && top <= line) low = at + 1; else high = middle;
  }
  return low;
}
