import { type RefObject, useLayoutEffect } from "react";

/**
 * Marks the box of a simple table that has more than the box shows
 * (data-cut), so that one cut inside the page fades there and one that fits
 * has neither the fade nor the layer it is drawn in (EditorSimpleTable). The
 * room a cut one keeps to scroll out of the fade (--simple-table-end-clear)
 * cuts none by itself. It follows the sizes of the box and what it holds,
 * never the scroll, which only says whether its end is reached (data-at-end).
 */
export function useSimpleTableCut(ref: RefObject<HTMLElement | null>) {
  useLayoutEffect(() => {
    const scroller = ref.current;
    const canvas = scroller?.firstElementChild;
    if (!scroller || !canvas) return undefined;
    // Off by less than a pixel at the end, where the box's own width isn't whole.
    const scrolled = () => {
      scroller.toggleAttribute("data-at-end", Math.abs(scroller.scrollLeft) + scroller.clientWidth >= scroller.scrollWidth - 1);
    };
    // Its first call comes before the table is first painted.
    const observer = new ResizeObserver(() => {
      const clear = scroller.hasAttribute("data-cut") ? parseFloat(getComputedStyle(canvas).getPropertyValue("--simple-table-end-clear")) || 0 : 0;
      scroller.toggleAttribute("data-cut", scroller.scrollWidth - clear > scroller.clientWidth);
      scrolled();
    });
    observer.observe(scroller);
    observer.observe(canvas);
    scroller.addEventListener("scroll", scrolled, { passive: true });
    return () => {
      observer.disconnect();
      scroller.removeEventListener("scroll", scrolled);
      scroller.removeAttribute("data-cut");
      scroller.removeAttribute("data-at-end");
    };
  }, [ref]);
}
