import { useSyncExternalStore } from "react";
import { hasDesktopTabs, onDesktopWindowEvent, packagedWindows } from "./desktopMenuCommands";
import { takeKeysFromStrip } from "./desktopStripTabIn";
import { tellPaintedOnShow } from "./desktopTabPainted";
import { keyCameLast } from "./lastPress";
import { handTypingToNextTab, holdAtCloseKey, takeTypingFromClosedTab } from "./newTabTyping";
import { pressOutsidePage } from "./overlayLayer";
import { pointerMovedOnStrip } from "./typingFade";

// What the Mac or Windows app's shown tab draws for its window's strip of tabs
// (desktop/window_tabs_page.go, window_tabs_strip_menus.go), as Notion's app
// has its page draw them (7.42.3 and 7.44.1, measured 2026-11-10 and
// 2026-11-24): the back and forward buttons' history menu, the card of a tab
// the pointer rests on, its buttons' tips, and while a menu the strip draws stands over it, that
// it does — its presses close it — and a group's menu's icon picker. A pinned
// tab's page also learns it is pinned: the pages it goes to open in new tabs
// (router.ts).

export type TabHistoryEntry = { offset: number; path: string; title: string };
export type TabHistoryMenu = { forward: boolean; entries: TabHistoryEntry[] };
export type TabPreview = { path: string; title: string; icon: string; left: number; right: number };
/** A strip button's tip, which the page draws under the button (its place from the page's top left; keys, on the name's line where `line`). */
export type StripTip = { name: string; keys: string; line: boolean; left: number; right: number; top: number; bottom: number };
/** A group of the window's tabs as its menus show it (desktop/window_tabs_groups.go). */
export type StripGroup = { id: string; name: string; color: string; icon: string };
/** A group's icon picker under its menu's icon (at, from the strip's top left; strip, the strip's height). */
export type StripIconPicker = {
  kind: "icon";
  at: { left: number; right: number; top: number; bottom: number };
  strip: number;
  rtl: boolean;
  group: StripGroup;
};
/** What the strip has over the page: a menu of it (through: a press on the page goes on there, as outside a tab's menu), or a group's menu with its icon picker. */
export type StripCover = { kind: "open"; through?: boolean } | StripIconPicker;
/** The strip's menus' boxes, from the strip's top left, whose shadow the page casts under them (Windows; strip, the strip's height). */
export type StripShadows = { boxes: { left: number; top: number; width: number; height: number }[]; strip: number };

type TabPageState = {
  history: TabHistoryMenu | null;
  preview: TabPreview | null;
  tip: StripTip | null;
  menu: StripCover | null;
  shadows: StripShadows | null;
};

// The history menu lists the ten entries nearest the shown one, either way,
// as Notion's (its web client's getHistoryEntries, read 2026-11-13; seen
// 2026-11-12: 18 pages gone through listed the newest ten).
const HISTORY_MENU_ENTRIES = 10;

let state: TabPageState = { history: null, preview: null, tip: null, menu: null, shadows: null };
const listeners = new Set<() => void>();
let pinned = false;
let started = false;

function update(change: Partial<TabPageState>) {
  state = { ...state, ...change };
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  startDesktopTabPage();
  return () => listeners.delete(listener);
}

/** What the shown tab draws for the strip now. */
export function useDesktopTabPage(): TabPageState {
  return useSyncExternalStore(subscribe, () => state, () => state);
}

/** Whether this page's tab is pinned: the pages it goes to open in new tabs, as Notion's. */
export function desktopTabPinned(): boolean {
  return pinned;
}

/** Takes the pinned state the app answers a report with (desktopTabs.ts). */
export function setDesktopTabPinned(value: unknown): void {
  if (typeof value === "boolean") pinned = value;
}

/** Starts hearing what the app asks the shown tab to draw, once (desktopTabs.ts). */
export function startDesktopTabPage(): void {
  if (started || !hasDesktopTabs()) return;
  started = true;
  tellPaintedOnShow();
  // Each names the window it is for (onDesktopWindowEvent).
  const on = (event: string, take: (data: Record<string, unknown>) => void) =>
    onDesktopWindowEvent(event, (data) => { if (typeof data === "object" && data !== null) take(data as Record<string, unknown>); });
  on("leafen:tab-history", (data) => {
    const forward = Boolean(data.forward);
    // Where the app has no list of the page's history (Windows), the page
    // lists its own; a ⌘- or ⌃-pressed arrow opens the nearest in a new tab.
    const listed = data.own ? ownHistory(forward) : (data.entries as TabHistoryEntry[]) ?? [];
    // Back goes no further than the tab keeps its history (desktopTabBackReach).
    const reach = desktopTabBackReach();
    const entries = forward ? listed : listed.filter((entry) => -entry.offset <= reach);
    if (data.open) {
      if (entries[0]) openInNewDesktopTab(entries[0].path, false);
      return;
    }
    // Its button's press on the strip is one outside the page: the page's other menus close as it opens, the other
    // way's history menu giving it its place (desktop/tab_strip_press.js).
    const shown = state.history;
    if (!shown) pressOutsidePage();
    if (!entries.length) {
      if (shown) closeTabHistoryMenu();
      return;
    }
    update({ history: { forward, entries: entries.slice(0, HISTORY_MENU_ENTRIES) } });
    // The strip takes a press on its button then as only closing it (desktop/window_tabs_page.go).
    tellStripMenu({ do: "historyOpened", forward });
  });
  // A press on a button or a tab of the strip, outside the page: its menus close as at a press outside them, as
  // Notion's page menus close at a press on its tab bar's buttons and tabs, not on its empty places, which move the
  // window (its Windows app, seen 2026-12-03 twice; desktop/tab_strip_press.js).
  on("leafen:strip-press", () => pressOutsidePage());
  on("leafen:tab-preview", (data) => {
    const preview = data as unknown as TabPreview;
    update({ preview: preview.path ? preview : null });
  });
  // The tip of the strip's button the pointer rests on, or none (desktop/tab_strip_tips.js).
  on("leafen:strip-tip", (data) => {
    const tip = data as unknown as StripTip;
    update({ tip: tip.name ? tip : null });
  });
  // The pointer moved on the strip's tabs or buttons, at a place the app gives in the page's own (above its top): what
  // the page put away while one wrote comes back if it moved somewhere else (lib/typingFade.ts).
  on("leafen:strip-pointed", (data) => pointerMovedOnStrip(Number(data.x), Number(data.y)));
  on("leafen:strip-menu", (data) => {
    const kind = data.kind;
    const menu: StripCover | null = kind === "icon" ? data as unknown as StripIconPicker : kind === "open" ? { kind: "open", through: Boolean(data.through) } : null;
    update(menu ? { menu } : { menu, shadows: null });
  });
  on("leafen:strip-shadows", (data) => {
    if (Array.isArray(data.boxes) && typeof data.strip === "number") update({ shadows: { boxes: data.boxes as StripShadows["boxes"], strip: data.strip } });
  });
  on("leafen:tab-pinned", (data) => { pinned = Boolean(data.pinned); });
  // A shortcut pressed while the Mac strip held the keys, which gave them to the page: pressed here where its focus
  // is, as if it had been pressed here (desktop/window_tabs_strip_shortcuts_darwin.go).
  on("leafen:strip-key", (data) => pressStripKey(data));
  // Tab past the strip's last part, or Shift+Tab past its first, gave the page the keys (desktop/tab_strip_keys.js).
  on("leafen:strip-tab-in", (data) => takeKeysFromStrip(data.way === "previous"));
  // This page's tab closes as it shows, or this page shows as the tab before it closes: what is typed as the keyboard
  // moves goes on to the page shown next (lib/newTabTyping.ts, desktop/window_tabs_close_keys.go).
  const closing = (event: string, take: (token: string) => void) =>
    window.addEventListener(event, (said) => { if (said instanceof CustomEvent && typeof said.detail === "string") take(said.detail); });
  closing("leafen:keys-to-next-tab", handTypingToNextTab);
  closing("leafen:keys-from-closed-tab", takeTypingFromClosedTab);
  // The Windows app's Ctrl+W reaches its page too, in turn with the keys typed after it, which the page holds from
  // that key on, ahead of the app's word above (lib/newTabTyping.ts holdAtCloseKey). The key, by the virtual key the
  // app binds, types nothing here.
  if (packagedWindows()) window.addEventListener("keydown", (event) => {
    if (!event.isTrusted || !event.ctrlKey || event.altKey || event.shiftKey || event.metaKey || event.keyCode !== 0x57) return;
    event.preventDefault();
    holdAtCloseKey();
  }, true);
  tellTyping();
  tellKeys();
}

// How often, while keys come, the page tells the app it took one: well within the shortest rest the app waits for.
const KEYS_TOLD_EVERY_MS = 100;

/**
 * Tells the app, at most every KEYS_TOLD_EVERY_MS while keys come and once after the last, that this page took a key
 * typed: what the app does only once the keys rest — making or letting go a tab's page, giving the keyboard to a new
 * page's tab — waits for the keys still reaching the page too, not only for the last one typed
 * (desktop/window_tabs_keys_windows.go inputRested). Keys typed fast on a busy Windows computer reach the page a
 * second or more after they were typed, and the keyboard given to a new tab meanwhile lost the ones on their way.
 * Each word carries when the page took its last key and when it was sent, on the clock the app reads too: on a busy
 * computer the word itself reaches the app late, and the app counts the rest from the key, as long again as the
 * words come late.
 */
function tellKeys(): void {
  let told = -Infinity;
  let later = 0;
  let took = 0;
  const tell = () => {
    told = performance.now();
    const last = took;
    void import("@wailsio/runtime").then(({ Call }) => Call.ByName("main.WindowTabs.Keys", last, Date.now())).catch(() => undefined);
  };
  window.addEventListener("keydown", (event) => {
    if (!event.isTrusted) return;
    took = Date.now();
    const since = performance.now() - told;
    if (since >= KEYS_TOLD_EVERY_MS) tell();
    else if (!later) later = window.setTimeout(() => { later = 0; tell(); }, KEYS_TOLD_EVERY_MS - since);
  }, true);
}

/**
 * Tells the app whether the page's chrome is away for writing (lib/typingFade.ts — not over a full-page
 * database, whose top bar stays), as the page starts and each time that changes: the strip's tab bar goes and comes
 * with it while this page shows (desktop/window_tabs_typing.go). Each call carries when it was made, its page's
 * time, which a page loaded later starts past.
 */
function tellTyping(): void {
  const root = document.documentElement;
  let told: boolean | null = null;
  const tell = () => {
    const typing = root.dataset.typing === "true";
    if (typing === told) return;
    told = typing;
    const at = performance.timeOrigin + performance.now();
    void import("@wailsio/runtime")
      .then(({ Call }) => Call.ByName("main.WindowTabs.Typing", typing, at))
      .catch(() => undefined);
  };
  new MutationObserver(tell).observe(root, { attributes: true, attributeFilter: ["data-typing"] });
  tell();
}

/** Presses the strip's key where the page's focus is, down and up. */
function pressStripKey(data: Record<string, unknown>): void {
  const target = document.activeElement instanceof HTMLElement ? document.activeElement : document.body;
  const keyCode = typeof data.keyCode === "number" ? data.keyCode : 0;
  for (const type of ["keydown", "keyup"]) {
    const key = new KeyboardEvent(type, { key: String(data.key ?? ""), code: String(data.code ?? ""), ctrlKey: Boolean(data.ctrl),
      altKey: Boolean(data.alt), shiftKey: Boolean(data.shift), metaKey: Boolean(data.meta), bubbles: true, cancelable: true, composed: true });
    // A keymap may read the key's number (w3c-keyname), which a made key lacks.
    Object.defineProperty(key, "keyCode", { value: keyCode });
    Object.defineProperty(key, "which", { value: keyCode });
    target.dispatchEvent(key);
  }
}

// ---- How far back a tab's history goes ----
//
// A tab keeps its last 20 entries, as Notion's app's does (its web client's
// electron router store: pushEntry drops the oldest past 20, read
// 2026-11-14), so its back goes at most 19 entries — the strip's button,
// the menu's and the page's own (desktopTabs.ts) and the history menu.
// Each entry the page goes to carries its place in the tab's history, and
// the tab notes the oldest place it keeps.

const TAB_ENTRIES = 20;
const PLACE_KEY = "leafenTabEntry";
const OLDEST_KEY = "leafen-tab-history-oldest";

function placeOf(state: unknown): number | null {
  const place = state && typeof state === "object" ? (state as Record<string, unknown>)[PLACE_KEY] : undefined;
  return typeof place === "number" && Number.isInteger(place) && place >= 0 ? place : null;
}

/** The place of the entry shown in the tab's history: an entry without one is the newest. */
function placeHere(): number {
  return placeOf(window.history.state) ?? Math.max(0, window.history.length - 1);
}

function oldestKept(): number {
  try {
    const oldest = Number(sessionStorage.getItem(OLDEST_KEY));
    return Number.isInteger(oldest) && oldest > 0 ? oldest : 0;
  } catch {
    return 0;
  }
}

function keepFrom(place: number): void {
  if (place - (TAB_ENTRIES - 1) <= oldestKept()) return;
  try {
    sessionStorage.setItem(OLDEST_KEY, String(place - (TAB_ENTRIES - 1)));
  } catch {
    // Without storage the tab goes back as far as its web view's history.
  }
}

function withPlace(state: unknown, place: number): unknown {
  if (state === null || state === undefined) return { [PLACE_KEY]: place };
  if (typeof state !== "object" || Array.isArray(state) || Object.getPrototypeOf(state) !== Object.prototype) return state;
  return { ...(state as Record<string, unknown>), [PLACE_KEY]: place };
}

/** The state an entry the page goes to (push) or puts in place of the shown one carries: its place in the tab's history (desktopTabs.ts). */
export function desktopTabEntryState(state: unknown, push: boolean): unknown {
  const place = push ? placeHere() + 1 : placeHere();
  if (push) keepFrom(place);
  return withPlace(state, place);
}

/** The shown entry's place, given it as the tab starts (desktopTabs.ts). */
export function desktopTabEntryPlace(): unknown {
  const place = placeHere();
  keepFrom(place);
  return withPlace(window.history.state, place);
}

/** How many entries back the tab's history goes from the shown one. */
export function desktopTabBackReach(): number {
  return Math.max(0, placeHere() - oldestKept());
}

// ---- The page's own history (Windows) ----
//
// WebView2 lists no history to the app: the page lists its entries itself
// with the browser's Navigation API, each with the title it had there.

type HistoryNavigation = {
  currentEntry: { key: string; index: number } | null;
  entries(): { key: string; index: number; url: string | null }[];
};

const TITLES_KEY = "leafen-tab-history-titles";
const TITLES_KEPT = 200;

function navigationApi(): HistoryNavigation | null {
  return (window as unknown as { navigation?: HistoryNavigation }).navigation ?? null;
}

function readTitles(): Record<string, string> {
  try {
    return JSON.parse(sessionStorage.getItem(TITLES_KEY) ?? "{}") as Record<string, string>;
  } catch {
    return {};
  }
}

/** Keeps the title the page has now for its history entry, to list it later (desktopTabs.ts). */
export function noteDesktopTabTitle(title: string): void {
  const entry = navigationApi()?.currentEntry;
  if (!entry || !title) return;
  const titles = readTitles();
  if (titles[entry.key] === title) return;
  delete titles[entry.key];
  titles[entry.key] = title;
  const keys = Object.keys(titles);
  for (const key of keys.slice(0, Math.max(0, keys.length - TITLES_KEPT))) delete titles[key];
  try {
    sessionStorage.setItem(TITLES_KEY, JSON.stringify(titles));
  } catch {
    // Without storage the entries are listed without their titles.
  }
}

/** The page's history one way: back from the newest entry, or forward from the nearest — the app's pages only. */
function ownHistory(forward: boolean): TabHistoryEntry[] {
  const navigation = navigationApi();
  const current = navigation?.currentEntry;
  if (!navigation || !current) return [];
  const titles = readTitles();
  const entries = navigation.entries().filter((entry) => (forward ? entry.index > current.index : entry.index < current.index));
  if (!forward) entries.reverse();
  return entries.flatMap((entry) => {
    if (!entry.url) return [];
    const url = new URL(entry.url);
    if (url.origin !== window.location.origin) return [];
    return [{ offset: entry.index - current.index, path: `${url.pathname}${url.search}${url.hash}`, title: titles[entry.key] ?? "" }];
  });
}

/** Closes the history menu; its button on the strip takes the keys back, as Notion's, ringed when a key closed it
 *  and quiet for a press (desktop/window_tabs_strip_keys.go). */
export function closeTabHistoryMenu(): void {
  const shown = state.history;
  update({ history: null });
  if (shown) tellStripMenu({ do: "historyClosed", forward: shown.forward, keys: keyCameLast() });
}

/** A place of the page, from its top left. */
type PageRect = { left: number; top: number; right: number; bottom: number };

/**
 * Tells the app what the page under a strip menu said (WindowTabs.StripMenu):
 * that it was pressed, or of a group's icon picker an icon picked, where it
 * stands, or that it closed, which closes it here at once; or that the
 * history menu opened or closed (keys: by a key).
 */
export function tellStripMenu(message: { do: "pressed" | "icon" | "picker" | "pickerClosed" | "historyOpened" | "historyClosed"; group?: string;
  icon?: string; rect?: PageRect; forward?: boolean; keys?: boolean }): void {
  if (message.do === "pickerClosed") update({ menu: { kind: "open" } });
  void import("@wailsio/runtime")
    .then(({ Call }) => Call.ByName("main.WindowTabs.StripMenu", message))
    .catch(() => undefined);
}

/** Opens one of the app's pages in a new tab after this one's, in front or behind. */
export function openInNewDesktopTab(path: string, active: boolean): void {
  const address = new URL(path, window.location.href).href;
  void import("@wailsio/runtime")
    .then(({ Call }) => Call.ByName("main.WindowOpener.Open", address, active, false))
    .catch(() => undefined);
}
