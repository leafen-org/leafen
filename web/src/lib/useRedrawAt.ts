import { useEffect, useReducer } from "react";

// The longest a timer waits: past it a browser fires it at once.
const LONGEST_WAIT_MS = 2 ** 31 - 1;

/**
 * Draws its component again as the clock reaches `instant`, for what holds
 * only until then: a page's verification running out while the page is open.
 */
export function useRedrawAt(instant: string | null | undefined) {
  const [, redraw] = useReducer((count: number) => count + 1, 0);
  const at = instant ? Date.parse(instant) : Number.NaN;
  useEffect(() => {
    if (!(at > Date.now())) return undefined;
    let timer = 0;
    const wait = () => {
      timer = window.setTimeout(() => { if (Date.now() < at) wait(); else redraw(); }, Math.min(at - Date.now(), LONGEST_WAIT_MS));
    };
    wait();
    return () => window.clearTimeout(timer);
  }, [at]);
}
