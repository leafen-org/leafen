import { packagedCredentials, type AccountListStore } from "./packagedCredentials";
import {
  activeProfileId,
  forgetProfile,
  listProfiles,
  LOCAL_PROFILE_ID,
  pageStorage,
  profileOf,
  saveProfiles,
  subscribeProfiles,
  type ServerProfile,
} from "./profileRegistry";
import { serverIdentity } from "./serverOrigin";
import { serverProfileId } from "./serverProfileId";

// The packaged app keeps its other servers' accounts in its secret storage
// as well as in the page's storage (profileRegistry.ts), one entry a server
// (packagedCredentials.ts AccountListStore): there a phone's apps of one
// maker share them — a shared keychain group on iOS, the apps of one
// signature on Android — so a server account added in one shows in the
// others. The page's storage stays what the window reads at once, and a
// plain browser keeps only that. The app's own server ("local") is each
// app's own and is not kept there.
//
// Each change of the list in the page is written there after it is made. A
// start, and the window shown again, reads what is kept there and merges it
// with the page's list against what the page last wrote there (KEPT_KEY):
// what changed in the page since is written there, what changed there is
// taken — a server another app added is added, one it removed is removed.
// The first start after an update, which wrote nothing there yet, writes the
// whole list there and takes nothing away.

const KEPT_KEY = "leafen:v2:profiles-kept";
const LOCK_NAME = "leafen:kept-profile-list";

// What one server's entry holds: what shows it in another app before that
// app asks the server — its workspaces, apps and notices come with that ask.
const SHARED_FIELDS = [
  "id", "addedAt", "email", "name", "avatar", "address", "pairAddress", "serverName", "serverAlias", "label",
] as const;

// Windows keeps 2,560 bytes an item; a long name and picture come back with
// the server's own list.
const MAX_ENTRY_BYTES = 2_000;

// Reading the list again when the window is shown, at most this often.
const SETTLE_AGAIN_MS = 10_000;

type Kept = Record<string, string>;

function bytes(text: string): number {
  return new TextEncoder().encode(text).length;
}

function entryOf(profile: ServerProfile): string {
  const entry: Record<string, unknown> = {};
  for (const field of SHARED_FIELDS) entry[field] = profile[field];
  let text = JSON.stringify(entry);
  for (const field of ["avatar", "name"] as const) {
    if (bytes(text) <= MAX_ENTRY_BYTES) break;
    entry[field] = "";
    text = JSON.stringify(entry);
  }
  return text;
}

function parsed(entry: string): Record<string, unknown> | null {
  try {
    const value = JSON.parse(entry) as unknown;
    return value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;
  } catch {
    return null;
  }
}

function sharedOf(entry: string): Partial<ServerProfile> {
  const value = parsed(entry) ?? {};
  return Object.fromEntries(SHARED_FIELDS.filter((field) => field in value).map((field) => [field, value[field]]));
}

// A server's entry as this app writes it, or "" for one it can't read.
function canonical(id: string, entry: string): string {
  const profile = parsed(entry) ? profileOf({ ...sharedOf(entry), id }) : null;
  return profile ? entryOf(profile) : "";
}

// The account an entry shows is the one the app that wrote it uses there,
// which each app chooses for itself (appAccountChoice.ts): an app that has
// the server shows its own, and only one that adds the server takes it from
// there. Entries are told apart by the rest.
const OWN_FIELDS = ["email", "name", "avatar"] as const;

function serverPart(entry: string | undefined): string {
  const value = entry ? parsed(entry) : null;
  if (!value) return "";
  for (const field of OWN_FIELDS) value[field] = "";
  return JSON.stringify(value);
}

function sameServer(left: string | undefined, right: string | undefined): boolean {
  const part = serverPart(left);
  return part !== "" && part === serverPart(right);
}

// What a server's entry there changes of this app's profile of it.
function takenFrom(entry: string, profile: ServerProfile): Partial<ServerProfile> {
  const taken = sharedOf(entry);
  if (profile.email || profile.name) for (const field of OWN_FIELDS) delete taken[field];
  return taken;
}

function keptKey(place: string): string {
  return place ? `${KEPT_KEY}:${place}` : KEPT_KEY;
}

// What the page last wrote there, or null before it ever wrote.
function readKept(place: string): Kept | null {
  try {
    const value = parsed(pageStorage()?.getItem(keptKey(place)) ?? "");
    if (!value) return null;
    return Object.fromEntries(Object.entries(value).filter((pair): pair is [string, string] => typeof pair[1] === "string"));
  } catch {
    return null;
  }
}

function writeKept(place: string, kept: Kept): void {
  try {
    pageStorage()?.setItem(keptKey(place), JSON.stringify(kept));
  } catch {
    // Written again at the next change.
  }
}

// Where the list is kept, once a read said: a development build's own
// place, "" for the person's own app.
let place: string | null = null;
let off = false;
let settledAt = 0;
let chain: Promise<void> = Promise.resolve();
let pushQueued = false;

// One window at a time reads and writes it, in this window one step after another.
function queue(work: () => Promise<void>): void {
  const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
  const run = async (): Promise<void> => {
    if (locks) await locks.request(LOCK_NAME, () => work());
    else await work();
  };
  chain = chain.then(run).catch(() => undefined);
}

async function write(accounts: AccountListStore, where: string, id: string, entry: string | null): Promise<void> {
  try {
    if (entry === null) await accounts.drop(id);
    else await accounts.keep(id, entry);
  } catch {
    // Written at the next change or start.
    return;
  }
  const kept = readKept(where) ?? {};
  if (entry === null) delete kept[id];
  else kept[id] = entry;
  writeKept(where, kept);
}

function otherServers(): ServerProfile[] {
  return listProfiles().filter((profile) => profile.id !== LOCAL_PROFILE_ID);
}

/** The servers kept there, and those of them the page's own storage knew nothing of: added there since, or lost here. */
type KeptThere = { kept: string[]; unknown: string[] };

// Answers the servers kept there.
async function settle(accounts: AccountListStore): Promise<KeptThere> {
  const listed = await accounts.list();
  if (!listed) {
    // This app keeps no list there (an Android app from before it did).
    off = true;
    return { kept: [], unknown: [] };
  }
  settledAt = Date.now();
  const where = listed.place;
  place = where;
  const kept: Kept = readKept(where) ?? {};
  const there = new Map<string, string>();
  for (const [id, entry] of Object.entries(listed.entries)) {
    if (serverProfileId(id) === id) there.set(id, canonical(id, entry));
  }
  const local = otherServers();
  // The server the window is on, and the one it opened last, stay.
  const own = new Set([serverIdentity(), activeProfileId()]);
  const writes: Array<[string, string | null]> = [];
  const taken = new Map<string, ServerProfile>();
  const removed: string[] = [];
  for (const profile of local) {
    const mine = entryOf(profile), base = kept[profile.id], theirs = there.get(profile.id);
    if (sameServer(theirs, mine)) {
      kept[profile.id] = theirs ?? mine;
    } else if (base === undefined || !sameServer(base, mine) || theirs === "" || (theirs === undefined && own.has(profile.id))) {
      // New or changed here since it was written there, or removed there while the window is on it: the page's goes there.
      writes.push([profile.id, mine]);
    } else if (theirs === undefined) {
      removed.push(profile.id);
      delete kept[profile.id];
    } else {
      const next = profileOf({ ...profile, ...takenFrom(theirs, profile), id: profile.id });
      if (next) taken.set(profile.id, next);
      kept[profile.id] = theirs;
    }
  }
  for (const id of Object.keys(kept)) {
    if (local.some((profile) => profile.id === id)) continue;
    // Removed here since it was written there.
    if (there.has(id)) writes.push([id, null]);
    else delete kept[id];
  }
  const added: ServerProfile[] = [];
  for (const [id, theirs] of there) {
    if (!theirs || kept[id] !== undefined || local.some((profile) => profile.id === id)) continue;
    const profile = profileOf({ ...sharedOf(theirs), id });
    if (!profile) continue;
    added.push(profile);
    kept[id] = theirs;
  }
  writeKept(where, kept);
  if (taken.size || added.length) {
    const storage = pageStorage();
    saveProfiles([...listProfiles(storage).map((profile) => taken.get(profile.id) ?? profile), ...added], storage);
  }
  for (const id of removed) forgetProfile(id);
  for (const [id, entry] of writes) await write(accounts, where, id, entry);
  return { kept: [...there].flatMap(([id, entry]) => entry ? [id] : []), unknown: added.map((profile) => profile.id) };
}

// Writes there what changed in the page since it last wrote.
async function push(accounts: AccountListStore): Promise<void> {
  const where = place;
  if (where === null || off) return;
  const kept = readKept(where) ?? {};
  const local = otherServers();
  for (const profile of local) {
    const mine = entryOf(profile);
    if (!sameServer(kept[profile.id], mine)) await write(accounts, where, profile.id, mine);
  }
  for (const id of Object.keys(kept)) {
    if (!local.some((profile) => profile.id === id)) await write(accounts, where, id, null);
  }
}

let started = false;

// The servers kept there at the start's read, once it is done: none where the
// app keeps no list there or it couldn't be read.
let keptAtStart: (servers: KeptThere) => void = () => undefined;
const startRead = new Promise<KeptThere>((resolve) => { keptAtStart = resolve; });

/** The servers the app's secret storage kept as the page started, once read (keepProfileListInApp); none where it keeps none. */
export function serversKeptAtStart(): Promise<string[]> {
  return startRead.then(({ kept }) => kept);
}

/**
 * Those of them the page's own storage knew nothing of as it started — not even as removed since —, in the order they
 * were added to its list then: another of the maker's apps added them, or this page's storage lost them.
 */
export function serversUnknownAtStart(): Promise<string[]> {
  return startRead.then(({ unknown }) => unknown);
}

/**
 * The packaged app's page keeps its other servers' accounts in the app's
 * secret storage too, from its start on: it takes in what is kept there,
 * and writes each change there.
 */
export function keepProfileListInApp(): void {
  if (started) return;
  started = true;
  void (async () => {
    const accounts = (await packagedCredentials())?.accounts;
    if (!accounts) {
      keptAtStart({ kept: [], unknown: [] });
      return;
    }
    queue(() => settle(accounts).then(keptAtStart, (error: unknown) => {
      keptAtStart({ kept: [], unknown: [] });
      throw error;
    }));
    subscribeProfiles(() => {
      if (pushQueued || off) return;
      pushQueued = true;
      queue(() => {
        pushQueued = false;
        return push(accounts);
      });
    });
    if (typeof document === "undefined") return;
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState !== "visible" || off || Date.now() - settledAt < SETTLE_AGAIN_MS) return;
      settledAt = Date.now();
      queue(() => settle(accounts).then(() => undefined));
    });
  })();
}
