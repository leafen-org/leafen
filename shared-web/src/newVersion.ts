// The one way an open screen of Leafen's learns that what it was drawn from
// was replaced on the server — a new build of the server's own screens, or a
// new version of an app installed — for every app on the server alike: the
// documents (web/src/lib/serviceWorker.ts), each service's screens
// (newBuildCard.ts), the app platform's frame and the pages' app frames.
//
// Looked for at the same moments everywhere: as the tab shows again, and
// each minute it shows (whenNewerMayHaveCome); the documents look too as
// their server answers after being away. What a screen then says is the
// documents' own words, "A new version of the app is available" with
// Refresh (newVersionWords.ts), and it stays until the person takes it. A
// screen is never opened anew by itself here: what the person is writing in
// it is theirs, and its page may not keep it.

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
 * Follows the build of an app's screens served under `base` (its
 * import.meta.env.BASE_URL), calling `newer` once the server serves another:
 * the build list beside its page (app-files.json, shared-web/build/
 * appFiles.mjs) no longer names a module this page started from. Each build
 * names its files by their content, so the list of another build names
 * others. A list that doesn't come says nothing, and the next moment looks
 * again. Returns what stops it.
 */
export function followNewBuild(base: string, newer: () => void): () => void {
  if (typeof window === "undefined") return () => undefined;
  const started = startModules(base);
  if (started.length === 0) return () => undefined;
  let told = false;
  let looking = false;
  const look = () => {
    if (told || looking) return;
    looking = true;
    void fetch(`${base}app-files.json`, { cache: "no-store", credentials: "same-origin" })
      .then((response) => (response.ok ? (response.json() as Promise<{ sizes?: unknown }>) : null))
      .then((list) => {
        const sizes = list?.sizes;
        if (told || !sizes || typeof sizes !== "object" || started.every((path) => path in sizes)) return;
        told = true;
        stop();
        newer();
      })
      .catch(() => undefined)
      .finally(() => { looking = false; });
  };
  const stop = whenNewerMayHaveCome(look);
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
 * serves another. A page can hold many screens of one thing — an app's
 * blocks, a database's cells — and a browser several such pages: the server
 * is asked once a minute in the browser, by whichever screen looks first,
 * and what it said is kept in the browser's storage, where every other
 * screen of it reads it, and hears it at once. What was heard before a
 * screen was drawn never counts against it. Returns what stops it.
 */
export function followServed({ key, drawn, read, also }: Served, newer: () => void): () => void {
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
    newer();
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
