import type { LocalSecretBox } from "./localSecretBox";
import { changesLetGo, changesWent } from "../../../shared-web/src/changesLetGo";
import { errorField } from "./errorField";
import { opensInTime } from "./storeOpensInTime";
import {
  isStoredYgoUpdate,
  openedYgoUpdate,
  storedYgoUpdate,
  ygoRecoveryCustody,
  ygoRecoveryCustodyOf,
  type StoredYgoUpdate,
  type YgoRecoveryCustody,
} from "./ygoRecoveryCustody";

/*
 * The files put in a page that the server doesn't have yet, kept on this
 * device until it does, as the page's text is: by account, sealed with the
 * key its page copies are kept under (ygoRecoveryCustody.ts) — locked with
 * the passphrase lock, none kept in a tab that goes online only —, gone with
 * a sign-out and counted before one. In IndexedDB, not the Cache Storage the
 * files read offline lie in (offlineFiles.ts), which can't be sealed; in a
 * database of its own, so that the pages' copies open the same in a version
 * of the app that knows nothing of it.
 *
 * What a file is and where it goes (`about`) is sealed beside its bytes, which
 * lie in parts: a large file is read, sealed and written a part at a time. A
 * file counts as kept once all of it is on the disk.
 */

const DATABASE = "leafen-files-to-send-v1";
const FILES = "files";
const PARTS = "parts";
const PART_BYTES = 4 * 1024 * 1024;
// One begun and never finished, its tab gone meanwhile, is taken off after this long.
const UNFINISHED_MS = 60 * 60 * 1000;
// What a file takes on the disk past its own bytes, and what is left free for the pages' own copies.
const ROOM_LEFT_BYTES = 16 * 1024 * 1024;

/** A file kept here: `about` as it was given, its size and when it was put in (ms). */
export type KeptFile<About> = { id: string; at: number; size: number; refused: boolean; about: About };
/** Whether a file was kept: "full" with no room for it, "none" where this tab keeps nothing or the store can't be used. */
export type FileKeeping = "kept" | "full" | "none";

// `begun`, when it began to be written here (ms), which may be long after it was put in.
type FileRecord = { userId: string; id: string; at: number; begun: number; size: number; parts: number; whole: boolean; refused: boolean; about: StoredYgoUpdate };

const ofUser = (userId: string) => IDBKeyRange.bound([userId], [userId, []]);
const partsOf = (userId: string, id: string) => IDBKeyRange.bound([userId, id], [userId, id, []]);
// What each sealed piece is bound to: its account, file and place in it.
const boundTo = (userId: string, id: string, part: number | "about") => JSON.stringify([userId, "file-to-send", id, part]);

const news = typeof BroadcastChannel === "function" ? new BroadcastChannel(DATABASE) : null;

/** Tells `heard` that another tab keeps a file here, which this one sends once that tab is gone. */
export function onFileKeptElsewhere(heard: () => void): () => void {
  news?.addEventListener("message", heard);
  return () => news?.removeEventListener("message", heard);
}

let opened: Promise<IDBDatabase> | null = null;

function open(): Promise<IDBDatabase> {
  if (opened) return opened;
  if (typeof indexedDB === "undefined") return Promise.reject(new DOMException("This browser has no store for files.", "NotSupportedError"));
  const opening = opensInTime(new Promise<IDBDatabase>((resolve, reject) => {
    const request = indexedDB.open(DATABASE, 1);
    request.onupgradeneeded = () => {
      request.result.createObjectStore(FILES, { keyPath: ["userId", "id"] });
      request.result.createObjectStore(PARTS, { keyPath: ["userId", "id", "part"] });
    };
    request.onsuccess = () => {
      takeOffLetGo(request.result).then(() => resolve(request.result), (error: unknown) => {
        request.result.close();
        reject(error);
      });
    };
    request.onerror = () => reject(request.error);
  }));
  opened = opening;
  const letGo = () => { if (opened === opening) opened = null; };
  opening.then((database) => {
    database.onversionchange = () => {
      letGo();
      database.close();
    };
    database.onclose = letGo;
  }, letGo);
  return opening;
}

function done(transaction: IDBTransaction): Promise<void> {
  return new Promise((resolve, reject) => {
    transaction.oncomplete = () => resolve();
    transaction.onerror = transaction.onabort = () => reject(transaction.error ?? new DOMException("The file wasn't kept.", "AbortError"));
  });
}

const read = <T>(request: IDBRequest<T>) => new Promise<T>((resolve, reject) => {
  request.onsuccess = () => resolve(request.result);
  request.onerror = () => reject(request.error);
});

async function change(run: (files: IDBObjectStore, parts: IDBObjectStore) => void): Promise<void> {
  const transaction = (await open()).transaction([FILES, PARTS], "readwrite", { durability: "strict" });
  run(transaction.objectStore(FILES), transaction.objectStore(PARTS));
  await done(transaction);
}

/** Takes off what people let go of here while the store didn't answer (shared-web changesLetGo.ts), before any of it is read. */
async function takeOffLetGo(database: IDBDatabase): Promise<void> {
  const gone = changesLetGo("files");
  if (!gone.length) return;
  const transaction = database.transaction([FILES, PARTS], "readwrite");
  for (const { user, upTo } of gone) {
    const request = transaction.objectStore(FILES).openCursor(ofUser(user));
    request.onsuccess = () => {
      const cursor = request.result;
      if (!cursor) return;
      const file = cursor.value as FileRecord;
      if (file.at <= upTo) {
        transaction.objectStore(PARTS).delete(partsOf(user, file.id));
        cursor.delete();
      }
      cursor.continue();
    };
  }
  await done(transaction);
  for (const { user, upTo } of gone) changesWent("files", user, upTo);
}

/** Opens the store as the app starts, which takes off what was let go of there. */
export function openFilesToSend(): Promise<void> {
  return open().then(() => undefined);
}

// Accounts whose files were let go of in this tab: one still being written then isn't kept, nor any till it is signed in again.
const forgotten = new Set<string>();

/** Keeps the account's files here again: it is signed in, whatever it let go of in this tab before. */
export function keepFilesAgain(userId: string): void {
  forgotten.delete(userId);
}

const text = (value: unknown) => new TextEncoder().encode(JSON.stringify(value));

async function hasRoomFor(bytes: number): Promise<boolean> {
  try {
    const { quota, usage } = await navigator.storage.estimate();
    return quota === undefined || quota - (usage ?? 0) > bytes + ROOM_LEFT_BYTES;
  } catch {
    // Not told: the writing itself finds out.
    return true;
  }
}

/** Keeps a file, put in at `at`, on this device till it is let go of (forgetFileToSend), with what `about` says of it. */
export async function keepFileToSend(userId: string, id: string, about: object, file: Blob, at = Date.now()): Promise<FileKeeping> {
  try {
    const custody = await ygoRecoveryCustody(userId);
    if (!custody || forgotten.has(userId)) return "none";
    if (!await hasRoomFor(file.size)) return "full";
    const parts = Math.ceil(file.size / PART_BYTES);
    const record: FileRecord = {
      userId, id, at, begun: Date.now(), size: file.size, parts, whole: false, refused: false,
      about: await storedYgoUpdate(custody, boundTo(userId, id, "about"), text(about)),
    };
    await change((files) => { files.put(record); });
    for (let part = 0; part < parts; part += 1) {
      const bytes = new Uint8Array(await file.slice(part * PART_BYTES, (part + 1) * PART_BYTES).arrayBuffer());
      const sealed = await storedYgoUpdate(custody, boundTo(userId, id, part), bytes);
      if (forgotten.has(userId)) return "none";
      await change((_files, store) => { store.put({ userId, id, part, ...sealed }); });
    }
    let kept = false;
    await change((files) => {
      const request = files.get([userId, id]);
      request.onsuccess = () => {
        // Let go of while it was written, it isn't kept after all.
        kept = Boolean(request.result);
        if (kept) files.put({ ...request.result as FileRecord, whole: true });
      };
    });
    if (kept) {
      news?.postMessage(null);
      return "kept";
    }
    await forgetFileToSend(userId, id);
    return "none";
  } catch (error) {
    await forgetFileToSend(userId, id).catch(() => undefined);
    return errorField(error, "name") === "QuotaExceededError" ? "full" : "none";
  }
}

async function recordsOf(userId: string): Promise<FileRecord[]> {
  return await read((await open()).transaction(FILES).objectStore(FILES).getAll(ofUser(userId))) as FileRecord[];
}

/** The files the account keeps here, the oldest first; those this tab can't open (another lock's, or online only) left out. */
export async function listFilesToSend<About>(userId: string): Promise<KeptFile<About>[]> {
  const found: KeptFile<About>[] = [];
  const records = await recordsOf(userId);
  if (!records.length) return found;
  const custody = await ygoRecoveryCustody(userId);
  for (const { id, at, begun, size, whole, refused, about } of records) {
    if (!whole) {
      if (Date.now() - begun > UNFINISHED_MS) await forgetFileToSend(userId, id);
      continue;
    }
    const bytes = isStoredYgoUpdate(about) ? await openedYgoUpdate(custody, boundTo(userId, id, "about"), about) : null;
    if (bytes) found.push({ id, at, size, refused, about: JSON.parse(new TextDecoder().decode(bytes)) as About });
  }
  return found.sort((a, b) => a.at - b.at);
}

/** The bytes of a file kept here, or null where they are gone or can't be opened. */
export async function readFileToSend(userId: string, id: string): Promise<Blob[] | null> {
  const record = await read((await open()).transaction(FILES).objectStore(FILES).get([userId, id])) as FileRecord | undefined;
  const custody = record?.whole ? await ygoRecoveryCustody(userId) : null;
  if (!record || !custody) return null;
  const pieces: Blob[] = [];
  for (let part = 0; part < record.parts; part += 1) {
    const stored = await read((await open()).transaction(PARTS).objectStore(PARTS).get([userId, id, part]));
    const bytes = isStoredYgoUpdate(stored) ? await openedYgoUpdate(custody, boundTo(userId, id, part), stored) : null;
    if (!bytes) return null;
    pieces.push(new Blob([bytes as BlobPart]));
  }
  return pieces;
}

/** Whether a file is kept here still. */
export async function fileToSendIsHere(userId: string, id: string): Promise<boolean> {
  return await read((await open()).transaction(FILES).objectStore(FILES).count([userId, id])) > 0;
}

/** Says something else of a file kept here: where it stands, or that the server refused it. */
export async function noteFileToSend(userId: string, id: string, about: object, refused = false): Promise<void> {
  const custody = await ygoRecoveryCustody(userId);
  if (!custody) return;
  const sealed = await storedYgoUpdate(custody, boundTo(userId, id, "about"), text(about));
  await change((files) => {
    const request = files.get([userId, id]);
    request.onsuccess = () => { if (request.result) files.put({ ...request.result as FileRecord, about: sealed, refused }); };
  });
}

/** Lets go of a file kept here: the server has it where it belongs, or nobody wants it any more. */
export async function forgetFileToSend(userId: string, id: string): Promise<void> {
  await change((files, parts) => {
    files.delete([userId, id]);
    parts.delete(partsOf(userId, id));
  });
}

/** Lets go of every file the account keeps here, as a sign-out does. */
export async function forgetFilesToSend(userId: string): Promise<void> {
  forgotten.add(userId);
  await change((files, parts) => {
    files.delete(ofUser(userId));
    parts.delete(ofUser(userId));
  });
  changesWent("files", userId);
}

/** How many files the account keeps here that the server doesn't have, whether this tab can open them or not; `waiting`, those it didn't refuse. */
export async function countFilesToSend(userId: string, { waiting = false } = {}): Promise<number> {
  return (await recordsOf(userId)).filter((file) => file.whole && !(waiting && file.refused)).length;
}

/** Keeps the account's files again for the key a change of the device's lock goes to, as its page copies are (ygoRecoveryCarry.ts). */
export async function carryFilesToSendUnderCustody(
  userId: string,
  { from, to }: { from: LocalSecretBox | "device"; to: LocalSecretBox | "device" },
): Promise<void> {
  const records = await recordsOf(userId);
  if (!records.length) return;
  const [was, next] = await Promise.all([ygoRecoveryCustodyOf(userId, from), ygoRecoveryCustodyOf(userId, to)]);
  if (!next) return;
  for (const { id, parts, about } of records) {
    for (let part = 0; part < parts; part += 1) {
      const stored = await read((await open()).transaction(PARTS).objectStore(PARTS).get([userId, id, part]));
      const again = await sealedAgain(was, next, boundTo(userId, id, part), stored);
      if (again) await change((_files, store) => { store.put({ userId, id, part, ...again }); });
    }
    const again = await sealedAgain(was, next, boundTo(userId, id, "about"), about);
    if (again) await change((files) => {
      const request = files.get([userId, id]);
      request.onsuccess = () => { if (request.result) files.put({ ...request.result as FileRecord, about: again }); };
    });
  }
}

async function sealedAgain(from: YgoRecoveryCustody, to: NonNullable<YgoRecoveryCustody>, bound: string, stored: unknown): Promise<StoredYgoUpdate | null> {
  const bytes = isStoredYgoUpdate(stored) ? await openedYgoUpdate(from, bound, stored) : null;
  return bytes && storedYgoUpdate(to, bound, bytes);
}
