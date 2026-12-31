import { scrollIntoViewNearest } from "./scrollIntoViewNearest";

/** The scrollers waiting for the frame that puts them at their start, each with how to put it there now. */
const waiting = new Map<Element, () => void>();

/**
 * Puts scrollers back at their start in the frame being drawn, once that
 * frame has laid them out and before it paints, and only those not there
 * already. Set as a press's draw ended, a scroll position made the browser
 * work out the styles and layout the draw had just changed there and then,
 * even one already at the start (2026-11-14: a database's view settings,
 * 18–145 elements and 2–13 ms of layout at each "레이아웃" row or "←", NAS
 * condition, CPU ×2). Read and set after the frame's own layout, it costs
 * nothing more. Armed before the draw, as the press that changes the screen
 * runs, it goes before other observers drawing in that frame (PanelHeading).
 *
 * What scrolls to a part or row of the new screen meanwhile calls
 * scrollStartsNow first, and stays where it put it. A scroll event alone
 * says nothing of that: the browser itself moves a scroller whose content
 * got shorter, as far as it still reaches, and says so by the same event
 * (2026-12-30: a phone's settings opened 48px down, the first line out of
 * sight, where the last row of the list left them). Only a control of the
 * new screen that took the focus stays in sight. Returns how to call it off.
 */
export function scrollStartBeforePaint(scrollers: readonly (Element | null | undefined)[]): () => void {
  const targets = scrollers.filter((scroller): scroller is Element => Boolean(scroller));
  if (!targets.length) return () => undefined;
  if (typeof ResizeObserver === "undefined") {
    for (const target of targets) target.scrollTop = 0;
    return () => undefined;
  }
  let frame = 0;
  const left = new Set(targets), moved = new Set<EventTarget>();
  const scrolled = (event: Event) => { if (event.target) moved.add(event.target); };
  const letGo = (target: Element) => {
    left.delete(target);
    if (waiting.get(target) === starts.get(target)) waiting.delete(target);
    target.removeEventListener("scroll", scrolled);
    observer.unobserve(target);
    if (!left.size) window.cancelAnimationFrame(frame);
  };
  const start = (target: Element) => {
    if (!left.has(target)) return;
    letGo(target);
    if (target.isConnected && target.scrollTop !== 0) target.scrollTop = 0;
  };
  const starts = new Map(targets.map((target) => [target, () => start(target)]));
  const observer = new ResizeObserver(() => {
    for (const target of [...left]) {
      start(target);
      const focused = document.activeElement;
      if (moved.has(target) && focused instanceof HTMLElement && focused !== target && target.contains(focused)) scrollIntoViewNearest(focused);
    }
  });
  for (const [target, now] of starts) {
    waiting.set(target, now);
    target.addEventListener("scroll", scrolled, { passive: true });
    observer.observe(target);
  }
  const stop = () => { for (const target of [...left]) letGo(target); };
  // A scroller with no box has no first notice and nothing to scroll: let go
  // once the next frame has begun, so a later resize moves nothing.
  frame = window.requestAnimationFrame(() => { frame = window.requestAnimationFrame(stop); });
  return stop;
}

/**
 * Puts the scrollers around an element at their start now, those still
 * waiting for their frame: called before the element is brought into sight,
 * which is measured from there and then stays.
 */
export function scrollStartsNow(element: Element | null | undefined) {
  if (element) for (const [scroller, start] of [...waiting]) if (scroller.contains(element)) start();
}

/** Brings an element of a screen that may be just opening into sight in it. */
export function showInScreen(element: Element | null | undefined, block: "start" | "center" | "nearest") {
  scrollStartsNow(element);
  element?.scrollIntoView({ block });
}
