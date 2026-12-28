import { APP_WINDOW_MARK } from "../../../shared-web/src/appWindow";
import { followAddressChange } from "./addressChangeFollow";
import { loadSession } from "./authSessionStore";
import { isComputerApp, servicesInAppWindow } from "./packagedOrigins";
import { keepPlaceInUse, type PlaceInUse } from "./placeInUse";
import { activeProfileId, profileAddress } from "./profileRegistry";
import { serverUrl } from "./serverOrigin";
import { keepTabAccount } from "./tabAccount";
import { pageTopGround } from "./windowTabs/grounds";

// The app's own pages in its window with tabs (desktop/window_tabs.go): the
// page under the row, which shows the start screen, the sign-in and the first
// setup, and each of the pages in a tab of its own. What either opens beside
// itself is a tab, which the row opens as it is asked.

const mark = () => document.documentElement.getAttribute(APP_WINDOW_MARK);

// What an account's tabs keep at its server's address is no page's of the app's to see: the app counts and lets go of it
// (desktop/window_tab_stores.go). Nothing where the window has no tabs.
async function ofTabs<T>(method: string, userId: string): Promise<T | undefined> {
  if (!servicesInAppWindow()) return undefined;
  const { Call } = await import("@wailsio/runtime");
  return await Call.ByName(`main.Tabs.${method}`, activeProfileId(), userId) as T;
}

/**
 * How much the account's tabs keep here that the server doesn't have yet, and how many of its open tabs would lose
 * something as the sign-out closes them, as closing one asks (desktop/window_tab_leaves.go); it throws where that can't be told.
 */
export async function unsentInTabs(userId: string): Promise<number> {
  const unsent = await ofTabs<number>("Unsent", userId) ?? 0;
  if (unsent < 0) throw new Error("What the tabs keep can't be told.");
  return unsent;
}

/** Lets go of what the account's tabs keep here: it was logged out by hand, or deleted. */
export async function forgetInTabs(userId: string): Promise<void> {
  await ofTabs("Forget", userId);
}

/**
 * Has the account's tabs wait for it: the server ended its sign-in, and signing in again opens them where they stood, as
 * the sign-in screen says (desktop/window_tabs_ended.go). Said before the sign-in is let go of; nothing where the window
 * has no tabs.
 */
export async function tabsWaitFor(userId: string): Promise<void> {
  await ofTabs("Ended", userId).catch(() => undefined);
}

/**
 * Hears the app say the server refused the sign-in it keeps for an account as it signed a tab of the account in again
 * (desktop/window_tab_goes.go): `check` has this page learn whether its own sign-in of that account is over. The window's
 * own page alone; returns the way to stop.
 */
export function followTabSignInsRefused(check: (profile: string, userId: string) => void): () => void {
  return hearsApp("leafen:tab-sign-in-refused", ({ profile, user }) => {
    if (typeof profile === "string" && typeof user === "string") check(profile, user);
  });
}

/**
 * Hears the app say that a server it asks for itself sends it on to another address (desktop/server_addresses_desktop.go):
 * the server's profile follows it there where the server vouches for that (addressChangeFollow.ts), and this page, where it
 * is on that server, starts again there as it is at rest. The window's own page alone; returns the way to stop.
 */
export function followServersMoved(): () => void {
  return hearsApp("leafen:server-goes-on", ({ profile }) => {
    if (typeof profile === "string") void followAddressChange(profile, profileAddress(profile)).catch(() => undefined);
  });
}

// Hears an event of the app's in the window's own page.
function hearsApp(event: string, hear: (said: { profile?: unknown; user?: unknown }) => void): () => void {
  if (!underTabs()) return () => undefined;
  let stop: (() => void) | null = null, stopped = false;
  void import("@wailsio/runtime").then(({ Events }) => {
    if (stopped) return;
    stop = Events.On(event, (said: { data: unknown }) => hear(((Array.isArray(said.data) ? said.data[0] : said.data) ?? {}) as { profile?: unknown; user?: unknown }));
  });
  return () => {
    stopped = true;
    stop?.();
  };
}

/** Whether this page is the window's own, under the row of tabs: its start screen. Known from its first moment, as no mark of the app's is. */
export const underTabs = (): boolean => servicesInAppWindow() && mark() !== "tabs";

/** Whether this page is one of the app's own in a tab. */
export const inTab = (): boolean => isComputerApp() && mark() === "tabs";

/**
 * Tells the row the ground this page has along its top, which home goes on into, as each tab's page tells its own
 * (desktop/window_tab_hears.go): the start screen's, or a first setup's or a sign-in's. Read again now and then while
 * the page is seen, as no screen says its colors changed. The window's own page alone; returns the way to stop.
 */
export function tellHomeGround(): () => void {
  if (!underTabs()) return () => undefined;
  let said: string | null = null;
  const tell = () => {
    if (document.visibilityState !== "visible" || !document.body) return;
    const ground = pageTopGround();
    if (ground === said) return;
    said = ground;
    void import("@wailsio/runtime").then(({ Call }) => Call.ByName("main.Tabs.HomeGround", ground)).catch(() => { said = null; });
  };
  const every = window.setInterval(tell, 1000);
  document.addEventListener("visibilitychange", tell);
  window.addEventListener("load", tell);
  tell();
  return () => {
    window.clearInterval(every);
    document.removeEventListener("visibilitychange", tell);
    window.removeEventListener("load", tell);
  };
}

/** Tells the app which server the window's own page is on, as the page starts: the app asks over it what only that server's pages ask themselves (desktop/agent_asks_desktop.go). */
export function tellHomeServer(): void {
  if (!underTabs()) return;
  void import("@wailsio/runtime").then(({ Call }) => Call.ByName("main.Tabs.HomeOn", activeProfileId())).catch(() => undefined);
}

/**
 * The person goes to another account in this tab's page: the tab is that one's as it starts over (tabAccount.ts), and
 * what the app shows beside the window goes along (placeInUse.ts). Of the start screen the row says it.
 */
export function goesToPlace(place: PlaceInUse): void {
  if (!inTab()) return;
  keepTabAccount(place.profile, place.user);
  keepPlaceInUse(place);
}

/** Tells the app that this page shows an agent's request to connect, for it not to ask over another tab as well. */
export function tellAgentShown(request: string): void {
  if (!servicesInAppWindow()) return;
  void import("@wailsio/runtime").then(({ Call }) => Call.ByName("main.Tabs.AgentShown", request)).catch(() => undefined);
}

/** Tells the app that the person put a request off here, which its other tabs then don't ask about. */
export function tellAgentLater(request: string): void {
  if (!servicesInAppWindow()) return;
  void import("@wailsio/runtime").then(({ Call }) => Call.ByName("main.Tabs.AgentLater", request)).catch(() => undefined);
}

/** Hears which requests the person put off anywhere in the window, as this page starts and each time one is; returns the way to stop. */
export function followAgentsLater(hear: (requests: string[]) => void): () => void {
  if (!servicesInAppWindow()) return () => undefined;
  let stop: (() => void) | null = null, stopped = false;
  // An event's list comes to the window's own page as the one thing told, and to a tab's as it is.
  const take = (said: unknown) => { if (!stopped) hear([said].flat(2).filter((one): one is string => typeof one === "string")); };
  void import("@wailsio/runtime").then(({ Call, Events }) => {
    if (stopped) return;
    stop = Events.On("leafen:agents-later", (said: { data: unknown }) => take(said.data));
    return Call.ByName("main.Tabs.AgentsLater").then(take);
  }).catch(() => undefined);
  return () => {
    stopped = true;
    stop?.();
  };
}

// How long after a press its place may still turn out to open in the browser.
const IN_BROWSER_WITHIN_MS = 30_000;

/**
 * Calls `then` if a place just asked for a tab opens in this computer's browser instead: the window keeps one account of
 * a server where the computer can't keep more apart (desktop/window_tab_stores.go).
 */
export async function ifOpensInBrowser(path: string, then: () => void): Promise<void> {
  const { Events } = await import("@wailsio/runtime");
  const stop = Events.On("leafen:tab-in-browser", (said: { data: unknown }) => {
    const address = Array.isArray(said.data) ? said.data[0] : said.data;
    if (address !== serverUrl(path)) return;
    stop();
    then();
  });
  window.setTimeout(stop, IN_BROWSER_WITHIN_MS);
}

/** Opens a place of the server's — a page, a service, an app; "/" for the start screen — in a tab of the app's window; in `tab`, by its id, while that is there. */
export async function openInTab(path: string, tab = ""): Promise<void> {
  const { Call } = await import("@wailsio/runtime");
  await Call.ByName("main.Tabs.Ask", {
    tab, address: path === "/" ? path : serverUrl(path), from: inTab() ? "tab" : "app", beside: "", again: false,
    profile: activeProfileId(), user: loadSession()?.user.id ?? "",
  });
}
