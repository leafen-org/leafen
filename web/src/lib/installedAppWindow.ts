import { isPackagedClient } from "./packagedOrigins";
import { appAddressKeptAtRoot, keepAppAddressAtRoot, pagesAddress, rootPagesPath } from "./pagesAddressSpace.mjs";

// An app a person put on a home screen, the Dock or a desktop before the
// pages' addresses moved under /pages/ starts at /apps/<slug>/ and stays
// within it: the range its browser took as it was added. Moved on to
// /pages/apps/<slug>/, its window left that range, and showed the browser's
// address and tools over the app: an iPhone, which never reads an installed
// app's manifest again, at every opening, and Chrome until it did. So a
// window installed so keeps its app's addresses as they were, and names a
// manifest that says the same, which leaves the installed app as it is. One
// added since starts under /pages/ and stays there.

const APP_AT_ROOT = /^\/apps\/[a-z0-9][a-z0-9-]{1,39}(?=\/|$)/u;

// The service worker opens an app's notices and can't ask which range the
// app's window is held to: the one the app's manifest says as a page here
// last named it, which Chrome takes for an installed app from any tab. So the
// address that manifest has the app at is kept here for it, each under the
// app's in the root's form (public/sw-notices.js).
const APP_ADDRESSES = "leafen-app-addresses";

// The app this window was installed as, /apps/<slug>, or "" for Leafen's
// own: where its first document opened. Kept for the window, which is that
// app's whatever page it goes on to.
const WINDOW_APP_KEY = "leafen:window-app";
const WINDOW_APP_MESSAGE = "leafen:window-app";

/** Keeps the app this window is installed for at the address it was added with; read as the document starts, before its address moves on. */
export function keepInstalledAppAddress(): void {
  if (!installedWindow()) return;
  try {
    if (window.sessionStorage.getItem(WINDOW_APP_KEY) === null) {
      window.sessionStorage.setItem(WINDOW_APP_KEY, APP_AT_ROOT.exec(rootPagesPath(window.location.pathname))?.[0] ?? "");
    }
  } catch { /* Unkept, the window goes by its address (windowApp). */ }
  const app = APP_AT_ROOT.exec(window.location.pathname)?.[0];
  if (app) keepAppAddressAtRoot(app);
}

/** The app this window was installed as, /apps/<slug>; "" in a tab, one the window was moved to among them, and in Leafen's own window. */
function windowApp(): string {
  if (window.matchMedia?.("(display-mode: browser)").matches) return "";
  try {
    return window.sessionStorage.getItem(WINDOW_APP_KEY) ?? "";
  } catch {
    return APP_AT_ROOT.exec(rootPagesPath(window.location.pathname))?.[0] ?? "";
  }
}

/** Tells the service worker, which asks every window as a notice is clicked, which app's window this is (public/sw-notices.js). */
export function sayWindowAppForNotices(): void {
  navigator.serviceWorker.addEventListener("message", (event: MessageEvent) => {
    if ((event.data as { type?: unknown } | null)?.type === WINDOW_APP_MESSAGE) event.ports[0]?.postMessage(windowApp());
  });
}

/** The manifest an app's screen names here: the app's own, in the form of address this window keeps the app at. */
export function manifestForWindow(manifestUrl: string): string {
  return appAddressKeptAtRoot(window.location.pathname) ? `${manifestUrl}&root=1` : manifestUrl;
}

// On a Mac, Chrome runs an installed app in a small program of its own, and
// changing that program's icon while it starts closes the window that was
// just opened. Chrome changes it as it reads a manifest naming another icon:
// a picture drawn and kept since the app was added, or an update's new one.
// It starts within about two seconds, also on a busy Mac.
const WINDOW_STARTED_MS = 5_000;

/** Runs `name` at once in a tab, and in an installed app's window once the window has started; what it answers calls it off. */
export function onceWindowStarted(name: () => void): () => void {
  const left = installedWindow() ? WINDOW_STARTED_MS - performance.now() : 0;
  if (left <= 0) {
    name();
    return () => undefined;
  }
  const waiting = window.setTimeout(name, left);
  return () => window.clearTimeout(waiting);
}

/** Keeps, for the service worker, the address the app's manifest, as this window names it, holds the app's window to, and whether this is that window. */
export function keepAppAddressForNotices(): void {
  const app = APP_AT_ROOT.exec(rootPagesPath(window.location.pathname))?.[0];
  if (!app || isPackagedClient() || typeof caches === "undefined") return;
  void caches.open(APP_ADDRESSES).then((kept) => Promise.all([kept.put(app, new Response(pagesAddress(app))),
    windowApp() === app ? kept.put(`${app}?window`, new Response()) : undefined])).catch(() => undefined);
}

function installedWindow(): boolean {
  if (isPackagedClient()) return false;
  return window.matchMedia?.("(display-mode: standalone)").matches === true
    || (navigator as Navigator & { standalone?: boolean }).standalone === true;
}
