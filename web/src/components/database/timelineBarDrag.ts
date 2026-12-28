import type { MutableRefObject } from "react";
import { letGoChosen } from "@/lib/carriedChoice";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import type { ScrollAxis } from "@/lib/edgeAutoScroll";
import { heldEdgeScroll } from "@/lib/heldEdgeScroll";
import { readsRightToLeft } from "@/lib/readingDirection";
import { timelineTableCover } from "./timelineShownEdge";

/** Where the pointer is, and where that is on the lanes as they stood when the bar was pressed: scrolled since, further on. */
export type BarPointer = { clientX: number; clientY: number; onLanes: { clientX: number; clientY: number } };

/** A press on a bar as its drag follows it: where it was, the lanes it is in, and where they stood then. */
export type BarPress = { clientX: number; clientY: number; lanes: HTMLElement; left: number; top: number };

export function barPress(bar: Element, { clientX, clientY }: { clientX: number; clientY: number }): BarPress | null {
  const lanes = bar.closest<HTMLElement>("[data-timeline-lanes]"), box = lanes?.getBoundingClientRect();
  return lanes && box ? { clientX, clientY, lanes, left: box.left, top: box.top } : null;
}

/**
 * A timeline's bar pressed to move or stretch, followed by the pointer until
 * it is let go (`released`), and given up (`givenUp`): the bars go back where
 * they were and nothing is written. Escape gives it up: the view's chosen
 * bars are let go and the release that follows opens nothing — `suppressOpen`
 * stays set until that release has passed. Held near an edge of the days or of
 * the page, resting or not, it scrolls them on (heldEdgeScroll; the days from
 * a table laid over them on, along `axes`), the bar going on under it, as it
 * does while a wheel scrolls them. The browser taking the press for
 * itself (`pointercancel`: a finger's press the page scrolls under, sent by
 * Chrome on Android at clientX 0) gives it up too, never lands it: taken as a
 * release, the bar was written as dragged to the screen's edge; no release
 * follows it, and what was chosen stays so.
 */
export function listenTimelineBarDrag({ press, axes, moved, released, givenUp, suppressOpen }: {
  press: BarPress | null;
  axes: readonly ScrollAxis[];
  moved(pointer: BarPointer): void;
  released(pointer: BarPointer): void;
  givenUp(): void;
  suppressOpen: MutableRefObject<boolean>;
}) {
  const listening = new AbortController(), options = { signal: listening.signal };
  let pointer: { clientX: number; clientY: number } | null = null;
  const where = ({ clientX, clientY }: { clientX: number; clientY: number }): BarPointer => {
    const now = press?.lanes.isConnected ? press.lanes.getBoundingClientRect() : press;
    return { clientX, clientY, onLanes: press && now ? { clientX: clientX + press.left - now.left, clientY: clientY + press.top - now.top } : { clientX, clientY } };
  };
  const scroll = heldEdgeScroll({ held: () => press?.lanes ?? null, axes, pressed: press ?? { clientX: 0, clientY: 0 }, across: daysShown,
    // A press that has gone nowhere yet opens its row where it is let go.
    at: () => suppressOpen.current ? pointer : null, moved: () => { if (pointer) moved(where(pointer)); } });
  options.signal.addEventListener("abort", () => scroll.stop());
  window.addEventListener("pointermove", (event) => {
    pointer = { clientX: event.clientX, clientY: event.clientY };
    moved(where(pointer));
    scroll.follow();
  }, options);
  window.addEventListener("pointerup", (event) => released(where(event)), options);
  window.addEventListener("pointercancel", () => {
    listening.abort();
    suppressOpen.current = false;
    givenUp();
  }, options);
  window.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || imeComposing(event)) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    listening.abort();
    suppressOpen.current = true;
    window.addEventListener("pointerup", () => {
      const swallow = (click: MouseEvent) => { click.stopImmediatePropagation(); click.preventDefault(); };
      window.addEventListener("click", swallow, { capture: true });
      window.setTimeout(() => { window.removeEventListener("click", swallow, { capture: true }); suppressOpen.current = false; }, 0);
    }, { capture: true, once: true });
    letGoChosen();
    givenUp();
  }, { capture: true, signal: listening.signal });
  return () => listening.abort();
}

/** The left and right of a timeline's days as they show, a table laid over their start apart. */
function daysShown(scroller: HTMLElement): readonly [number, number] {
  const box = scroller.getBoundingClientRect(), left = box.left + scroller.clientLeft, right = left + scroller.clientWidth;
  if (!scroller.matches("[data-timeline-canvas]")) return [left, right];
  const cover = timelineTableCover(scroller);
  return readsRightToLeft(scroller) ? [left, right - cover] : [left + cover, right];
}
