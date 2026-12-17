// A screen's code that doesn't arrive within the wait fails as code that
// couldn't load (2026-10-17: a stalled connection could leave a screen on its
// placeholder for good); the boundary around it says so where the screen
// would be (components/ScreenLoadBoundary.tsx).
import { errorField } from "./errorField";
import { drawFailedStylesAgain } from "./failedAppFiles";
import { pageGoing, whenPageStays } from "./pageLeaving";

const SCREEN_LOAD_WAIT_MS = 30_000;

/**
 * Code asked for as the page stands, as a read is (lib/leavingRequests.ts).
 * A page asked to go has the files it has out cut off, and is refused those it
 * asks for, till the next address shows: a screen still coming then was said
 * to have failed, its card and an error reference drawn on the page being
 * left. So code asked for then waits till the page proves to stay, and code
 * cut off then is asked for again once it does, its style sheets first;
 * whoever waits on it waits on, quietly, and a page that goes takes the wait
 * with it. Code that fails in a page that stays fails as it did.
 */
export function codeAsPageStands<T>(ask: () => Promise<T>): Promise<T> {
  if (pageGoing()) return whenPageStays().then(() => codeAsPageStands(ask));
  return ask().catch((error: unknown) => {
    if (!pageGoing()) throw error;
    return whenPageStays().then(drawFailedStylesAgain).then(() => codeAsPageStands(ask));
  });
}

/**
 * How much longer than its load's own wait a screen's late code is waited for
 * before the page loads again for it: over a slow link (a server seconds
 * away, dozens of files through a browser's six connections) it is still on
 * its way then (ErrorBoundary, ScreenLoadBoundary).
 */
export const LATE_CODE_GRACE_MS = 120_000;

/**
 * The load — one begun already, or code asked for as the page stands
 * (codeAsPageStands) — failing when it takes longer than the wait. The wait counts only
 * while the tab shows: a tab behind others that a new build reloaded is given
 * little of a busy machine, and its code came after the wait there, leaving
 * it on "화면을 불러오는 데 시간이 걸리고 있습니다" with an error reference,
 * which a moment in front would have drawn (2026-11-12, tabs reloaded behind
 * others on a new build).
 */
export function withLoadDeadline<T>(code: Promise<T> | (() => Promise<T>), waitMs = SCREEN_LOAD_WAIT_MS): Promise<T> {
  const load = typeof code === "function" ? codeAsPageStands(code) : code;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let left = waitMs, since = 0;
  let late: () => void = () => {};
  const lateness = new Promise<never>((_, reject) => {
    late = () => reject(Object.assign(new Error("A screen's code didn't arrive in time."), {
      code: "LEAFEN_SCREEN_LOAD_TIMEOUT" as const,
      stillComing: load,
    }));
  });
  const hidden = () => typeof document !== "undefined" && document.visibilityState === "hidden";
  const count = () => {
    if (timer !== undefined || hidden()) return;
    since = Date.now();
    timer = setTimeout(late, left);
  };
  const follow = () => {
    if (!hidden()) {
      count();
      return;
    }
    if (timer === undefined) return;
    clearTimeout(timer);
    timer = undefined;
    left = Math.max(0, left - (Date.now() - since));
  };
  count();
  if (typeof document !== "undefined") document.addEventListener("visibilitychange", follow);
  return Promise.race([load, lateness]).finally(() => {
    clearTimeout(timer);
    if (typeof document !== "undefined") document.removeEventListener("visibilitychange", follow);
  });
}

/**
 * The load a screen gave up on, which may yet arrive. On a machine busy enough
 * every tab that reloaded for a new build sat on the error screen with its
 * code there a little later (2026-11-05: 53 seconds, 18 tabs).
 */
export function screenCodeStillComing(error: unknown): Promise<unknown> | null {
  if (errorField(error, "code") !== "LEAFEN_SCREEN_LOAD_TIMEOUT") return null;
  return (errorField(error, "stillComing") as Promise<unknown> | undefined) ?? null;
}

const SCREEN_LOAD_FAILED = "leafenScreenLoadFailed";

/** What a screen's code load threw, marked as such: no fault of the screen, only its code not here. */
export function screenLoadFailure(error: unknown): Error {
  const failure = error instanceof Error ? error : new Error(String(error));
  try {
    Object.defineProperty(failure, SCREEN_LOAD_FAILED, { value: true });
  } catch {
    // A frozen error stays unmarked; its message may still name the file.
  }
  return failure;
}

/** Whether an error is a screen's code not loading, rather than a screen failing to draw. */
export function isScreenLoadFailure(error: unknown) {
  return error instanceof Error
    && ((error as unknown as Record<string, unknown>)[SCREEN_LOAD_FAILED] === true || screenCodeStillComing(error) !== null);
}
