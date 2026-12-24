// How many of a row's tools stand in it, the rest going under a ⋯ at its end.
// They are measured once, as they are all drawn, before anything is seen; from
// then on the row's width alone says how many there is room for.
import { useLayoutEffect, useRef, useState, type RefObject } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";

/** `row`'s own children marked data-fit are its tools, `all` of them; `more` is the room the ⋯ takes. Shown again
 * (`shown`), a row that was away is measured then. */
export function useRowFit(row: RefObject<HTMLElement | null>, all: number, shown: boolean, more: number): number {
  const [fit, setFit] = useState(Infinity);
  const ends = useRef<number[]>([]);
  useLayoutEffect(() => {
    const bar = row.current;
    if (!bar || !shown) return;
    const look = () => {
      if (!bar.clientWidth) return;
      if (ends.current.length !== all) {
        const { start } = sidesOf(bar.getBoundingClientRect());
        const drawn = [...bar.querySelectorAll(":scope > [data-fit]")].map((one) => sidesOf(one.getBoundingClientRect()).end - start);
        if (drawn.length !== all) return setFit(Infinity);
        ends.current = drawn;
      }
      const room = bar.clientWidth - parseFloat(getComputedStyle(bar).paddingInlineEnd);
      setFit((ends.current.at(-1) ?? 0) <= room ? Infinity : Math.max(1, ends.current.filter((end) => end <= room - more).length));
    };
    look();
    const watch = new ResizeObserver(look);
    watch.observe(bar);
    return () => watch.disconnect();
  }, [all, shown, more, fit]);
  return fit;
}
