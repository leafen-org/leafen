import { loadSession } from "./authSessionStore";
import { onDesktopWindowEvent } from "./desktopMenuCommands";
import { serverUrl } from "./serverOrigin";
import { inTab, openInTab, underTabs } from "./windowTab";

// What the desktop app's page asks to open in a new window or tab —
// window.open from a link in text, a ⌘-pressed page — goes so: one of the
// app's own pages opens in a tab of the app's window (windowTab.ts), or,
// where that has none, in this computer's browser, signed in as this page is
// (desktopBrowserOpen.ts); a site,
// mail or a phone number goes to the app's rule (desktop/new_window.go),
// which opens it with the computer's own browser or app. A window the page
// fills itself (an empty or blob: address it points or writes later) is the
// window's own to open, as is going in the same window. A browser's page
// keeps its own window.open.

const OUTSIDE_PROTOCOLS = new Set(["http:", "https:", "mailto:", "tel:"]);
const SAME_WINDOW_TARGETS = new Set(["_self", "_top", "_parent"]);

/** The address the app opens for a window.open call, or null when the window opens it itself. */
function appAddress(url: string | URL | undefined, target: string | undefined): URL | null {
  if (url === undefined || url === null || String(url) === "") return null;
  if (target && SAME_WINDOW_TARGETS.has(target.toLowerCase())) return null;
  let address: URL;
  try {
    address = new URL(String(url), window.location.href);
  } catch {
    return null;
  }
  return ownPage(address) || OUTSIDE_PROTOCOLS.has(address.protocol) ? address : null;
}

function ownPage(address: URL): boolean {
  return address.protocol === window.location.protocol && address.host === window.location.host;
}

/** Opens one of the app's pages, by its path, apart from this one: in a tab, else in the browser, signed in as this page is. */
function openPageApart(path: string): void {
  if (underTabs() || inTab()) return void openInTab(path).catch(() => undefined);
  const session = loadSession();
  void import("./desktopBrowserOpen").then(({ openInBrowserAt, openInBrowserSignedIn }) =>
    session ? openInBrowserSignedIn(session, path) : openInBrowserAt(path)).catch(() => undefined);
}

/** In the desktop app, sends the page's new windows and tabs to the app. */
export function sendNewWindowsToApp(): void {
  const own = window.open.bind(window);
  window.open = (url?: string | URL, target?: string, features?: string) => {
    const address = appAddress(url, target);
    if (!address) return own(url, target, features);
    if (ownPage(address)) openPageApart(`${address.pathname}${address.search}${address.hash}`);
    else {
      void import("@wailsio/runtime")
        .then(({ Call }) => Call.ByName("main.WindowOpener.Open", address.href))
        .catch(() => undefined);
    }
    // Opened outside this page, as a "noopener" window is.
    return null;
  };
  // A link to one of the app's pages the app itself was asked to open in a
  // new window — ⌘-pressed or middle-pressed (desktop/new_window.go).
  onDesktopWindowEvent("leafen:open-in-browser", (data) => {
    const path = typeof data === "object" && data !== null ? (data as { path?: unknown }).path : null;
    if (typeof path === "string" && path.startsWith("/")) openPageApart(path);
  });
  // The Mac app's right-press menu on a link to one of its pages
  // (desktop/text_menu_darwin.m): its address on the server, for the browser
  // or the clipboard.
  (window as Window & { leafenLinkMenu?: (action: string, href: string) => string }).leafenLinkMenu = (action, href) => {
    let address: URL;
    try {
      address = new URL(href, window.location.href);
    } catch {
      return "";
    }
    if (action === "browser" || action === "copy") return serverUrl(`${address.pathname}${address.search}${address.hash}`);
    return "";
  };
}
