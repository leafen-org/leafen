// On a phone one thing fills the screen at a time, as Slack's app: a tab's
// list, or what was opened from it, with the way back to the list — the
// arrow at its top, the phone's own back — kept in the browser's history.
import { useEffect, useRef, useSyncExternalStore, type TouchEvent } from "react";

const PHONE = window.matchMedia("(max-width: 767px)");
const told = new Set<() => void>();
let inside = false;
// The step just added for what is being opened, whose address comes next.
let fresh = false;

// A page loaded anew (reloaded, or reopened by the browser) starts at its
// list: the step it was on had gone into something, and kept so, the way
// back would stay where it is.
if ((window.history.state as { inside?: boolean } | null)?.inside) window.history.replaceState(null, "");

function set(next: boolean): void {
  if (inside === next) return;
  inside = next;
  for (const one of told) one();
}

/** Whether the screen is a phone's width now. */
export const narrow = () => PHONE.matches;

export const useNarrow = () =>
  useSyncExternalStore((tell) => {
    PHONE.addEventListener("change", tell);
    return () => PHONE.removeEventListener("change", tell);
  }, narrow);

/** Whether what was opened fills the phone's screen, not the list. */
export const useInside = () =>
  useSyncExternalStore((tell) => {
    told.add(tell);
    return () => told.delete(tell);
  }, () => inside);

/** From the list into what it opens. */
export function goIn(): void {
  if (!narrow() || inside) return;
  window.history.pushState({ inside: true }, "");
  fresh = true;
  set(true);
}

/** Back to the list. */
export function goOut(): void {
  if ((window.history.state as { inside?: boolean } | null)?.inside) window.history.back();
  else set(false);
}

/** Whether a step back on a phone came to the list. */
export const backAtList = () => narrow() && !(window.history.state as { inside?: boolean } | null)?.inside;

/** Keeps the address with what is open: a new step, but for the first and
 * for the step just taken from the list. */
export function keepAddress(path: string, first: boolean): void {
  if (first || fresh) window.history.replaceState(window.history.state, "", path);
  else window.history.pushState(inside && narrow() ? { inside: true } : null, "", path);
  fresh = false;
}

// With the keyboard up only the part of the screen above it shows: the
// messenger takes that height, as a phone's app does, its head kept in sight
// and the box written in just over the keys; what the browser slid up to
// show the box comes back, the box showing already. Zoomed in, the screen is
// left where the reader moved it.
const seen = window.visualViewport;
function fitSeen(): void {
  const root = document.documentElement.style;
  // The keys up, the tabs along the bottom stay under them, as an app's do.
  document.documentElement.toggleAttribute("data-keys-up", Boolean(seen && narrow() && document.documentElement.clientHeight - seen.height * seen.scale > 120));
  if (!seen || !narrow()) {
    root.removeProperty("--seen-height");
    return;
  }
  root.setProperty("--seen-height", `${Math.round(seen.height * seen.scale)}px`);
  if (seen.scale <= 1.01 && (seen.offsetTop > 0 || window.scrollY > 0)) window.scrollTo(0, 0);
}
seen?.addEventListener("resize", fitSeen);
seen?.addEventListener("scroll", fitSeen);
PHONE.addEventListener("change", fitSeen);
fitSeen();

window.addEventListener("popstate", (event) => {
  fresh = false;
  set(Boolean((event.state as { inside?: boolean } | null)?.inside));
});

// A row that leads somewhere leads there on a phone too, the place already
// open behind the list among them.
document.addEventListener(
  "click",
  (event) => {
    const at = event.target as Element | null;
    if (at?.closest?.("[data-leads]")) goIn();
  },
  true,
);

/** Something over what is open (a thread, a pane): the phone's back closes
 * it alone. */
export function useLayer(open: boolean, close: () => void): void {
  const now = useRef(close);
  now.current = close;
  useEffect(() => {
    if (!open || !narrow()) return;
    let gone = false;
    const back = () => {
      gone = true;
      now.current();
    };
    window.history.pushState({ inside: true, over: true }, "");
    window.addEventListener("popstate", back);
    return () => {
      window.removeEventListener("popstate", back);
      // Closed by its own button: its step goes, unless another was taken.
      if (!gone) setTimeout(() => (window.history.state as { over?: boolean } | null)?.over && window.history.back());
    };
  }, [open]);
}

/** A finger held on something for a moment: what it can do opens, where a
 * pointer's hovering would show it. */
export function useHold(run: () => void) {
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const stop = () => clearTimeout(timer.current);
  useEffect(() => stop, []);
  return {
    onTouchStart: (event: TouchEvent) => {
      stop();
      if (!narrow() || event.touches.length !== 1 || (event.target as Element).closest("button, a, input, textarea, video, audio, [contenteditable]")) return;
      timer.current = setTimeout(() => {
        navigator.vibrate?.(10);
        run();
      }, 450);
    },
    onTouchMove: stop,
    onTouchEnd: stop,
    onTouchCancel: stop,
  };
}
