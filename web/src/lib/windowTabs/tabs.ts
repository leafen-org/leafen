import type { TabSeen } from "../../../../shared-web/src/tabRest";
import { NO_TAB_STATE, type TabState } from "../../../../shared-web/src/tabState";
import { pagePathForOldPath } from "../pageAddressForms";
import { rootPagesPath } from "../pagesAddressSpace.mjs";

// The rules of the app window's tabs, apart from how they are drawn
// (components/windowTabs) and from the window that shows their pages. A tab
// is an address, a name, an icon and what its page says of itself
// (shared-web/src/tabState.ts) — never which app it is, so an app installed
// tomorrow has tabs without a line added here. Every rule takes the tabs as
// they are and gives them as they come to be, so the window keeps, undoes and
// checks them without a page.

export type WindowTab = {
  id: string;
  /** The place it shows, with its server: START_PLACE for a new tab's start screen. */
  address: string;
  /** Its server's profile in the app and the account there, as the tab was opened; "" for the start screen. */
  profile: string;
  user: string;
  /** The page's title; "" until it says one. */
  name: string;
  /** The app's icon, as an address; "" for the start screen. */
  icon: string;
  pinned: boolean;
  /** Whether its page was let go to spare memory, or not opened yet since the app started: pressing it opens it. */
  resting: boolean;
  state: TabState;
  /** The ground its page has along its top (grounds.ts); "" until it says one. */
  ground: string;
  /** When it was last looked at (ms), as the person went to another; 0 while it is shown, or not looked at since the app started. */
  leftAt: number;
  /** What its page kept as it went, for coming back where it was read. */
  seen: TabSeen | null;
};

/** A closed tab as it is brought back: where it stood too. */
export type ClosedTab = Pick<WindowTab, "address" | "profile" | "user" | "name" | "icon" | "pinned" | "seen"> & { at: number };

export type WindowTabs = {
  /** The pinned ones first, then the rest, each in the person's order. */
  tabs: readonly WindowTab[];
  /** The tab shown, by its id; HOME for the start screen under the home icon. */
  shown: string;
  /** The tabs shown before it, the latest last: closing the one shown goes back to the latest still open. */
  before: readonly string[];
  /** The closed ones, the latest last. */
  closed: readonly ClosedTab[];
};

/** A new tab's address: the start screen, where choosing an app makes the tab that app's. */
export const START_PLACE = "/";

/**
 * The home icon, always before every tab: the start screen, where choosing an app opens a tab of its own and home stays. It
 * is none of the tabs, so nothing done to them — closing, dragging, pinning, counting, bringing back — reaches it.
 */
export const HOME = "home";

/** How many closed tabs are kept to bring back. */
export const CLOSED_KEPT = 25;

let made = 0;
const newId = () => `tab-${Date.now().toString(36)}-${(made++).toString(36)}`;

function newTab(address: string, known: Partial<Omit<WindowTab, "id" | "address">> = {}): WindowTab {
  return { id: newId(), address, profile: "", user: "", name: "", icon: "", pinned: false, resting: false, state: NO_TAB_STATE, ground: "", leftAt: 0, seen: null, ...known };
}

export const isStartTab = (tab: Pick<WindowTab, "address">) => tab.address === START_PLACE;

const home: WindowTab = { ...newTab(START_PLACE), id: HOME };

/** What the window shows: a tab, or home as if it were one. */
export const shownTab = (tabs: WindowTabs): WindowTab => tabs.tabs.find((tab) => tab.id === tabs.shown) ?? home;

/** Home alone: a first start's window, and one whose last tab was closed. */
export const startTabs = (closed: readonly ClosedTab[] = []): WindowTabs => ({ tabs: [], shown: HOME, before: [], closed });

// A page's address in any form it has (/p/<ID>, /pages/<ID>, the ID with its dashes or without) as one: a tab asked for
// by an old one, whose page then says or asks for the new, is that page's all the same.
const inOneForm = (pathname: string) => rootPagesPath(pagePathForOldPath(pathname, () => true) ?? pathname);

/**
 * The place an address names, for finding it among the open ones: its server
 * and path. What it shows there — a view, the line it goes to — is the
 * address's query and fragment, which the open tab is taken to.
 */
export function placeOf(address: string): string {
  try {
    const { origin, pathname } = new URL(address, "leafen://window"), path = inOneForm(pathname);
    return `${origin === "null" ? "" : origin}${path.length > 1 ? path.replace(/\/+$/u, "") : path}`;
  } catch {
    return address;
  }
}

/**
 * The open tab at an address's place, the account's it is asked for as: the same place of another's is another tab. The
 * one shown first, where it is there twice.
 */
export function findOpen(tabs: WindowTabs, address: string, user = ""): WindowTab | undefined {
  const place = placeOf(address);
  const there = tabs.tabs.filter((tab) => !isStartTab(tab) && placeOf(tab.address) === place && (!user || !tab.user || tab.user === user));
  return there.find((tab) => tab.id === tabs.shown) ?? there[0];
}

/** Of the tabs that are asked for, the one shown or else looked at last; the first where none was since the app started. */
export function lastShown(tabs: WindowTabs, asked: (tab: WindowTab) => boolean): WindowTab | undefined {
  const there = tabs.tabs.filter((tab) => !isStartTab(tab) && asked(tab));
  return [...tabs.before, tabs.shown].reverse().map((id) => there.find((tab) => tab.id === id)).find(Boolean) ?? there[0];
}

const pinnedCount = (tabs: readonly WindowTab[]) => tabs.filter((tab) => tab.pinned).length;

/** Puts a tab among the others where its kind may stand: the pinned ones are always first. */
function putAt(tabs: readonly WindowTab[], tab: WindowTab, at: number): WindowTab[] {
  const pins = pinnedCount(tabs);
  const place = tab.pinned ? Math.max(0, Math.min(at, pins)) : Math.max(pins, Math.min(at, tabs.length));
  return [...tabs.slice(0, place), tab, ...tabs.slice(place)];
}

const changeTab = (tabs: WindowTabs, id: string, change: (tab: WindowTab) => WindowTab): WindowTabs => {
  const at = tabs.tabs.findIndex((tab) => tab.id === id);
  if (at < 0) return tabs;
  const next = change(tabs.tabs[at]);
  return next === tabs.tabs[at] ? tabs : { ...tabs, tabs: tabs.tabs.map((tab, index) => (index === at ? next : tab)) };
};

/** Shows a tab, or home; a resting tab opens again at its address. */
export function showTab(tabs: WindowTabs, id: string): WindowTabs {
  if (id !== HOME && !tabs.tabs.some((tab) => tab.id === id)) return tabs;
  const awake = changeTab(tabs, id, (tab) => (tab.resting || tab.leftAt ? { ...tab, resting: false, leftAt: 0 } : tab));
  if (id === tabs.shown) return awake;
  const left = changeTab(awake, tabs.shown, (tab) => ({ ...tab, leftAt: Date.now() }));
  return { ...left, shown: id, before: [...tabs.before.filter((one) => one !== id && one !== tabs.shown), tabs.shown] };
}

/** Steps to the next tab or the one before, round the ends, home among them where it stands. */
export function stepTab(tabs: WindowTabs, by: 1 | -1): WindowTabs {
  const all = [HOME, ...tabs.tabs.map((tab) => tab.id)];
  return showTab(tabs, all[(all.indexOf(tabs.shown) + by + all.length) % all.length]);
}

/** Shows the tab at a number as the keys count them: 1 to 8 from the first, 9 the last; home isn't counted. */
export function showNumber(tabs: WindowTabs, number: number): WindowTabs {
  const tab = number >= 9 ? tabs.tabs[tabs.tabs.length - 1] : tabs.tabs[number - 1];
  return tab ? showTab(tabs, tab.id) : tabs;
}

/** A new tab at the start screen, last. */
export function addTab(tabs: WindowTabs): WindowTabs {
  const tab = newTab(START_PLACE);
  return showTab({ ...tabs, tabs: [...tabs.tabs, tab] }, tab.id);
}

/** Where a place not open yet comes: last, or right beside the tab shown. */
export type OpenAt = "last" | "beside";

/**
 * Opens a place: the tab already there is shown and taken to the address, as
 * a place open once is enough — whoever wants it twice duplicates it, or
 * asks for it `again`. Else a new tab still at its start screen becomes it,
 * or a new one comes where it is asked to (`at`). The start screen itself is
 * home. What may open here at all is opening.ts's to say.
 */
export function openPlace(tabs: WindowTabs, address: string,
  { at = "last", again = false, ...known }: Partial<Pick<WindowTab, "name" | "icon" | "profile" | "user">> & { at?: OpenAt; again?: boolean } = {}): WindowTabs {
  const here = shownTab(tabs);
  if (address === START_PLACE) return isStartTab(here) ? tabs : showTab(tabs, HOME);
  const blank = isStartTab(here) && here.id !== HOME;
  const open = again ? undefined : findOpen(tabs, address, known.user);
  if (open) {
    const there = showTab(changeTab(tabs, open.id, (tab) => (tab.address === address ? tab : { ...tab, address })), open.id);
    // A new tab nothing was opened in yet doesn't stay behind.
    return blank ? { ...there, tabs: there.tabs.filter((tab) => tab.id !== here.id), before: there.before.filter((id) => id !== here.id) } : there;
  }
  if (blank) return changeTab(tabs, here.id, (tab) => ({ ...tab, name: "", icon: "", ...known, address }));
  const tab = newTab(address, known);
  return showTab({ ...tabs, tabs: putAt(tabs.tabs, tab, at === "beside" ? tabs.tabs.indexOf(here) + 1 : tabs.tabs.length) }, tab.id);
}

/** A tab whose place opened elsewhere goes, with nothing to bring back, and home is shown. */
export const openedElsewhere = (tabs: WindowTabs, id: string): WindowTabs => ({ ...showTab(closeTab(tabs, id), HOME), closed: tabs.closed });

/** Whether a press or a key may close a tab: a pinned one is closed from its menu alone, so none goes by mistake. */
export const closesByPress = (tab: WindowTab) => !tab.pinned;

/** Whether a tab's place may be open once more: not the start screen, nor one its page says is worked on in one tab at a time. */
export const canDuplicate = (tab: WindowTab) => !isStartTab(tab) && !tab.state.single;

/** The same place once more, right after it, shown. */
export function duplicateTab(tabs: WindowTabs, id: string): WindowTabs {
  const at = tabs.tabs.findIndex((tab) => tab.id === id);
  if (at < 0 || !canDuplicate(tabs.tabs[at])) return tabs;
  const { address, profile, user, name, icon } = tabs.tabs[at];
  const tab = newTab(address, { profile, user, name, icon });
  return showTab({ ...tabs, tabs: putAt(tabs.tabs, tab, at + 1) }, tab.id);
}

/** Where the window goes as the tab shown closes: the latest shown before that is still open, else its neighbour. */
function afterClosing(tabs: WindowTabs, left: readonly WindowTab[], at: number): string {
  const before = [...tabs.before].reverse().find((id) => id === HOME || left.some((tab) => tab.id === id));
  return before ?? (left[at] ?? left[left.length - 1]).id;
}

/** Closes a tab; the last one leaves home. What a page asks first is the window's (asksBeforeClosing). */
export function closeTab(tabs: WindowTabs, id: string): WindowTabs {
  const at = tabs.tabs.findIndex((tab) => tab.id === id);
  if (at < 0) return tabs;
  const { address, profile, user, name, icon, pinned, seen } = tabs.tabs[at];
  const closed = isStartTab(tabs.tabs[at]) ? tabs.closed : [...tabs.closed, { address, profile, user, name, icon, pinned, seen, at }].slice(-CLOSED_KEPT);
  const left = tabs.tabs.filter((tab) => tab.id !== id);
  if (!left.length) return startTabs(closed);
  const next = { ...tabs, tabs: left, closed, before: tabs.before.filter((one) => one !== id) };
  return id === tabs.shown ? { ...showTab(next, afterClosing(next, left, at)), before: next.before.filter((one) => one !== afterClosing(next, left, at)) } : next;
}

/** The tabs "close the others" closes: not the pinned ones, which stay until each is closed itself. */
export const othersOf = (tabs: WindowTabs, id: string) => tabs.tabs.filter((tab) => tab.id !== id && !tab.pinned);

/** Brings the last closed tab back where it stood, shown. */
export function reopenTab(tabs: WindowTabs): WindowTabs {
  const last = tabs.closed[tabs.closed.length - 1];
  if (!last) return tabs;
  const { at, ...known } = last;
  const tab = newTab(last.address, known);
  return showTab({ ...tabs, closed: tabs.closed.slice(0, -1), tabs: putAt(tabs.tabs, tab, at) }, tab.id);
}

/**
 * Closes the tabs `of` says among the closed ones, as an account's whose sign-in its server ended do, and gives them as
 * they are kept there: the window opens them again as the account is back (reopenAwaited), where it waits for it.
 */
export function closeAwaited(tabs: WindowTabs, of: (tab: WindowTab) => boolean): { tabs: WindowTabs; awaited: readonly ClosedTab[] } {
  const next = tabs.tabs.filter((tab) => !isStartTab(tab) && of(tab)).reduce((all, tab) => closeTab(all, tab.id), tabs);
  return { tabs: next, awaited: next.closed.filter((one) => !tabs.closed.includes(one)) };
}

/** Opens again the closed tabs closeAwaited gave that are closed still, where they stood; the one at `shown` shown. */
export function reopenAwaited(tabs: WindowTabs, awaited: readonly ClosedTab[], shown = ""): WindowTabs {
  const back = tabs.closed.filter((one) => awaited.includes(one));
  if (!back.length) return tabs;
  let next: WindowTabs = { ...tabs, closed: tabs.closed.filter((one) => !back.includes(one)) };
  let seen = "";
  // The latest closed first, each where it stood then, as they were.
  for (const { at, ...known } of [...back].reverse()) {
    const tab = newTab(known.address, known);
    next = { ...next, tabs: putAt(next.tabs, tab, at) };
    if (known.address === shown) seen = tab.id;
  }
  return seen ? showTab(next, seen) : next;
}

/** Pins a tab, last of the pinned, or lets it go, first of the rest. The start screen has no icon to leave, so it isn't pinned. */
export function pinTab(tabs: WindowTabs, id: string, pinned: boolean): WindowTabs {
  const tab = tabs.tabs.find((one) => one.id === id);
  if (!tab || tab.pinned === pinned || isStartTab(tab)) return tabs;
  const rest = tabs.tabs.filter((one) => one !== tab);
  return { ...tabs, tabs: putAt(rest, { ...tab, pinned }, pinnedCount(rest)) };
}

/**
 * Where a tab dragged to a place among the others lands: the place, and
 * whether it is pinned there. Before a pinned tab it is pinned; a pinned one
 * past the last of them is not any more; with none pinned yet, the far end
 * itself (`atEdge`) pins it. The start screen stays after the pinned ones.
 */
export function dropAt(tabs: WindowTabs, id: string, at: number, atEdge: boolean): { at: number; pinned: boolean } {
  const tab = tabs.tabs.find((one) => one.id === id);
  const pins = pinnedCount(tabs.tabs.filter((one) => one.id !== id));
  if (!tab || isStartTab(tab)) return { at: Math.max(at, pins), pinned: false };
  const pinned = atEdge || at < pins || (tab.pinned && at === pins && pins > 0);
  return { at: pinned ? Math.min(at, pins) : at, pinned };
}

/** Moves a tab as dropAt said. */
export function moveTab(tabs: WindowTabs, id: string, to: { at: number; pinned: boolean }): WindowTabs {
  const tab = tabs.tabs.find((one) => one.id === id);
  if (!tab) return tabs;
  const rest = tabs.tabs.filter((one) => one !== tab);
  const next = putAt(rest, tab.pinned === to.pinned ? tab : { ...tab, pinned: to.pinned }, to.at);
  return next.every((one, index) => one === tabs.tabs[index]) ? tabs : { ...tabs, tabs: next };
}

/** Drops the tabs whose account left the window, with nothing of them to bring back: home where none is left. */
export function dropTabs(tabs: WindowTabs, gone: (tab: Pick<WindowTab, "address" | "profile" | "user">) => boolean): WindowTabs {
  const without = { ...tabs, closed: tabs.closed.filter((tab) => !gone(tab)) };
  const next = tabs.tabs.filter((tab) => !isStartTab(tab) && gone(tab)).reduce((all, tab) => closeTab(all, tab.id), without as WindowTabs);
  if (next === without && without.closed.length === tabs.closed.length) return tabs;
  return { ...next, closed: without.closed };
}

/** Takes the tabs of a server to where it answers now: the app's own server may answer at another port each start, another one move. */
export function movedTo(tabs: WindowTabs, profile: string, origin: string): WindowTabs {
  const moved = <T extends Pick<WindowTab, "address" | "profile">>(tab: T): T => {
    if (tab.profile !== profile || tab.address === START_PLACE) return tab;
    const { pathname, search, hash, origin: was } = new URL(tab.address);
    return was === origin ? tab : { ...tab, address: `${origin}${pathname}${search}${hash}` };
  };
  return { ...tabs, tabs: tabs.tabs.map(moved), closed: tabs.closed.map(moved) };
}

/** What a tab's page says: where it went, its title, its icon, its state. */
export function tabSays(tabs: WindowTabs, id: string, said: Partial<Pick<WindowTab, "address" | "name" | "icon" | "state" | "user" | "profile" | "ground">>): WindowTabs {
  return changeTab(tabs, id, (tab) => ({ ...tab, ...said }));
}

/** A tab's page was let go (resting.ts says when), with what it kept; what it said of itself goes with it. */
export function restTab(tabs: WindowTabs, id: string, seen: TabSeen | null): WindowTabs {
  if (id === tabs.shown) return tabs;
  return changeTab(tabs, id, (tab) => (tab.resting || isStartTab(tab) ? tab : { ...tab, resting: true, seen, state: { ...NO_TAB_STATE, unread: tab.state.unread } }));
}

/** A tab's page has opened with what it had kept: that is its own again. */
export const cameBack = (tabs: WindowTabs, id: string): WindowTabs => changeTab(tabs, id, (tab) => (tab.seen ? { ...tab, seen: null } : tab));
