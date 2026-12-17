import { useEffect, useRef, useSyncExternalStore } from "react";
import { requestSettingsWindow } from "@/components/settings/settingsWindowRequest";
import { loadSession } from "./authSessionStore";
import { onDesktopMenuCommand, onDesktopWindowEvent, packagedComputer, packagedWindows } from "./desktopMenuCommands";
import { fieldEscape } from "./fieldKeyBoundary";
import { followAnyKeptSignIn } from "./keptSignIns";
import { activeProfileId } from "./profileRegistry";
import { openSearch } from "./searchOpen";
import { serverUrl } from "./serverOrigin";

// The desktop app's command search window (desktop/quick_search_desktop.go):
// the app's page opened with
// `?leafen-quick-search=1` in a window of its own over the app in use. It
// shows the search alone (the rest is hidden, app/globals.css), opens it
// each time the window comes up, and what the search chooses opens in the
// app's window (a Mac's) or this computer's browser, signed in, instead of
// here; Esc, or the window losing
// the keys, takes it away. Nothing of this in any other window.

const PARAM = "leafen-quick-search";
const HIDDEN_EVENT = "leafen:quick-search-hidden";

let inWindow = false;
// The window's search is up: a page it goes to opens outside it.
let choosing = false;
let pending: string | null = null;
let ready = false;

// On Windows the window's page goes on drawing while the window is hidden
// (desktop/quick_search_windows.go) and its search opens again as the window
// goes away, so the window comes up with it drawn: opened as the window came up, the window showed white
// and then empty first, 0.5–1.1 s (the Windows VM, 2026-12-07). Away, the
// search holds the pages it had, going through none as they change, as a
// shut one does; as the window comes up it takes them again and reads again
// what an opening reads (its visits, earlier searches, the server's answer).
let away = false;
let comings = 0;
const awayListeners = new Set<() => void>();

function setAway(next: boolean) {
  if (away === next) return;
  away = next;
  if (!next) comings += 1;
  for (const listener of [...awayListeners]) listener();
}

function subscribeAway(listener: () => void) {
  awayListeners.add(listener);
  return () => { awayListeners.delete(listener); };
}

/** How many times the window came up with its search held open: each is an opening, for what the search reads as it opens. */
export function useQuickSearchComing(): number {
  return useSyncExternalStore(subscribeAway, () => comings, () => 0);
}

/** `value` as it was when the window went away with its search held open, while it is away; else `value`. */
export function useHeldWhileAway<T>(value: T): T {
  const isAway = useSyncExternalStore(subscribeAway, () => away, () => false);
  const held = useRef(value);
  if (!isAway) held.current = value;
  return held.current;
}

/** Marks the page as the command search window's, from its first address (main.tsx). */
export function markQuickSearchWindow(): void {
  if (typeof window === "undefined" || !packagedComputer()) return;
  inWindow = new URLSearchParams(window.location.search).has(PARAM);
  if (!inWindow) return;
  document.documentElement.dataset.quickSearchWindow = "";
  // Esc takes the window away whatever it shows before its search is drawn, as it does from the search (leaveQuickSearch).
  window.addEventListener("keydown", (event) => {
    if (!fieldEscape(event) || event.defaultPrevented || document.querySelector("[data-search-overlay]")) return;
    void call("Hide").catch(() => undefined);
  });
}

let searchless = false;

/**
 * The window's page has no search to open — nobody signed in on its server,
 * the app's first start not done, its server not started: a press of the
 * command search brings the app's window forward instead
 * (desktop/quick_search_desktop.go NoSearch), and the page starts anew, as a
 * window made then would, once another window of the app keeps a sign-in or
 * opens another server, and at such a press. Left so, the window stayed
 * empty after the sign-in till the app started again.
 */
export function quickSearchWithoutSearch(): void {
  if (!inWindow) return;
  void call("NoSearch").catch(() => undefined);
  if (searchless) return;
  searchless = true;
  const profile = activeProfileId();
  const startAnew = () => window.location.reload();
  followAnyKeptSignIn(startAnew);
  window.addEventListener("storage", () => { if (activeProfileId() !== profile) startAnew(); });
  onDesktopMenuCommand("openSearch", startAnew);
}

/** Whether this page is the command search window's. */
export function isQuickSearchWindow(): boolean {
  return inWindow;
}

async function call(method: string, ...args: unknown[]): Promise<unknown> {
  const { Call } = await import("@wailsio/runtime");
  return await Call.ByName(`main.QuickSearch.${method}`, ...args);
}

/**
 * A page or database the window's search goes to opens in the app's window
 * or this computer's browser, as the window's account on its server (the router asks
 * before it moves); the last one asked in a task goes, as a result opens its
 * page and then its block on it.
 */
export function forwardFromQuickSearch(path: string, kind: string): boolean {
  if (!inWindow || !choosing || (kind !== "page" && kind !== "database")) return false;
  const first = pending === null;
  pending = path;
  if (first) {
    window.setTimeout(() => {
      const going = pending;
      pending = null;
      choosing = false;
      if (going) void call("Open", activeProfileId(), loadSession()?.user.id ?? "", serverUrl(going)).catch(() => undefined);
    }, 0);
  }
  return true;
}

// The window is going away: its search closes once it is away (the hidden event).
let leaving = false;

/**
 * Whether the window's search waits to close till the window is away: in
 * the window, its search left (Esc) asks the app to take the window away —
 * a result opened takes it away itself (Open) — and stays drawn till then,
 * as the window comes up only once its search is drawn. Closed at once, the
 * window stood with its ground alone till the app took it away: 16 of 20
 * times, for 0.03–0.8 s (the Windows VM, 2026-12-07).
 */
export function leaveQuickSearch(opened: boolean): boolean {
  if (!inWindow || leaving) return false;
  leaving = true;
  if (!opened) {
    choosing = false;
    void call("Hide").catch(() => undefined);
  }
  return true;
}

/**
 * The search's own part in the window: once open it may send what it
 * chooses on and tells the app it is ready to show, once drawn; the window
 * going away closes it, so it opens anew the next time — on Windows at once,
 * held open while the window is away, and said ready again each time it is
 * drawn so (desktop/quick_search_desktop.go tellHidden).
 */
export function useQuickSearchWindow(open: boolean, close: () => void): void {
  const closeRef = useRef(close);
  closeRef.current = close;
  const isAway = useSyncExternalStore(subscribeAway, () => away, () => false);
  useEffect(() => {
    if (!inWindow) return;
    if (open) choosing = !isAway;
    else if (isAway) openSearch();
    if (!open || (ready && !isAway)) return;
    // The frame after the one that drew it.
    const held = isAway;
    let frame = window.requestAnimationFrame(() => {
      frame = window.requestAnimationFrame(() => {
        ready = true;
        void call("Ready", held).catch(() => undefined);
      });
    });
    return () => window.cancelAnimationFrame(frame);
  }, [open, isAway]);
  useEffect(() => {
    if (!inWindow) return;
    const stopHidden = onDesktopWindowEvent(HIDDEN_EVENT, () => {
      choosing = false;
      if (packagedWindows()) setAway(true);
      leaving = true;
      closeRef.current();
      leaving = false;
    });
    // The window came up: its search, opened or held open, may choose.
    const stopShown = onDesktopMenuCommand("openSearch", () => {
      choosing = true;
      leaving = false;
      setAway(false);
    });
    return () => { stopHidden(); stopShown(); };
  }, []);
}

/**
 * Opens 설정 › 이 컴퓨터 at the command search's key, as the search's foot
 * asks ("클릭하여 단축키 편집"): from the window, in the app's preferences
 * over its window's start screen.
 */
export function editCommandSearchShortcut(): void {
  if (inWindow) {
    void call("EditShortcut").catch(() => undefined);
    return;
  }
  requestSettingsWindow({ section: "servers", part: "computer" });
}
