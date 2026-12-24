// The person comes back to the page from another window or tab, where they may
// have changed what it shows: it is asked again then, by one rule everywhere.

/** How long before a list is asked for again, however often the person comes and goes. */
const REST = 10_000;

type Rule = { rest?: number; expecting?: () => boolean };

/**
 * Calls `read` when it is asked for: at once, but not more than once in
 * `rest`; asked sooner than that, once it is time — or, the page out of sight
 * by then, not till it is asked again, which `owed` says meanwhile.
 * `expecting` says they went to change it just now, so it is asked at once.
 */
export function rested(read: () => void, { rest = REST, expecting }: Rule = {}): { ask: () => void; owed: () => boolean; stop: () => void } {
  let due = 0;
  let last = -Infinity;
  let waiting = false;
  const now = () => {
    window.clearTimeout(due);
    due = 0;
    waiting = false;
    last = performance.now();
    read();
  };
  return {
    ask: () => {
      const wait = last + rest - performance.now();
      if (wait <= 0 || expecting?.()) return now();
      waiting = true;
      due ||= window.setTimeout(() => (document.hidden ? (due = 0) : now()), wait);
    },
    owed: () => waiting,
    stop: () => window.clearTimeout(due),
  };
}

/**
 * Calls `read` as the person comes back to the page, as `rested` does. Only
 * another window or tab is away: the keyboard going to a frame on the page and
 * back is no coming back, and a window brought forward that says so twice
 * comes back once. `ask` asks by the same rule for another reason it may have
 * changed, the two sharing one reading; `stop` ends it.
 */
export function comingBack(read: () => void, rule?: Rule): { ask: () => void; stop: () => void } {
  if (typeof window === "undefined" || typeof document === "undefined") return { ask: read, stop: () => undefined };
  // Opened behind another, the page is first seen by coming to it.
  let away = document.hidden || !document.hasFocus();
  const { ask, stop } = rested(read, rule);
  const left = () => (away ||= document.hidden || !document.hasFocus());
  const back = () => {
    if (!away || document.hidden) return;
    away = false;
    ask();
  };
  const seen = () => (document.hidden ? left() : back());
  window.addEventListener("blur", left);
  window.addEventListener("focus", back);
  document.addEventListener("visibilitychange", seen);
  return {
    ask,
    stop: () => {
      stop();
      window.removeEventListener("blur", left);
      window.removeEventListener("focus", back);
      document.removeEventListener("visibilitychange", seen);
    },
  };
}

/** Calls `read` as the person comes back to the page (comingBack); answers how to stop. */
export const onComingBack = (read: () => void, rule?: Rule): (() => void) => comingBack(read, rule).stop;
