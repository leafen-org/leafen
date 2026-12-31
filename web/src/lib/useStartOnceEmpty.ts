import { useLayoutEffect, useRef } from "react";

/**
 * What scrolls a list wider than its room sideways. As the list empties it goes back to its start, where the line that
 * says so stands: left scrolled to the rows' last columns, it would keep that line out of sight.
 */
export function useStartOnceEmpty(empty: boolean) {
  const scroller = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (empty && scroller.current) scroller.current.scrollLeft = 0;
  }, [empty]);
  return scroller;
}
