import { useEffect, useState } from "react";

/** How long the start screen's first picture waits for what isn't known of it yet, so nothing on it moves as the rest comes. */
const KNOWN_WAIT_MS = 1_500;

/** Whether a part of the start screen is drawn: once it is known, and at the latest after a moment; never put away again. */
export function useShownOnceKnown(known: boolean): boolean {
  const [shown, setShown] = useState(known);
  if (known && !shown) setShown(true);
  useEffect(() => {
    if (shown) return undefined;
    const timer = window.setTimeout(() => setShown(true), KNOWN_WAIT_MS);
    return () => window.clearTimeout(timer);
  }, [shown]);
  return shown;
}
