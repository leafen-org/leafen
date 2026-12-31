import { appPlatformBounds } from "@/appPlatformWire.generated";
import { within } from "../../../shared-web/src/withinTime";
import { diskWaitsFor } from "../../../shared-web/src/writtenHere";
import type { LocalSecretBox } from "./localSecretBox";
import { opensInTime } from "./storeOpensInTime";
import { isStoredYgoUpdate, openedYgoUpdate, storedYgoUpdate, ygoRecoveryCustody, ygoRecoveryCustodyOf, type StoredYgoUpdate } from "./ygoRecoveryCustody";

/*
 * What an uploaded HTML file keeps in its localStorage and sessionStorage. Its
 * frame has no origin, so a browser gives it neither: the script the server
 * draws the file with (internal/app/app_platform_html_page.js) stands in for
 * them, drawn with what is kept here and telling each change over a channel.
 *
 * Each place is one person's, one block's and one file's: another file, the
 * same file in another block and another person have places of their own, and
 * none of them reaches what Leafen keeps. localStorage lasts, on this device
 * alone, sealed as the account's page copies are (ygoRecoveryCustody.ts); a
 * published page's visitor, a tab that goes online only and a browser whose
 * store doesn't answer have it while the window is open. sessionStorage is
 * always the window's. A sign-out by hand takes it off, as it does the page
 * copies; after a sign-in the server ended it waits for the same person, being
 * nowhere else.
 */

/** Which of its two storages, a name in it, and its value, or null for one taken off. */
type Change = [area: 0 | 1, key: string, value: string | null];
type Kept = [key: string, value: string][];
type Held = { userId: string; place: string; used: number; characters: number; values: StoredYgoUpdate };
type News = { userId: string; place: string; change: Change } | { userId: string; gone: true };

/** What one drawing of a frame is given: its name, and the channel its script opens. */
export type HtmlFrameKept = {
  name: string;
  /** Takes the frame's changes, and gives it those made elsewhere; `stopped` hears the first of its scripts to end on an error. Returns the stop. */
  join: (port: MessagePort, stopped: (words: string) => void) => () => void;
};

const DATABASE = "leafen-html-kept-v1";
const PLACES = "places";
const BY_USE = "by-use";
// The word the frame's script (app_platform_html_page.js) knows its name by.
const NAMED = "leafen-html-frame";
// The most every file's places hold here together: past it the one used longest ago goes.
const MOST_HERE_CHARACTERS = 50_000_000;
// A file that writes without end, as a game does at each drawing, is written here no oftener than this.
const REST_MS = 250;

const news = typeof BroadcastChannel === "function" ? new BroadcastChannel(DATABASE) : null;
const boundTo = (userId: string, place: string) => JSON.stringify([userId, "html-kept", place]);
const ofUser = (userId: string) => IDBKeyRange.bound([userId], [userId, []]);

let opened: Promise<IDBDatabase> | null = null;

function open(): Promise<IDBDatabase> {
  if (opened) return opened;
  if (typeof indexedDB === "undefined") return Promise.reject(new DOMException("This browser has no store.", "NotSupportedError"));
  const opening = opensInTime(new Promise<IDBDatabase>((resolve, reject) => {
    const request = indexedDB.open(DATABASE, 1);
    request.onupgradeneeded = () => {
      request.result.createObjectStore(PLACES, { keyPath: ["userId", "place"] }).createIndex(BY_USE, ["used", "characters"]);
    };
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  }));
  opened = opening;
  const letGo = () => { if (opened === opening) opened = null; };
  opening.then((database) => {
    database.onversionchange = () => { letGo(); database.close(); };
    database.onclose = letGo;
  }, letGo);
  return opening;
}

/** Runs one transaction over the places, done once it is on the disk. */
async function inPlaces<T>(mode: IDBTransactionMode, run: (places: IDBObjectStore, answer: (value: T) => void) => void): Promise<T | undefined> {
  const transaction = (await open()).transaction(PLACES, mode);
  let answered: T | undefined;
  run(transaction.objectStore(PLACES), (value) => { answered = value; });
  await new Promise<void>((resolve, reject) => {
    transaction.oncomplete = () => resolve();
    transaction.onerror = transaction.onabort = () => reject(transaction.error ?? new DOMException("Not kept.", "AbortError"));
  });
  return answered;
}

// A place written again since has another.
const sealOf = (values: StoredYgoUpdate) => "sealed" in values ? String(values.sealed.iv) : "";
const bytesOf = (kept: Kept) => new TextEncoder().encode(JSON.stringify(kept));

/** What is kept at a place, used now; null where this tab keeps nothing. What can't be opened, sealed under a key that is gone, is as nothing. */
async function readPlace(userId: string, place: string): Promise<Kept | null> {
  const custody = await ygoRecoveryCustody(userId);
  if (!custody) return null;
  const held = await inPlaces<Held>("readwrite", (places, answer) => {
    const request = places.get([userId, place]);
    request.onsuccess = () => {
      if (!request.result) return;
      answer(request.result as Held);
      places.put({ ...request.result as Held, used: Date.now() });
    };
  });
  const bytes = isStoredYgoUpdate(held?.values) ? await openedYgoUpdate(custody, boundTo(userId, place), held.values) : null;
  return bytes ? JSON.parse(new TextDecoder().decode(bytes)) as Kept : [];
}

/** Puts a place's values as they are now, unless it was let go of meanwhile, and takes off those used longest ago past what fits here. */
async function writePlace(userId: string, place: string, kept: Kept, characters: number, stands: () => boolean): Promise<void> {
  const custody = await ygoRecoveryCustody(userId);
  if (!custody) return;
  const values = await storedYgoUpdate(custody, boundTo(userId, place), bytesOf(kept));
  await open();
  if (!stands()) return;
  await inPlaces("readwrite", (places) => {
    places.put({ userId, place, used: Date.now(), characters, values } satisfies Held);
    let here = 0;
    const older = places.index(BY_USE).openKeyCursor(null, "prev");
    older.onsuccess = () => {
      const cursor = older.result;
      if (!cursor) return;
      here += (cursor.key as [number, number])[1];
      if (here > MOST_HERE_CHARACTERS) places.delete(cursor.primaryKey);
      cursor.continue();
    };
  });
}

function makePlace(userId: string, place: string, kept: Kept | null) {
  const areas = [new Map(kept ?? []), new Map<string, string>()] as const;
  const frames = new Set<MessagePort>();
  const sizeOf = (area: Map<string, string>) => [...area].reduce((size, [key, value]) => size + key.length + value.length, 0);
  let gone = false, changed = false, writing = false;

  const write = async () => {
    if (!kept || writing) return;
    writing = true;
    try {
      while (changed && !gone) {
        changed = false;
        await writePlace(userId, place, [...areas[0]], sizeOf(areas[0]), () => !gone);
        await new Promise((rested) => { window.setTimeout(rested, REST_MS); });
      }
    } catch {
      // Not kept on this device: it lasts as long as the window, and is tried again at the next change.
    } finally {
      writing = false;
    }
  };
  const take = (change: Change, from: MessagePort | null) => {
    const [at, key, value] = change;
    if (value === null) areas[at].delete(key);
    else areas[at].set(key, value);
    for (const frame of frames) if (frame !== from) frame.postMessage(change);
  };

  return {
    /** Another window's change, kept by it. */
    take: (change: Change) => take(change, null),
    letGo() {
      gone = true;
      frames.clear();
    },
    frame(): HtmlFrameKept {
      const given = areas.map((area) => new Map(area));
      return {
        name: `${NAMED}:${JSON.stringify(areas.map((area) => [...area]))}`,
        join(port, stopped) {
          port.onmessage = ({ data }: MessageEvent<unknown>) => {
            if (gone || !Array.isArray(data)) return;
            const [at, key, value] = data as unknown[];
            if (at === "stopped") { stopped(String(key)); return; }
            if (at !== 0 && at !== 1 || typeof key !== "string" || typeof value !== "string" && value !== null) return;
            // The script refuses what doesn't fit: what comes all the same isn't the script's.
            const before = areas[at].get(key), size = sizeOf(areas[at]) + (value?.length ?? 0) + (before === undefined ? key.length : -before.length);
            if (value !== null && size > appPlatformBounds.htmlFrameKeptCharacters) return;
            take([at, key, value], port);
            if (at === 1 || !kept) return;
            news?.postMessage({ userId, place, change: [at, key, value] } satisfies News);
            changed = true;
            void write();
          };
          // Changed elsewhere since the frame was given what it is drawn with.
          areas.forEach((area, at) => {
            for (const key of new Set([...given[at].keys(), ...area.keys()])) {
              const value = area.get(key) ?? null;
              if (value !== (given[at].get(key) ?? null)) port.postMessage([at, key, value]);
            }
          });
          frames.add(port);
          // What the file says as its frame goes still comes over the channel: only what is said to it ends.
          return () => { frames.delete(port); };
        },
      };
    },
  };
}

// Every place this window opened, for as long as it is open: its sessionStorage, and what isn't kept on the device, is here alone.
const places = new Map<string, Promise<ReturnType<typeof makePlace>>>();
const placeKey = (userId: string, place: string) => JSON.stringify([userId, place]);

function letGoOfPlaces(userId: string): void {
  for (const [key, made] of [...places]) {
    if ((JSON.parse(key) as [string, string])[0] !== userId) continue;
    places.delete(key);
    void made.then((place) => place.letGo());
  }
}

news?.addEventListener("message", ({ data }: MessageEvent<News>) => {
  if ("gone" in data) letGoOfPlaces(data.userId);
  else void places.get(placeKey(data.userId, data.place))?.then((place) => place.take(data.change));
});

/** What a file keeps in a block for a person, or for a published page's visitor (""), as its frame is to be drawn with it. */
export async function htmlFrameKept(userId: string, blockId: string, fileId: string): Promise<HtmlFrameKept> {
  const place = `${blockId}/${fileId}`, key = placeKey(userId, place);
  let made = places.get(key);
  if (!made) {
    const reading = userId ? within(readPlace(userId, place), diskWaitsFor(), "What the file keeps couldn't be read in time.").catch(() => null) : Promise.resolve(null);
    made = reading.then((kept) => makePlace(userId, place, kept));
    places.set(key, made);
  }
  return (await made).frame();
}

/** Takes off what every file keeps here for the account, as a sign-out by hand does. */
export async function forgetHtmlKept(userId: string): Promise<void> {
  letGoOfPlaces(userId);
  news?.postMessage({ userId, gone: true } satisfies News);
  await inPlaces("readwrite", (held) => { held.delete(ofUser(userId)); });
}

/** Seals what the account's files keep again for the key a change of the device's lock goes to, as its page copies are (ygoRecoveryCarry.ts). */
export async function carryHtmlKeptUnderCustody(userId: string, { from, to }: { from: LocalSecretBox | "device"; to: LocalSecretBox | "device" }): Promise<void> {
  const held = await inPlaces<Held[]>("readonly", (all, answer) => {
    const request = all.getAll(ofUser(userId));
    request.onsuccess = () => answer(request.result as Held[]);
  });
  if (!held?.length) return;
  const [was, next] = await Promise.all([ygoRecoveryCustodyOf(userId, from), ygoRecoveryCustodyOf(userId, to)]);
  if (!next) return;
  for (const { place, values } of held) {
    const bytes = isStoredYgoUpdate(values) ? await openedYgoUpdate(was, boundTo(userId, place), values) : null;
    if (!bytes) continue;
    const again = await storedYgoUpdate(next, boundTo(userId, place), bytes);
    await inPlaces("readwrite", (all) => {
      const request = all.get([userId, place]);
      // Written meanwhile, it is under the next key already.
      request.onsuccess = () => {
        const now = request.result as Held | undefined;
        if (now && sealOf(now.values) === sealOf(values)) all.put({ ...now, values: again });
      };
    });
  }
}
