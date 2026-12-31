import type { AppCatalogNewer } from "@/appPlatformWire.generated";
import { fetchFromPlatform, platformAnswers } from "@/lib/appPlatform";
import { keepAppsList, keptAppsList } from "@/lib/appsChangedEvents";
import type { Session } from "@/types";
import type { AppChange } from "./appInstallWords";
import type { AskedLine } from "../../../../shared-web/src/askedWords";
import type { PlatformAskedBox, PlatformAskedLine, PlatformDoor, PlatformDriveFor, PlatformPerson, PlatformToGive, PlatformUnready, PlatformWho } from "./platformAskedApi";
import type { PlatformLeftManaged, PlatformManagers } from "./platformManagersApi";
import type { PlatformRemoved, PlatformTaken, PlatformUntaken } from "./platformExportApi";
import type { PlatformAskedAgain } from "./platformAsksAgain";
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
  /** How many people letting it asks again (platformAsksAgain.ts). */
  asksAgain?: number;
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
 * Where an installed version came from: a catalog, a GitHub release, a
 * package's file or a link someone shared it by, with the server's host the
 * link is of ("" for one installed before the platform kept it), and whether
 * Leafen reviewed it — a version from the official catalog alone.
 */
export type PlatformSource = { kind: "catalog" | "github" | "file" | "link" | ""; host?: string; catalog?: string; catalogName?: string; repo?: string; tag?: string; reviewed: boolean };

/** The websites whose pages may show an app's screen, how many there may be, and the address their pages hold, none where others open the server at none of https. */
export type PlatformEmbed = { sites: string[]; most: number; page?: string };

/** An app the platform installed, as its administration answers it. */
export type PlatformApp = {
  /** "app:" and its slug. */
  id: string;
  slug: string;
  name: string;
  version: string;
  /** The languages it speaks, by its screen's words and its name; none for one that says none of itself. */
  languages?: string[];
  /** Its icon's address, from its package (a server path). */
  icon?: string;
  developer?: string;
  /** It reads as Leafen's while Leafen didn't review the app. */
  developerClaimed?: boolean;
  /** The fingerprint of the key its package is signed by, "" for one trusted unsigned. */
  signedBy?: string;
  /** The company groups whose people may use it; none is every account, the server's guests with guests alone. */
  audience?: string[];
  guests?: boolean;
  /** Who may use it, the people chosen too; none from an older server, whose apps are given to groups alone. */
  who?: PlatformWho;
  /** The parts of it the administrator opens one by one: those off, and the ways out that reach anyone. */
  doors?: PlatformDoor[];
  /** An app it works with could send on what it tells that one, and one tells it what that one reads. */
  sendsBy?: boolean;
  told?: boolean;
  /** Whether it shows in pages (blocks, a side panel, menu lines), where each organization may turn it off in its own. */
  inPages?: boolean;
  problem?: string;
  /** That is as its data is a later version's, which opens it once installed again. */
  dataAhead?: boolean;
  /** Why it doesn't run: "administrator" (paused here), "refusals" (paused by the server) or "revoked". */
  paused?: string;
  revoked?: string;
  uses: PlatformUse[];
  agent?: PlatformAgent;
  notices?: boolean;
  schedules?: string[];
  /** What it does at set times, or keeps running, waits for the administrator's word (`laterHeld`). */
  workHeld?: boolean;
  failed?: { name: string; at: string; error: string };
  source?: PlatformSource;
  trouble?: { name: string; skipped: number; failed: number }[];
  /** While what it keeps running waits for its turn: how many apps' the server keeps running at a time. */
  longRunWaits?: number;
  /** The outside addresses it reaches through Leafen, with the secrets each carries as set. */
  network?: PlatformRelay[];
  /** The TCP and TLS addresses it opens; the addresses the administrator sets for them; whether people may give it their credentials. */
  sockets?: PlatformReach[];
  settings?: PlatformSetting[];
  credentials?: PlatformCredentials;
  /** It reads any public address, and those of http too; where its screen opens new tabs, "*" for anywhere. */
  web?: boolean;
  webHttp?: boolean;
  outsidePages?: string[];
  /** The webhooks of other services its people gave it to send to, where it asks for any. */
  hookAddresses?: PlatformHookAddresses;
  /** Its own accounts at a mail server, which the administrator gives. */
  accounts?: PlatformAccount[];
  /** Its outside logins: the address providers send people back to, and each login's state. */
  logins?: PlatformLogins;
  /** The webhooks it takes: where outside services call it, whether a secret is made, what waits. */
  hooks?: PlatformHook[];
  /** The changes in its own places in the pages that run it. */
  events?: PlatformEvent[];
  /** Where programs outside Leafen reach it, with an app password made for App endpoints. */
  endpoints?: PlatformEndpoint[];
  /** It declares guests, and the administrator lets it take them: its own setting (guestsBlocked beside the apps blocks every app's). */
  takesGuests?: boolean;
  guestsOn?: boolean;
  /** How many people letting it take them asks again (platformAsksAgain.ts). */
  guestsAskAgain?: number;
  /** Its version opens to anyone with the app's address too, and the administrator lets it, or had before who uses the app changed. */
  byAddress?: boolean;
  addressOn?: boolean;
  addressShut?: boolean;
  /** The websites whose pages may show its screen; none for a version that says nothing of it. */
  embed?: PlatformEmbed;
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
  || app.hooks?.length || app.endpoints?.length || app.web || app.outsidePages?.length || app.hookAddresses);
/** The webhooks an app sends to, in the lists it asks for; administrators says they alone add any. */
export type PlatformHookAddresses = { administrators: boolean; lists: string[]; addresses: PlatformHookAddress[] };
/** One of them: who gave it, its host and never its address, when something was last taken there, and why nothing is sent there now. */
export type PlatformHookAddress = { id: string; list?: string; name: string; host: string; by?: string; added: string; used?: string;
  stopped?: "refused" | "left" | "unread" | "resting"; until?: string };
export type PlatformHook = { key: string; name?: string; verify: string; address: string; made: boolean; waiting?: number;
  /** The calls of the last week its action failed for good, and why the last one did (appRunWords). */
  failed?: number; lastError?: string; last?: string;
  /** The calls it refused in the last days, and when and why the last one was (AppHookRefused.tsx). */
  refused?: number; refusedLast?: string; refusedWhy?: string };
/** A change that runs an app: its types, the app's table it is about, and the changes of the last week it lost, as a webhook's failed calls. */
export type PlatformEvent = { key: string; types: string[]; table?: string; failed?: number; lastError?: string };
/** An action an app runs later: how many wait, are on hold or weren't run after a restore, and those of the last week that failed for good, with why the last did. */
export type PlatformLater = { action: string; name: string; waiting?: number; held?: number; missed?: number; failed?: number; lastError?: string };
/** An address the administrator sets for an app, "" while it isn't: a site's (type "url"), or a host and a port for a socket. */
export type PlatformSetting = {
  key: string; type?: string; name: string; help?: string; value: string; defaultPort: number;
  /** Only parts of the app that are off go there: nothing waits for it now. */
  idle?: boolean;
  /** A certificate may be given for it, being reached by TLS, and the one given; why says it holds no more: "expired", "early", "names". */
  certified?: boolean; certificate?: PlatformCertificate;
  /** Of a list of addresses (type "addresses"): what may be let at each, those in it, and how many it holds. */
  allow?: PlatformAddressMay[]; lines?: PlatformAddress[]; most?: number;
};
export type PlatformCertificate = { certificates: { name: string; by?: string; until: string; fingerprint: string }[]; why?: string };
/** What an administrator lets an app do at an address of a list. */
export type PlatformAddressMay = "read" | "send" | "port";
/** An address in a list the administrator keeps for an app; inside says it is on the private network, here on the server's own machine. */
export type PlatformAddress = {
  number: number; name: string; address: string; allow: PlatformAddressMay[]; inside?: boolean; here?: boolean;
  certified?: boolean; certificate?: PlatformCertificate;
};
/** An account of an app's own, by its fields, and whether it is given; unread is one another server encrypted. */
export type PlatformAccount = { key: string; name: string; help?: string; fields: { key: string; name: string; secret?: boolean }[]; given: boolean; unread?: boolean;
  /** Only parts of the app that are off use it: nothing waits for it now. */
  idle?: boolean };
/** What an administrator set for an app, as it stands after a change; dropped says another address let go of what was given for the one before. */
export type PlatformConnections = {
  settings: PlatformSetting[]; credentials?: PlatformCredentials; accounts?: PlatformAccount[]; network?: PlatformRelay[]; logins?: PlatformLogins;
  hookAddresses?: PlatformHookAddresses; dropped?: boolean;
  /** The certificate given for the address before went with it. */
  certificateDropped?: boolean;
};
/** An app's outside logins: where providers send people back to, and each login's state. */
export type PlatformLogins = { callback: string; logins: PlatformLogin[] };
export type PlatformLogin = {
  key: string; forApp?: boolean; connected?: boolean; people?: number;
  /** The ID of the registration the app carries; own says the administrator gave one, which it goes by instead. */
  carried?: string; own?: boolean;
  /** How many are still connected by another registration than the one it goes by now. */
  before?: number;
  /** The return address its service has from before the server's address changed; added says the administrator added the new one there. */
  earlier?: string; added?: boolean;
};
/** What an app asks each person for, whether the administrator lets them give it, and how many have. */
export type PlatformCredentials = { names: string[]; enabled: boolean; given: number };
/** An outside address an app reaches through Leafen, and its secrets: set or not, their last four characters. */
export type PlatformRelay = {
  url: string;
  privateNetwork?: boolean;
  /** The name of the address the administrator sets, for one reached there: url is it once set. */
  setting?: string;
  /** spare is one the app goes without: a client for a login that carries one. */
  secrets?: { name: string; set: boolean; last4?: string; unread?: boolean; spare?: boolean }[];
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
  /** How many people the switch over every app's guest links, or over their ways out, asks again as it goes off (platformAsksAgain.ts). */
  guestBlockAsksAgain?: number; outsideAsksAgain?: number;
  /** The mail the apps send, for the server whole; none from a server before it. */
  mail?: PlatformMail;
  /** The server shuts every app's ways out, undefined on one without the switch. */
  outsideClosed?: boolean;
  /**
   * How much of what the apps do on their own waits for the administrator's word, as another server may do it too, and that
   * they said to leave it. Without `workHeld` it is only what the apps had planned: they do the rest.
   */
  laterHeld?: number; workHeld?: boolean; laterStopped?: boolean;
};

/** How many mails the apps send in a day, how many went in the last 24 hours, whom the server says to ask, and whether it has mail settings. */
export type PlatformMail = { perDay: number; most: number; sent: number;
  /** Mails there was no room for in the last day, that haven't gone since; a server from before it was counted has none of these. */
  left?: number;
  /** Apps whose own day is near its end: what one sent of what it may, and how many people with no account may set going where they had. */
  near?: { name: string; sent?: number; most?: number; guests?: number }[];
  contactName: string; contact: string; set: boolean };

/** A window of an app's calls, the latest first: where the next goes on from, none once the first one kept is read, and how many the platform keeps of an app. */
export type PlatformCalls = { calls: PlatformCall[]; next?: number; keeps: number };

/** What a package is, read before it is installed (the platform's check). */
export type PlatformPackageAbout = {
  /** Its manifest's id. */
  id?: string;
  slug: string; name: string; version: string; developer?: string; signedBy: string;
  /** Its name, and its maker's, read as Leafen's own while Leafen didn't review it. */
  nameClaimed?: boolean; developerClaimed?: boolean;
  /** Where one a link brought is from. */
  source?: PlatformSource;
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
  drive?: PlatformDriveFor;
  /** What its maker says it is for, and that this version changed. */
  description?: string; changes?: string;
  /** Who may use it unless its review says otherwise, for an app that isn't installed: those who could before it was removed. None from an older server. */
  who?: PlatformWho;
  /** What its review asks of its guests; none where it asks nothing, as an update that stays as it is set. */
  guestLinks?: PlatformGuestsLine;
  /** Whether people may give it the accounts of theirs it asks for, the box as it opens (internal/platform/people_give.go); none where it asks nothing anew, and from an older server. */
  peopleGive?: { ticked: boolean };
  /** Whom installing it asks again, by its boxes (platformAsksAgain.ts). */
  asksAgain?: PlatformAskedAgain[];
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

/** The platform's installed apps, those removed whose data it keeps and the company groups. */
export async function readPlatformApps(session: Session): Promise<PlatformOverview> {
  const overview = await answered<Partial<PlatformOverview>>(await fetchFromPlatform("/a/_platform/api/admin", {}, session));
  return { apps: overview.apps ?? [], removed: overview.removed ?? [], groups: overview.groups ?? [], guestsBlocked: overview.guestsBlocked === true,
    outsideClosed: overview.outsideClosed, laterHeld: overview.laterHeld ?? 0, workHeld: overview.workHeld === true, laterStopped: overview.laterStopped === true, mail: overview.mail,
    leftManaged: overview.leftManaged, taken: overview.taken, tellsAsked: overview.tellsAsked,
    guestBlockAsksAgain: overview.guestBlockAsksAgain, outsideAsksAgain: overview.outsideAsksAgain };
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
  return answered<{ network?: PlatformRelay[]; logins?: PlatformLogins }>(await fetchSignedIn("/a/_platform/api/admin/secret", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, name, value }),
  }, session));
}

/** Lets an app take guests by the links its people make, by its own address too, or not. */
export async function setPlatformGuests(session: Session, appId: string, said: PlatformGuestsSaid) {
  return answered<{ guests: boolean; address: boolean }>(await fetchSignedIn("/a/_platform/api/admin/guests", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, enabled: said !== "off", address: said === "address" }),
  }, session));
}

/** Names a website whose pages may show an app's screen, or takes it away: the websites as they stand after it. */
export async function setPlatformEmbed(session: Session, appId: string, site: string, on: boolean) {
  return answered<{ embed: PlatformEmbed }>(await fetchSignedIn("/a/_platform/api/admin/embed", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, site, on }),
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

/** A member's request to let an app take guests, or use another app: "" while it waits, else how it was answered, by whom and when; blocked while the server blocks every app's. */
export type PlatformGuestAsk = { id: string; answer: "" | "allowed" | "declined"; answeredBy?: string; answeredByName?: string; answeredAt?: string; blocked?: boolean;
  /** It is about another app, and allowing it takes more than a word: Server admin › Apps is where. */
  manage?: boolean;
  /** Where else in Server admin it is settled, by its address there. */
  at?: string;
  /** What allowing it opens, told as an install's review tells it. */
  opens?: PlatformAskedLine[];
  /** What the app could send out of the server then, and where to, in the server's words. */
  sends?: string;
  /** How many people allowing it asks again (platformAsksAgain.ts). */
  asksAgain?: number;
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

/**
 * One of an app's endpoints. A public one an administrator opened answers
 * anyone, and may have a short address, /tv: short is the one it has —
 * shortHeld once Leafen itself has something there, where it leads nowhere —,
 * and wish the one the app asks for, "" where another has it. With images, other
 * websites may show its images too, and with frames its pages show other
 * websites inside them.
 */
export type PlatformEndpoint = { key: string; name: string; address: string; public?: boolean; open?: boolean; short?: string; shortHeld?: boolean; wish?: string; images?: boolean; frames?: boolean };

/** Opens one of an app's public endpoints to anyone, with the short address given or none, or shuts it again. */
export async function setPlatformEndpointOpen(session: Session, appId: string, endpoint: string, open: boolean, short?: string) {
  return answered<{ open: boolean; short?: string }>(await fetchSignedIn("/a/_platform/api/admin/endpoints", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, endpoint, open, short }),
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

/** Has those connected to one of an app's outside logins by the registration from before connect again. */
export async function endPlatformLogins(session: Session, appId: string, key: string) {
  return answered<PlatformConnections>(await fetchSignedIn("/a/_platform/api/admin/logins/again", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, key }),
  }, session));
}

/** Says a login's service has the server's return address now, or takes it back. */
export async function setPlatformLoginReturn(session: Session, appId: string, key: string, added: boolean) {
  return answered<PlatformConnections>(await fetchSignedIn("/a/_platform/api/admin/logins/return", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, key, added }),
  }, session));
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

/** Writes an address into a list the administrator keeps for an app: anew with no number, or in place of the one that has it. */
export async function keepPlatformAddress(session: Session, appId: string, setting: string, line: Pick<PlatformAddress, "name" | "address" | "allow"> & { number?: number }) {
  return addressAsked(session, { app: appId, setting, ...line });
}

/** Takes an address out of such a list. */
export async function removePlatformAddress(session: Session, appId: string, setting: string, number: number) {
  return addressAsked(session, { app: appId, setting, number, remove: true });
}

/** Takes one of the webhooks people gave an app, or all of them, or keeps adding any to the server's administrators. */
export async function changePlatformHookAddresses(session: Session, appId: string, change: { remove: string } | { removeAll: true } | { administrators: boolean }) {
  return answered<PlatformConnections>(await fetchSignedIn("/a/_platform/api/admin/hook-addresses", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, ...change }),
  }, session));
}

const addressAsked = async (session: Session, asked: object) => answered<PlatformConnections>(await fetchSignedIn("/a/_platform/api/admin/address", {
  method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(asked),
}, session));

/** Gives an address the administrator set the certificate to trust there, or takes it back with "". */
export async function setPlatformCertificate(session: Session, appId: string, key: string, certificate: string) {
  return answered<PlatformConnections>(await fetchSignedIn("/a/_platform/api/admin/certificate", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, key, certificate }),
  }, session));
}

/** Lets people give an app their credentials or not, or takes back every one they gave. */
export async function setPlatformCredentials(session: Session, appId: string, change: { enabled: boolean } | { takeBack: true }) {
  return answered<PlatformConnections>(await fetchSignedIn("/a/_platform/api/admin/credentials", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, ...change }),
  }, session));
}

/** A line of an app's calls outside through Leafen, as the platform keeps it 30 days: one call, or the same read `times` times from `at` to `lastAt`. */
export type PlatformRelayCall = {
  id: number; at: string; lastAt?: string; times?: number; userName?: string; method: string; host: string; path: string; status?: number;
  /** "ok", "denied", "failed", "limited", "certificate" and others (relayOutcome). */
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
