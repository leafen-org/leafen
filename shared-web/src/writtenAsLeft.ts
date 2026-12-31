// What a page puts on this device the moment it is left (writtenAtOnce.ts) goes in a database of its own, with nothing
// else ever under way in it. In the one the writing is kept in (writtenHere.ts) it waited behind whatever the page had
// just begun there, a change of the same thing often, and could only end that first: Safari's engine does the first a
// tab being closed asked of its databases, and no more, and what was typed last was in neither. What is put here is
// taken into the writing before any of that is next read or changed: it is later than what is there of the same entry.
import type { LetGo } from "./changesLetGo";
import { asideOf, leftNone } from "./keptAside";
import { cutOff, freesStores } from "./storesFreed";

export const LEFT_DATABASE = "leafen-written-as-left";
export const LEFT_STORE = "left";
/** The marks of what was taken in last, kept beside the writing: two pages that both found it take it in once. */
export const TAKEN = "leafen-taken-as-left";
export const mostTaken = 64;
/**
 * Beside an entry of the writing put in its place with no stop here (writtenAtOnce.ts), its key after this: the mark of
 * what was put, which says that it, and all that was put with it, got there.
 */
export const AMONG = "leafen-put-among:";
/**
 * One thing put here: the key its entry has among the writing, a mark of its own, and what is kept, none where the entry
 * is to go. In the quick place, `without` is what it is instead where the database hasn't what was put there with it: a
 * tab being closed goes before something large is on the disk.
 */
export type Left = { key: string; mark: string; value?: unknown; without?: unknown };

/**
 * Where it is put too, by its key: Safari's engine finishes nothing of a database's where the page goes on to another
 * server, nor what is begun as it goes for good, and does this. Small things alone: a browser keeps a few million letters
 * so for all a server's pages.
 */
export const QUICK = "leafen:v2:left:";
const quickMost = 2_000_000;
/** Bytes as text, as the app takes them from address to address (writtenCarried.ts). */
export const BYTES = "leafen:bytes";

/** Says when something was last put here, so that a page that changes its writing often needn't ask the disk each time. */
const NEWS = "leafen:v2:written-as-left";
/**
 * How long the database is waited for as it opens: with none, what is kept beside it is read all the same. Counted once a
 * page, from when it was first asked to open: where a page was left as it was making the database, Safari's engine keeps
 * that page to go back to and answers no other's asking for as long, and each thing read would wait the whole while anew.
 */
const opensWithin = 3_000;

let database: Promise<IDBDatabase | null> | null = null;
let openingSince = 0;
export function openLeft(): Promise<IDBDatabase | null> {
  if (!database) openingSince = Date.now();
  database ??= new Promise<IDBDatabase | null>((resolve) => {
    const none = () => {
      database = null;
      resolve(null);
    };
    if (typeof indexedDB === "undefined") return resolve(null);
    try {
      const request = indexedDB.open(LEFT_DATABASE, 1);
      request.onupgradeneeded = () => void request.result.createObjectStore(LEFT_STORE);
      request.onsuccess = () => {
        const made = freesStores(request.result);
        made.onversionchange = () => (made.close(), (database = null));
        made.onclose = () => (database = null);
        resolve(made);
      };
      request.onerror = none;
    } catch {
      none();
    }
  });
  return database;
}
const opened = (): Promise<IDBDatabase | null> => {
  const opening = openLeft();
  return Promise.race([opening, new Promise<null>((none) => setTimeout(none, Math.max(0, openingSince + opensWithin - Date.now()), null))]);
};

const placeOf = ({ key, mark }: Left) => `${key}\n${mark}`;
/** When it was put here (ms). */
const putAt = ({ mark }: Left) => Number(mark.split("-")[0]);

const letters = (bytes: Uint8Array) => {
  let text = "";
  for (let at = 0; at < bytes.length; at += 32_768) text += String.fromCharCode(...bytes.subarray(at, at + 32_768));
  return btoa(text);
};
/** A thing as it is in the quick place, the bytes in its fields as text; nothing where it is too large for it. */
function quickly({ key: _, ...one }: Left): string {
  const size = Object.values(one.value ?? {}).reduce<number>((all, field) => all + (field instanceof Uint8Array ? field.length : 0), 0);
  const text = size * 1.4 > quickMost ? "" : JSON.stringify(one, (_, field: unknown) => (field instanceof Uint8Array ? { [BYTES]: letters(field), kind: "Uint8Array" } : field));
  return text.length > quickMost ? "" : text;
}
/** Puts one in the quick place; whether it is there. */
export function putQuickly(one: Left): boolean {
  const text = quickly(one);
  try {
    if (text) localStorage.setItem(QUICK + one.key, text);
    return Boolean(text);
  } catch {
    // No room: the database may have it still.
    return false;
  }
}
/** As it is where all that was put with it got there. */
const settled = ({ without: _, ...one }: Left): Left => one;
/** Puts those small enough in the quick place, or where they are to be there `alone` all of them or none; whether they all are. */
function putQuick(left: Left[], alone: boolean): boolean {
  if (alone && !left.every((one) => quickly(settled(one)))) return false;
  // All of them, one after another, none short of another.
  if (left.map((one) => putQuickly(settled(one))).every(Boolean)) return true;
  for (const one of left) if ("without" in one) putQuickly(one);
  return false;
}

/** How many times something is on its way to the disk that the quick place hasn't. */
let landing = 0;
/** Whether something put as the page is left may not be on the disk yet: too large for the quick place, it goes with a tab that goes at once. */
export const landsLate = (): boolean => landing > 0;
/** Follows these to the disk: once they are there, each in the quick place still is had do as `there` says. */
export function untilLanded(writing: IDBTransaction, left: Left[], there: (one: Left) => void): void {
  landing += 1;
  writing.addEventListener("abort", () => (landing -= 1));
  writing.addEventListener("complete", () => {
    landing -= 1;
    for (const one of left) if ("without" in one && quickUnder(one.key).some(({ key, mark }) => key === one.key && mark === one.mark)) there(one);
  });
}
/** Takes what was put in the quick place alone of an entry off there again. */
export function quickOff(key: string): void {
  try {
    localStorage.removeItem(QUICK + key);
  } catch {
    // Not there to be read either.
  }
}
/** What is in the quick place of keys that begin so. */
function quickUnder(begins: string): Left[] {
  const found: Left[] = [];
  try {
    for (const name of Object.keys(localStorage).filter((one) => one.startsWith(QUICK + begins))) {
      const one = JSON.parse(localStorage.getItem(name) ?? "null", (_, field: Record<string, string> | null) =>
        (field && typeof field === "object" && BYTES in field ? Uint8Array.from(atob(field[BYTES]), (letter) => letter.charCodeAt(0)) : field)) as Omit<Left, "key"> | null;
      if (one?.mark) found.push({ ...one, key: name.slice(QUICK.length) });
    }
  } catch {
    // What can't be read is as good as not there.
  }
  return found;
}

/** Puts these in the database in place of what is there of the same entries, in one go that waits for no answer. */
export function putBeside(into: IDBDatabase, left: Left[], durability: IDBTransactionDurability = "strict"): IDBTransaction {
  const writing = into.transaction(LEFT_STORE, "readwrite", { durability }), store = writing.objectStore(LEFT_STORE);
  for (const one of left) {
    store.delete(IDBKeyRange.bound(`${one.key}\n`, `${one.key}\n\uffff`));
    store.put(settled(one), placeOf(one));
  }
  writing.commit();
  return writing;
}
/**
 * Puts these in place of what is here of the same entries, in one go that waits for no answer: whether they are here. It
 * throws where the database doesn't take them; without one they go in the quick place alone.
 */
export function putAsLeft(into: IDBDatabase | null, left: Left[]): boolean {
  const writing = into && putBeside(into, left);
  const quick = putQuick(left, !into);
  if (writing && !quick) untilLanded(writing, left, (one) => putQuickly(settled(one)));
  sayPut(left);
  return Boolean(into) || quick;
}
/** Has every page look here again before it next reads or changes its writing. */
export function sayPut(left: Left[]): void {
  try {
    localStorage.setItem(NEWS, left.at(-1)?.mark ?? "");
  } catch {
    // Asked of the disk each time then.
  }
}
/** These, each with a mark of its own, to be put here. */
export const marked = (entries: Omit<Left, "mark">[]): Left[] =>
  entries.map(({ key, value, without }) => ({ key, mark: `${Date.now()}-${Math.random().toString(36).slice(2)}`, value, ...(without === undefined ? {} : { without }) }));

/** What changes each time something is put here by any page; undefined where that can't be told. */
function leftNews(): string | null | undefined {
  try {
    return localStorage.getItem(NEWS);
  } catch {
    return undefined;
  }
}

/** What was put here under these keys, and stands; null where that can't be told. */
async function leftUnder(keys: IDBKeyRange): Promise<Left[] | null> {
  const db = await opened();
  if (!db) return null;
  return new Promise((resolve) => {
    try {
      const reading = db.transaction(LEFT_STORE, "readonly"), asked = reading.objectStore(LEFT_STORE).getAll(keys);
      reading.oncomplete = () => resolve(asked.result as Left[]);
      reading.onabort = () => resolve(null);
    } catch {
      resolve(null);
    }
  });
}

/** Takes these off here; answers once they have gone, or couldn't. */
async function takeOff(left: Left[]): Promise<void> {
  for (const { key, mark } of left) if (quickUnder(key).some((one) => one.key === key && one.mark === mark)) localStorage.removeItem(QUICK + key);
  const db = left.length ? await opened() : null;
  if (!db) return;
  await new Promise<void>((resolve) => {
    try {
      const writing = db.transaction(LEFT_STORE, "readwrite", { durability: "strict" });
      for (const one of left) writing.objectStore(LEFT_STORE).delete(placeOf(one));
      writing.commit?.();
      writing.oncomplete = writing.onabort = () => resolve();
    } catch {
      resolve();
    }
  });
}

type Opens = () => Promise<IDBDatabase | null>;
// What was last said to be put here, as each service's of an account was last looked for.
const lookedFor = new Map<string, string | null | undefined>();
/** Takes what was put here under these keys, a service's of an account (`whose`), into the store the writing is kept in, and lets go of it. */
export async function takeInLeft(whose: string, keys: IDBKeyRange, opens: Opens, storeName: string): Promise<void> {
  const news = leftNews();
  if (news !== undefined && lookedFor.has(whose) && lookedFor.get(whose) === news) return;
  const beside = await leftUnder(keys), quick = quickUnder(`${whose}:`);
  // What was put in both is one, and in the database it has all with it that was put with it; of the same entry the later
  // is put in after the other.
  const left = [...(beside ?? []), ...quick.filter(({ mark }) => !beside?.some((one) => one.mark === mark))].sort((one, other) => putAt(one) - putAt(other));
  if (left.length && !(await takenIn(left, opens, storeName))) return;
  if (beside) lookedFor.set(whose, news);
  await takeOff(left);
}

/** Puts them in their places among the writing: whether they are there. */
async function takenIn(left: Left[], opens: Opens, storeName: string): Promise<boolean> {
  const db = await opens();
  if (!db) return false;
  return new Promise((resolve) => {
    try {
      const transaction = db.transaction(storeName, "readwrite", { durability: "strict" });
      const store = transaction.objectStore(storeName);
      const among = left.map((one) => ("without" in one ? (store.get(AMONG + one.key) as IDBRequest<string | undefined>) : null)), before = store.get(TAKEN);
      transaction.oncomplete = () => resolve(true);
      transaction.onabort = () => resolve(cutOff(transaction) && takenIn(left, opens, storeName));
      before.onsuccess = () => {
        // Another page found it too, took it in, and may have changed it since.
        const taken = (before.result ?? []) as string[], fresh = left.filter(({ mark }) => !taken.includes(mark));
        // One after another, as two may be of the same entry.
        const put = ([one, ...others]: Left[]): void => {
          if (!one) {
            if (fresh.length) store.put([...taken, ...fresh.map(({ mark }) => mark)].slice(-mostTaken), TAKEN);
            return transaction.commit?.();
          }
          // In its place already, and changed there since maybe.
          const there = among[left.indexOf(one)]?.result === one.mark, value = "without" in one ? one.without : one.value;
          if ("without" in one) store.delete(AMONG + one.key);
          if (there) return put(others);
          if (value === undefined) {
            store.delete(one.key);
            return put(others);
          }
          const place = store.get(one.key);
          place.onsuccess = () => {
            const at = one.key.lastIndexOf(":") + 1, name = one.key.slice(0, one.key.indexOf(":"));
            const aside = asideOf(name, one.key.slice(at), place.result, value);
            if (aside) store.put(place.result, one.key.slice(0, at) + aside);
            if (leftNone(name, value)) store.delete(one.key);
            else store.put(value, one.key);
            put(others);
          };
        };
        put(fresh);
      };
    } catch {
      resolve(false);
    }
  });
}

/** Takes off what an account let go of (changesLetGo.ts), before any of it is taken in. */
export async function takeOffLeft(gone: LetGo[], under: (user: string) => IDBKeyRange[]): Promise<void> {
  for (const { user, upTo } of gone) {
    for (const keys of under(user)) await takeOff([...((await leftUnder(keys)) ?? []), ...quickUnder(String(keys.lower))].filter((one) => putAt(one) <= upTo));
  }
}
