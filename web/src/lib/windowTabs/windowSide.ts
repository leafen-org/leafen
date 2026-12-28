import { Call } from "@wailsio/runtime";
import { signInsHeldScript } from "../../../../shared-web/src/signInsHeld";
import { writtenCarriedScript } from "../../../../shared-web/src/writtenCarried";
import type { TabKeys } from "./menuLines";

// What the row of tabs and the app's window say to each other
// (desktop/window_tabs.go): the row asks by the methods of main.Tabs, and the
// window tells by events of the row's own window. There is no other way
// between them.

/** Which end of the row the window's own buttons are at, and how much of the row they cover. */
export type TabsRoom = { buttons: "start" | "end"; room: number };
/** What changed of a tab's page; `gone`: its process ended by itself; `saved`: it was opened for a file, which downloads, and has nothing to show. */
export type TabSays = { id: string; address?: string; name?: string; icon?: string; state?: string; user?: string; profile?: string; ground?: string; gone?: boolean; saved?: boolean };
/** A tab and the place it shows; `own`: a page of the server the window's own page is on; `first`: a script its first page runs before any of its own */
export type TabPlace = { id: string; address: string; profile: string; user: string; own: boolean; first: string };
/** `home`: the ground the window's own page said last, which home goes on into ("" for none yet). */
export type TabsStart = TabsRoom & { kept: string; live: TabSays[]; keys: TabKeys; memory: number; home?: string };
/** An address to open, and who asks; "" where the one asking doesn't say. */
export type TabOpen = { tab?: string; address: string; from: "app" | "tab"; beside: string; again: boolean; profile: string; user: string };
export type TabsMemory = { pages: Record<string, number> | null; short: boolean };
/**
 * A server the window is signed in to: its profile in the app, where it answers now ("" where it doesn't yet), the
 * addresses it left (`earlier`), and the accounts signed in there, the one used last first. `unread`: who is signed in there can't be told now. `ended`: the
 * accounts there whose sign-in the server ended, whose tabs wait for them (desktop/window_tabs_ended.go).
 */
export type TabServer = { profile: string; origin: string; earlier?: string[]; users: string[]; unread?: boolean; ended?: string[] };
/** How a tab stands as its server's address changed: its page at the new one, or gone, with what it kept; neither while it stays at the earlier one. */
export type TabFollowed = { there: boolean; gone: boolean; answer: string };
/** An account that left the window, whose tabs' sign-in at its server's address is to end. */
export type SignInLeft = { profile: string; user: string; origin: string };
export type TabMenuWords = { does: string; words: string; keys: string; off: boolean };

export type WindowTells = {
  "leafen:tab-says": TabSays;
  "leafen:tab-open": TabOpen;
  "leafen:tab-key": string;
  "leafen:tabs-memory": TabsMemory;
  "leafen:tabs-picked": string;
  /** The app is asked to end, and asks about this tab first, by id: it is to be shown. */
  "leafen:tabs-ending": string;
  "leafen:tabs-room": TabsRoom;
  /** The servers the window is signed in to, as the row starts and each time one changes. */
  "leafen:tabs-servers": TabServer[];
  /** The tabs the window of every tab is opened with, as the row writes them (`all`). */
  "leafen:tabs-all": string;
  /** The ground the window's own page has along its top, which home goes on into, each time it changes ("" for none). */
  "leafen:home-ground": string;
};

// What the window tells is heard from this page's first moment, before the page asks it anything, and kept till somebody
// here comes for it: the row is made once the window has answered and its words are read, and the window, which started
// telling as it answered, waits for neither.
type Heard = { [K in keyof WindowTells]: { hears: Set<(said: WindowTells[K]) => void>; kept: WindowTells[K][] } };
const nobody = <T,>(): { hears: Set<(said: T) => void>; kept: T[] } => ({ hears: new Set(), kept: [] });
const heard: Heard = {
  "leafen:tab-says": nobody(), "leafen:tab-open": nobody(), "leafen:tab-key": nobody(), "leafen:tabs-memory": nobody(),
  "leafen:tabs-picked": nobody(), "leafen:tabs-ending": nobody(), "leafen:tabs-room": nobody(), "leafen:tabs-servers": nobody(), "leafen:tabs-all": nobody(),
  "leafen:home-ground": nobody(),
};
function listen<K extends keyof WindowTells>(event: K): void {
  const { hears, kept } = heard[event];
  window.addEventListener(event, (told) => {
    const said = (told as unknown as CustomEvent<WindowTells[K]>).detail;
    if (hears.size) [...hears].forEach((hear) => hear(said));
    else kept.push(said);
  });
}
(Object.keys(heard) as (keyof WindowTells)[]).forEach(listen);

const ask = <T,>(method: string, ...args: unknown[]): Promise<T> => Call.ByName(`main.Tabs.${method}`, ...args) as Promise<T>;

// An ask may be taken up after one made later. One that sets how something is — the tab shown, a tab's place, the tabs
// kept — says its turn, and the window lets the last asked stand (desktop/window_tabs_show.go). They count on from the
// time, so what a page before this one asked is earlier too.
let turn = Date.now();
const inTurn = <T,>(method: string, ...args: unknown[]): Promise<T> => ask<T>(method, ...args, (turn += 1));

export const windowSide = {
  start: () => ask<TabsStart>("Start", signInsHeldScript(), writtenCarriedScript()),
  /** Shows a tab; none, the window's own page: the start screen. `inBrowser`: its place opened in the browser instead. */
  show: (place: TabPlace | null) => inTurn<{ inBrowser: boolean } | null>("Show", place ?? { id: "", address: "", profile: "", user: "", own: false, first: "" }),
  go: (place: TabPlace) => inTurn<void>("Go", place),
  close: (id: string) => ask<void>("Close", id),
  /** Whether closing a tab loses nothing of the person's, as its page says: "no" where it does, "" where the page doesn't answer. */
  mayClose: (id: string) => ask<"yes" | "no" | "">("MayClose", id),
  rest: (id: string) => ask<{ rested: boolean; answer: string }>("Rest", id),
  /** Has a tab's page at an address its server left go, where that loses nothing, for its place to open at the new one. */
  follow: (id: string) => ask<TabFollowed>("Follow", id),
  /** Opens a tab's place in the browser, once the server has all that was changed in it; the window says where it hasn't. */
  openOnWeb: (place: TabPlace) => ask<void>("OpenOnWeb", place),
  openInBrowser: (address: string) => ask<void>("OpenInBrowser", address),
  /** Has the window's own page open a place of another server's, which it goes to for it. */
  openElsewhere: (profile: string, user: string, address: string) => ask<void>("OpenElsewhere", profile, user, address),
  /** Ends the sign-in an account's tabs had at its server's address, once they are gone; says whether it is done. */
  endSignIn: (left: SignInLeft) => ask<boolean>("EndSignIn", left),
  keep: (kept: string) => inTurn<void>("Keep", kept),
  menu: (parts: TabMenuWords[][], x: number, y: number) => ask<string>("Menu", parts, x, y),
  /** Where the row's tabs are, which take a press at once while the window is behind others. */
  grip: (at: { x: number; y: number; right: number; bottom: number }) => inTurn<void>("Grip", at),
  all: (all: { open: boolean; end: number; foot: number; tabs: string }) => ask<void>("All", all),
  /** The words the app asks in before it ends over something unsaved. */
  words: (ending: { title: string; detail: string; yes: string; no: string }) => inTurn<void>("Words", ending),
  askClose: (words: { title: string; detail: string; yes: string; no: string }) => ask<boolean>("AskClose", words),
  /** The window of every tab hears what it is told from now on. */
  allReady: () => ask<void>("AllReady"),
  /** A tab chosen in the window of every tab. */
  picked: (id: string) => ask<void>("Picked", id),
  /** Opens the tab shown once more, whose server didn't answer. */
  again: () => ask<void>("Again"),
  closeWindow: () => ask<void>("CloseWindow"),
  /** Hears what the window tells from now on, and, a moment after, what it told while nobody here did; returns the way to stop. */
  on<K extends keyof WindowTells>(event: K, hear: (said: WindowTells[K]) => void): () => void {
    const { hears, kept } = heard[event];
    hears.add(hear);
    queueMicrotask(() => { if (hears.has(hear)) kept.splice(0).forEach(hear); });
    return () => void hears.delete(hear);
  },
};

export type WindowSide = typeof windowSide;
