import { fetchFailedAppFilesAgain } from "./failedAppFiles";
import { reloadKeepingPlace } from "./reloadKeepingPlace";
import { serverHealthForPress, serverSaysAwayNow } from "./serverAnswers";

// A file of the app's that failed to load in a page is fetched again only by
// a new load of the page: a browser keeps a module it couldn't fetch as
// failed for as long as the page stays — Chrome fails every later import of
// it at once, asking the server nothing. A page link's first load in an
// app's own browser, which turns the offline worker down and can drop a
// request as the page loads, met it twice (2026-11-29): the screen's code
// asked for again by "다시 시도" failed again, the press seeming to do
// nothing while a reload opened the page; and the first screen's language
// that didn't come drew every word as its key, with no way on. Where a new
// load alone can meet the file failed still (an iPhone home screen web app),
// the files that failed are fetched first (failedAppFiles.ts).

// A press of "다시 시도": how long it shows it is trying at least, and how
// long a load again that hasn't taken the page yet (its address not
// answering) keeps the press before it can be pressed again.
const PRESS_SHOWN_MS = 600;
const PRESS_STAYS_MS = 10_000;

const wait = (ms: number) => new Promise<void>((done) => { setTimeout(done, ms); });

/**
 * Whether the server said it is away within a press's wait
 * (serverHealthForPress). A question this page asked that hears nothing at
 * all says nothing of the server — this page's own requests may be what is
 * stuck, which a new load asks anew — and neither does one still out when
 * the wait is.
 */
async function serverSaidAway(): Promise<boolean> {
  return await serverHealthForPress() === "away";
}

/**
 * "다시 시도" on a screen whose code didn't come does what a reload does:
 * it loads the page again, keeping what is open over it — code still on its
 * way is asked for anew the same way — unless the server says it is away,
 * where a reload would only leave for the browser's error page. The page
 * stays then, resolving false once the press has shown it tried, and the
 * screen's boundary goes on waiting for the server; it resolves false too
 * while a load again hasn't taken the page PRESS_STAYS_MS after.
 */
export async function loadScreenCodeAgain(): Promise<boolean> {
  const pressedAt = performance.now();
  if (!(await serverSaidAway())) {
    reloadKeepingPlace();
    await wait(PRESS_STAYS_MS);
    return false;
  }
  const shown = performance.now() - pressedAt;
  if (shown < PRESS_SHOWN_MS) await wait(PRESS_SHOWN_MS - shown);
  return false;
}

// Shared with the page's own loading screen, which loads the page once more
// for a file of the app's that failed as an element's (public/theme-init.js).
const RELOAD_KEY = "leafen:older-build-reload";
const RELOAD_ONCE_MS = 30_000;

function appDrawn() {
  const boot = document.getElementById("boot-screen");
  return Boolean(document.getElementById("root")?.hasChildNodes() || boot?.hidden);
}

/**
 * A file the app needs before it first draws failed: the page loads once
 * more, as its loading screen does for the files it names, while nothing is
 * drawn yet and the server doesn't say it is away (an answer, or nothing
 * heard at all, which a new load asks anew) — resolving true as it goes.
 * Once the app has drawn, the server says it is away, or the page loaded
 * again for this a moment ago, it stays (false).
 */
export async function loadPageAgainBeforeDrawn(): Promise<boolean> {
  if (typeof window === "undefined" || appDrawn()) return false;
  if (await serverSaysAwayNow() || appDrawn()) return false;
  try {
    if (Date.now() - Number(window.sessionStorage.getItem(RELOAD_KEY) || 0) < RELOAD_ONCE_MS) return false;
    window.sessionStorage.setItem(RELOAD_KEY, String(Date.now()));
  } catch {
    return false;
  }
  void fetchFailedAppFilesAgain().then(() => window.location.reload());
  return true;
}
