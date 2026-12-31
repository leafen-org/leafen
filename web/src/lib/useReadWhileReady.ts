import { useEffect, useRef } from "react";

const READ_EVERY_MS = 5_000;

/**
 * Reads again, while a link stands on the screen ready to copy, whether it is
 * still one: every few seconds the window is seen and as it is come back to.
 * Another window of its person's, or another owner, turns a link off, and no
 * other sign of that comes here (2026-12-28: one turned off was sent on, and
 * whoever got it was told it was off).
 */
export function useReadWhileReady(ready: boolean, read: (signal: AbortSignal) => unknown) {
  const now = useRef(read);
  now.current = read;
  useEffect(() => {
    if (!ready) return undefined;
    const controller = new AbortController();
    // One at a time: on a slow line the next waits for the one still being read.
    let reading = false;
    const look = async () => {
      if (reading || document.visibilityState !== "visible") return;
      reading = true;
      try {
        await now.current(controller.signal);
      } finally {
        reading = false;
      }
    };
    const timer = window.setInterval(look, READ_EVERY_MS);
    window.addEventListener("focus", look);
    document.addEventListener("visibilitychange", look);
    return () => {
      controller.abort();
      window.clearInterval(timer);
      window.removeEventListener("focus", look);
      document.removeEventListener("visibilitychange", look);
    };
  }, [ready]);
}
