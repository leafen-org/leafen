import { afterHeldTyping } from "./heldTypingPlayback";
import { isComputerApp } from "./packagedOrigins";

// What the desktop app asks of its windows' pages: its preferences
// ("환경설정…", ⌘, — desktop/app_menu_bar_darwin.go, the Windows and Linux tray) over
// the window's start screen, in the pages' settings over the pages; from the
// Mac's menu bar the pages' sidebar ("사이드바 표시/숨기기") and the page's
// export window ("인쇄", desktop/app_menu_page_darwin.go); and the command
// search's window (desktop/command_search_desktop.go) its search. Each names
// the window it is for, so only that one answers when the app has more than
// one.
const DESKTOP_MENU_EVENTS = {
  openSettings: "leafen:open-settings",
  toggleSidebar: "leafen:toggle-sidebar",
  exportPage: "leafen:export-page",
  openSearch: "leafen:open-search",
} as const;

export type DesktopMenuCommand = keyof typeof DESKTOP_MENU_EVENTS;

/** Whether this window is the desktop app's own page on a computer, not a
 * browser's or a phone's (packagedOrigins.ts, light as this file stays for
 * keyboardShortcuts.ts). */
export function packagedComputer(): boolean {
  return isComputerApp();
}

/** Whether this window is the Mac app's, under its menu bar. */
export function hasDesktopMenuBar(): boolean {
  return packagedComputer() && /Macintosh/u.test(navigator.userAgent) && navigator.maxTouchPoints < 2;
}

/** Whether this window is the Windows app's, which has no menu bar. */
export function packagedWindows(): boolean {
  return packagedComputer() && /Windows/u.test(navigator.userAgent);
}

/** Whether this window is the Linux app's, which has no menu bar. */
export function packagedLinux(): boolean {
  return packagedComputer() && /Linux/u.test(navigator.userAgent);
}

/** Whether this window is an app's without a menu bar, the Windows or the Linux one: its tray's menu holds what a Mac's app menu does. */
export function packagedWithoutMenuBar(): boolean {
  return packagedWindows() || packagedLinux();
}

/** Whether this window saves a PDF export straight to a file, with no print window: the Mac app's (desktopPdfFile.ts). */
export function savesPdfFile(): boolean {
  return hasDesktopMenuBar();
}

/** How long an ask for the window's name is waited on: the app answers in a moment, or a lost ask never. */
const ASK_WAIT = 3000;

/**
 * Calls `take` with each of the desktop app's events of that name meant for
 * this window: its data names the window, as itself or in its `window`, or
 * names none and is meant for every window. The window's name is asked when
 * an event comes, again until the app answers: a page whose first ask was
 * lost as its window was made (a Mac tab's page, put in its window's frame
 * as it loads, 2026-11-10) would otherwise hear nothing. Events are taken
 * in the order the app sent them: while the name is asked, every event
 * waits on that one ask (its answer, or none in ASK_WAIT) — a new tab's page
 * shown and then told to take down a tab's card, each asking on its own,
 * took them the other way round and kept the card. Returns the way to stop.
 */
export function onDesktopWindowEvent(name: string, take: (data: unknown) => void): () => void {
  if (!packagedComputer()) return () => undefined;
  let stopped = false;
  let stop: (() => void) | undefined;
  void import("@wailsio/runtime").then(({ Events, Window }) => {
    if (stopped) return;
    let mine = "";
    let asking: Promise<string> | null = null;
    const named = (): Promise<string> => mine ? Promise.resolve(mine) : asking ??= Promise.race([
      Window.Name().catch(() => ""),
      new Promise<string>((done) => window.setTimeout(() => done(""), ASK_WAIT)),
    ]).then((own) => {
      asking = null;
      mine = own;
      return own;
    });
    stop = Events.On(name, (event) => {
      const data: unknown = event.data;
      const meant = typeof data === "string" ? data
        : typeof data === "object" && data !== null && typeof (data as { window?: unknown }).window === "string"
          ? (data as { window: string }).window : "";
      if (!meant && !asking) {
        take(data);
        return;
      }
      void named().then((own) => { if (!stopped && (!meant || own === meant)) take(data); });
    });
  }, () => undefined);
  return () => {
    stopped = true;
    stop?.();
  };
}

/**
 * Calls `take` with each of the desktop app's menu events of that name meant
 * for this window, once what was typed before it has reached its place, as a
 * shortcut pressed in the page waits for it (afterHeldTyping); returns the way to stop.
 */
export function onDesktopMenuEvent(name: string, take: (data: unknown) => void): () => void {
  return onDesktopWindowEvent(name, (data) => afterHeldTyping(() => take(data)));
}

/** Calls `run` whenever the desktop app's menu asks this window for `command`; returns the way to stop. */
export function onDesktopMenuCommand(command: DesktopMenuCommand, run: () => void): () => void {
  return onDesktopMenuEvent(DESKTOP_MENU_EVENTS[command], () => run());
}

/**
 * Calls `open` whenever the desktop app's menu asks for Settings, with the
 * section and part asked for when one is (the command search's "단축키 변경"
 * asks for 이 컴퓨터, desktop/quick_search_desktop.go); returns the way to stop.
 */
export function onDesktopSettingsCommand(open: (asked?: { section: string; part?: string }) => void): () => void {
  return onDesktopMenuEvent(DESKTOP_MENU_EVENTS.openSettings, (data) => {
    const asked = typeof data === "object" && data !== null ? data as { section?: unknown; part?: unknown } : {};
    if (typeof asked.section === "string") open({ section: asked.section, part: typeof asked.part === "string" ? asked.part : undefined });
    else open();
  });
}
