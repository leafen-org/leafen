// Whether the person opened this page just now by a press of theirs in Leafen:
// an icon of the start screen, a line of a menu, a link in a page, a tab of the
// app's window. Only then does an app's page take the keys by itself
// (platform-web/src/openedFocus.ts). One that came back by itself, was loaded
// again, or was gone back to is as it was, and one opened by its address — a
// bookmark, a link in a mail, a browser's tabs of the last time — says nothing
// of who had it open.
//
// A browser says it by where the page was gone to from: one of this server's
// own. In the Leafen app's window each tab is a page of its own that comes from
// nowhere, a restored one like one just pressed, and signs in on its way by a
// page of the server's; so there the window alone says it, in the page's
// session storage before any of its code runs (web/src/lib/windowTabs/row.ts).
import { inAppWindow } from "./appWindow";
import { takeTabSeen } from "./tabRest";

const KEPT = "leafen-opened-by-press";
/** How long after the press its page may come, by way of a sign-in: past that it opens as any other. */
const OPENS_WITHIN_MS = 120_000;

/** The script by which the app's window says it to the first page of a tab, for the pages under `path` on the server at `origin`. */
export function openedByPressScript(path: string, origin: string): string {
  const said = [origin, KEPT, path].map((each) => JSON.stringify(each).replace(/</gu, "\\u003c"));
  return `(()=>{try{if(window.top!==window||location.origin!==${said[0]})return;sessionStorage.setItem(${said[1]},JSON.stringify({path:${said[2]},at:Date.now()}))}catch{}})();`;
}

function goneToFromLeafen(): boolean {
  const [opening] = performance.getEntriesByType("navigation") as PerformanceNavigationTiming[];
  // A tab the browser let go of for its memory loads again as it is looked at.
  if (opening?.type !== "navigate" || (document as { wasDiscarded?: boolean }).wasDiscarded) return false;
  return URL.canParse(document.referrer) && new URL(document.referrer).origin === window.location.origin;
}

let known: boolean | undefined;

/** Whether they did: read once, as what the window said is gone once read. */
export function openedByPress(): boolean {
  return known ??= window.top === window && (inAppWindow() ? saidByWindow() : goneToFromLeafen());
}

function saidByWindow(): boolean {
  const said = takeTabSeen<{ path?: unknown; at?: unknown }>(KEPT);
  return typeof said?.path === "string" && typeof said.at === "number" && window.location.pathname.startsWith(said.path) && Date.now() - said.at < OPENS_WITHIN_MS;
}
