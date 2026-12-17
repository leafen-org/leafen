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
// The Mac or Windows app ends with the page in its window: it takes the page
// to a blank page so it goes as a browser's closed tab does, and nothing on
// it asks to stay first — the app ended without asking before
// (desktop/app_leave.go).
let appCloses = false;
let asked: BeforeUnloadEvent | null = null;
let askedTimer: ReturnType<typeof setTimeout> | undefined;
let staying: Array<() => void> = [];

const STAYS_AFTER_MS = 10_000;

// The app lets the page go itself (goForTheApp): first, once what it writes
// down with is ready (holdGoingStartFor), it goes as a closed
// tab does — its "pagehide", where it writes down what it hasn't sent — and
// it takes itself to the blank page only once what it wrote in IndexedDB
// then is written (holdGoingFor). A Mac app's page, taken there at once, lost
// those writes: WebKit stops a page's IndexedDB writes with the page (2026-12-07:
// 30,000 lines pasted and their tab closed at once, the 7,000 kept there and
// the lines' words were on neither the server nor the device; Chrome and
// Windows keep such writes).
const goingWrites = new Set<Promise<unknown>>();
// What the page writes down with, still being made ready as the app closes
// it in its first moment — the tab's key for sealing what it writes down
// (writtenDownSeal.ts) — is waited for before it goes: written down without
// it, nothing would be.
const goingStarts = new Set<Promise<unknown>>();
let goneForTheApp = false;
// The most the page takes to go so, below the app's own wait for it.
const APP_GOING_MOST_MS = 15_000;

// Then to the blank page, or, the app reloading the page (its 다시 불러오기), the page loaded again.
async function goForTheApp(reload: boolean) {
  const most = new Promise((done) => { setTimeout(done, APP_GOING_MOST_MS); });
  let late = false;
  void most.then(() => { late = true; });
  while (goingStarts.size && !late) await Promise.race([Promise.allSettled([...goingStarts]), most]);
  window.dispatchEvent(new PageTransitionEvent("pagehide", { persisted: false }));
  // What the step wrote down a moment after it (a microtask) is held too, and what writing that began.
  await Promise.resolve();
  while (goingWrites.size && !late) await Promise.race([Promise.allSettled([...goingWrites]), most]);
  goneForTheApp = true;
  if (reload) location.reload();
  else location.replace("about:blank");
}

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
  // An app that waits for the page asks so (a cancelable event); one that doesn't takes it to the blank page at once.
  window.addEventListener("leafen:app-closes-page", (event) => {
    appCloses = true;
    if (!event.cancelable || leaving) return;
    event.preventDefault();
    void goForTheApp(event instanceof CustomEvent && event.detail === "reload");
  });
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
 * Runs `leave` each time the page goes, after all that hears it go by the time
 * `last` was last called: what saves as the page goes has saved by then.
 *
 * Its place is taken anew at each `last`, and the one before given up only in
 * a later task. Something else may hear the page going before the app does, an
 * extension's script for one, and what the page was waiting for, cut off by
 * its going, runs on between the two: `last` is called then in the midst of
 * the going itself, and a browser calls no listener that came so, nor one
 * taken off. Taken off at once, its place was lost with it: nothing left with
 * the page, and the changes on their way stayed on the device until Leafen was
 * opened again there. The last of its places the browser still calls runs it.
 */
export function hearPageGoLast(leave: () => void): { last: () => void; stop: () => void } {
  if (typeof window === "undefined") return { last: () => undefined, stop: () => undefined };
  const places: { at: number; hear: (event: Event) => void }[] = [];
  let clearing: ReturnType<typeof setTimeout> | undefined;
  const giveUp = (gone: typeof places) => { for (const { hear } of gone) window.removeEventListener("pagehide", hear); };
  const last = () => {
    const place = { at: performance.now(), hear: (event: Event) => {
      if (!places.slice(places.indexOf(place) + 1).some(({ at }) => at < event.timeStamp)) leave();
    } };
    places.push(place);
    window.addEventListener("pagehide", place.hear);
    clearing ??= setTimeout(() => { clearing = undefined; giveUp(places.splice(0, places.length - 1)); });
  };
  last();
  return { last, stop: () => { clearTimeout(clearing); giveUp(places.splice(0)); } };
}

/** Holds a page the Mac or Windows app closes till `write`, begun as it goes, ends (goForTheApp). */
export function holdGoingFor(write: Promise<unknown>) {
  const held = write.then(() => undefined, () => undefined);
  goingWrites.add(held);
  void held.then(() => { goingWrites.delete(held); });
}

/** Holds a page the Mac or Windows app closes, before it writes down what it holds, till `ready` ends (goForTheApp). */
export function holdGoingStartFor(ready: Promise<unknown>) {
  const held = ready.then(() => undefined, () => undefined);
  goingStarts.add(held);
  void held.then(() => { goingStarts.delete(held); });
}

/** Whether an IndexedDB write begun now lands: not once a page the app closes is on its way to the blank page. */
export function deviceWritesLand() {
  return !goneForTheApp;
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
