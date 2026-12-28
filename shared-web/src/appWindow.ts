/**
 * Whether this page is drawn in the Leafen app's window on a computer: a
 * service's screen the window went to, at the server's own address. The
 * window's title bar then holds the way back to the services, the service's
 * name and the way to open the place shown on the web, so a screen leaves
 * those out of its own; and a place it asks to open in a new tab or window
 * opens in a tab of the window's, or, where it has none (windowHasTabs), in
 * the browser, signed in. The app marks
 * each page it loads (desktop/window_tab_hears.go); a browser's never
 * carry the mark.
 */
export const APP_WINDOW_MARK = "data-leafen-app-window";

/**
 * On the pages of a window whose app takes a login gone through again to the
 * computer's browser and brings it back (desktop/window_tab_logins.go), and
 * "apps" in it where it does so with the logins of installed apps too
 * (appLogins.ts). An app from before does not, and its pages carry no such mark.
 */
export const APP_WINDOW_LOGINS_MARK = "data-leafen-app-window-logins";

/** Whether the window's app goes through such a login for this page. */
export function windowTakesLogins(): boolean {
  return inAppWindow() && document.documentElement.hasAttribute(APP_WINDOW_LOGINS_MARK);
}

/** Whether the page is drawn in the Leafen app's window (APP_WINDOW_MARK). */
export function inAppWindow(): boolean {
  return typeof document !== "undefined" && document.documentElement.hasAttribute(APP_WINDOW_MARK);
}

/**
 * Whether a page of this very server's around this one is drawn there: the
 * mark is the outermost page's alone.
 */
export function framedInAppWindow(): boolean {
  try {
    for (let page: Window = window; page.parent !== page; page = page.parent) {
      if (page.parent.document.documentElement.hasAttribute(APP_WINDOW_MARK)) return true;
    }
  } catch {
    // Another origin's page around this one.
  }
  return false;
}

/**
 * Whether the page is in one of the tabs of the app's window (the mark says
 * "tabs"): a place asked for in a new tab then opens in one beside it, as in a
 * browser (desktop/window_tabs.go).
 */
export function windowHasTabs(): boolean {
  return typeof document !== "undefined" && document.documentElement.getAttribute(APP_WINDOW_MARK) === "tabs";
}

/** Whether the page goes to a place itself where a browser's would open a new tab: in the app's window without tabs. */
export function windowGoesItself(): boolean {
  return inAppWindow() && !windowHasTabs();
}

/**
 * Where a service's screen in the app's window sends it for the app's own
 * "add another server": the window's start screen, opened at adding one. The
 * app takes the window back to its own page at a path of the server's that
 * is no service's, the fragment kept (desktop/window_tab_goes.go), and the start
 * screen opens the server's address window at this fragment
 * (web/src/components/serviceChooser/AddServerLink.tsx).
 */
export const ADD_SERVER_PLACE = "/#add-server";
