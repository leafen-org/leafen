import type { MutableRefObject } from "react";
import { letGoChosen } from "@/lib/carriedChoice";
import { imeComposing } from "@/lib/fieldKeyBoundary";

/**
 * A timeline's bar pressed to move or stretch, followed by the pointer until
 * it is let go (`released`), and given up (`givenUp`): the bars go back where
 * they were and nothing is written. Escape gives it up, as Notion's (seen
 * 2026-11-24 in Chrome at 1685, dpr 1, a synthetic database, its timeline
 * showing its table: a bar moved alone along the days, two chosen bars
 * carried up a lane and along a day, a bar stretched by its end — each time
 * the bars, their days and their order were as before, the faint copies and
 * the days marked over the bars gone, none chosen, and the pointer's further
 * moves moved nothing): the view's chosen bars are let go and the release
 * that follows opens nothing — `suppressOpen` stays set until that release
 * has passed. The browser taking the press for itself (`pointercancel`: a
 * finger's press the page scrolls under, sent by Chrome on Android at
 * clientX 0) gives it up too, never lands it: taken as a release, the bar
 * was written as dragged to the screen's edge; no release follows it, and
 * what was chosen stays so.
 */
export function listenTimelineBarDrag({ moved, released, givenUp, suppressOpen }: {
  moved(event: PointerEvent): void;
  released(event: PointerEvent): void;
  givenUp(): void;
  suppressOpen: MutableRefObject<boolean>;
}) {
  const listening = new AbortController(), options = { signal: listening.signal };
  window.addEventListener("pointermove", moved, options);
  window.addEventListener("pointerup", released, options);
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
