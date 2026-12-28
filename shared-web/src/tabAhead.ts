// A tab or window opened by the press itself for a page whose address comes a
// moment later — a login elsewhere, a file or a copy still to be made —, as
// one opened after is one the browser stops. In a browser it opens at an
// address of the server's that waits for this page's word and then redirects
// there (internal/app/opened_tabs.go), so nothing stands behind the page it is
// for: opened empty and sent on, the way back from it led to a blank page on an
// iPhone, or to a second copy of this one. The Leafen app makes a window that
// opens empty its own, and is given an empty one as before.
import { framedInAppWindow, inAppWindow } from "./appWindow";
import { bytesHex, randomBytes } from "./browserCrypto";
import { framedByPackagedClient, isPackagedClient } from "./packagedOrigins";

const PLACE = "/api/leafen/v1/opened-tabs/";
/** How long the browser knows the tab as one opened here (pressedtabs.go markCookie): as long as the server has it wait. */
const KNOWN_SECONDS = 60;
/** How long the page counts on the tab waiting there still: a little less than the server has it wait. */
const WAITS_MS = 50_000;

// What the server knows each waiting tab by, and until when it waits. Past that it is an empty tab, as the server let it go.
const waiting = new WeakMap<Window, { key: string; until: number }>();

/**
 * Names a tab about to be opened at an address of the server's that waits, and
 * marks it as this browser's for as long as it does: the server sends on no tab
 * without its mark (internal/pressedtabs). "" in a browser that keeps no
 * cookies: the tab opens empty there, and its page sends it on.
 */
export function markTab(): string {
  const key = bytesHex(randomBytes(16));
  document.cookie = `leafen-tab-${key}=1;path=/;samesite=strict;max-age=${KNOWN_SECONDS}${window.location.protocol === "https:" ? ";secure" : ""}`;
  return document.cookie.includes(`leafen-tab-${key}=`) ? key : "";
}

/** Whether this page is seen in the Leafen app, by itself or as a place in a page there. */
const inLeafenApp = () => isPackagedClient() || inAppWindow() || framedByPackagedClient() || framedInAppWindow();

/**
 * Opens it, by the press under way; null where the browser lets the page open none. `sendTabOn` says where it goes. With
 * the connection gone it opens empty too, and where the server alone is out of reach the worker at the root leaves it
 * so (web/public/sw.js openedTab).
 */
export function openTabAhead(name = "_blank", features?: string): Window | null {
  if (inLeafenApp() || navigator.onLine === false) return window.open("about:blank", name, features);
  const key = markTab();
  const tab = window.open(key ? `${PLACE}${key}` : "about:blank", name, features);
  if (tab && key) waiting.set(tab, { key, until: performance.now() + WAITS_MS });
  return tab;
}

/** Sends a tab opened ahead to its page, without this page's address as where it came from. */
export function sendTabOn(tab: Window, address: string): void {
  const { key = "", until = 0 } = waiting.get(tab) ?? {};
  waiting.delete(tab);
  // What this page holds itself, a file's bytes, the server can't send it to; nor does an empty page stay behind that one.
  if (!key || performance.now() > until || address.startsWith("blob:")) return goItself(tab, address);
  const goes = new AbortController(), late = window.setTimeout(() => goes.abort(), 5_000);
  void fetch(`${PLACE}${key}`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ address }), signal: goes.signal, keepalive: true,
  }).then(async (answer) => answer.ok && (await answer.json() as { sent?: unknown }).sent === true).catch(() => false).then((sent) => {
    window.clearTimeout(late);
    if (!sent && !tab.closed) goItself(tab, address);
  });
}

/**
 * Opens an address in a tab of its own, telling it nothing of this page, and
 * says whether one opened: a browser that lets the page open none now — no
 * press stands — says so only of a tab asked for with a hold on it, which is
 * let go of at once. The app takes the address itself.
 */
export function openTabNow(address: string): boolean {
  if (inLeafenApp()) return window.open(address, "_blank", "noopener,noreferrer"), true;
  const policy = document.createElement("meta");
  policy.name = "referrer";
  policy.content = "no-referrer";
  document.head.append(policy);
  try {
    const tab = window.open(address, "_blank");
    if (tab) tab.opener = null;
    return tab !== null;
  } finally {
    // A page keeps the policy its last such line named after the line is gone: the browsers' own again.
    policy.content = "strict-origin-when-cross-origin";
    policy.remove();
  }
}

// The tab this page sends on goes with the tab's own page as where it came from; its link says to name none.
function goItself(tab: Window, address: string): void {
  try {
    const link = tab.document.createElement("a");
    link.href = new URL(address, window.location.href).href;
    link.rel = "noreferrer";
    link.click();
  } catch {
    // The tab went elsewhere meanwhile, or holds no page of ours.
    tab.location.replace(address);
  }
}
