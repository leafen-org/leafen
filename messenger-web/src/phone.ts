// On a phone one thing fills the screen at a time, as Slack's app: a tab's
// list, or what was opened from it, with the way back to the list — the
// arrow at its top, the phone's own back — kept in the browser's history.
import { useEffect, useRef, useSyncExternalStore, type TouchEvent } from "react";

const PHONE = window.matchMedia("(max-width: 767px)");
const told = new Set<() => void>();
let inside = false;
// The step just added for what is being opened, whose address comes next.
let fresh = false;
// Whether the page was inside something when it was loaded anew.
let left = false;

type Step = { inside?: boolean; over?: boolean };

// A page loaded anew (reloaded, or reopened by the browser) starts at its
// list: the step it was on had gone into something, and kept so, the way
// back would stay where it is. What was open there stays with it (address.ts).
if ((window.history.state as Step | null)?.inside) {
  const { inside: _, over: __, ...spot } = window.history.state as Step;
  window.history.replaceState(spot, "");
  left = true;
}

function set(next: boolean): void {
  if (inside === next) return;
  inside = next;
  for (const one of told) one();
}

/** Whether the screen is a phone's width now. */
export const narrow = () => PHONE.matches;

// Whether a computer's screen shows one thing at a time too (oneAtATime.ts).
let simple = false;
const single = () => narrow() || simple;

/** Has a computer's screen show one thing at a time, or everything again. */
export function oneAtATime(on: boolean): void {
  if (simple === on) return;
  simple = on;
  // A computer's page loaded anew is where it was.
  if (on && left) (window.history.replaceState({ ...(window.history.state as object | null), inside: true }, ""), set(true));
  left = false;
  if (!single()) set(false);
}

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
  if (!single() || inside) return;
  window.history.pushState({ inside: true }, "");
  fresh = true;
  set(true);
}

/** Back to the list. */
export function goOut(): void {
  if ((window.history.state as { inside?: boolean } | null)?.inside) window.history.back();
  else set(false);
}

/** A step to what is inside nothing, with what is kept beside it (spot). */
export function stepOut(spot: object): void {
  window.history.pushState(spot, "");
  set(false);
}

/** Whether a step back on a phone came to the list. */
export const backAtList = () => single() && !(window.history.state as { inside?: boolean } | null)?.inside;

/** Keeps the address with what is open, and what is kept beside it (spot):
 * a new step, but for the first and for the step just taken from the list. */
export function keepAddress(path: string, first: boolean, spot: object): void {
  const step = window.history.state as Step | null;
  if (first || fresh) window.history.replaceState({ ...(step?.inside && { inside: true }), ...(step?.over && { over: true }), ...spot }, "", path);
  else window.history.pushState({ ...(inside && single() && { inside: true }), ...spot }, "", path);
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

// The step just added is the address of the move that added it alone: what
// was open already, chosen again, keeps its address, and the next move is a
// step of its own — the way back goes through it.
for (const kind of ["pointerdown", "keydown"] as const) document.addEventListener(kind, () => void (fresh = false), true);

/** Whether the keys are a phone's: its return starts a new line, as Slack's
 * app, and its send button sends. */
export const phoneKeys = () => narrow() && window.matchMedia("(pointer: coarse)").matches;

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
    if (!open || !single()) return;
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
