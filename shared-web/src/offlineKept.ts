// What this device keeps of the drive to open without the server, in this
// browser's caches: the files and the list of them with whose they are, the
// screens and the editors that open them, and the answers the screens were
// given. The drive's worker (leafen-drive/drive-web/public/sw.js) reads them by the same
// names. The drive's page, or the office's, keeps the files and writes the
// list, one tab at a time (offlineKeeping.ts); any screen of theirs writes in
// it the files the person asks for by name (offlineMarks.ts).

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
export type KeptFile<Facts = KeptFacts> = {
  id: string; revision: string; size: number; facts: Facts;
  /** It opens to read alone, though the person may change it: its editor isn't here yet, or has no room. */
  reads?: true;
};
/** A kind of file the office's editors make, by its ending; Hangul's is hwpx. */
export type MadeKind = "docx" | "xlsx" | "pptx" | "hwp";
/**
 * The kinds a new file can be made of here without the server, their editors and blank files being here; those still to
 * come; and why they don't, where they don't: the person's browser saves data, or it has no room.
 */
export type Making = { kinds: MadeKind[]; left: MadeKind[]; held?: "saving" | "room" };
/**
 * Whose it is, the files here, those the person asked for by name ("Available offline"), those they turned that off for,
 * which don't come back for having been used lately, and what can be made here.
 */
export type KeptList<Facts = KeptFacts> = { owner: string; files: KeptFile<Facts>[]; asked: string[]; turnedOff?: string[]; making?: Making };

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

/**
 * Drops what the screens were told of files the person no longer gets to, or no longer wants here: their facts, their
 * comments, their pictures. An address names the file it is of between its slashes, a picture's between its dots.
 */
export async function forgetAnswers(ids: string[]): Promise<void> {
  if (!ids.length || !canKeep() || !(await caches.has(ANSWERS))) return;
  const cache = await caches.open(ANSWERS);
  const of = (key: Request) => new URL(key.url).pathname.split(/[/.]/u).some((part) => ids.includes(part));
  await Promise.all((await cache.keys()).filter(of).map((key) => cache.delete(key, { ignoreVary: true })));
}

/** Lets go of files here, and of what the screens were told of them; what was changed in them here and isn't sent stays. */
export async function letGoOf(ids: string[]): Promise<void> {
  if (!ids.length || !canKeep() || !(await caches.has(FILES))) return;
  const cache = await caches.open(FILES);
  await Promise.all(ids.map((id) => cache.delete(fileKey(id), { ignoreVary: true })));
  await forgetAnswers(ids);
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

/** Lets go of what one person changed here and didn't send, once they were asked: what else is kept stays. */
export async function forgetChanges(owner: string): Promise<void> {
  const cache = await caches.open(FILES);
  for (const key of await cache.keys()) {
    if (new URL(key.url).pathname.startsWith(changesAt) && (await cache.match(key))?.headers.get("X-Leafen-Owner") === owner) await cache.delete(key);
  }
}

/**
 * Keeps the worker at both places, which answers where the server doesn't.
 * The office's takes the drive's as a script of its own (importScripts),
 * which a browser would otherwise read from its cache for a new one.
 */
export async function register(): Promise<void> {
  const here = await Promise.all(PLACES.map((scope) => navigator.serviceWorker.register(`${scope}sw.js`, { scope, updateViaCache: "none" })));
  for (const worker of here) lookForNewer(worker);
  void registerRoot().catch(() => undefined);
}

/**
 * Registering a worker that is here already looks for no newer one: the browser does as a page opens at the worker's own
 * place, and the office's and the root's stayed a build behind for whoever opened the drive alone after an update.
 */
const lookForNewer = (worker: ServiceWorkerRegistration) => void worker.update().catch(() => undefined);

/**
 * The addresses people type are outside both places — the server's own, "/", and "/drive" and "/office" without their
 * last slash — and only a worker at the root answers them: the documents' (web/public/sw.js), which their pages
 * register for whoever opens one. Whoever opens the drive alone has it from here, as those pages register it; it stays
 * once offline is off, holding nothing of anyone's. One turned off in this browser (web/src/lib/serviceWorker.ts) stays off.
 */
async function registerRoot(): Promise<void> {
  if (localStorage.getItem("leafen.sw.disabled") === "1") return;
  const here = await navigator.serviceWorker.getRegistration("/");
  if (here) lookForNewer(here);
  else await navigator.serviceWorker.register("/sw.js");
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
  // Two people's changes of one file are beside each other (leafen-drive/drive-web/public/sw.js): each goes by whose it is.
  for (const key of await cache.keys()) {
    const change = new URL(key.url).pathname.startsWith(changesAt);
    if (!change || (changesOf && (await cache.match(key))?.headers.get("X-Leafen-Owner") === changesOf)) await cache.delete(key);
  }
  if (!(await cache.keys()).length) await caches.delete(FILES);
}
