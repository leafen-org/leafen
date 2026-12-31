// The one way an open screen of Leafen's learns that what it was drawn from
// was replaced on the server — a new build of the server's own screens, or a
// new version of an app installed — for every app on the server alike: the
// documents (web/src/lib/serviceWorker.ts), each service's screens
// (newBuildCard.ts), the app platform's frame and the pages' app frames.
//
// Looked for at the same moments everywhere: as the tab shows again, and
// each minute it shows (whenNewerMayHaveCome); the documents look too as
// their server answers after being away, and a service's screens as a module
// of theirs fails to load (followNewBuild). What a screen then says is the
// documents' own words, "A new version of the app is available" with
// Refresh (newVersionWords.ts), and it stays until the person takes it. A
// screen is never opened anew by itself here: what the person is writing in
// it is theirs, and its page may not keep it.

import { followsServer } from "./serverMoved";

/** How often a tab in sight looks again. */
export const LOOK_EVERY_MS = 60_000;

/**
 * Runs `look` as the tab shows again, and each minute it shows; a tab out
 * of sight asks nothing. Returns what stops it.
 */
export function whenNewerMayHaveCome(look: () => void): () => void {
  const shown = () => {
    if (document.visibilityState === "visible") look();
  };
  document.addEventListener("visibilitychange", shown);
  const timer = window.setInterval(shown, LOOK_EVERY_MS);
  return () => {
    document.removeEventListener("visibilitychange", shown);
    window.clearInterval(timer);
  };
}

/** The build's modules the page started from, under `base`, by their paths: its entry, and one it runs first (the office's). */
function startModules(base: string): string[] {
  return [...document.querySelectorAll<HTMLScriptElement>('script[type="module"][src]')]
    .map((script) => new URL(script.src, window.location.href).pathname)
    .filter((path) => path.startsWith(`${base}assets/`));
}

/**
 * Whether the server serves another build of the screens under `base` than
 * the one this page started from: the build list beside its page
 * (app-files.json, shared-web/build/appFiles.mjs) no longer names a module
 * the page started with. Each build names its files by their content, so the
 * list of another build names others. Null where the list doesn't come. A
 * screen nothing else is asked of learns here that its server moved
 * (serverMoved.ts).
 */
async function servesAnother(base: string, started: string[]): Promise<boolean | null> {
  try {
    const response = await fetch(`${base}app-files.json`, { cache: "no-store", credentials: "same-origin" });
    followsServer(`${base}app-files.json`, response);
    const sizes = response.ok ? ((await response.json()) as { sizes?: unknown } | null)?.sizes : null;
    return !sizes || typeof sizes !== "object" ? null : !started.every((path) => path in sizes);
  } catch {
    return null;
  }
}

// The builds this page follows, by their base: a screen whose code didn't come asks them (anotherBuildServed).
const followed = new Map<string, () => Promise<boolean>>();

/**
 * Whether an error is the page's own code not coming, or coming cut short,
 * as the browsers word it: Chrome's and Firefox's "dynamically imported
 * module", Safari's "Importing a module script failed" and "Load failed",
 * the build's loader's "Unable to preload", a file read cut short.
 */
export function codeDidNotCome(error: unknown): boolean {
  if (!(error instanceof Error)) return false;
  return error.name === "SyntaxError" || /dynamically imported module|module script failed|unable to preload|loading chunk|load failed/i.test(error.message);
}

/**
 * Whether code a screen needed didn't come because the server went to
 * another build of the screens this page follows meanwhile: the files the
 * page started from are no longer the server's. Where so, the page's notice
 * of the new version shows at once too, rather than at its next look.
 */
export async function anotherBuildServed(): Promise<boolean> {
  const answers = await Promise.all([...followed.values()].map((ask) => ask()));
  return answers.includes(true);
}

/**
 * Follows the build of an app's screens served under `base` (its
 * import.meta.env.BASE_URL), calling `newer` once the server serves another
 * (servesAnother). A list that doesn't come says nothing, and the next moment
 * looks again. A module of the page's own that fails to load is such a
 * moment too: after a new build went up, the code a click or a screen needed
 * is the first to say so, and nothing it waits for ever comes. Returns what
 * stops it.
 */
export function followNewBuild(base: string, newer: () => void): () => void {
  if (typeof window === "undefined") return () => undefined;
  const started = startModules(base);
  if (started.length === 0) return () => undefined;
  let told = false;
  let asking: Promise<boolean> | null = null;
  const ask = (): Promise<boolean> => {
    if (told) return Promise.resolve(true);
    asking ??= servesAnother(base, started).then((another) => {
      asking = null;
      if (another !== true || told) return told;
      told = true;
      stop();
      newer();
      return true;
    });
    return asking;
  };
  const look = () => void ask();
  const failed = (error: unknown) => {
    if (codeDidNotCome(error)) look();
  };
  const preloadFailed = (event: Event) => failed((event as Event & { payload?: unknown }).payload);
  const unanswered = (event: PromiseRejectionEvent) => failed(event.reason);
  window.addEventListener("vite:preloadError", preloadFailed);
  window.addEventListener("unhandledrejection", unanswered);
  followed.set(base, ask);
  const stopMoments = whenNewerMayHaveCome(look);
  const stop = () => {
    stopMoments();
    window.removeEventListener("vite:preloadError", preloadFailed);
    window.removeEventListener("unhandledrejection", unanswered);
  };
  return stop;
}

// What another screen heard this recently stands for a look: a screen's own
// look of a minute before is older than this when it looks next.
const HEARD_FOR_MS = LOOK_EVERY_MS - 5_000;

/** What the server said last in this browser: what it serves, and when it was asked. */
type Heard = { digest: string; at: number };

function heardOf(value: string | null): Heard | null {
  try {
    const heard = JSON.parse(value ?? "") as Partial<Heard> | null;
    return typeof heard?.digest === "string" && typeof heard.at === "number" ? { digest: heard.digest, at: heard.at } : null;
  } catch {
    return null;
  }
}

function readHeard(key: string): Heard | null {
  try {
    return heardOf(window.localStorage.getItem(key));
  } catch {
    return null;
  }
}

function keepHeard(key: string, heard: Heard): void {
  try {
    window.localStorage.setItem(key, JSON.stringify(heard));
  } catch {
    // A browser that keeps nothing has each screen ask for itself.
  }
}

/** What a screen follows on the server: the package of an app it was drawn from, say. */
export type Served = {
  /** The browser storage name what was heard is kept under, one for each thing followed (a server's scoped name). */
  key: string;
  /** What the screen was drawn from, as the server names it. */
  drawn: string;
  /** Asks the server what it serves now; undefined or "" where it didn't say. */
  read: () => Promise<string | undefined>;
  /**
   * More moments to look at besides the shared ones, at once past what
   * another screen heard — a change the server told of, say. Returns what
   * stops it.
   */
  also?: (look: () => void) => () => void;
};

/**
 * Follows what a screen was drawn from, calling `newer` once the server
 * serves another, with what it serves. A page can hold many screens of one thing — an app's
 * blocks, a database's cells — and a browser several such pages: the server
 * is asked once a minute in the browser, by whichever screen looks first,
 * and what it said is kept in the browser's storage, where every other
 * screen of it reads it, and hears it at once. What was heard before a
 * screen was drawn never counts against it. Returns what stops it.
 */
export function followServed({ key, drawn, read, also }: Served, newer: (served: string) => void): () => void {
  if (typeof window === "undefined" || !drawn) return () => undefined;
  const since = Date.now();
  let told = false;
  let looking = false;
  // A look asked past what was heard while one was on its way goes once it answers.
  let again = false;
  const judge = (digest: string) => {
    if (told || digest === "" || digest === drawn) return;
    told = true;
    stop();
    newer(digest);
  };
  const look = (past = false) => {
    if (told) return;
    if (looking) {
      again ||= past;
      return;
    }
    const kept = readHeard(key);
    const now = Date.now();
    if (!past && kept && Math.abs(now - kept.at) < HEARD_FOR_MS) {
      if (kept.at >= since) judge(kept.digest);
      return;
    }
    // Marked as asked, with nothing heard yet, before the answer comes: the other screens wait for it.
    keepHeard(key, { digest: "", at: now });
    looking = true;
    void read()
      .then((digest) => {
        if (typeof digest !== "string" || digest === "") return;
        keepHeard(key, { digest, at: now });
        judge(digest);
      })
      .catch(() => undefined)
      .finally(() => {
        looking = false;
        if (again) {
          again = false;
          look(true);
        }
      });
  };
  const heard = (event: StorageEvent) => {
    const said = event.key === key ? heardOf(event.newValue) : null;
    if (said && said.at >= since) judge(said.digest);
  };
  window.addEventListener("storage", heard);
  const stopMoments = whenNewerMayHaveCome(() => look());
  const stopAlso = also?.(() => look(true));
  const stop = () => {
    window.removeEventListener("storage", heard);
    stopMoments();
    stopAlso?.();
  };
  return stop;
}
