import type { AppCatalogEntry, AppCatalogNewer } from "@/appPlatformWire.generated";
import { fetchFromPlatform, platformAnswers } from "@/lib/appPlatform";
import { keepAppsList, keptAppsList } from "@/lib/appsChangedEvents";
import type { Session } from "@/types";
import type { AppChange } from "./appInstallWords";
import type { AskedLine } from "../../../../shared-web/src/askedWords";
import type { PlatformAskedBox, PlatformAskedLine, PlatformDoor, PlatformPerson, PlatformToGive, PlatformUnready, PlatformWho } from "./platformAskedApi";
import type { PlatformLeftManaged, PlatformManagers } from "./platformManagersApi";
import type { PlatformRemoved, PlatformTaken, PlatformUntaken } from "./platformExportApi";
import { platformAnswered as answered } from "./platformAnswered";
import { fetchSignedIn } from "../../../../shared-web/src/signedInRequests";

// The apps on the app platform as Server admin › Apps shows them beside the
// page plugins: the platform's own administration (internal/platform,
// /a/_platform/api/admin…), its installs from a package's file and from a
// catalog the server trusts. The shapes are the ones the platform answers.

/** A service an app uses as the person at it, in the reader's language. */
export type PlatformUse = { service: string; title: string; may: "read" | "change"; here: boolean; says?: string; why?: string;
  /** What the service says letting it means (says), by its meaning: said in the screen's language where it knows it. */
  saysMeans?: AskedLine;
  /** For an action of another app's, that app: its line is among the app's links instead. */
  app?: PlatformLinkedApp };
/** Another app beside one: by its id, and by its slug and name where it is installed. */
export type PlatformLinkedApp = { id: string; slug?: string; name: string };
/**
 * An action of another app's (callee) an app (caller) runs, as it stands
 * (internal/platform/links.go): what the action is called and does, whether
 * the administrator lets it, and why it doesn't work now — the other app
 * isn't installed ("missing"), doesn't open it to others ("unopened"), or is
 * stopped ("paused"), or it isn't let ("off").
 */
export type PlatformLink = {
  caller: PlatformLinkedApp; callee: PlatformLinkedApp; action: string; name: string; does?: PlatformDoes;
  state?: "missing" | "unopened" | "off" | "paused"; on: boolean;
};
/** What an action does: only reads, changes something, or changes what can't be undone. */
export type PlatformDoes = "read" | "change" | "final";
/** One of those as an install's review shows it: let by the install itself, or — what can't be undone — only where it is ticked (asks), by the name it is ticked by. */
export type PlatformReviewedLink = PlatformLink & { lets?: boolean; asks?: boolean; ticks?: string; ends?: boolean };

/** A service an app uses, as a catalog's entry names it (service and how far) or the platform says it (with its words). */
export type PlatformUseNamed = Pick<PlatformUse, "service" | "may"> & Partial<Pick<PlatformUse, "title" | "here" | "says" | "saysMeans" | "why" | "app">>;
/** What an app lets a person's agent change: what it asks them first, and what it does at once. */
export type PlatformAgent = { asks?: string[]; does?: string[] };

/**
 * Where an installed version came from: a catalog, a GitHub release or a
 * package's file ("" for one installed before the platform kept it), and
 * whether Leafen reviewed it — a version from the official catalog alone.
 */
export type PlatformSource = { kind: "catalog" | "github" | "file" | ""; catalog?: string; catalogName?: string; repo?: string; tag?: string; reviewed: boolean };

/** An app the platform installed, as its administration answers it. */
export type PlatformApp = {
  /** "app:" and its slug. */
  id: string;
  slug: string;
  name: string;
  version: string;
  /** Its icon's address, from its package (a server path). */
  icon?: string;
  developer?: string;
  /** The fingerprint of the key its package is signed by, "" for one trusted unsigned. */
  signedBy?: string;
  /** The company groups whose people may use it; none is every account, the server's guests with guests alone. */
  audience?: string[];
  guests?: boolean;
  /** Who may use it, the people chosen too; none from an older server, whose apps are given to groups alone. */
  who?: PlatformWho;
  /** The parts of it the administrator opens one by one: those off, and the ways out that reach anyone. */
  doors?: PlatformDoor[];
  /** Whether it shows in pages (blocks, a side panel, menu lines), where each organization may turn it off in its own. */
  inPages?: boolean;
  problem?: string;
  /** Why it doesn't run: "administrator" (paused here), "refusals" (paused by the server) or "revoked". */
  paused?: string;
  revoked?: string;
  uses: PlatformUse[];
  agent?: PlatformAgent;
  notices?: boolean;
  schedules?: string[];
  failed?: { name: string; at: string; error: string };
  source?: PlatformSource;
  trouble?: { name: string; skipped: number; failed: number }[];
  /** The outside addresses it reaches through Leafen, with the secrets each carries as set. */
  network?: PlatformRelay[];
  /** The TCP and TLS addresses it opens; the addresses the administrator sets for them; whether people may give it their credentials. */
  sockets?: PlatformReach[];
  settings?: PlatformSetting[];
  credentials?: PlatformCredentials;
  /** It reads any public address; where its screen opens new tabs, "*" for anywhere. */
  web?: boolean;
  outsidePages?: string[];
  /** Its own accounts at a mail server, which the administrator gives. */
  accounts?: PlatformAccount[];
  /** Its outside logins: the address providers send people back to, and each login's state. */
  logins?: { callback: string; logins: { key: string; forApp?: boolean; connected?: boolean; people?: number }[] };
  /** The webhooks it takes: where outside services call it, whether a secret is made, what waits. */
  hooks?: PlatformHook[];
  /** The changes in its own places in the pages that run it. */
  events?: PlatformEvent[];
  /** Where programs outside Leafen reach it, with an app password made for App endpoints. */
  endpoints?: { key: string; name: string; address: string; public?: boolean; open?: boolean }[];
  /** It declares guests, and the administrator lets it take them: its own setting (guestsBlocked beside the apps blocks every app's). */
  takesGuests?: boolean;
  guestsOn?: boolean;
  /** Its version opens to anyone with the app's address too, and the administrator lets it. */
  byAddress?: boolean;
  addressOn?: boolean;
  /** What its guests may do once let in, beside being in its rooms. */
  guestActs?: PlatformGuestAct[];
  /** How many megabytes a file they put in may take, and all of theirs together; none where they put in none. */
  guestFiles?: { each: number; all: number };
  guestAlso?: PlatformAskedLine[];
  /** The actions it runs of other apps, and they of it. */
  links?: PlatformLink[];
  /** What people make in its rooms is kept (internal/platform/rooms_admin.go). */
  keepsRooms?: boolean;
  /** The actions it runs later. */
  later?: PlatformLater[];
  /** What removing it takes away beside it, its data apart (internal/platform/remove_ends.go). */
  ends?: string[];
  /** Its source's license, as its manifest names it. */
  license?: string;
  /** What it takes of the disk. */
  storage?: PlatformStorage;
  /** The reader may export its data, and a bundle of it that wasn't downloaded yet; none from a server before that. */
  takesOut?: boolean; untaken?: PlatformUntaken;
  /** Who manages it; none from a server whose apps are all its administrators'. */
  managers?: PlatformManagers;
};
/** What an app takes: its data, and where it keeps files in the drive those and what is in its trash, each apart, left out while the drive is off. */
export type PlatformStorage = { dataBytes: number; filesKept?: boolean; filesBytes?: number; trashBytes?: number };
/** Whether an app reaches outside, so its row, its menu and its window say where. */
export const reaches = (app: PlatformApp) => Boolean(
  app.network?.length || app.sockets?.length || app.settings?.length || app.credentials || app.accounts?.length || app.logins
  || app.hooks?.length || app.endpoints?.length || app.web || app.outsidePages?.length);
export type PlatformHook = { key: string; name?: string; verify: string; address: string; made: boolean; waiting?: number;
  /** The calls of the last week its action failed for good, and why the last one did (appRunWords). */
  failed?: number; lastError?: string; last?: string };
/** A change that runs an app: its types, the app's table it is about, and the changes of the last week it lost, as a webhook's failed calls. */
export type PlatformEvent = { key: string; types: string[]; table?: string; failed?: number; lastError?: string };
/** An action an app runs later: how many wait, are on hold or weren't run after a restore, and those of the last week that failed for good, with why the last did. */
export type PlatformLater = { action: string; name: string; waiting?: number; held?: number; missed?: number; failed?: number; lastError?: string };
/** An address the administrator sets for an app, "" while it isn't: a site's (type "url"), or a host and a port for a socket. */
export type PlatformSetting = { key: string; type?: string; name: string; help?: string; value: string; defaultPort: number };
/** An account of an app's own, by its fields, and whether it is given; unread is one another server encrypted. */
export type PlatformAccount = { key: string; name: string; help?: string; fields: { key: string; name: string; secret?: boolean }[]; given: boolean; unread?: boolean };
/** What an administrator set for an app, as it stands after a change; dropped says another address let go of what was given for the one before. */
export type PlatformConnections = { settings: PlatformSetting[]; credentials?: PlatformCredentials; accounts?: PlatformAccount[]; network?: PlatformRelay[]; dropped?: boolean };
/** What an app asks each person for, whether the administrator lets them give it, and how many have. */
export type PlatformCredentials = { names: string[]; enabled: boolean; given: number };
/** An outside address an app reaches through Leafen, and its secrets: set or not, their last four characters. */
export type PlatformRelay = {
  url: string;
  privateNetwork?: boolean;
  /** The name of the address the administrator sets, for one reached there: url is it once set. */
  setting?: string;
  secrets?: { name: string; set: boolean; last4?: string; unread?: boolean }[];
};
/** A TCP or TLS address an app opens; one at a setting names it. */
export type PlatformReach = { url: string; privateNetwork?: boolean; setting?: string };
export type PlatformGroup = { ID: string; Name: string; Members?: number };
export type PlatformCall = { id: number; app: string; appName: string; userId: string; userName: string; method: string; path: string; status: number; at: string;
  /** The app that called this one, for a call another app made of it. */
  by?: string; byName?: string };
export type PlatformOverview = {
  apps: PlatformApp[]; removed: PlatformRemoved[]; groups: PlatformGroup[];
  /** Apps passed on whose data was deleted, of whose files a hold or a rule keeps some; and apps whose data is gone, but for a bundle the reader exported. */
  leftManaged?: PlatformLeftManaged[]; taken?: PlatformTaken[];
  /** The server tells all an installed app asks (readPlatformAsked). */
  tellsAsked?: boolean;
  /** The server blocks every app's guest links, whatever each app's guestsOn says. */
  guestsBlocked: boolean;
  /** The mail the apps send, for the server whole; none from a server before it. */
  mail?: PlatformMail;
  /** The server shuts every app's ways out, undefined on one without the switch. */
  outsideClosed?: boolean;
  /** How much of what the apps had planned on another server waits for the administrator's word, and that they said to leave it. */
  laterHeld?: number; laterStopped?: boolean;
};

/** How many mails the apps send in a day, how many went in the last 24 hours, whom the server says to ask, and whether it has mail settings. */
export type PlatformMail = { perDay: number; most: number; sent: number; contactName: string; contact: string; set: boolean };

/** A window of an app's calls, the latest first: where the next goes on from, none once the first one kept is read, and how many the platform keeps of an app. */
export type PlatformCalls = { calls: PlatformCall[]; next?: number; keeps: number };

/** What a package is, read before it is installed (the platform's check). */
export type PlatformPackageAbout = {
  /** Its manifest's id. */
  id?: string;
  slug: string; name: string; version: string; developer?: string; signedBy: string;
  /** Its source's license, as its manifest names it: an SPDX expression or LicenseRef-<name>; none where it names none. */
  license?: string;
  /** Its uses and network are for an older server's answer (platformAsksBefore.ts): the lines of the list mark an update themselves. */
  installed?: { version: string; change?: AppChange; uses?: PlatformUse[]; network?: { url: string; privateNetwork?: boolean }[] }; revoked?: string;
  /** What it asks, line by line, none from a server older than the list; the services it uses and the actions of other apps, theirs and its own, in full beside them. */
  asks?: PlatformAskedLine[];
  uses: PlatformUse[];
  links?: PlatformReviewedLink[];
  /** The boxes of its review, what it reads of Leafen's, whether Leafen's list reviewed it, and what of it wouldn't work here now; none from an older server. */
  boxes?: PlatformAskedBox[];
  reads?: string[];
  reviewed?: boolean;
  unready?: PlatformUnready[];
  /** What the administrator is to give it once it is installed, by name: addresses, accounts and secrets. */
  toGive?: PlatformToGive[];
  /** What its maker says it is for, and that this version changed. */
  description?: string; changes?: string;
  /** Who may use it unless its review says otherwise, for an app that isn't installed: those who could before it was removed. None from an older server. */
  who?: PlatformWho;
  /** What its review asks of its guests; none where it asks nothing, as an update that stays as it is set. */
  guestLinks?: PlatformGuestsLine;
  /** From a catalog: its newest version, where this server is too old for that one and is offered this. */
  newer?: AppCatalogNewer;
};

/**
 * The review's line that allows an app's guest links, as the server decides
 * it (internal/platform/guest_lets.go): how its box stands as it opens, what
 * the install says of guests with it ticked and not — yes is "address" where
 * the version opens to anyone with the app's address —, whether an update
 * asks again of links that are on, and whether the server blocks every app's
 * for now — and what the version gives them to do.
 */
export type PlatformGuestsLine = { ticked: boolean; yes: PlatformGuestsSaid; no: PlatformGuestsSaid; on?: boolean; blocked?: boolean; acts?: PlatformGuestAct[] };

/** An action people with no account may run: address says anyone with the app's address may, and not only who has a link. */
export type PlatformGuestAct = { name: string; address?: boolean };

/** How an app takes guests: none, by its people's invite links, or by its own address too. */
export type PlatformGuestsSaid = "off" | "on" | "address";

/**
 * What an install says of the app beside its package: an unsigned one's maker
 * trusted, its guest links as the review's line was left (none where it had
 * none), what can't be undone in another app that was ticked, the boxes that
 * start empty that were ticked (let), the parts left closed by theirs
 * (close), and who may use one installed for the first time (none to leave it
 * as the review said).
 */
export type PlatformInstallAnswers = { trust: boolean; guests?: PlatformGuestsSaid; open?: string[]; let?: string[]; close?: string[]; who?: "everyone" | "me" };

function installQuery({ trust, guests, open = [], let: ticked = [], close = [], who }: PlatformInstallAnswers): string {
  const query = new URLSearchParams([...(trust ? [["trust", "unsigned"]] : []), ...(guests === undefined ? [] : [["guests", guests]]),
    ...open.map((each) => ["open", each]), ...ticked.map((each) => ["let", each]), ...close.map((each) => ["close", each]), ...(who ? [["who", who]] : [])]).toString();
  return query && `?${query}`;
}

/** The platform's installed apps, those removed whose data it keeps and the company groups. */
export async function readPlatformApps(session: Session): Promise<PlatformOverview> {
  const overview = await answered<Partial<PlatformOverview>>(await fetchFromPlatform("/a/_platform/api/admin", {}, session));
  return { apps: overview.apps ?? [], removed: overview.removed ?? [], groups: overview.groups ?? [], guestsBlocked: overview.guestsBlocked === true,
    outsideClosed: overview.outsideClosed, laterHeld: overview.laterHeld ?? 0, laterStopped: overview.laterStopped === true, mail: overview.mail,
    leftManaged: overview.leftManaged, taken: overview.taken, tellsAsked: overview.tellsAsked };
}

/** The name the installed apps' list is kept and held by in the tab (appsChangedEvents.ts): one list for every screen that shows it. */
export const SERVER_PLATFORM_APPS = "server-platform-apps";

/** The installed apps as Server admin › Apps lists them, null on a server without the platform; fails where either went unread. */
export async function readServerPlatformApps(session: Session): Promise<PlatformOverview | null> {
  return await platformAnswers() ? readPlatformApps(session) : null;
}

/** One of the administration's changes: who may use an app, pausing it, removing it, deleting a removed app's data. */
export async function changePlatformApp(session: Session, change: "audience" | "pause" | "remove" | "empty", body: Record<string, unknown>) {
  return answered<PlatformChanged>(await fetchSignedIn(`/a/_platform/api/admin/${change}`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
  }, session));
}

/** Opens a part of an app as it asks for it, or closes it for good: an app that is updated isn't asked about a closed one again. */
export async function setPlatformDoor(session: Session, appId: string, door: string, open: boolean) {
  return answered<{ doors: PlatformDoor[] }>(await fetchSignedIn("/a/_platform/api/admin/doors", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, door, open }),
  }, session));
}

/** The accounts an app may be given to, guests left out, by the start of a name or an address: a hundred, and whether there are more. */
export async function findPlatformPeople(session: Session, find: string) {
  return answered<{ people: PlatformPerson[]; more: boolean }>(await fetchFromPlatform(`/a/_platform/api/admin/people?${new URLSearchParams({ find })}`, {}, session));
}

/** What deleting a removed app's data left: how many of its files a rule keeps, and whether they go only once the drive is on. */
export type PlatformChanged = { filesKept?: number; filesLater?: boolean };

/** The calls an app made to the server's services, a window at a time (`before`: the last window's next). */
export async function readPlatformCalls(session: Session, appId: string, before?: number, signal?: AbortSignal) {
  const query = new URLSearchParams({ app: appId, ...(before ? { before: String(before) } : {}) });
  return answered<PlatformCalls>(await fetchFromPlatform(`/a/_platform/api/admin/calls?${query}`, { signal }, session));
}

/** What an installed app asks, a line for each kind of it as its review had them, and the services it uses in full. */
export type PlatformInstalledAsks = { id: string; asks: PlatformAskedLine[]; uses: PlatformUse[] };
export async function readPlatformAsked(session: Session, appId: string, signal?: AbortSignal) {
  return answered<PlatformInstalledAsks>(await fetchFromPlatform(`/a/_platform/api/admin/asked?${new URLSearchParams({ app: appId })}`, { signal }, session));
}

/** Sets one of an app's secrets, or clears it with "": the app's addresses as they stand after it. */
export async function setPlatformSecret(session: Session, appId: string, name: string, value: string) {
  return answered<{ network?: PlatformRelay[] }>(await fetchSignedIn("/a/_platform/api/admin/secret", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, name, value }),
  }, session));
}

/** Lets an app take guests by the links its people make, by its own address too, or not. */
export async function setPlatformGuests(session: Session, appId: string, said: PlatformGuestsSaid) {
  return answered<{ guests: boolean; address: boolean }>(await fetchSignedIn("/a/_platform/api/admin/guests", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, enabled: said !== "off", address: said === "address" }),
  }, session));
}

/** Lets an app (by "app:" and its slug) run another's actions, every one it asks for that can be undone, or cuts it off. */
export async function setPlatformLink(session: Session, appId: string, to: string, on: boolean) {
  return answered<{ links: PlatformLink[] }>(await fetchSignedIn("/a/_platform/api/admin/link", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, to, on }),
  }, session));
}

/** Blocks the guest links of every app on the server, or no more: each app's own setting stays. */
export async function setPlatformGuestBlock(session: Session, blocked: boolean) {
  return answered<{ blocked: boolean }>(await fetchSignedIn("/a/_platform/api/admin/guest-block", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ blocked }),
  }, session));
}

/** Sets what is given of the apps' mail: how many go in a day, and whom the server says to ask. */
export async function setPlatformMail(session: Session, change: Partial<Pick<PlatformMail, "perDay" | "contactName" | "contact">>) {
  return answered<{ mail: PlatformMail }>(await fetchSignedIn("/a/_platform/api/admin/mail", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(change),
  }, session));
}

/** Shuts every app's ways out of Leafen, or opens them as each was let. */
export async function setPlatformOutsideClosed(session: Session, closed: boolean) {
  return answered<{ closed: boolean }>(await fetchSignedIn("/a/_platform/api/admin/outside", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ closed }),
  }, session));
}

/** Whether this server does what its apps had planned on the server its data came from. */
export async function answerPlatformLater(session: Session, run: boolean) {
  return answered<{ laterHeld: number; laterStopped: boolean }>(await fetchSignedIn("/a/_platform/api/admin/later", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ run }),
  }, session));
}

/** A member's request to let an app take guests, or use another app: "" while it waits, else how it was answered, by whom and when; blocked while the server blocks every app's. */
export type PlatformGuestAsk = { id: string; answer: "" | "allowed" | "declined"; answeredBy?: string; answeredByName?: string; answeredAt?: string; blocked?: boolean;
  /** It is about another app, and allowing it takes more than a word: Server admin › Apps is where. */
  manage?: boolean;
  /** Where else in Server admin it is settled, by its address there. */
  at?: string;
  /** What allowing it opens, told as an install's review tells it. */
  opens?: PlatformAskedLine[];
  /** Who asked to use the app, whom allowing it gives it to. */
  people?: PlatformPerson[] };

/** The requests named that are still there, for the server's administrator. */
export async function readPlatformGuestAsks(session: Session, ids: string[], signal?: AbortSignal) {
  return (await answered<{ asks: PlatformGuestAsk[] }>(await fetchFromPlatform(`/a/_platform/api/admin/guest-asks?${new URLSearchParams({ ids: ids.join(",") })}`, { signal }, session))).asks;
}

/** Allows a request — the app takes guests from then on, or is given to the people named who asked for it — or declines it. */
export async function answerPlatformGuestAsk(session: Session, id: string, allow: boolean, people?: readonly string[]) {
  return answered<{ ask: PlatformGuestAsk }>(await fetchSignedIn(`/a/_platform/api/admin/guest-asks/${encodeURIComponent(id)}`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ allow, ...(allow && people ? { people } : {}) }),
  }, session));
}

/** Opens one of an app's public endpoints to anyone, or shuts it again. */
export async function setPlatformEndpointOpen(session: Session, appId: string, endpoint: string, open: boolean) {
  return answered<{ open: boolean }>(await fetchSignedIn("/a/_platform/api/admin/endpoints", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, endpoint, open }),
  }, session));
}

/** Makes a webhook's secret anew, shown this once. */
export async function makePlatformHookSecret(session: Session, appId: string, key: string) {
  return answered<{ secret: string; address: string }>(await fetchSignedIn("/a/_platform/api/admin/hook", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, key }),
  }, session));
}

/** Starts connecting an app's own outside login: the provider's page to go to. */
export async function startPlatformLogin(session: Session, slug: string, key: string) {
  return answered<{ authorizeUrl: string }>(await fetchSignedIn(`/a/${slug}/_/oauth/${encodeURIComponent(key)}`, { method: "POST" }, session));
}

/** Gives an app an account of its own, or takes it back with no values. */
export async function setPlatformAccount(session: Session, appId: string, key: string, values?: Record<string, string>) {
  return answered<PlatformConnections>(await fetchSignedIn("/a/_platform/api/admin/account", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, key, values }),
  }, session));
}

/** Sets an address the administrator gives an app, or clears it with "". */
export async function setPlatformSetting(session: Session, appId: string, key: string, value: string) {
  return answered<PlatformConnections>(await fetchSignedIn("/a/_platform/api/admin/setting", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, key, value }),
  }, session));
}

/** Lets people give an app their credentials or not, or takes back every one they gave. */
export async function setPlatformCredentials(session: Session, appId: string, change: { enabled: boolean } | { takeBack: true }) {
  return answered<PlatformConnections>(await fetchSignedIn("/a/_platform/api/admin/credentials", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, ...change }),
  }, session));
}

/** One of an app's calls outside through Leafen, as the platform keeps it 30 days. */
export type PlatformRelayCall = {
  id: number; at: string; userName?: string; method: string; host: string; path: string; status?: number;
  /** "ok", "denied", "failed", "limited". */
  outcome: string; sent: number; received: number; tookMs: number;
};
export type PlatformRelayCalls = { calls: PlatformRelayCall[]; next?: number; keepsDays: number };

/** An app's calls outside, a hundred at a time (`before`: the last window's next). */
export async function readPlatformRelay(session: Session, appId: string, before?: number, signal?: AbortSignal) {
  const query = new URLSearchParams({ app: appId, ...(before ? { before: String(before) } : {}) });
  return answered<PlatformRelayCalls>(await fetchFromPlatform(`/a/_platform/api/admin/relay?${query}`, { signal }, session));
}

/**
 * The list as a change the platform took leaves it, until it is read again:
 * its row shows what was saved even where that read fails. What an app
 * removed leaves behind, only the platform knows.
 */
export function platformAppsChanged(list: PlatformOverview, change: Parameters<typeof changePlatformApp>[1], id: string,
  body: Record<string, unknown>): PlatformOverview {
  if (change === "empty") return { ...list, removed: list.removed.filter((app) => app.id !== id) };
  if (change === "remove") return { ...list, apps: list.apps.filter((app) => app.id !== id) };
  const set: Partial<PlatformApp> = change === "pause" ? { paused: body.paused === true ? "administrator" : undefined }
    : { audience: Array.isArray(body.groups) ? body.groups.map(String) : [], guests: body.guests === true, who: body.who as PlatformWho | undefined };
  return { ...list, apps: list.apps.map((app) => (app.id === id ? { ...app, ...set } : app)) };
}

/** A change the platform took, in the installed apps' list every screen that shows it holds: each shows it before, or without, the reading after it. */
export function keepPlatformChange(session: Session, change: Parameters<typeof changePlatformApp>[1], id: string, body: Record<string, unknown> = {}) {
  const list = keptAppsList<PlatformOverview | null>(session, SERVER_PLATFORM_APPS);
  if (list) keepAppsList(session, SERVER_PLATFORM_APPS, platformAppsChanged(list, change, id, body));
}

/** A release on GitHub read for its review: what its package is, the file it is, and its checksum the install names. */
export type PlatformGitHubAbout = PlatformPackageAbout & { sha256: string; file?: string };

/**
 * A GitHub release to read: one named by its address — "owner/name", or the
 * address of its repository, a release or its package — or the newest
 * release of the repository an installed app came from, by its slug.
 */
export type PlatformGitHubRelease = { address: string } | { app: string };

/** An app on the app platform in a GitHub release, read without installing it. */
export async function readPlatformGitHub(session: Session, release: PlatformGitHubRelease, signal?: AbortSignal) {
  return answered<PlatformGitHubAbout>(await fetchSignedIn("/a/_platform/api/apps/from-github", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(release), signal,
  }, session));
}

/** Installs the release read, if its package is still the one whose checksum the review read; an unsigned one only with its maker trusted. */
export async function installPlatformGitHub(session: Session, release: PlatformGitHubRelease, sha256: string, answers: PlatformInstallAnswers) {
  return answered<PlatformInstalled>(await fetchSignedIn(`/a/_platform/api/apps/from-github${installQuery(answers)}`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ...release, sha256 }),
  }, session));
}

/** What a package's file is, read without installing it. */
export async function checkPlatformPackage(session: Session, file: Blob, signal?: AbortSignal) {
  return answered<PlatformPackageAbout>(await fetchSignedIn("/a/_platform/api/apps/check", {
    method: "POST", headers: { "Content-Type": "application/zip" }, body: file, signal,
  }, session));
}

/** What an install answers: the app's address and the version installed. */
export type PlatformInstalled = { slug?: string; version?: string };

/** Installs a package's file; an unsigned one only with its maker trusted. */
export async function installPlatformPackage(session: Session, file: Blob, answers: PlatformInstallAnswers) {
  return answered<PlatformInstalled>(await fetchSignedIn(`/a/_platform/api/apps${installQuery(answers)}`, {
    method: "POST", headers: { "Content-Type": "application/zip" }, body: file,
  }, session));
}

/** Installs, or updates, an app a trusted catalog lists: the server holds the package it downloads to the entry. */
export async function installPlatformFromCatalog(session: Session, app: Pick<AppCatalogEntry, "catalogId" | "id">, digest: string,
  answers: PlatformInstallAnswers) {
  return answered<PlatformInstalled>(await fetchSignedIn(`/a/_platform/api/apps/from-catalog${installQuery(answers)}`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ catalog: app.catalogId, app: app.id, digest }),
  }, session));
}

/** What a catalog's package for an app is, read from the package itself, with its digest for the install. */
export async function checkPlatformFromCatalog(session: Session, app: Pick<AppCatalogEntry, "catalogId" | "id">, signal?: AbortSignal) {
  return answered<PlatformPackageAbout & { digest: string }>(await fetchSignedIn("/a/_platform/api/apps/from-catalog/check", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ catalog: app.catalogId, app: app.id }), signal,
  }, session));
}
