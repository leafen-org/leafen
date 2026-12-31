import type { Session } from "@/types";
import { loadSession } from "./authSessionStore";
import { localEncryptionMode, onLocalEncryptionModeChange } from "./localLock";
import { subscribeSessionGenerationReset } from "./sessionGeneration";
import { afterStart } from "./startSettled";
import { createWorkspaceFileDownloadUrl } from "./storage";
import { serverPath, serverScopedName } from "./serverOrigin";

const OFFLINE_FILE_CACHE_PREFIX = "/__leafen_offline_file__/";
const MAX_OFFLINE_FILE_KEY_CHARACTERS = 255;
const CLEAR_OFFLINE_FILE_CACHE_EVENT = "leafen:clear-offline-file-cache";
/**
 * The preview width of the small pictures a page shows — icons, emoji, a
 * file's thumbnail — which are kept here as they are shown (fileUrls.ts).
 */
export const SHOWN_PICTURE_WIDTH = 512;

/** One of this device's stores of files: its cache's name, the most it holds, and how a picture kept as shown is named in it. */
type FileStore = { cache: string; files: number; fileBytes: number; bytes: number; shownMark: string };
const MB = 1024 * 1024;
// The files of the pages kept for offline use, whole, and the small pictures.
const OFFLINE_FILES: FileStore = { cache: "leafen-offline-files-v1", files: 500, fileBytes: 100 * MB, bytes: 500 * MB, shownMark: `#w${SHOWN_PICTURE_WIDTH}` };
// The larger pictures as the pages showed them: a page's own pictures and its
// cover. They have a store of their own, so that however many are looked at
// they push out no file of a page kept for offline use. What the server sends
// is kept by no browser cache, so each is read a second time to be kept: none
// so large that this would weigh (a preview is some hundred KB, a moving
// picture's own file many MB).
const SHOWN_PICTURES: FileStore = { cache: "leafen-shown-pictures-v1", files: 300, fileBytes: 8 * MB, bytes: 200 * MB, shownMark: "#shown" };

type OfflineFileCacheStorage = Pick<CacheStorage, "delete" | "open">;

type OfflineWorkspaceFilesOptions = {
  cacheStorage?: OfflineFileCacheStorage | null;
  createObjectUrl?: (blob: Blob) => string;
  currentSession?: () => Session | null;
  downloadUrl?: typeof createWorkspaceFileDownloadUrl;
  encryptionMode?: typeof localEncryptionMode;
  fetchResponse?: typeof globalThis.fetch | null;
  store?: FileStore;
};

function availableCacheStorage(): OfflineFileCacheStorage | null {
  return typeof caches === "undefined" ? null : caches;
}

function availableFetch(): typeof globalThis.fetch | null {
  return typeof fetch === "undefined" ? null : fetch;
}

function normalizedKey(value: unknown) {
  if (typeof value !== "string") throw new TypeError("Offline file key must be a string.");
  const key = value.trim();
  if (key.length > MAX_OFFLINE_FILE_KEY_CHARACTERS) {
    throw new RangeError("Offline file key exceeds its configured bound.");
  }
  return key;
}

// A page's files are kept or let go however many there are (2026-10-13:
// past 500 at once it threw, or a file wasn't kept while 500 were pending).
function boundedUniqueKeys(keys: Iterable<string>) {
  const unique: string[] = [];
  const seen = new Set<string>();
  for (const value of keys) {
    const key = normalizedKey(value);
    if (key && !seen.has(key)) {
      seen.add(key);
      unique.push(key);
    }
  }
  return unique;
}

export function createOfflineWorkspaceFiles(options: OfflineWorkspaceFilesOptions = {}) {
  const cacheStorage = options.cacheStorage === undefined
    ? availableCacheStorage()
    : options.cacheStorage;
  const fetchResponse = options.fetchResponse === undefined
    ? availableFetch()
    : options.fetchResponse;
  const currentSession = options.currentSession ?? loadSession;
  const encryptionMode = options.encryptionMode ?? localEncryptionMode;
  const downloadUrl = options.downloadUrl ?? createWorkspaceFileDownloadUrl;
  const createObjectUrl = options.createObjectUrl ?? ((blob: Blob) => (
    typeof URL.createObjectURL === "function" ? URL.createObjectURL(blob) : ""
  ));
  const store = options.store ?? OFFLINE_FILES;
  // A shown picture is kept apart from its original, which a page kept for
  // offline use keeps whole (2026-11-11: offline a table's picture icons
  // showed a plain file glyph, as nothing of them was kept).
  const shownKey = (key: string) => `${key}${store.shownMark}`;
  // The pictures kept as shown since this page opened, or found too large to, asked about once each.
  const shownKept = new Set<string>(), tooLarge = new Set<string>();
  const pendingByOwnerKey = new Map<string, Promise<boolean>>();
  let cacheEpoch = 0;
  let mutationTail = Promise.resolve();

  function apiAvailable() {
    return cacheStorage !== null && fetchResponse !== null;
  }

  function allowed() {
    // Passphrase mode promises sealed durable local data. CacheStorage cannot
    // bind a streaming response to that non-extractable key without buffering
    // the whole file, so plaintext attachment persistence fails closed.
    return encryptionMode(ownerId()) !== "passphrase";
  }

  function ownerId() {
    return currentSession()?.user?.id.trim() ?? "";
  }

  function cacheUrl(key: string, origin?: string, owner = "") {
    const base = origin
      || (typeof window === "undefined" ? "https://leafen.invalid" : window.location.origin);
    const ownerPrefix = owner ? `${encodeURIComponent(serverScopedName(owner))}/` : "";
    return new URL(
      `${OFFLINE_FILE_CACHE_PREFIX}${ownerPrefix}${encodeURIComponent(key)}`,
      base,
    ).toString();
  }

  function contextCurrent(epoch: number, owner: string) {
    return epoch === cacheEpoch && !!owner && owner === ownerId() && allowed();
  }

  function enqueueMutation<T>(mutation: () => Promise<T>) {
    const result = mutationTail.then(mutation, mutation);
    mutationTail = result.then(() => undefined, () => undefined);
    return result;
  }

  function sizeAllowed(contentLength: string | null) {
    if (contentLength === null || !/^\d+$/u.test(contentLength)) return false;
    const bytes = Number(contentLength);
    return Number.isSafeInteger(bytes) && bytes >= 0 && bytes <= store.fileBytes;
  }

  // Lets go of as many as the store is over, however many that is: the browser's
  // tabs share it, and several may have added to a full one at once (letting
  // all of it go then lost the files of the pages kept for offline use). A
  // picture that was only looked at goes before a file asked to be kept.
  async function trim(cacheStore: Cache) {
    const shown: Array<{ request: Request; bytes: number }> = [], files: typeof shown = [];
    let totalBytes = 0;
    for (const request of await cacheStore.keys()) {
      const response = await cacheStore.match(request);
      if (!response) continue;
      const contentLength = response.headers.get("content-length");
      if (!sizeAllowed(contentLength)) {
        await cacheStore.delete(request);
        continue;
      }
      const bytes = Number(contentLength);
      (request.url.endsWith(encodeURIComponent(store.shownMark)) ? shown : files).push({ request, bytes });
      totalBytes += bytes;
    }
    const oldestFirst = [...shown, ...files];
    let left = oldestFirst.length;
    for (const { request, bytes } of oldestFirst) {
      if (left <= store.files && totalBytes <= store.bytes) break;
      await cacheStore.delete(request);
      left -= 1;
      totalBytes -= bytes;
    }
  }

  function clear() {
    // Invalidate synchronously. Any admitted fetch must fail its next context
    // check before this serialized deletion can complete.
    cacheEpoch += 1;
    shownKept.clear();
    if (!cacheStorage) return Promise.resolve(false);
    return enqueueMutation(() => cacheStorage.delete(store.cache));
  }

  async function evict(keys: Iterable<string>, explicitOwner = ownerId()) {
    const unique = boundedUniqueKeys(keys);
    const owner = normalizedKey(explicitOwner);
    if (!unique.length || !apiAvailable() || !owner || !cacheStorage) return;
    cacheEpoch += 1;
    for (const key of unique) shownKept.delete(`${owner}\u0000${key}`);
    await enqueueMutation(async () => {
      const cacheStore = await cacheStorage.open(store.cache);
      for (const key of unique) {
        await cacheStore.delete(cacheUrl(key, undefined, owner));
        await cacheStore.delete(cacheUrl(shownKey(key), undefined, owner));
      }
    });
  }

  /** The files the person has anything of here, whole or as shown. */
  async function keptKeys(owner: string) {
    if (!cacheStorage || !owner) return [];
    const at = new URL(cacheUrl("", undefined, owner)).pathname, keys = new Set<string>();
    for (const { url } of await (await cacheStorage.open(store.cache)).keys()) {
      const { pathname } = new URL(url);
      if (!pathname.startsWith(at)) continue;
      const key = decodeURIComponent(pathname.slice(at.length));
      keys.add(key.endsWith(store.shownMark) ? key.slice(0, -store.shownMark.length) : key);
    }
    return [...keys];
  }

  // A file kept from its signed address, or from the address it was shown at.
  async function cacheOne(key: string, owner: string, shownAt?: string) {
    if (!apiAvailable() || !allowed() || !cacheStorage || !fetchResponse) return false;
    const epoch = cacheEpoch;
    const address = shownAt ?? serverPath((await downloadUrl({ fileId: key })).url);
    if (!contextCurrent(epoch, owner)) return false;
    const response = await fetchResponse(address);
    if (!response.ok || !sizeAllowed(response.headers.get("content-length"))) {
      if (response.ok) tooLarge.add(`${owner}\u0000${key}`);
      void response.body?.cancel().catch(() => undefined);
      return false;
    }
    if (!contextCurrent(epoch, owner)) return false;
    return enqueueMutation(async () => {
      if (!contextCurrent(epoch, owner)) return false;
      const cacheStore = await cacheStorage.open(store.cache);
      if (!contextCurrent(epoch, owner)) return false;
      const url = cacheUrl(shownAt ? shownKey(key) : key, undefined, owner);
      await cacheStore.put(url, response.clone());
      if (!contextCurrent(epoch, owner)) {
        await cacheStore.delete(url);
        return false;
      }
      await trim(cacheStore);
      if (!contextCurrent(epoch, owner)) {
        await cacheStore.delete(url);
        return false;
      }
      return true;
    });
  }

  function cache(keyValue: string, shownAt?: string) {
    const key = normalizedKey(keyValue);
    if (!key) return Promise.resolve(false);
    const owner = ownerId();
    if (!owner) return Promise.resolve(false);
    const pendingKey = `${owner}\u0000${shownAt ? shownKey(key) : key}`;
    const current = pendingByOwnerKey.get(pendingKey);
    if (current) return current;
    const pending = cacheOne(key, owner, shownAt).catch(() => false).finally(() => {
      if (pendingByOwnerKey.get(pendingKey) === pending) pendingByOwnerKey.delete(pendingKey);
    });
    pendingByOwnerKey.set(pendingKey, pending);
    return pending;
  }

  async function cacheMany(keys: Iterable<string>) {
    const unique = boundedUniqueKeys(keys);
    let complete = true;
    // Preserve retained sequential admission: file-heavy pinning must not burst
    // through auth/storage limits or monopolize the browser connection pool.
    // A file kept already is not fetched again: a page kept for offline use
    // is walked again each time a page comes from the server, and fetched
    // all its files, covers and pictures again each time.
    for (const key of unique) complete = (await has(key).catch(() => false) || await cache(key)) && complete;
    return complete;
  }

  async function has(keyValue: string, shown = false) {
    const key = shown ? shownKey(normalizedKey(keyValue)) : normalizedKey(keyValue);
    if (!key || !apiAvailable() || !allowed() || !cacheStorage) return false;
    const owner = ownerId();
    if (!owner) return false;
    const epoch = cacheEpoch;
    const cacheStore = await cacheStorage.open(store.cache);
    const cached = await cacheStore.match(cacheUrl(key, undefined, owner));
    return !!cached && sizeAllowed(cached.headers.get("content-length"))
      && contextCurrent(epoch, owner);
  }

  async function hasMany(keys: Iterable<string>) {
    for (const key of boundedUniqueKeys(keys)) {
      if (!(await has(key))) return false;
    }
    return true;
  }

  // The original kept here, or the picture as it was shown; either, with neither named.
  async function objectUrl(keyValue: string, form?: "original" | "shown") {
    const key = normalizedKey(keyValue);
    if (!key || !apiAvailable() || !allowed() || !cacheStorage) return "";
    const owner = ownerId();
    if (!owner) return "";
    const epoch = cacheEpoch;
    const cacheStore = await cacheStorage.open(store.cache);
    const response = (form === "shown" ? undefined : await cacheStore.match(cacheUrl(key, undefined, owner)))
      ?? (form === "original" ? undefined : await cacheStore.match(cacheUrl(shownKey(key), undefined, owner)));
    if (
      !response
      || !sizeAllowed(response.headers.get("content-length"))
      || !contextCurrent(epoch, owner)
    ) return "";
    const blob = await response.blob();
    if (
      blob.size !== Number(response.headers.get("content-length"))
      || blob.size > store.fileBytes
      || !contextCurrent(epoch, owner)
    ) return "";
    return createObjectUrl(blob);
  }

  /** Keeps a picture as it was shown at the address given, asked for only where it isn't kept yet. */
  async function keepShown(keyValue: string, addressNow: () => Promise<string>) {
    const key = normalizedKey(keyValue), owner = ownerId(), mark = `${owner}\u0000${key}`;
    if (!key || !owner || shownKept.has(mark)) return;
    shownKept.add(mark);
    if (await has(key, true).catch(() => true)) return;
    const address = await addressNow().catch(() => "");
    // One that didn't come is kept the next time it is shown.
    if (!(address && await cache(key, address)) && !tooLarge.has(mark)) shownKept.delete(mark);
  }

  return { allowed, cache, cacheMany, cacheUrl, clear, evict, has, hasMany, keepShown, keptKeys, objectUrl, sizeAllowed };
}

const offlineWorkspaceFiles = createOfflineWorkspaceFiles();
const shownPictures = createOfflineWorkspaceFiles({ store: SHOWN_PICTURES });

if (typeof window !== "undefined") {
  window.addEventListener(CLEAR_OFFLINE_FILE_CACHE_EVENT, () => {
    void clearOfflineWorkspaceFileCache().catch(() => {});
  });
}
onLocalEncryptionModeChange(() => {
  void clearOfflineWorkspaceFileCache().catch(() => {});
});
subscribeSessionGenerationReset(() => {
  void clearOfflineWorkspaceFileCache().catch(() => {});
});

export async function clearOfflineWorkspaceFileCache() {
  const cleared = await Promise.all([offlineWorkspaceFiles.clear(), shownPictures.clear()]);
  return cleared.some(Boolean);
}

export async function evictCachedWorkspaceFiles(keys: Iterable<string>, ownerId?: string) {
  const files = [...keys];
  await Promise.all([offlineWorkspaceFiles.evict(files, ownerId), shownPictures.evict(files, ownerId)]);
}

/** The IDs of the files this device keeps anything of for the person: whole, or a picture as shown. */
export async function keptWorkspaceFileIds(ownerId: string): Promise<string[]> {
  const kept = await Promise.all([offlineWorkspaceFiles.keptKeys(ownerId), shownPictures.keptKeys(ownerId)]);
  return [...new Set(kept.flat())];
}

export function cacheWorkspaceFilesForOffline(keys: Iterable<string>) {
  return offlineWorkspaceFiles.cacheMany(keys);
}

export function hasCachedWorkspaceFiles(keys: Iterable<string>) {
  return offlineWorkspaceFiles.hasMany(keys);
}

/** The file itself as this device keeps it, to open or save; "" for none, a picture kept as shown too. */
export function keptWorkspaceFileObjectUrl(key: string) {
  return offlineWorkspaceFiles.objectUrl(key, "original");
}

/** What this device keeps of a file: whole, else a picture as a page showed it, the larger one first. */
export async function cachedWorkspaceFileObjectUrl(key: string) {
  const whole = await keptWorkspaceFileObjectUrl(key);
  if (whole) return whole;
  const shown = await shownPictures.objectUrl(key, "shown") || await offlineWorkspaceFiles.objectUrl(key, "shown");
  if (shown) shownCopies.add(shown);
  for (const oldest of shownCopies) {
    if (shownCopies.size <= SHOWN_COPIES_MOST) break;
    shownCopies.delete(oldest);
  }
  return shown;
}

// The addresses given here that are a picture as it was shown, not its file.
const shownCopies = new Set<string>();
const SHOWN_COPIES_MOST = 2_000;

/** Whether an address is a picture as a page showed it, maybe smaller than its file: to look at, never to save as the file. */
export function isShownPictureCopy(url: string): boolean {
  return shownCopies.has(url);
}

// The larger pictures are kept one after another, once the page has started and has nothing
// else to do, as each is read again for it.
let keepingShown: Promise<unknown> = Promise.resolve();

/**
 * Keeps a picture a page showed, as shown at the address `addressNow` gives,
 * so that the page's copy here shows it without the server as it shows its
 * text: a small one (SHOWN_PICTURE_WIDTH), or a larger where the person's
 * browser doesn't save data.
 */
export function keepShownWorkspacePicture(key: string, addressNow: () => Promise<string>, width: number) {
  if (width === SHOWN_PICTURE_WIDTH) return offlineWorkspaceFiles.keepShown(key, addressNow).catch(() => undefined);
  if ((navigator as { connection?: { saveData?: boolean } }).connection?.saveData) return Promise.resolve();
  const kept = keepingShown.then(() => new Promise<void>((free) => { afterStart(free); }))
    .then(() => shownPictures.keepShown(key, addressNow)).catch(() => undefined);
  keepingShown = kept;
  return kept;
}
