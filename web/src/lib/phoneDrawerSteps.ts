import { chooserAt } from "./pagesEntrance";
import { ROUTE_CHANGE_EVENT, type RouteMove } from "./router";

/*
 * Which steps of the tab's history a phone took from its open drawer. The
 * drawer stands where an app keeps its home: the list of pages a person
 * starts from. A page chosen there is a page opened from home, so its bar's
 * ‹ leads back to the drawer rather than to the page shown before
 * (TopBarPhoneBack). A step taken from the server's service chooser at a
 * browser's root (its "페이지" card) is marked the same: the pages start
 * there, and the chooser behind them is no page of theirs — ‹ going back to
 * it left the drawer, and every place in it, out of reach, as the card only
 * opens the start page again. The chooser stays a step behind the pages,
 * reached by the browser's own back. Each move within the app marks its own
 * step, as the step it left is copied into the new one (router.ts pushState).
 */
const FROM_DRAWER = "leafenFromDrawer";

// The app's shell says how its sidebar lies, and its page is one of its
// children: found by its id, not looked for through the document, which went
// through every element of a page of 30,000 lines each time the address
// changed — some 20 ms at CPU ×2 in the press that opened a side peek.
function drawerOpenNow(): boolean {
  return document.getElementById("app-main-content")?.parentElement?.getAttribute("data-mobile-sidebar-layout") === "drawer";
}

function chooserLeft(href: string): boolean {
  try {
    return chooserAt(new URL(href));
  } catch {
    return false;
  }
}

if (typeof window !== "undefined") {
  let address = window.location.href;
  window.addEventListener(ROUTE_CHANGE_EVENT, (event) => {
    const left = address;
    const moved = window.location.href !== left;
    address = window.location.href;
    // A step that takes the place of the one shown keeps that step's mark.
    if (!moved || (event as CustomEvent<RouteMove | undefined>).detail?.replace) return;
    const state: unknown = window.history.state;
    const next: Record<string, unknown> = state && typeof state === "object" ? { ...(state as Record<string, unknown>) } : {};
    if (drawerOpenNow() || chooserLeft(left)) next[FROM_DRAWER] = true;
    else delete next[FROM_DRAWER];
    window.history.replaceState(next, "", window.location.href);
  });
  window.addEventListener("popstate", () => { address = window.location.href; });
}

/** Whether the step shown was taken from the phone's drawer, or from the service chooser the pages start from. */
export function stepTakenFromDrawer(): boolean {
  const state: unknown = window.history.state;
  return Boolean(state && typeof state === "object" && (state as Record<string, unknown>)[FROM_DRAWER] === true);
}
