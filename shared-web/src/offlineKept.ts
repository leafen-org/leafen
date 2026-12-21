// What this device keeps of the drive to open without the server, in this
// browser's caches: the files and the list of them with whose they are, the
// screens and the editors that open them, and the answers the screens were
// given. The drive's worker (drive-web/public/sw.js) reads them by the same
// names. The drive's page keeps the files and writes the list, one tab at a
// time (drive-web/src/offline/keeping.ts); a screen of the drive's or the
// office's writes in it only the files the person asks for by name
// (offlineMarks.ts).

export const FILES = "leafen-drive-offline-files";
export const SCREENS = "leafen-drive-offline-screens";
export const EDITORS = "leafen-drive-offline-editors";
const ANSWERS = "leafen-drive-offline-answers";
const DEVICE = "/drive/offline/v1/";
const LIST = `${DEVICE}list`;
const PLACES = ["/drive/", "/office/"];

/** What the drive said of a kept file, as far as every screen reads it. */
export type KeptFacts = { id: string; name: string; mimeType: string };
/** A kept file: the version of it here, and what the drive said of it. */
export type KeptFile<Facts = KeptFacts> = { id: string; revision: string; size: number; facts: Facts };
/** Whose it is, the files here, and those the person asked for by name ("Available offline"). */
export type KeptList<Facts = KeptFacts> = { owner: string; files: KeptFile<Facts>[]; asked: string[] };

export const fileKey = (id: string) => `${DEVICE}files/${encodeURIComponent(id)}`;
const changesAt = `${DEVICE}changes/`;

/** A file made here that the drive doesn't have yet. */
export const madeHere = (id: string): boolean => id.startsWith("local-");

/** Whether this browser can keep anything: one at an address without https can't. */
export const canKeep = () => "caches" in window && "serviceWorker" in navigator && window.isSecureContext;

export async function readList<Facts = KeptFacts>(): Promise<KeptList<Facts> | null> {
  if (!canKeep()) return null;
  const held = await caches.match(LIST, { cacheName: FILES }).catch(() => undefined);
  return held ? ((await held.json().catch(() => null)) as KeptList<Facts> | null) : null;
}

export async function writeList<Facts>(list: KeptList<Facts>): Promise<void> {
  await (await caches.open(FILES)).put(LIST, new Response(JSON.stringify(list), { headers: { "Content-Type": "application/json" } }));
}

/**
 * Reads the list and writes it changed, one change after another whichever tab makes it: what one writes is never
 * written over with what another read before. Answers the list as written, or null where there is none or `change`
 * leaves it as it is.
 */
export async function changeList<Facts = KeptFacts>(change: (list: KeptList<Facts>) => KeptList<Facts> | null): Promise<KeptList<Facts> | null> {
  if (!canKeep()) return null;
  return navigator.locks.request("leafen-drive-offline-list", async () => {
    const list = await readList<Facts>();
    const changed = list && change(list);
    if (changed) await writeList(changed);
    return changed;
  });
}

/** The IDs of the files changed here and not in the drive yet, of one person. */
export async function changedHere(owner: string): Promise<string[]> {
  if (!canKeep() || !(await caches.has(FILES))) return [];
  const cache = await caches.open(FILES);
  const changed: string[] = [];
  for (const key of await cache.keys()) {
    const { pathname } = new URL(key.url);
    if (!pathname.startsWith(changesAt)) continue;
    if ((await cache.match(key))?.headers.get("X-Leafen-Owner") === owner) changed.push(decodeURIComponent(pathname.slice(changesAt.length)));
  }
  return changed;
}

/**
 * Keeps the worker at both places, which answers where the server doesn't.
 * The office's takes the drive's as a script of its own (importScripts),
 * which a browser would otherwise read from its cache for a new one.
 */
export async function register(): Promise<void> {
  await Promise.all(PLACES.map((scope) => navigator.serviceWorker.register(`${scope}sw.js`, { scope, updateViaCache: "none" })));
}

/**
 * Removes everything kept here and the worker with it. What was changed here
 * and isn't in the drive yet stays, for the one who changed it; what the
 * person `changesOf` names changed goes too, and no one else's.
 */
export async function forget({ changesOf = "" }: { changesOf?: string } = {}): Promise<void> {
  if (!canKeep()) return;
  // The list first: without it the worker, which answers this page until it goes, keeps nothing more.
  await (await caches.open(FILES)).delete(LIST);
  for (const registration of await navigator.serviceWorker.getRegistrations()) {
    if (PLACES.some((place) => new URL(registration.scope).pathname === place)) await registration.unregister();
  }
  await Promise.all([SCREENS, EDITORS, ANSWERS].map((name) => caches.delete(name)));
  const cache = await caches.open(FILES);
  // Two people's changes of one file are beside each other (drive-web/public/sw.js): each goes by whose it is.
  for (const key of await cache.keys()) {
    const change = new URL(key.url).pathname.startsWith(changesAt);
    if (!change || (changesOf && (await cache.match(key))?.headers.get("X-Leafen-Owner") === changesOf)) await cache.delete(key);
  }
  if (!(await cache.keys()).length) await caches.delete(FILES);
}
