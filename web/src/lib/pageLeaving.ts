// Whether this page is going away: from its "pagehide" (a reload, a closed
// window, another address) until it is shown again from the back-forward
// cache. A change saved then has no time to be kept on the device first, so
// it goes straight out in a request that outlives the page (apiTransport).
// The capturing listener is added as the module loads, before any field's
// own "pagehide" save, so those saves already see the page going.
//
// The page starts to go a little before that: from the browser's own
// "beforeunload", the browser cuts off what the page has out and refuses what
// it asks till the next address shows (lib/leavingRequests.ts). One nothing
// held there (a "Leave site?" ask holds it) counts as going till the page
// proves to stay: shown again, pressed or typed in, its window focused, or
// still here a while after (a link that only downloaded a file).

let leaving = false;
// The Mac or Windows app closes the page's tab or window: it takes the page
// to a blank page so it goes as a browser's closed tab does, and nothing on
// it asks to stay first — the app closed it without asking before
// (desktop/window_tabs_leave.go).
let appCloses = false;
let asked: BeforeUnloadEvent | null = null;
let askedTimer: ReturnType<typeof setTimeout> | undefined;
let staying: Array<() => void> = [];

const STAYS_AFTER_MS = 10_000;

function stays() {
  asked = null;
  clearTimeout(askedTimer);
  const waiting = staying;
  staying = [];
  for (const resume of waiting) resume();
}

if (typeof window !== "undefined") {
  window.addEventListener("pagehide", () => { leaving = true; }, { capture: true });
  window.addEventListener("pageshow", () => {
    leaving = false;
    stays();
  });
  window.addEventListener("leafen:app-closes-page", () => { appCloses = true; });
  // Heard before any other part of the page's (this listens from the module's loading), it keeps them from asking.
  window.addEventListener("beforeunload", (event) => {
    // The page's own check whether anything would ask first (lib/reloadAtRest.ts) is no leaving.
    if (!event.isTrusted) return;
    if (appCloses) event.stopImmediatePropagation();
    asked = event;
    clearTimeout(askedTimer);
    askedTimer = setTimeout(() => { if (!leaving) stays(); }, STAYS_AFTER_MS);
  }, { capture: true });
  const used = (event: Event) => {
    if (event.isTrusted && asked && !leaving && (event.type !== "focus" || event.target === window)) stays();
  };
  for (const type of ["pointerdown", "keydown", "focus"]) window.addEventListener(type, used, { capture: true });
}

export function pageLeaving() {
  return leaving;
}

/**
 * Whether the page is going: hidden for another address, or asked to go by
 * the browser with nothing holding it. Read once every "beforeunload"
 * listener has run, so one that asks first holds the page.
 */
export function pageGoing() {
  if (leaving) return true;
  return asked !== null && !asked.defaultPrevented && !(typeof asked.returnValue === "string" && asked.returnValue !== "");
}

/** Settles once the page proves to stay; while it goes, never. */
export function whenPageStays(): Promise<void> {
  if (!pageGoing()) return Promise.resolve();
  return new Promise((resume) => { staying.push(resume); });
}
