// What the services beside the pages keep on this device for when the server
// doesn't answer, and whose it is: the one list of it, so that however an
// account's sign-in ends here — at a service's screen, the pages' or the
// account's own page, by hand or by the server — what was kept of it goes,
// whichever service kept it. A service that keeps something a person
// put in it on the device writes it as a line of `kept` says, and needs
// nothing more; what a screen remembers of its own look (a list's layout, a
// band closed) isn't here. What a screen's first picture is drawn with of an
// account (keptFirst.ts) goes the same ways, and so does what the screens of
// the apps installed here left for it (appDataKept.ts). Nothing here asks the server.
//
// What a person writes that a service keeps on the device until its server
// has it — the messenger's and the drive's words in a box, a workbook's cells entered while
// another is still open — is kept by writtenHere.ts, one value an account and
// a service, an entry in it for each thing not sent yet. It is counted and
// asked about as the changes are, goes with a sign-out by hand and stays for
// its writer once the server ended the sign-in. So does what an installed
// app's screen left as not sent yet (appDataKept.ts).
import { forgetAppData, letGoOfAppData, unsentInApps } from "./appDataKept";
import { letGoOfApps } from "./appFilesKept";
import { changesLetGo, changesWent, letGoFirst } from "./changesLetGo";
import { forgetCopiedCells } from "./copiedCells";
import { forgetKeptFirst, forgetKeptFirstBut } from "./keptFirst";
import { accountsLeftHere, letAccountGo } from "./leavingAccounts";
import { within } from "./withinTime";
import { forgetWritten, writtenWaiting } from "./writtenHere";

/** What a service keeps, in this browser's caches. */
type Kept = {
  /** The cache with the list, its files and what was changed here. */
  holds: string;
  /** The list's address there: JSON with `owner`, whose all of it is, and `files`, those kept. */
  list: string;
  /** Under it, each thing changed here that the server may not have yet, with whose it is in OWNER. */
  changes: string;
  /** The caches of what the service's screens were told, the owner's too. */
  answers: string[];
  /** The caches of what opens the rest, no one's: the same for whoever uses it. */
  tools: string[];
  /** Where its worker answers, which goes with it. */
  workers: string[];
};

export const kept: readonly Kept[] = [{
  holds: "leafen-drive-offline-files",
  list: "/drive/offline/v1/list",
  changes: "/drive/offline/v1/changes/",
  answers: ["leafen-drive-offline-answers"],
  tools: ["leafen-drive-offline-screens", "leafen-drive-offline-editors"],
  workers: ["/drive/", "/office/"],
}];

/** Whose a thing changed here is, an account's ID. */
export const OWNER = "X-Leafen-Owner";
/** When it was changed here, as an ISO time. */
export const SAVED = "X-Leafen-Saved";

type Listed = { owner?: string; files?: unknown[] };

const canKeep = () => typeof caches !== "undefined";
// How long whoever signs out waits to hear what the caches hold.
const CACHES_ANSWER_MS = 3_000;
const pathOf = (key: Request) => new URL(key.url).pathname;

/** One at a time in this browser: a sign-out removes what a tab that learned of it later would write anew. */
function alone<T>(work: () => Promise<T>): Promise<T> {
  return typeof navigator.locks === "undefined" ? work() : navigator.locks.request("leafen-kept-by-services", work) as Promise<T>;
}

async function listed(cache: Cache, at: string): Promise<Listed | null> {
  return await (await cache.match(at))?.json().catch(() => null) as Listed | null ?? null;
}

async function changesOf(cache: Cache, under: string, userId: string): Promise<Request[]> {
  const changes = (await cache.keys()).filter((key) => pathOf(key).startsWith(under));
  const owners = await Promise.all(changes.map(async (key) => (await cache.match(key))?.headers.get(OWNER)));
  return changes.filter((_, at) => owners[at] === userId);
}

/** The services beside the pages that keep on this device what their server hasn't yet. */
export type KeepsHere = "messenger" | "office" | "drive";

/**
 * How many things the account changed in each of the services here that their server may not have yet; it rejects where
 * what they write on this device couldn't be read in time, which a sign-out and a tab moving to the server's new address
 * (web lib/addressCarry.ts, sendsFirst.ts) ask about as unknown, not as nothing.
 */
export async function unsentByService(userId: string): Promise<Record<KeepsHere, number>> {
  const changed = async () => {
    let found = 0;
    for (const { holds, changes } of canKeep() ? kept : []) {
      if (await caches.has(holds)) found += (await changesOf(await caches.open(holds), changes, userId)).length;
    }
    return found;
  };
  const [written, drive] = await Promise.all([writtenWaiting(userId), within(changed(), CACHES_ANSWER_MS, "What was changed offline couldn't be read in time.")]);
  const of = (service: KeepsHere) => written.reduce((all, { name, waiting }) => all + (name.startsWith(`leafen-${service}-`) ? waiting : 0), 0);
  return { messenger: of("messenger"), office: of("office"), drive: drive + of("drive") };
}

/** The same, of all of them together, and of the apps installed on the server. */
export async function unsentInServices(userId: string): Promise<number> {
  const [services, apps] = await Promise.all([unsentByService(userId), unsentInApps(userId)]);
  return Object.values(services).reduce((all, one) => all + one, apps);
}

/**
 * Removes all the services keep here of an account signed out by hand or
 * deleted, what it changed with the rest: whoever signs out was asked about
 * that first (unsentInServices). Another account's stays. What a browser that
 * doesn't answer keeps goes from the server's next page here
 * (forgetServicesLeft).
 */
export function forgetKeptByServices(userId: string): Promise<void> {
  return letAccountGo(userId, "services", () => forgetServicesOf(userId));
}

/**
 * Takes off the files changed offline that people let go of while the caches
 * didn't answer (changesLetGo.ts): asked as a page starts, and before what
 * waits here is sent. One changed since stays.
 */
export async function forgetChangesLetGo(): Promise<void> {
  if (!canKeep()) for (const { user } of changesLetGo("offline")) changesWent("offline", user);
  if (!changesLetGo("offline").length) return;
  await alone(() => letGoFirst("offline", async ({ user, upTo }) => {
    for (const { holds, changes } of kept) {
      if (!await caches.has(holds)) continue;
      const cache = await caches.open(holds);
      for (const key of await changesOf(cache, changes, user)) {
        const saved = Date.parse((await cache.match(key))?.headers.get(SAVED) ?? "");
        if (!(saved > upTo)) await cache.delete(key);
      }
    }
  }));
}

/** Tries again, as a page starts, what sign-outs here left of accounts not signed in now (leavingAccounts.ts), and what people let go of. */
export function forgetServicesLeft(signedIn: readonly string[]): void {
  void forgetChangesLetGo().catch(() => undefined);
  for (const user of accountsLeftHere("services", signedIn)) void forgetKeptByServices(user).catch(() => undefined);
}

/** Whether all of it went. */
async function forgetServicesOf(userId: string): Promise<boolean> {
  forgetKeptFirst(userId);
  forgetCopiedCells();
  // The files of the apps opened here are no one's (appFilesKept.ts), but say which apps were: they come again from the
  // server. What the apps' screens left here is the account's, as the services' is.
  void letGoOfApps();
  const written = (await Promise.all([forgetAppData(userId), forgetWritten(userId)])).every(Boolean);
  if (!canKeep()) return written;
  await alone(async () => {
    for (const { holds, list, changes, answers, tools, workers } of kept) {
      if (!await caches.has(holds)) continue;
      const cache = await caches.open(holds);
      const theirs = (await listed(cache, list))?.owner === userId;
      await Promise.all((await changesOf(cache, changes, userId)).map((key) => cache.delete(key)));
      if (theirs) {
        // The list first: the worker keeps nothing more without one.
        await cache.delete(list);
        for (const registration of await navigator.serviceWorker?.getRegistrations() ?? []) {
          if (workers.includes(new URL(registration.scope).pathname)) await registration.unregister();
        }
        await Promise.all([...answers, ...tools].map((name) => caches.delete(name)));
        const rest = (await cache.keys()).filter((key) => !pathOf(key).startsWith(changes));
        await Promise.all(rest.map((key) => cache.delete(key)));
      }
      if ((await cache.keys()).length === 0) await caches.delete(holds);
    }
    changesWent("offline", userId);
  });
  return written;
}

/**
 * Lets go of what the services keep here of accounts no longer signed in in
 * this browser, whose sign-in the server ended — ran out, or ended from
 * another device — while any app of the server's was open: their files,
 * what screens were told of them and what the installed apps' screens left.
 * What they changed or wrote here stays for them to send, what such a screen
 * left as not sent too, and the list stays
 * with what they had asked to be kept, so both are as they left them once the
 * same person signs in again.
 */
export function letGoOfEndedSignIns(signedIn: readonly string[]): Promise<void> {
  forgetKeptFirstBut(signedIn);
  forgetCopiedCells(signedIn);
  const apps = letGoOfAppData(({ user }) => !signedIn.includes(user), { butUnsent: true }).then(() => undefined);
  if (!canKeep()) return apps;
  return alone(async () => {
    for (const { holds, list, changes, answers } of kept) {
      if (!await caches.has(holds)) continue;
      const cache = await caches.open(holds);
      const held = await listed(cache, list);
      if (!held?.owner || signedIn.includes(held.owner)) continue;
      const files = (await cache.keys()).filter((key) => pathOf(key) !== list && !pathOf(key).startsWith(changes));
      if (files.length === 0 && !held.files?.length) continue;
      await cache.put(list, new Response(JSON.stringify({ ...held, files: [] }), { headers: { "Content-Type": "application/json" } }));
      await Promise.all([...files.map((key) => cache.delete(key)), ...answers.map((name) => caches.delete(name))]);
    }
    await apps;
  });
}
