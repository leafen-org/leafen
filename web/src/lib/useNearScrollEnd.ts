import { type RefObject, useEffect, useRef } from "react";

/**
 * Calls `onNear` once `target` comes within `distance` px under the foot of
 * what scrolls the page (`[data-page-scroll]`, else the window), as a
 * database page's board loads a column's next cards before its end shows.
 * The watch starts afresh whenever `key` changes, so a target still near
 * after more have drawn asks again. `lowerHalf` counts it only from the
 * middle of what shows down: a list with more of the page under it reads on
 * as its end comes up from below, not when the page was brought to what
 * stands under it (those parts would be pushed away as it grew).
 */
export function useNearScrollEnd(target: RefObject<HTMLElement | null>, onNear: (() => void) | undefined, distance: number, key: unknown,
  { lowerHalf = false }: { lowerHalf?: boolean } = {}) {
  const latest = useRef(onNear);
  latest.current = onNear;
  const watching = !!onNear;
  useEffect(() => {
    const element = target.current;
    if (!watching || !element || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver(([entry]) => {
      if (entry?.isIntersecting) latest.current?.();
    }, { root: element.closest("[data-page-scroll]"), rootMargin: `${lowerHalf ? "-50%" : "0px"} 0px ${distance}px 0px` });
    observer.observe(element);
    return () => observer.disconnect();
  }, [distance, key, lowerHalf, target, watching]);
}
