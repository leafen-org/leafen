import type { AppCatalogEntry } from "@/appPlatformWire.generated";
import { fetchFromPlatform, platformAnswers } from "@/lib/appPlatform";
import { keepAppsList, keptAppsList } from "@/lib/appsChangedEvents";
import type { Session } from "@/types";
import type { AppChange } from "./appInstallWords";
import { fetchSignedIn } from "../../../../shared-web/src/signedInRequests";

// The apps on the app platform as Server admin › Apps shows them beside the
// page plugins: the platform's own administration (internal/platform,
// /a/_platform/api/admin…), its installs from a package's file and from a
// catalog the server trusts. The shapes are the ones the platform answers.

/** A service an app uses as the person at it, in the reader's language. */
export type PlatformUse = { service: string; title: string; may: "read" | "change"; here: boolean; says?: string; why?: string };
/** A service an app uses, as a catalog's entry names it (service and how far) or the platform says it (with its words). */
export type PlatformUseNamed = Pick<PlatformUse, "service" | "may"> & Partial<Pick<PlatformUse, "title" | "here" | "says">>;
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
  /** Its outside logins: the address providers send people back to, and each login's state. */
  logins?: { callback: string; logins: { key: string; forApp?: boolean; connected?: boolean; people?: number }[] };
  /** The webhooks it takes: where outside services call it, whether a secret is made, what waits. */
  hooks?: PlatformHook[];
  /** The changes in its own places in the pages that run it. */
  events?: PlatformEvent[];
  /** Where programs outside Leafen reach it, with an app password made for App endpoints. */
  endpoints?: { key: string; name: string; address: string; public?: boolean; open?: boolean }[];
  /** It declares guests, and the administrator lets it take them. */
  takesGuests?: boolean;
  guestsOn?: boolean;
  /** What removing it takes away beside it, its data apart (internal/platform/remove_ends.go). */
  ends?: string[];
  /** Its source's license, as its manifest names it. */
  license?: string;
};
/** Whether an app reaches outside, so its row, its menu and its window say where. */
export const reaches = (app: PlatformApp) => Boolean(
  app.network?.length || app.sockets?.length || app.settings?.length || app.credentials || app.logins
  || app.hooks?.length || app.endpoints?.length || app.takesGuests);
export type PlatformHook = { key: string; name?: string; verify: string; address: string; made: boolean; waiting?: number;
  /** The calls of the last week its action failed for good, and why the last one did (appRunWords). */
  failed?: number; lastError?: string; last?: string };
/** A change that runs an app: its types, the app's table it is about, and the changes of the last week it lost, as a webhook's failed calls. */
export type PlatformEvent = { key: string; types: string[]; table?: string; failed?: number; lastError?: string };
/** An address the administrator sets for an app's sockets, "" while it isn't. */
export type PlatformSetting = { key: string; name: string; help?: string; value: string; defaultPort: number };
/** What an app asks each person for, whether the administrator lets them give it, and how many have. */
export type PlatformCredentials = { names: string[]; enabled: boolean; given: number };
/** An outside address an app reaches through Leafen, and its secrets: set or not, their last four characters. */
export type PlatformRelay = {
  url: string;
  privateNetwork?: boolean;
  secrets?: { name: string; set: boolean; last4?: string; unread?: boolean }[];
};
/** An outside address as a package's review shows it, before it is installed; a socket's at a setting names it. */
export type PlatformReach = { url: string; privateNetwork?: boolean; secrets?: string[]; setting?: string };
/** An app removed whose data the platform keeps until it is deleted. */
export type PlatformRemoved = { id: string; name: string; removedAt: string; storageBytes: number };
export type PlatformGroup = { ID: string; Name: string };
export type PlatformCall = { id: number; app: string; appName: string; userId: string; userName: string; method: string; path: string; status: number; at: string };
export type PlatformOverview = { apps: PlatformApp[]; removed: PlatformRemoved[]; groups: PlatformGroup[] };

/** A window of an app's calls, the latest first: where the next goes on from, none once the first one kept is read, and how many the platform keeps of an app. */
export type PlatformCalls = { calls: PlatformCall[]; next?: number; keeps: number };

/** What a package is, read before it is installed (the platform's check). */
export type PlatformPackageAbout = {
  slug: string; name: string; version: string; developer?: string; signedBy: string; uses: PlatformUse[]; agent?: PlatformAgent | null;
  /** Its source's license, as its manifest names it: an SPDX expression or LicenseRef-<name>; none where it names none. */
  license?: string;
  notices?: boolean; schedules?: string[]; installed?: { version: string; uses: PlatformUse[]; change?: AppChange; network?: PlatformReach[] }; revoked?: string;
  network?: PlatformReach[];
  sockets?: PlatformReach[];
  credentials?: string[];
  logins?: string[];
  direct?: string[];
  webhooks?: string[];
  endpoints?: string[];
  publicEndpoints?: string[];
  tables?: string[];
  events?: string[];
  device?: string[];
  webrtc?: boolean;
  /** How many people with no account a room of it takes by a link, once the administrator lets it. */
  guests?: number;
};

/** A refusal the platform answered: its code, and its reason in English for the log. */
export class PlatformRefused extends Error {
  constructor(readonly code: string, message: string) {
    super(message);
  }
}

async function answered<T>(response: Response): Promise<T> {
  if (!response.ok) {
    const body = (await response.json().catch(() => ({}))) as { error?: unknown; message?: unknown };
    throw new PlatformRefused(typeof body.error === "string" ? body.error : "", typeof body.message === "string" ? body.message : `HTTP ${response.status}`);
  }
  return (await response.json()) as T;
}

/** The platform's installed apps, those removed whose data it keeps and the company groups. */
export async function readPlatformApps(session: Session): Promise<PlatformOverview> {
  const overview = await answered<Partial<PlatformOverview>>(await fetchFromPlatform("/a/_platform/api/admin", {}, session));
  return { apps: overview.apps ?? [], removed: overview.removed ?? [], groups: overview.groups ?? [] };
}

/** The name the installed apps' list is kept and held by in the tab (appsChangedEvents.ts): one list for every screen that shows it. */
export const SERVER_PLATFORM_APPS = "server-platform-apps";

/** The installed apps as Server admin › Apps lists them, null on a server without the platform; fails where either went unread. */
export async function readServerPlatformApps(session: Session): Promise<PlatformOverview | null> {
  return await platformAnswers() ? readPlatformApps(session) : null;
}

/** One of the administration's changes: who may use an app, pausing it, removing it, deleting a removed app's data. */
export async function changePlatformApp(session: Session, change: "audience" | "pause" | "remove" | "empty", body: Record<string, unknown>) {
  await answered(await fetchSignedIn(`/a/_platform/api/admin/${change}`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
  }, session));
}

/** The calls an app made to the server's services, a window at a time (`before`: the last window's next). */
export async function readPlatformCalls(session: Session, appId: string, before?: number, signal?: AbortSignal) {
  const query = new URLSearchParams({ app: appId, ...(before ? { before: String(before) } : {}) });
  return answered<PlatformCalls>(await fetchFromPlatform(`/a/_platform/api/admin/calls?${query}`, { signal }, session));
}

/** Sets one of an app's secrets, or clears it with "": the app's addresses as they stand after it. */
export async function setPlatformSecret(session: Session, appId: string, name: string, value: string) {
  return answered<{ network?: PlatformRelay[] }>(await fetchSignedIn("/a/_platform/api/admin/secret", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, name, value }),
  }, session));
}

/** Lets an app take guests by the links its people make, or not. */
export async function setPlatformGuests(session: Session, appId: string, enabled: boolean) {
  return answered<{ guests: boolean }>(await fetchSignedIn("/a/_platform/api/admin/guests", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, enabled }),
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

/** Sets an address the administrator gives an app's sockets, or clears it with "". */
export async function setPlatformSetting(session: Session, appId: string, key: string, value: string) {
  return answered<{ settings: PlatformSetting[]; credentials?: PlatformCredentials }>(await fetchSignedIn("/a/_platform/api/admin/setting", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ app: appId, key, value }),
  }, session));
}

/** Lets people give an app their credentials or not, or takes back every one they gave. */
export async function setPlatformCredentials(session: Session, appId: string, change: { enabled: boolean } | { takeBack: true }) {
  return answered<{ settings: PlatformSetting[]; credentials?: PlatformCredentials }>(await fetchSignedIn("/a/_platform/api/admin/credentials", {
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
    : { audience: Array.isArray(body.groups) ? body.groups.map(String) : [], guests: body.guests === true };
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
export async function installPlatformGitHub(session: Session, release: PlatformGitHubRelease, sha256: string, trustUnsigned: boolean) {
  return answered<PlatformInstalled>(await fetchSignedIn(`/a/_platform/api/apps/from-github${trustUnsigned ? "?trust=unsigned" : ""}`, {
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
export async function installPlatformPackage(session: Session, file: Blob, trustUnsigned: boolean) {
  return answered<PlatformInstalled>(await fetchSignedIn(`/a/_platform/api/apps${trustUnsigned ? "?trust=unsigned" : ""}`, {
    method: "POST", headers: { "Content-Type": "application/zip" }, body: file,
  }, session));
}

/** Installs, or updates, an app a trusted catalog lists: the server holds the package it downloads to the entry. */
export async function installPlatformFromCatalog(session: Session, app: Pick<AppCatalogEntry, "catalogId" | "id">, digest: string,
  trustUnsigned: boolean) {
  return answered<PlatformInstalled>(await fetchSignedIn(`/a/_platform/api/apps/from-catalog${trustUnsigned ? "?trust=unsigned" : ""}`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ catalog: app.catalogId, app: app.id, digest }),
  }, session));
}

/** What a catalog's package for an app is, read from the package itself, with its digest for the install. */
export async function checkPlatformFromCatalog(session: Session, app: Pick<AppCatalogEntry, "catalogId" | "id">, signal?: AbortSignal) {
  return answered<PlatformPackageAbout & { digest: string }>(await fetchSignedIn("/a/_platform/api/apps/from-catalog/check", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ catalog: app.catalogId, app: app.id }), signal,
  }, session));
}

// A zip's end record and its directory's entries, as the format lays them out.
const END_RECORD = 0x06054b50;
const DIRECTORY_ENTRY = 0x02014b50;
const PLATFORM_MANIFEST = "leafen-service-app.json";

/**
 * Whether a file is an app on the app platform's package — a zip holding its
 * manifest at the top — rather than a page plugin's: read from the zip's
 * directory at its end, so a large package isn't read whole.
 */
export async function isPlatformPackage(file: Blob): Promise<boolean> {
  const tailSize = Math.min(file.size, 22 + 0xffff);
  const tail = new DataView(await file.slice(file.size - tailSize).arrayBuffer());
  let end = -1;
  for (let at = tail.byteLength - 22; at >= 0; at -= 1) {
    if (tail.getUint32(at, true) === END_RECORD) {
      end = at;
      break;
    }
  }
  if (end < 0) return false;
  const size = tail.getUint32(end + 12, true), offset = tail.getUint32(end + 16, true);
  if (offset + size > file.size) return false;
  const directory = new DataView(await file.slice(offset, offset + size).arrayBuffer());
  const decoder = new TextDecoder();
  for (let at = 0; at + 46 <= directory.byteLength && directory.getUint32(at, true) === DIRECTORY_ENTRY;) {
    const nameLength = directory.getUint16(at + 28, true), extra = directory.getUint16(at + 30, true), comment = directory.getUint16(at + 32, true);
    const name = decoder.decode(new Uint8Array(directory.buffer, directory.byteOffset + at + 46, Math.min(nameLength, directory.byteLength - at - 46)));
    if (name === PLATFORM_MANIFEST) return true;
    at += 46 + nameLength + extra + comment;
  }
  return false;
}
