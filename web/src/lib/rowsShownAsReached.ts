import { useEffect, useState } from "react";

// The rows a long list draws at first, and adds each time its end comes into
// view: every row is reached by scrolling, and none is drawn long before it
// can be seen.
const ROWS_AT_ONCE = 50;

/**
 * A list's rows drawn as its end is reached: the first ones, then more each
 * time the element `end` takes — put after the last row drawn — comes into
 * view, until every row is drawn. `from` starts it over (a new search, another
 * group opened).
 */
export function useRowsShownAsReached<T>(rows: readonly T[], from: unknown) {
  const [shown, setShown] = useState(ROWS_AT_ONCE);
  const [endAt, setEndAt] = useState<HTMLElement | null>(null);
  useEffect(() => setShown(ROWS_AT_ONCE), [from]);
  const more = shown < rows.length;
  useEffect(() => {
    if (!endAt || !more || typeof IntersectionObserver === "undefined") return;
    // Made again as each window is drawn, so an end still in view draws the next one.
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) setShown((count) => count + ROWS_AT_ONCE);
    });
    observer.observe(endAt);
    return () => observer.disconnect();
  }, [endAt, more, shown]);
  return { rows: more ? rows.slice(0, shown) : rows, end: more ? setEndAt : null };
}
