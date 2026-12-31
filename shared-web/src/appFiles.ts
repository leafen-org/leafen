// An app's own build files (its modules and styles under <base>assets/)
// that failed in this page, by address: each is fetched anew, past every
// cache, before the page loads again for them. One rule for every app on the
// server — the documents' screens (web/src/lib/failedAppFiles.ts) and each
// service's (watchServiceAppFiles below). A file failed when it didn't come —
// heard as its element's error: a screen's code comes with a <link> for it
// and the code it needs first, so also where the failure itself names no
// file (Safari's) — or when it came cut short.
//
// On an iPhone home screen web app a new load of the page alone didn't
// bring such a file: two reloads in a row failed on the same file the
// server had again, and the page opened only once the file had been
// fetched (2026-12-10, iPhone 17 simulator, iOS 27) — a browser keeping
// the failed file as it was until something asks for it again. Asked for
// past every cache here, through an offline worker where one is in charge
// (which keeps what comes in place of its copy), the next load gets the file.
//
// A browser that ends while it is writing a file into its cache can keep
// the part it had and answer with it as the whole file ever after: killed a
// few seconds into a first visit, Chrome started again with the app's main
// module ending partway, and the app never opened in it again, reloads
// included (2026-12-14). A module cut short fails as it is read, wherever it
// was cut (shared-web/build/wholeModules.mjs), with a
// SyntaxError: the page's own first script hears one the page starts with
// (the documents' public/theme-init.js, a service's
// shared-web/classic/app-files-again.js); one loaded later names no file, so
// the files this page read are measured against the sizes the build lists for
// them (its build list's "sizes", shared-web/build/appFiles.mjs) and those
// that came short are the failed ones. A style sheet cut short fails nowhere:
// the files are measured once the start has settled where they came from a
// copy kept on the device. Each file found cut short is fetched anew at once,
// which mends the browser's copy for any load after.

import { cutFiles, fetchWhole, loadPageAgainOnce, mendFolder, noteReadsIn, readKept, watchFolder, type WholeFolder } from "./wholeFiles";

const FETCH_AGAIN_MS = 5_000;

export type AppFilesPlace = {
  /** The app's address its build is served under, ending in a slash: "/", "/messenger/". */
  base: string;
  /** The build list naming each build file's size by its path, under "sizes". */
  list: string;
  /**
   * The app's offline worker keeps only whole files: a page it is in charge
   * of is never measured at the start's end, and files it answered count as
   * none kept on the device.
   */
  workerKeepsWhole?: boolean;
};

let place: (WholeFolder & { workerKeepsWhole: boolean }) | null = null;
// The files that failed, by address, with the size each has whole where that is known.
const failed = new Map<string, number>();
let measuring: Promise<boolean> | null = null;
let measuringAll = false;

function ownBuildFile(address: string): string | null {
  if (!place) return null;
  try {
    const url = new URL(address, window.location.href);
    return url.origin === window.location.origin && url.pathname.startsWith(place.folder) ? url.href : null;
  } catch {
    return null;
  }
}

// Its name read so the reading itself can't fail, whatever shape the failure has.
function brokeAsRead(error: unknown): boolean {
  if ((typeof error !== "object" || error === null) && typeof error !== "function") return false;
  try {
    return Reflect.get(error, "name") === "SyntaxError";
  } catch {
    return false;
  }
}

function noteFailedLoad(event: Event) {
  const target = event.target;
  const named = target instanceof HTMLLinkElement ? target.href : target instanceof HTMLScriptElement ? target.src : "";
  // A module read cut short names its file in the error, the page's start's
  // (its first script hears those before this runs) or a later script's.
  const cut = !named && event instanceof ErrorEvent && brokeAsRead(event.error) ? event.filename : "";
  const file = ownBuildFile(named || cut);
  if (!file) return;
  if (!failed.has(file)) failed.set(file, 0);
  if (cut) void fetchAgain();
}

/**
 * Listens, once in a page, for the app's own build files under `base` that
 * fail in it, and notes the ones it reads with their bytes.
 */
export function listenForAppFiles({ base, list, workerKeepsWhole = false }: AppFilesPlace): void {
  if (typeof window === "undefined" || place) return;
  place = { folder: `${base}assets/`, list, workerKeepsWhole };
  window.addEventListener("error", noteFailedLoad, true);
  // A module loaded later that failed as it was read: through the build's
  // loader (its preload helper) or on its own, unanswered.
  const heard = (error: unknown) => { if (brokeAsRead(error)) noteModuleFailure(); };
  window.addEventListener("vite:preloadError", (event) => heard((event as Event & { payload?: unknown }).payload));
  window.addEventListener("unhandledrejection", (event) => heard(event.reason));
  watchFolder(place);
}

/**
 * A module that failed as it loaded, or a screen that couldn't be drawn of
 * its code: one that broke as it was read names no file, and one that came
 * empty only lacks what was asked of it, so the files this page read are
 * measured for one cut short.
 */
export function noteModuleFailure(): void {
  void measureReadFiles();
}

/**
 * Fetches anew the build files that this page, or a frame of its own
 * (`frame`), read cut short, for what can be drawn again without the page
 * loading again. Resolves whether there was one, and all have come whole.
 */
export function mendAppFilesRead(frame?: Window): Promise<boolean> {
  if (!place) return Promise.resolve(false);
  if (frame) noteReadsIn(frame);
  return mendFolder(place);
}

/**
 * Measures the build files this page read against the sizes the build lists,
 * noting each that came short as failed and fetching it anew at once;
 * resolves whether a style sheet was among them. `stylesAlone` leaves the
 * modules the browser gave no size of: one of those cut short failed as it
 * was read, and reading every one out of the cache is spared each visit.
 */
function measureReadFiles(stylesAlone = false): Promise<boolean> {
  const where = place;
  if (!where) return Promise.resolve(false);
  if (measuring && (stylesAlone || measuringAll)) return measuring;
  const before = measuring;
  measuringAll = !stylesAlone;
  const now = (async () => {
    await before;
    const cut = await cutFiles(where, stylesAlone ? { unsized: isStyle } : {});
    if (!cut.length) return false;
    for (const { address, size } of cut) failed.set(address, size);
    void fetchAgain();
    return cut.some(({ address }) => isStyle(new URL(address).pathname));
  })().catch(() => false).finally(() => { if (measuring === now) measuring = null; });
  measuring = now;
  return now;
}

const isStyle = (path: string) => path.endsWith(".css");

/**
 * Once the start has settled (`whenSettled`), measures the build files a
 * page read from a copy kept on the device — the browser's cache, or an
 * offline worker's where it doesn't keep only whole files — calling
 * `cutStyle` when a style sheet it drew with came cut short: the page shows
 * without part of its styles until it loads again.
 */
export function watchCutAppFiles(whenSettled: (run: () => void) => void, cutStyle: () => void): void {
  if (typeof window === "undefined") return;
  whenSettled(() => {
    if (!place) return;
    const keptOnDevice = place.workerKeepsWhole
      ? readKept(place.folder) && !navigator.serviceWorker?.controller
      : readKept(place.folder, { worker: true });
    if (!keptOnDevice) return;
    void measureReadFiles(true).then((style) => { if (style) cutStyle(); });
  });
}

// Each failed file asked for past every cache.
function fetchAgain(): Promise<void> {
  return Promise.all([...failed].map(([address, size]) => fetchWhole(address, size).then((came) => { if (came) failed.delete(address); }))).then(() => undefined);
}

/**
 * Fetches again, past every cache, the build files that failed in this page,
 * resolving once they have come — or failed, or a few seconds passed: the
 * page loads again then as it would have. Resolves at once where none did.
 */
export async function fetchFailedAppFilesAgain(): Promise<void> {
  if (failed.size === 0 && !measuring) return;
  let timer = 0;
  const late = new Promise<void>((done) => { timer = window.setTimeout(done, FETCH_AGAIN_MS); });
  await Promise.race([Promise.resolve(measuring).then(fetchAgain), late]);
  window.clearTimeout(timer);
}

// The style sheets being drawn again, by address: several screens wait on one.
const drawing = new Map<string, Promise<void>>();

/**
 * Draws again, each in its place, the style sheets of the build that failed in
 * this page: a module asked for again brings none of its own a second time,
 * and its screen would show without them. Fails as the sheet's first load did
 * where one fails again.
 */
export async function drawFailedStylesAgain(): Promise<void> {
  const sheets = [...document.querySelectorAll<HTMLLinkElement>("link[rel=stylesheet]")].filter((link) => failed.has(link.href));
  await Promise.all(sheets.map((link) => {
    const address = link.href;
    const drawn = drawing.get(address) ?? new Promise<void>((came, fail) => {
      const again = link.cloneNode() as HTMLLinkElement;
      again.addEventListener("load", () => {
        failed.delete(address);
        came();
      }, { once: true });
      again.addEventListener("error", () => fail(new Error(`Unable to preload CSS for ${address}`)), { once: true });
      link.replaceWith(again);
    }).finally(() => drawing.delete(address));
    drawing.set(address, drawn);
    return drawn;
  }));
}

// A service's start settles at the page's load and the first idle moment after it.
function whenLoadedAndIdle(run: () => void) {
  const idle = () => {
    if (typeof window.requestIdleCallback === "function") window.requestIdleCallback(run, { timeout: 5_000 });
    else window.setTimeout(run, 1_000);
  };
  if (document.readyState === "complete") idle();
  else window.addEventListener("load", idle, { once: true });
}

// The person pressed or typed since the page began.
let touched = false;
// The browser counted a press of theirs as the page began already: it carries
// one over from the page before on this server, which says nothing of this one.
let pressedBefore = false;

// The frame the page gave the focus by itself, and whether the person used what it holds since.
let given: { frame: HTMLIFrameElement; used: () => boolean } | null = null;

/** The page gives a frame the focus by itself: nobody is at work in it till they `used` what it holds. */
export function focusGiven(frame: HTMLIFrameElement, used: () => boolean): void {
  given = { frame, used };
}

/**
 * The person is at work in what a frame in the page holds — an app's screen,
 * a page plugin, an editor: the focus is in the frame, and what they press
 * and type there isn't heard out here, nor kept by the page around it.
 */
export function atWorkInFrame(): boolean {
  const on = document.activeElement;
  return on instanceof HTMLIFrameElement && !(given?.frame === on && !given.used());
}

/**
 * The person started on the page, or on what a frame in it holds
 * (atWorkInFrame), or the browser counted their press for the pages around
 * it too.
 */
export function started(): boolean {
  return touched || atWorkInFrame() || (!pressedBefore && navigator.userActivation?.hasBeenActive === true);
}

/**
 * A style sheet came cut short in a service's page: once it has come whole,
 * the page loads again — where the person hasn't started on it yet, and not
 * for this a moment ago. Else the next load reads it whole.
 */
function reloadUntouched() {
  void fetchFailedAppFilesAgain().then(() => {
    if (!started()) loadPageAgainOnce();
  });
}

/**
 * A service's screens, served under `base` (their build's
 * import.meta.env.BASE_URL), keep their build files whole: those that fail
 * or came cut short are fetched anew past every cache, against the build
 * list the service's build writes beside its page (app-files.json,
 * shared-web/build/appFiles.mjs), a style sheet cut short loading the page
 * again while the person hasn't started on it. The start's own files are the
 * first script's (app-files-again.js), which the same build puts in the page.
 */
export function watchServiceAppFiles(base: string): void {
  if (typeof window === "undefined") return;
  pressedBefore = navigator.userActivation?.hasBeenActive === true;
  for (const kind of ["pointerdown", "keydown"]) window.addEventListener(kind, () => { touched = true; }, { capture: true, once: true });
  listenForAppFiles({ base, list: `${base}app-files.json` });
  watchCutAppFiles(whenLoadedAndIdle, reloadUntouched);
}
