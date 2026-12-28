import { useEffect, useRef } from "react";
import { prefersReducedMotion } from "@/lib/motion";

/** How far one wheel event takes the map, in zoom levels a pixel turned: a mouse's notch of 100 makes it about an eighth larger. */
const LEVELS_PER_PIXEL = 1 / 612;
/** A step no larger than this is a finger's on a trackpad, which the map follows: 100 in such steps make it 1.6 times as large. */
const FINE_STEP = 4;
const LEVELS_PER_FINE_PIXEL = 1 / 140;
/** A larger step than this is one notch of a mouse, which the map glides over rather than jump. */
const NOTCH_STEP = 40;
const GLIDE_MS = 200;
/** A notch is three lines where the browser counts in lines, a page where it counts in pages. */
const PIXELS_PER_UNIT = [1, 100 / 3, 100];

/** How many pixels a wheel event turned, whatever the browser counts in; `deltaMode` is read first, as one that is asked for it answers in lines. */
function pixelsTurned(event: Pick<WheelEvent, "deltaMode" | "deltaY">) {
  const unit = PIXELS_PER_UNIT[event.deltaMode] ?? 1;
  return event.deltaY * unit;
}

/**
 * The zoom levels a turn of so many pixels is, up being larger. A turn of a
 * few pixels counts for more each than a mouse's notch does, and between the
 * two a longer turn is never less than a shorter one; back by as much, the map
 * is where it was.
 */
export function wheelLevels(pixels: number) {
  const turned = Math.abs(pixels);
  return -Math.sign(pixels) * Math.max(Math.min(turned, FINE_STEP) * LEVELS_PER_FINE_PIXEL, turned * LEVELS_PER_PIXEL);
}

/**
 * The wheel over a map: `onZoom` is told by how many levels to zoom and about
 * which point of the map. A trackpad's small steps are taken as they come; a
 * mouse's notch is spread over a fifth of a second, one turned during another
 * adding to what is left of it, unless less motion is asked for.
 */
export function useMapWheel(element: HTMLElement | null, onZoom: (levels: number, anchor: { left: number; top: number }) => void) {
  const zoom = useRef(onZoom);
  useEffect(() => { zoom.current = onZoom; });
  useEffect(() => {
    if (!element) return;
    let glide: { levels: number; done: number; from: number; anchor: { left: number; top: number } } | null = null;
    let frame = 0;
    const step = (now: number) => {
      if (!glide) return;
      const part = Math.min(1, Math.max(0, (now - glide.from) / GLIDE_MS));
      const done = glide.levels * (1 - (1 - part) ** 3);
      const { anchor } = glide, more = done - glide.done;
      if (part < 1) { glide.done = done; frame = requestAnimationFrame(step); } else glide = null;
      if (more) zoom.current(more, anchor);
    };
    const onWheel = (event: WheelEvent) => {
      event.preventDefault();
      const pixels = pixelsTurned(event);
      if (!pixels) return;
      const rect = element.getBoundingClientRect();
      const anchor = { left: event.clientX - rect.left, top: event.clientY - rect.top };
      const levels = wheelLevels(pixels);
      if (Math.abs(pixels) < NOTCH_STEP || prefersReducedMotion()) {
        zoom.current(levels, anchor);
        return;
      }
      glide = { levels: levels + (glide ? glide.levels - glide.done : 0), done: 0, from: performance.now(), anchor };
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(step);
    };
    element.addEventListener("wheel", onWheel, { passive: false });
    return () => {
      cancelAnimationFrame(frame);
      element.removeEventListener("wheel", onWheel);
    };
  }, [element]);
}
