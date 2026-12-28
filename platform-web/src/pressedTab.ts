// The tab a page outside Leafen opens in, opened by the press itself, before
// the server has said whether it may and where it goes. It opens at an address
// of the app's that waits for this page's request and then redirects there
// (internal/pressedtabs), so nothing stands behind the page
// outside: opened empty and sent on, on an iPhone the way back from it led to
// a blank page.
import { framedInAppWindow, inAppWindow } from "@leafen/shared-web/appWindow";
import { framedByPackagedClient, isPackagedClient } from "@leafen/shared-web/packagedOrigins";
import { markTab } from "@leafen/shared-web/tabAhead";
import { mayBePressedInApp, takesYes } from "./appPress";

export interface PressedTab {
  /** What the request that says where it goes names it by; "" for one no server sends on. */
  key: string;
  /** Goes to the address the server answered, which it has sent the tab to already where `sent`. */
  goes(address: string, sent: unknown): void;
  close(): void;
}

/**
 * Whether the browser lets a page open a tab only as word of the press
 * reaches it, as Safari and every browser on an iPhone do; others do for some
 * seconds after.
 */
const opensAtOnceAlone = () => /AppleWebKit/u.test(navigator.userAgent) && !/Chrome|Chromium|Edg\/|Android/u.test(navigator.userAgent);

/** Whether this page is seen in the Leafen app, by itself or as a place in a page there. */
export const inLeafenApp = () => isPackagedClient() || inAppWindow() || framedByPackagedClient() || framedInAppWindow();

/** Whether the Leafen app this page is seen in draws it by WebView2, as on Windows. */
const byWebView2 = () => /Edg\//u.test(navigator.userAgent);

/**
 * Has an address outside opened by the Leafen app, in the computer's or the
 * phone's browser, or the whole page go there where there is no app: a login
 * in place of the app's own page.
 *
 * The app takes a page that goes outside whole as one to open in the browser,
 * and keeps the page where it is (desktop/window_tab_goes.go tabWay,
 * new_window.go pageLeavesApp), as it has in every version with apps; a new
 * window it takes by a press alone, and WebKit's is over once the server has
 * answered. But WebView2 has asked the page outside for itself by the time the
 * app stops the window going there, so on Windows a new window is asked for: it
 * goes to the browser alone, and Chromium lets one be asked for while a press
 * stands, as it says. (On Linux the page is asked for twice: WebKitGTK says
 * whose going there it is only with the answer, window_tabs_linux_pages.c.)
 *
 * False where it isn't let be opened: no press stands, or a place in a page
 * wasn't let lead the page around it away.
 */
export function goOutside(address: string): boolean {
  try {
    if (!inLeafenApp() || !byWebView2()) return window.open(address, "_top") !== null;
    if (!navigator.userActivation.isActive) return false;
    // It answers nothing of a window that has no hold on this page.
    window.open(address, "_blank", "noopener,noreferrer");
    return true;
  } catch {
    return false;
  }
}

/** Opens a page outside from a press on Leafen's own page: in a tab beside it, which has no hold on it, or by the Leafen app. */
export function openBeside(address: string): void {
  if (!/^https:\/\//u.test(address)) return;
  if (inLeafenApp()) goOutside(address);
  else window.open(address, "_blank", "noopener,noreferrer");
}

/**
 * Asks whether the person pressed for it, and opens the tab if so. Where it
 * can't be opened once that is known, it is opened first, by the browser's
 * word that a press stands, and closed at a no: it waits at an address of the
 * app's meanwhile, and nothing outside is reached. Where the last press is
 * known to be on Leafen's own page — it closed a window, say — none is opened,
 * so no app has a tab come and go by it; but for what the person just gave the
 * app in such a window: the tab has that then, and nothing asked beside it. A
 * tab the browser itself lets this page open none of is a no as well: in Safari
 * on an iPhone, by what a person chose in a window of Leafen's, which carries on
 * in other browsers.
 */
export async function pressedTab(slug: string, pressed: (stood: boolean) => Promise<boolean>): Promise<{ pressed: boolean; tab: PressedTab | null }> {
  const atOnce = opensAtOnceAlone() && (navigator.userActivation?.isActive ?? true), may = atOnce && mayBePressedInApp();
  const given = atOnce && !may && takesYes();
  const early = may || given ? openPressedTab(slug) : null;
  const stood = early !== null && early !== "none";
  if (given || await pressed(stood)) {
    const tab = stood ? early : openPressedTab(slug);
    return tab === "none" ? { pressed: false, tab: null } : { pressed: true, tab };
  }
  if (stood) early.close();
  return { pressed: false, tab: null };
}

/**
 * Opens it, or says "none" where the browser lets the page open none; null in
 * the Leafen app, which opens a new tab by where it goes, once that is known.
 */
function openPressedTab(slug: string): PressedTab | null | "none" {
  if (inLeafenApp()) return null;
  const key = markTab();
  const opened = window.open(key ? `/a/${encodeURIComponent(slug)}/_/outside/${key}` : "about:blank", "_blank");
  if (!opened) return "none";
  // The page outside gets no hold on Leafen's.
  opened.opener = null;
  return {
    key,
    goes: (address, sent) => {
      if (sent === true) return;
      const on = opened.document.createElement("a");
      on.href = address;
      on.rel = "noreferrer";
      on.click();
    },
    close: () => opened.close(),
  };
}
