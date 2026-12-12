import { desktopBackgroundAvailable } from "./desktopBackground";
import { isQuickSearchWindow } from "./quickSearchWindow";
import { routeInfoFromPath, type RouteInfo } from "./router";

// The places of the pages the window is asked to show — a link the app was
// opened with, the settings' section, the server management page — which
// its start screen opens in the browser.
const BROWSER_PLACES: ReadonlySet<RouteInfo["kind"]> = new Set(["page", "database", "workspace", "library", "trash", "myTasks",
  "people", "settings", "account", "server", "apps", "app", "developers"]);

/**
 * Whether this page is a Mac or Windows app window's, which shows the app's
 * service chooser (components/serviceChooser) in place of the pages: the
 * window runs the server, its first setup and that screen, and pages open
 * in the browser. The command search's window keeps its search, and a
 * phone's app its pages.
 */
export function desktopLandingHere(): boolean {
  return desktopBackgroundAvailable() && !isQuickSearchWindow();
}

function addressOf(path: string): URL | null {
  try {
    return new URL(path, "http://leafen.invalid");
  } catch {
    return null;
  }
}

/**
 * Whether the start screen hands the place at `path` (an address on the
 * window's server, its search and hash beside it) to the browser: the
 * pages and the settings, not the start or a sign-in step.
 */
export function opensInBrowser(path: string): boolean {
  const address = addressOf(path);
  return address !== null && BROWSER_PLACES.has(routeInfoFromPath(address.pathname).kind);
}

/**
 * Whether a link is a sign-in step's — an invitation on a page's address, a
 * device's sign-in code — which the browser opens as it is, as one opened
 * there: it makes or signs in an account, or says it was left
 * (components/auth/SignedInLinkNotice.tsx), and isn't the window's account's.
 */
export function linkSignsIn(path: string): boolean {
  const address = addressOf(path);
  if (!address) return false;
  return /^\/device\/[^/]+\/?$/u.test(address.pathname) || /(?:^#|&)invitation=/u.test(address.hash);
}

/**
 * Whether a link the signed-in start screen takes goes to the browser whole:
 * a page or the settings (opensInBrowser), and a sign-in step's link
 * (linkSignsIn), which the window took for itself and sent the page on
 * without.
 */
export function linkOpensInBrowser(path: string): boolean {
  return opensInBrowser(path) || linkSignsIn(path);
}

// Where the start screen is asked to open a link's place in the browser,
// past the window's own address, which takes a sign-in step's parts for
// itself: the start screen that shows takes it at once, one still coming —
// loading, or the window starting over on another server for it — as it
// shows (kept across that start in the tab's storage).
const LANDING_ASKED_KEY = "leafen:v2:landing-asked";
let landingTakes: ((path: string) => void) | null = null;

/** Has the start screen open `path` in the browser, now or as it shows. */
export function openFromLanding(path: string, afterStartOver = false): void {
  if (landingTakes && !afterStartOver) {
    landingTakes(path);
    return;
  }
  try {
    window.sessionStorage.setItem(LANDING_ASKED_KEY, path);
  } catch {
    // Without storage the start screen opens on its own.
  }
}

/** The start screen takes what it is asked to open; returns the way to stop. */
export function onLandingAsked(take: (path: string) => void): () => void {
  landingTakes = take;
  let kept: string | null = null;
  try {
    kept = window.sessionStorage.getItem(LANDING_ASKED_KEY);
    window.sessionStorage.removeItem(LANDING_ASKED_KEY);
  } catch {
    // Nothing kept where nothing can be.
  }
  if (kept) take(kept);
  return () => {
    if (landingTakes === take) landingTakes = null;
  };
}
