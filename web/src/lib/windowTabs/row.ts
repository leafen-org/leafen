import { openedByPressScript } from "../../../../shared-web/src/openedByPress";
import { comesBackScript, readTabRest } from "../../../../shared-web/src/tabRest";
import { readTabState } from "../../../../shared-web/src/tabState";
import type { PlaceInUse } from "../placeInUse";
import { tabAccountScript } from "../tabAccount";
import { keepTabs, restoreTabs, signInsLeft } from "./kept";
import { openAddress } from "./opening";
import { tabsToRest } from "./resting";
import {
  cameBack, closeAwaited, closeTab, dropTabs, HOME, isStartTab, lastShown, movedTo, openPlace, openedElsewhere, reopenAwaited, restTab, shownTab,
  showTab, START_PLACE, tabSays, type ClosedTab, type WindowTab, type WindowTabs,
} from "./tabs";
import type { SignInLeft, TabOpen, TabPlace, TabSays, TabServer, TabsMemory, TabsStart, WindowSide } from "./windowSide";

// The row of tabs in the app's window: it holds the tabs and has the window's
// web views follow them. Whatever changes the tabs — a press, a key, an
// address the app is asked to open, a page saying something of itself — gives
// `change` how they come to be, and this alone asks the window for what that
// takes: the tab shown, opened where it has no page; the closed ones' pages
// gone; the tabs kept for the next start.

const KEEP_AFTER_MS = 150;
// A page that ends by itself again and again isn't opened over and over: pressed again, it is.
const GONE_AGAIN_MS = 10_000;
// How long what is asked to open waits for the window to say its servers, a little over what the window itself waits for
// the app's own to answer (window_tabs_servers.go).
const SERVERS_WAIT_MS = 6_000;
// How soon a page that stays at an address its server left is asked again whether it may go.
const FOLLOW_AGAIN_MS = 10_000;
// How long the one shown waits for the others to have gone.
const FOLLOW_OTHERS_MS = 3_000;

/**
 * What the row reads of the pages' own: which places are a service's or an app's, the profile the window's own page is on,
 * and which app an address is of, whether it is that app's entrance, and whether the window's own page shows it (apps.ts).
 */
export type RowPages = {
  isService(address: string): boolean; active(): string; appOf(address: string): string; isEntrance(address: string): boolean; shownAtHome(address: string): boolean;
};

export type WindowRow = {
  tabs(): WindowTabs;
  change(next: WindowTabs): void;
  openOnWeb(tab: WindowTab): void;
  /** Whose place is shown, and in which workspace of the pages; `user` is "" where that isn't known yet. */
  inUse(): PlaceInUse;
  /** Called with each change; returns the way to stop. */
  follow(hear: () => void): () => void;
  stop(): void;
};

export function windowRow(side: WindowSide, start: TabsStart, reads: RowPages, now: () => number = Date.now): WindowRow {
  // The tabs whose pages are there, each by the address its page is at.
  const pages = new Map<string, string>(start.live.map((tab) => [tab.id, tab.address ?? ""]));
  const gone = new Map<string, number>();
  // The servers the window is signed in to; none known till the window says.
  let servers: TabServer[] | null = null;
  let tabs = restoreTabs(parsed(start.kept), new Set(pages.keys()));
  const hearing = new Set<() => void>();
  let keeping = 0;
  let memory: TabsMemory | null = null;
  const asked = new Set<string>();
  const waiting: TabOpen[] = [];
  let waits = 0;
  let left = signInsLeft(parsed(start.kept));
  const asking = new Set<SignInLeft>();
  // The tabs whose page is still at an address their server left, and those asked about now (follows).
  const behind = new Set<string>(), following = new Set<string>();
  let follow = 0;
  // The tabs of the accounts whose sign-in their server ended, closed to wait for them, with the address shown then.
  const awaited = new Map<string, { tabs: readonly ClosedTab[]; shown: string }>();

  for (const said of start.live) tabs = says(said);
  for (const id of pages.keys()) if (!tabs.tabs.some((tab) => tab.id === id)) forget(id);

  function parsed(text: string): unknown {
    try {
      return JSON.parse(text || "null");
    } catch {
      return null;
    }
  }

  // An address of a server's as it is where the server answers now, whichever of its earlier ones it is written with;
  // where another server the window is signed in to answers at that one by now, it is that server's.
  function atNow(address: string, profile = ""): string {
    if (address === START_PLACE || !URL.canParse(address)) return address;
    const { origin, pathname, search, hash } = new URL(address);
    if (!profile && servers?.some((one) => one.origin === origin)) return address;
    const moved = servers?.find((one) => one.origin && one.origin !== origin && (!profile || one.profile === profile) && one.earlier?.includes(origin));
    return moved ? `${moved.origin}${pathname}${search}${hash}` : address;
  }

  function says({ id, address, name, icon, state, user, profile, ground }: TabSays): WindowTabs {
    if (address !== undefined) pages.set(id, address);
    return tabSays(tabs, id, {
      ...(address === undefined ? {} : { address: atNow(address, profile ?? tabs.tabs.find((tab) => tab.id === id)?.profile) }),
      ...(name === undefined ? {} : { name }), ...(icon === undefined ? {} : { icon }),
      ...(state === undefined ? {} : { state: readTabState(state) }), ...(user === undefined ? {} : { user }), ...(profile === undefined ? {} : { profile }), ...(ground === undefined ? {} : { ground }),
    });
  }

  function forget(id: string) {
    pages.delete(id);
    behind.delete(id);
    void side.close(id).catch(() => undefined);
  }

  function placeOf(tab: WindowTab): TabPlace {
    const own = !reads.isService(tab.address) && tab.profile === reads.active();
    const { id, address, profile, user, seen } = tab;
    const origin = own ? window.location.origin : new URL(address).origin;
    return { id, address, profile, user, own, first: (own ? tabAccountScript(profile, user, origin) : "") + (seen ? comesBackScript(seen, origin) : "") };
  }

  // Has the window show the tab shown, its page opened where it has none or taken to the address the tab was given. An
  // app's page hears that a press of the person's opened it: what they type next goes into it (platform-web openedFocus.ts).
  function open(pressed = false) {
    const tab = shownTab(tabs);
    if (isStartTab(tab)) return void side.show(null).catch(() => undefined);
    const place = placeOf(tab), app = reads.appOf(tab.address);
    if (pressed && app.startsWith("/a/")) place.first += openedByPressScript(app, new URL(tab.address).origin);
    if (!pages.has(tab.id) && !place.own && !reads.isService(tab.address)) {
      // One of another server's pages: the window's own page goes to that server, and asks for it then.
      void side.show(null).then(() => side.openElsewhere(tab.profile, tab.user, tab.address)).catch(() => undefined);
      return;
    }
    const at = pages.get(tab.id);
    if (!behind.has(tab.id)) {
      pages.set(tab.id, tab.address);
      if (at !== undefined && at !== tab.address) void side.go(place).catch(() => undefined);
    }
    void side.show(place).then((shown) => {
      if (!shown?.inBrowser) return void (tab.seen && put(cameBack(tabs, tab.id)));
      // Opened in the browser instead: the start screen says why.
      pages.delete(tab.id);
      change(openedElsewhere(tabs, tab.id));
    }, () => pages.delete(tab.id));
  }

  function keep() {
    window.clearTimeout(keeping);
    keeping = window.setTimeout(() => {
      void side.keep(JSON.stringify({ ...keepTabs(tabs), ...(left.length ? { left } : {}) })).catch(() => undefined);
    }, KEEP_AFTER_MS);
  }

  function put(next: WindowTabs) {
    if (next === tabs) return;
    tabs = next;
    keep();
    hearing.forEach((hear) => hear());
  }

  function change(next: WindowTabs, again = false, pressed = again) {
    const before = shownTab(tabs), was = tabs;
    put(next);
    for (const { id } of was.tabs) if (pages.has(id) && !next.tabs.some((tab) => tab.id === id)) forget(id);
    const shown = shownTab(next);
    if (again || shown.id !== before.id || shown.address !== before.address) open(pressed);
  }

  // The start screen is its server's account used last. The pages' tabs, the app's own, say themselves whose they are,
  // and nobody's while a page loads again, which may be another's by then; one not opened yet is whose it was. What a
  // service's page says of that counts for nothing.
  function inUse(): PlaceInUse {
    const tab = shownTab(tabs);
    if (isStartTab(tab)) return { profile: reads.active(), user: servers?.find(({ profile }) => profile === reads.active())?.users[0] ?? "", workspace: "" };
    if (reads.isService(tab.address)) return { profile: tab.profile, user: tab.user, workspace: "" };
    return { profile: tab.profile, user: tab.state.user || (pages.has(tab.id) ? "" : tab.user), workspace: tab.state.workspace };
  }

  // The pages of a server the window's own page left rest: opened again, the window goes back to it for them.
  function elsewhere() {
    for (const tab of tabs.tabs) {
      if (pages.has(tab.id) && tab.id !== tabs.shown && !reads.isService(tab.address) && tab.profile !== reads.active()) void rest(tab.id);
    }
  }

  // A server moved to another address, and the pages open at the one it left go with it, each as it holds nothing of the
  // person's that the server doesn't have: it opens again at the new one where it was read, once it is looked at.
  async function follows(id: string) {
    if (following.has(id)) return;
    following.add(id);
    try {
      const { there, gone: went, answer } = await side.follow(id);
      if (!there && !went) return;
      behind.delete(id);
      const tab = tabs.tabs.find((one) => one.id === id);
      if (!went || !tab) return;
      pages.delete(id);
      const seen = readTabRest(answer, Number((parsed(answer) as { ask?: unknown } | null)?.ask))?.seen ?? null;
      if (id !== tabs.shown) return put(restTab(tabs, id, seen));
      put({ ...tabs, tabs: tabs.tabs.map((one) => (one === tab ? { ...one, seen } : one)) });
      open();
    } catch {
      // Asked again at the next look.
    } finally {
      following.delete(id);
      window.clearTimeout(follow);
      if (behind.size) follow = window.setTimeout(() => followAll([...behind]), FOLLOW_AGAIN_MS);
    }
  }

  // The one shown goes last, though it waits for the others only so long: what the pages keep at the earlier address
  // comes along once none is open there, and it opens signed in with that rather than anew beside it.
  function followAll(ids: readonly string[]) {
    const others = Promise.all(ids.filter((id) => id !== tabs.shown).map(follows));
    if (ids.includes(tabs.shown)) void Promise.race([others, new Promise((late) => { window.setTimeout(late, FOLLOW_OTHERS_MS); })]).then(() => { if (behind.has(tabs.shown)) void follows(tabs.shown); });
  }

  // The sign-in an account that left had at its server's address goes too, the tabs' own there: tried again at each look
  // till it is done.
  function endSignIns() {
    for (const one of left) {
      if (asking.has(one)) continue;
      asking.add(one);
      void side.endSignIn(one).catch(() => false).then((done) => {
        asking.delete(one);
        if (!done) return;
        left = left.filter((other) => other !== one);
        keep();
      });
    }
  }

  // A server answers where it does now, and the tabs of an account that signed out go with nothing left of theirs.
  // One whose accounts can't be read now has those it had: nobody left for that. One whose sign-in its server ended has
  // its tabs closed to wait for it, as its sign-in screen says signing in again comes back where it was: back, they open
  // again where they stood (window_tabs_ended.go).
  function signedIn(told: TabServer[]) {
    const said = told.map((one) => (one.unread ? { ...one, users: servers?.find(({ profile }) => profile === one.profile)?.users ?? one.users } : one));
    const stays = (profile: string, user: string) => said.some((one) => one.profile === profile && (one.unread || one.users.includes(user)));
    const waits = (profile: string, user: string) => said.some((one) => one.profile === profile && (one.ended ?? []).includes(user));
    const went = (servers ?? []).flatMap(({ profile, origin, users }) => users.filter((user) => origin && !stays(profile, user)).map((user) => ({ profile, user, origin })));
    // One signed in again meanwhile goes on with the sign-in it has there.
    left = [...left.filter((one) => !stays(one.profile, one.user)), ...went];
    servers = said;
    const moved = said.reduce((all, { profile, origin }) => (origin ? movedTo(all, profile, origin) : all), tabs);
    // The window opened the app's own server's where it answers already (window_tabs.go), and the app's own pages go to
    // their server's address by themselves: they aren't taken there again. The others follow it.
    const elsewhere = moved.tabs.filter((tab) => {
      const at = pages.get(tab.id), server = said.find(({ profile }) => profile === tab.profile);
      if (!at || !server?.origin || new URL(at).origin === server.origin) return false;
      if (server.earlier?.includes(new URL(at).origin) && !placeOf(tab).own) return true;
      pages.set(tab.id, tab.address);
      return false;
    });
    elsewhere.forEach(({ id }) => behind.add(id));
    const closedNow = new Map(tabs.closed.map((one, at) => [one, moved.closed[at]]));
    for (const [key, { tabs: these, shown }] of awaited) awaited.set(key, { tabs: these.map((one) => closedNow.get(one) ?? one), shown: shown && atNow(shown, key.split("\n")[0]) });
    let next = dropTabs(moved, ({ profile, user }) => user !== "" && !stays(profile, user) && !waits(profile, user));
    for (const { profile, user } of went.filter((one) => waits(one.profile, one.user))) {
      const shown = shownTab(next);
      const closed = closeAwaited(next, (tab) => tab.profile === profile && tab.user === user);
      next = closed.tabs;
      awaited.set(`${profile}\n${user}`, { tabs: closed.awaited, shown: shown.profile === profile && shown.user === user ? shown.address : "" });
    }
    for (const [key, { tabs: these, shown }] of awaited) {
      const [profile, user] = key.split("\n");
      if (waits(profile, user)) continue;
      awaited.delete(key);
      if (stays(profile, user)) next = reopenAwaited(next, these, shown);
    }
    change(next);
    followAll(elsewhere.map(({ id }) => id));
    if (went.length) keep();
    endSignIns();
    hearing.forEach((hear) => hear());
    waiting.splice(0).forEach(opens);
  }

  async function rest(id: string) {
    if (asked.has(id)) return;
    asked.add(id);
    try {
      const { rested, answer } = await side.rest(id);
      if (!rested) return;
      pages.delete(id);
      const said = readTabRest(answer, Number((parsed(answer) as { ask?: unknown } | null)?.ask));
      put(restTab(tabs, id, said?.seen ?? null));
      // Pressed as it went: it opens again.
      if (tabs.shown === id) open(true);
    } catch {
      // It stays awake, and is asked again at the next look.
    } finally {
      asked.delete(id);
    }
  }

  function look() {
    if (!memory) return;
    const used = new Map(Object.entries(memory.pages ?? {}));
    for (const id of tabsToRest(tabs, { memory: used, computerMemory: start.memory, short: memory.short, now: now() })) void rest(id);
  }

  function opens(wanted: TabOpen) {
    // Before the window has said which servers it is signed in to, nothing says whose an address is.
    // Were it never to say, the address opens by what came with it — the server and the account of the tab it was pressed in —,
    // or in the browser: whoever pressed sees it open somewhere.
    if (!servers) {
      waiting.push(wanted);
      waits ||= window.setTimeout(() => {
        servers ??= [];
        waiting.splice(0).forEach(opens);
      }, SERVERS_WAIT_MS);
      return;
    }
    const { from, beside, again, profile, user, tab } = wanted;
    // A link written with an address a server left is still that server's.
    const address = atNow(wanted.address, profile);
    if (tab && tabs.tabs.some(({ id }) => id === tab)) return change(showTab(tabs, tab), true);
    const asker = tabs.tabs.find((tab) => tab.id === beside);
    // One asked for as an account's is on that account's server, whichever of its addresses it is written with.
    const origins = [...servers.flatMap(({ origin }) => origin || []), ...(profile && address !== START_PLACE ? [new URL(address).origin] : [])];
    // One the app asks for without its server — the pages as it starts — is the server's the window is on; where nobody is
    // signed in there it is no place, and the window's own page says what comes first.
    const here = asker && !isStartTab(asker) ? asker.address : servers.find((one) => one.profile === reads.active())?.origin;
    if (!here && address !== START_PLACE && !URL.canParse(address)) return;
    const goes = openAddress(tabs, address, { from, servers: origins, here: here || window.location.href, again });
    if (goes.goes === "browser") return void side.openInBrowser(goes.address).catch(() => undefined);
    if (goes.goes === "nowhere") return;
    const at = goes.address === START_PLACE ? null : new URL(goes.address);
    if (at && reads.shownAtHome(goes.address)) {
      // A server's root is the start screen, which the window's own page shows, with what the address asks of it.
      change(openPlace(tabs, START_PLACE), true);
      if (at.pathname !== "/" || at.search || at.hash) void side.openElsewhere(profile, user, goes.address).catch(() => undefined);
      return;
    }
    const server = servers.find(({ origin }) => goes.address !== START_PLACE && origin === new URL(goes.address).origin);
    const known = { profile: profile || server?.profile || "", user: user || server?.users[0] || "" };
    // An app asked for at its entrance that is open already is gone to, wherever in it the person was: chosen at home, or the
    // pages as the app starts, whatever was shown last. Once more is a new tab's to open.
    const shown = shownTab(tabs), inNewTab = isStartTab(shown) && shown.id !== HOME;
    if (at && from === "app" && !again && !inNewTab && reads.isEntrance(goes.address)) {
      const app = reads.appOf(goes.address);
      const open = lastShown(tabs, (tab) => tab.profile === known.profile && tab.user === known.user && reads.appOf(tab.address) === app);
      if (open) return change(showTab(tabs, open.id), true);
    }
    change(openAddress(tabs, address, { from, servers: origins, here: here || window.location.href, again, ...known }).tabs, true);
  }

  const stops = [
    side.on("leafen:tab-says", (said) => {
      // Opened for a file alone, it isn't one to bring back.
      if (said.saved) return change({ ...closeTab(tabs, said.id), closed: tabs.closed });
      if (!said.gone) return put(says(said));
      pages.delete(said.id);
      const again = now() - (gone.get(said.id) ?? 0) < GONE_AGAIN_MS;
      gone.set(said.id, now());
      if (said.id === tabs.shown && !again) open();
      else put(restTab(tabs, said.id, null));
    }),
    side.on("leafen:tab-open", opens),
    side.on("leafen:tabs-memory", (said) => {
      memory = said;
      look();
      endSignIns();
    }),
    side.on("leafen:tabs-picked", (id) => change(showTab(tabs, id), false, true)),
    side.on("leafen:tabs-servers", signedIn),
  ];
  // The server the window's own page is on is kept in the pages' storage, which tells of each change.
  window.addEventListener("storage", elsewhere);

  open();
  return {
    tabs: () => tabs,
    // Pressed in the row, or gone to by its keys; one shown as the one before it closed is no press of theirs on it.
    change: (next) => change(next, false, tabs.shown === HOME || next.tabs.some(({ id }) => id === tabs.shown)),
    inUse,
    openOnWeb: (tab) => void side.openOnWeb(placeOf(tab)).catch(() => undefined),
    follow: (hear) => {
      hearing.add(hear);
      return () => void hearing.delete(hear);
    },
    stop: () => {
      stops.forEach((stop) => stop());
      window.clearTimeout(waits);
      window.clearTimeout(follow);
      window.removeEventListener("storage", elsewhere);
    },
  };
}
