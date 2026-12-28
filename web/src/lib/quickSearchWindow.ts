import { useEffect, useRef, useSyncExternalStore } from "react";
import { requestSettingsWindow } from "@/components/settings/settingsWindowRequest";
import { loadSession } from "./authSessionStore";
import { onDesktopMenuCommand, onDesktopWindowEvent, packagedComputer, packagedWindows } from "./desktopMenuCommands";
import { fieldEscape } from "./fieldKeyBoundary";
import { followAnyKeptSignIn } from "./keptSignIns";
import { PAGES_PATH } from "./pagesEntrance";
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
/** The address the app opens the window at (desktop/quick_search_desktop.go quickSearchPath). */
const OPENS_AT = `/?${PARAM}=1`;
// Kept for the window itself, as its address keeps no mark of it once its page has gone to another: a page loaded anew
// there, after a sign-out or a server's data put back, was the app's own in a window no one sees, and the command search
// brought the app's window forward at every press till the app started again.
const WINDOW_KEY = "leafen:quick-search-window";
/** The app took the window away. */
export const HIDDEN_EVENT = "leafen:quick-search-hidden";
/** Pressed as the person may be elsewhere by then, the app asks first whether the search is there. */
const ASKS_EVENT = "leafen:quick-search-asks";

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
  try {
    inWindow = new URLSearchParams(window.location.search).has(PARAM) || window.sessionStorage.getItem(WINDOW_KEY) !== null;
    if (inWindow) window.sessionStorage.setItem(WINDOW_KEY, "1");
  } catch {
    // Nothing kept for the window: its address alone says so, read above.
  }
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
  followAnyKeptSignIn(startQuickSearchAnew);
  window.addEventListener("storage", () => { if (activeProfileId() !== profile) startQuickSearchAnew(); });
  onDesktopMenuCommand("openSearch", startQuickSearchAnew);
}

/** Has the window's page start over, where a window made now would. */
export function startQuickSearchAnew(): void {
  window.location.replace(OPENS_AT);
}

/** Whether the window's search may go elsewhere now: not while it is up. A press waits for it from then on. */
export async function quickSearchMayMove(): Promise<boolean> {
  return await call("Moves").catch(() => false) === true;
}

/** The page draws its search anew, as another account's: it opens it as a page just loaded does, and says so. */
export function quickSearchOpensAgain(): void {
  ready = false;
}

/**
 * The window's search is where it was to go, or `stays` as it is, with no
 * such workspace here: a press may show it again. On Windows, where it is
 * held open while away, the one it went to says so itself once it is drawn
 * (useQuickSearchWindow), as does that of a page still opening.
 */
export function quickSearchMoved(stays = false): void {
  if (ready && (stays || !packagedWindows())) sayReady(true);
}

let goesFirst: () => boolean = () => false;

/** `goes` has the search go to where the person is by now, and says so, before the page says it is ready (quickSearchPlace.ts). */
export function quickSearchGoesFirst(goes: () => boolean): void {
  goesFirst = goes;
}

function sayReady(held: boolean): void {
  ready = true;
  if (!goesFirst()) void call("Ready", held).catch(() => undefined);
}

/**
 * The window's search has no workspace to look in: a press of the command
 * search opens the pages in the app's window instead, where one is made or
 * joined. The window came up over the app with nothing in it. The list is
 * asked for again (`again`) at such a press: once there is one its search
 * opens, and says so (useQuickSearchWindow).
 */
export function useQuickSearchWithoutWorkspace(none: boolean, again: () => void): void {
  const latest = useRef(again);
  latest.current = again;
  useEffect(() => {
    if (!inWindow || !none) return;
    void call("NoSearch").catch(() => undefined);
    return onDesktopMenuCommand("openSearch", () => {
      void call("Open", activeProfileId(), loadSession()?.user.id ?? "", serverUrl(PAGES_PATH)).catch(() => undefined);
      latest.current();
    });
  }, [none]);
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
    const held = isAway;
    const say = () => sayReady(held);
    // A page out of sight draws no frame, and waited for there, the app never heard that the window has a search by now:
    // pressed once before the sign-in (NoSearch), it brought the app's window forward at every press after, till it started
    // again. So a window still hidden says so at once: its search is in the page, and is drawn as it comes up. Windows
    // has the hidden window's page draw (desktop/quick_search_windows.go), and its window waits for that.
    if (document.hidden && !packagedWindows()) {
      const task = window.setTimeout(say, 0);
      return () => window.clearTimeout(task);
    }
    // The frame after the one that drew it.
    let frame = window.requestAnimationFrame(() => {
      frame = window.requestAnimationFrame(say);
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
    const stopAsks = onDesktopWindowEvent(ASKS_EVENT, () => { if (ready) sayReady(true); });
    return () => { stopHidden(); stopShown(); stopAsks(); };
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
