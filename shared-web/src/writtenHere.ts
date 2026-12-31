// What a person writes that a service keeps on this device until its server has it — the messenger's words in a box
// the server didn't take, the cells of a workbook entered while another is still being typed in, an editor's save too
// large to go on past its page while it goes, what an editor couldn't save in a file the person can no longer reach till
// its copy is made, what was typed while an editor opened its file: one value an account and a service, an entry in it
// for each thing not sent yet — or, of what holds a file's bytes, a key an entry (byEntry). In IndexedDB, not localStorage: Chrome writes localStorage
// to the disk a while after it is set — a minute and more once a page has set it a few times — and what was set
// meanwhile went with a browser killed half a minute later; a change here is on the disk once it is told done, as the
// pages' typing is (web/src/lib/typedDrafts.ts). What an earlier version kept in localStorage is taken in once (carry).
// What goes with a sign-out, and what is counted before one, is keptByServices.ts. What else must outlast a browser
// killed the moment after — the sign-ins it holds, the names the office's editors lock files by, the first run's
// presses the server hasn't had — is kept here the same way, beside the writing and apart from it (readKept, changeKept).
// The disk answers in a few milliseconds, but at times it keeps a page waiting for seconds — a page opened while the one
// before it was still making the database — and at times for good, a browser answering no opening of it at all. What
// waits for it waits a while only (within): past that a read answers as where nothing is kept, and a change as not on
// the disk, while the change goes on and is on the disk once the disk answers.

import { changesWent } from "./changesLetGo";
import { cutOff, freesStores } from "./storesFreed";
import { takeInLeft } from "./writtenAsLeft";
import { takeOffLetGo } from "./writtenLetGo";

export const DATABASE = "leafen-written-here";
export const STORE = "written";

/** The services' names for what they keep here. */
export const writtenNames = [
  "leafen-messenger-offline-drafts", "leafen-messenger-unanswered-sends", "leafen-messenger-begun-uploads", "leafen-messenger-words-left",
  "leafen-office-entered-cells", "leafen-office-unsent-saves", "leafen-office-unsent-copies", "leafen-office-typed-ahead",
  "leafen-office-cells-left-out", "leafen-drive-words-left",
] as const;
export type WrittenName = (typeof writtenNames)[number];

/** An account's entries of one service, each by its own name (a conversation, a file). */
export type Written<T> = Record<string, T>;

const keyOf = (name: WrittenName, userId: string) => `${name}:${userId}`;

/**
 * The writing whose entries each hold a file's bytes — an editor's save, a copy waiting to be made —, or are put on the
 * device as their page goes (writtenAtOnce.ts), kept an entry a key (`<name>:<account>:<entry>`): a change to one reads
 * and writes that one alone, and a change of the small writing beside them waits for no more. What an earlier version
 * kept of them as one value is taken into its entries by the next change, and read beside them till then.
 */
const byEntry: ReadonlySet<WrittenName> = new Set<WrittenName>(["leafen-office-entered-cells", "leafen-office-unsent-saves", "leafen-office-unsent-copies", "leafen-office-typed-ahead"]);
export const entryKey = (name: WrittenName, userId: string, entry: string) => `${keyOf(name, userId)}:${entry}`;
const entriesOfKey = (name: WrittenName, userId: string) => IDBKeyRange.bound(`${keyOf(name, userId)}:`, `${keyOf(name, userId)};`, false, true);

let database: Promise<IDBDatabase | null> | null = null;

// How long what is asked of the disk is waited for: a box keeps nothing as a draft, an editor takes no file to edit,
// the first run reads no steps, a sign-out isn't done, until the disk answers. A page waits that while once, counted
// from when it first asked to open the database: past it, with the database not open yet, what is asked waits a moment
// only — or each thing a page does in turn would wait the whole while again — till it opens. So does the tab's next
// page for a while, as a database that kept one page waiting keeps the next one too: a sign-out goes on from a service's
// page to the sign-out's own, and having waited the whole while on one, it isn't waited again on the other.
const WAITS_MS = 5_000;
const WAITED_ALREADY_MS = 60;
const WAITED_OUT = "leafen:v2:disk-waited-out";
const WAITED_OUT_FOR_MS = 30_000;
let keptWaiting = waitedOutBefore();
let opening = false;
let openingSince = 0;

/** Whether a page of this tab waited the whole while for the database lately, the database not open since. */
function waitedOutBefore(): boolean {
  try {
    return Math.abs(Date.now() - Number(sessionStorage.getItem(WAITED_OUT) ?? 0)) < WAITED_OUT_FOR_MS;
  } catch {
    return false;
  }
}

/** Notes that the database kept this page waiting the whole while, or (`over`) that it opened. */
function waitedOut(over = false): void {
  keptWaiting = !over;
  try {
    if (over) sessionStorage.removeItem(WAITED_OUT);
    else sessionStorage.setItem(WAITED_OUT, `${Date.now()}`);
  } catch {
    // A tab that keeps nothing waits the whole while on its next page.
  }
}

/** How long what is asked of the disk now is waited for: what is left of the page's while, or a moment once it ran out. */
export function diskWaitsFor(): number {
  if (keptWaiting) return WAITED_ALREADY_MS;
  return opening ? Math.max(WAITED_ALREADY_MS, WAITS_MS - Math.abs(Date.now() - openingSince)) : WAITS_MS;
}

/** What `answer` comes to within the wait, or `otherwise` past it. */
function within<T>(answer: Promise<T>, otherwise: T): Promise<T> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const past = new Promise<T>((done) => {
    timer = setTimeout(() => {
      if (opening) waitedOut();
      done(otherwise);
    }, diskWaitsFor());
  });
  return Promise.race([answer, past]).finally(() => clearTimeout(timer));
}

/** The database, opened once a page; null where this browser keeps nothing (then nothing is kept, as before). */
export function open(): Promise<IDBDatabase | null> {
  database ??= new Promise<IDBDatabase | null>((opened) => {
    const resolve = (made: IDBDatabase | null) => {
      opening = false;
      waitedOut(true);
      opened(made);
    };
    if (typeof indexedDB === "undefined") return resolve(null);
    opening = true;
    openingSince = Date.now();
    let request: IDBOpenDBRequest;
    try {
      request = indexedDB.open(DATABASE, 1);
    } catch {
      return resolve(null);
    }
    request.onupgradeneeded = () => {
      if (!request.result.objectStoreNames.contains(STORE)) request.result.createObjectStore(STORE);
    };
    request.onsuccess = () => {
      const made = freesStores(request.result);
      // Another tab's newer version, or the browser closing it: opened again when next needed.
      made.onversionchange = () => {
        made.close();
        database = null;
      };
      made.onclose = () => {
        database = null;
      };
      // Where that fails nothing here is read, nor sent.
      takeOffLetGo(made, STORE, (user) => writtenNames.flatMap((name) => [keyOf(name, user), entriesOfKey(name, user)])).then(() => resolve(made), () => {
        database = null;
        made.close();
        resolve(null);
      });
    };
    request.onerror = () => {
      database = null;
      resolve(null);
    };
  });
  return database;
}

const entriesOf = <T>(value: unknown): Written<T> => (value && typeof value === "object" && !Array.isArray(value) ? (value as Written<T>) : {});

const parsed = (text: string | null): unknown => {
  try {
    return text === null ? null : JSON.parse(text);
  } catch {
    return null;
  }
};

/**
 * What an earlier version kept of a service's entries in localStorage, by the keys it kept them under: the messenger's
 * words all under the account, a workbook's cells under the account and the file; of the others, none.
 */
function keptBefore(name: WrittenName, userId: string): { key: string; entries: Written<unknown> }[] {
  const found: { key: string; entries: Written<unknown> }[] = [];
  try {
    if (name === "leafen-messenger-offline-drafts") {
      const key = keyOf(name, userId);
      const text = localStorage.getItem(key);
      if (text !== null) found.push({ key, entries: entriesOf(parsed(text)) });
    } else if (name === "leafen-office-entered-cells") {
      const under = `leafen:office:entered:${userId}:`;
      for (let at = 0; at < localStorage.length; at++) {
        const key = localStorage.key(at);
        const kept = key?.startsWith(under) ? parsed(localStorage.getItem(key)) : null;
        if (key?.startsWith(under)) found.push({ key, entries: kept ? { [key.slice(under.length)]: kept } : {} });
      }
    }
  } catch {
    // A browser that keeps nothing there has nothing to take.
  }
  return found;
}

/** Takes off what an earlier version kept so of an account, which let go of it (changesLetGo.ts). */
export const forgetKeptBefore = (userId: string): void => writtenNames.forEach((name) => keptBefore(name, userId).forEach(({ key }) => localStorage.removeItem(key)));

// Taken in here once a page, before the service's entries are first read or changed: an entry kept here stands where
// both have one, and what was there goes only once the change is on the disk — where it can't be, it stays there.
const carried = new Map<string, Promise<void>>();
function carry(name: WrittenName, userId: string): Promise<void> {
  const key = keyOf(name, userId);
  let done = carried.get(key);
  if (!done) {
    done = (async () => {
      const before = keptBefore(name, userId);
      if (!before.length) return;
      const kept = await change(key, (entries) => {
        for (const { entries: old } of before) for (const [entry, value] of Object.entries(old)) if (!(entry in entries)) entries[entry] = value;
      });
      if (!kept) return;
      for (const { key: there } of before) {
        try {
          localStorage.removeItem(there);
        } catch {
          // It stays, and is taken again (an entry here standing).
        }
      }
    })();
    carried.set(key, done);
  }
  // What a page put beside the writing as it was left (writtenAsLeft.ts) is, each time.
  return byEntry.has(name) ? done.then(() => takeInLeft(key, entriesOfKey(name, userId), open, STORE)) : done;
}

/** What an account keeps here of a service, entry by entry; none where nothing could be read, nor read in time. */
export async function readWritten<T>(name: WrittenName, userId: string): Promise<Written<T>> {
  return (await readWrittenAnswered<T>(name, userId, null)) ?? {};
}

/**
 * Those named that an account keeps here of a service (all of them for null), undefined where they couldn't be read, nor
 * in time: what is here is unknown then, not none, and nothing is to be put in its place as if there were none.
 */
export function readWrittenAnswered<T>(name: WrittenName, userId: string, entries: string[] | null): Promise<Written<T> | undefined> {
  return within(carry(name, userId).then(() => (byEntry.has(name) ? readEntries<T>(name, userId, entries) : read<T>(keyOf(name, userId)))), undefined);
}

/** One entry an account keeps here of a service, undefined where there is none or it couldn't be read in time. */
export const readWrittenEntry = async <T>(name: WrittenName, userId: string, entry: string): Promise<T | undefined> =>
  (await readWrittenAnswered<T>(name, userId, [entry]))?.[entry];

/** The names of the entries an account keeps here of a service, none of them read; none where they couldn't be read in time. */
export async function writtenEntries(name: WrittenName, userId: string): Promise<string[]> {
  if (!byEntry.has(name)) return Object.keys(await readWritten(name, userId));
  return (await within(carry(name, userId).then(() => entryNames(name, userId)), null)) ?? [];
}

/** What is read with no database open: none where this browser has no such thing, else unknown. */
const unopened = () => (typeof indexedDB === "undefined" ? {} : undefined);

async function entryNames(name: WrittenName, userId: string): Promise<string[] | null> {
  const db = await open();
  if (!db) return unopened() ? [] : null;
  const under = `${keyOf(name, userId)}:`;
  return new Promise((resolve) => {
    try {
      const reading = db.transaction(STORE, "readonly"), store = reading.objectStore(STORE);
      const keys = store.getAllKeys(entriesOfKey(name, userId));
      const before = store.get(keyOf(name, userId));
      before.onsuccess = () => {
        const own = keys.result.map((key) => String(key).slice(under.length));
        resolve([...new Set([...own, ...Object.keys(entriesOf(before.result))])]);
      };
      reading.onabort = () => resolve(cutOff(reading) ? entryNames(name, userId) : null);
    } catch {
      resolve(null);
    }
  });
}

/** Of writing kept an entry a key, those named (all of them for null), what an earlier version kept as one value beside them. */
async function readEntries<T>(name: WrittenName, userId: string, entries: string[] | null): Promise<Written<T> | undefined> {
  const db = await open();
  if (!db) return unopened();
  const under = `${keyOf(name, userId)}:`;
  return new Promise((resolve) => {
    try {
      const reading = db.transaction(STORE, "readonly"), store = reading.objectStore(STORE);
      const own = entries ? entries.map((entry) => store.get(entryKey(name, userId, entry))) : [store.getAll(entriesOfKey(name, userId))];
      const keys = entries ? null : store.getAllKeys(entriesOfKey(name, userId));
      const before = store.get(keyOf(name, userId));
      // A transaction's requests are answered in the order they were made: this one last.
      before.onsuccess = () => {
        const earlier = entriesOf<T>(before.result);
        const found: Written<T> = {};
        if (entries) {
          entries.forEach((entry, at) => {
            if (own[at].result !== undefined) found[entry] = own[at].result as T;
            else if (entry in earlier) found[entry] = earlier[entry];
          });
        } else {
          Object.assign(found, earlier);
          keys?.result.forEach((key, at) => (found[String(key).slice(under.length)] = (own[0].result as T[])[at]));
        }
        resolve(found);
      };
      reading.onabort = () => resolve(cutOff(reading) ? readEntries(name, userId, entries) : undefined);
    } catch {
      resolve(undefined);
    }
  });
}

async function read<T>(key: string): Promise<Written<T> | undefined> {
  const db = await open();
  if (!db) return unopened();
  return new Promise((resolve) => {
    try {
      const transaction = db.transaction(STORE, "readonly"), reading = transaction.objectStore(STORE).get(key);
      reading.onsuccess = () => resolve(entriesOf<T>(reading.result));
      transaction.onabort = () => resolve(cutOff(transaction) ? read(key) : undefined);
    } catch {
      resolve(undefined);
    }
  });
}

/**
 * Changes an account's entries of a service: `changing` changes them in place, as read and written in one go whichever
 * tab changes them (a tab's change never writes over another's made meanwhile), and changes asked one after another are
 * made in that order. Answers once the change is on the disk — false where it couldn't be kept (no room, no storage),
 * or isn't yet within the wait.
 */
export function changeWritten<T>(name: WrittenName, userId: string, changing: (entries: Written<T>) => void): Promise<boolean> {
  const changed = carry(name, userId).then(() => (byEntry.has(name) ? changeEntries(name, userId, null, changing) : change(keyOf(name, userId), changing)));
  return within(changed, false);
}

/**
 * Changes some of an account's entries of a service, as changeWritten changes them all: `changing` is given those named
 * that are kept, and what it leaves of them is kept, with any it adds; an entry is written where it was given anew
 * (`entries[name] = …`), each read frozen. Of writing kept an entry a key, the others are neither read nor written.
 */
export function changeWrittenEntries<T>(name: WrittenName, userId: string, entries: string[], changing: (entries: Written<T>) => void): Promise<boolean> {
  return within(carry(name, userId).then(() => byEntry.has(name) ? changeEntries(name, userId, entries, changing) : change(keyOf(name, userId), (all: Written<T>) => {
    const some: Written<T> = {};
    for (const entry of entries) if (entry in all) some[entry] = all[entry];
    changing(some);
    for (const entry of entries) if (!(entry in some)) delete all[entry];
    Object.assign(all, some);
  })), false);
}

/**
 * Changes writing kept an entry a key, the entries named or all of them (null), in one transaction: first what an
 * earlier version kept as one value, each of its entries not on a key of its own yet put on one. Changes asked one
 * after another are made in that order, as the database makes its transactions on one store.
 */
async function changeEntries<T>(name: WrittenName, userId: string, entries: string[] | null, changing: (entries: Written<T>) => void): Promise<boolean> {
  const db = await open();
  if (!db) return false;
  const under = `${keyOf(name, userId)}:`;
  return new Promise((resolve) => {
    try {
      const transaction = db.transaction(STORE, "readwrite", { durability: "strict" });
      const store = transaction.objectStore(STORE);
      transaction.oncomplete = () => resolve(true);
      transaction.onabort = () => resolve(cutOff(transaction) && changeEntries(name, userId, entries, changing));
      // The entries asked for, changed: each written where it is given anew, and gone where it is taken away.
      const change = () => {
        const own = entries ? entries.map((entry) => store.get(entryKey(name, userId, entry))) : [store.getAll(entriesOfKey(name, userId))];
        const keys = entries ? null : store.getAllKeys(entriesOfKey(name, userId));
        const made = () => {
          const read: Written<T> = {};
          if (entries) entries.forEach((entry, at) => own[at].result !== undefined && (read[entry] = own[at].result as T));
          else keys?.result.forEach((key, at) => (read[String(key).slice(under.length)] = (own[0].result as T[])[at]));
          // Read frozen: one changed in place would not be written, so it can't be.
          for (const value of Object.values(read)) if (Object.getPrototypeOf(value) === Object.prototype) Object.freeze(value);
          const changed: Written<T> = { ...read };
          changing(changed);
          for (const entry of Object.keys(read)) if (!(entry in changed)) store.delete(entryKey(name, userId, entry));
          for (const [entry, value] of Object.entries(changed)) if (value !== read[entry]) store.put(value, entryKey(name, userId, entry));
          transaction.commit?.();
        };
        const last = keys ?? own.at(-1);
        if (last) last.onsuccess = made;
        else made();
      };
      const before = store.get(keyOf(name, userId));
      before.onsuccess = () => {
        if (before.result === undefined) return change();
        const earlier = Object.entries(entriesOf<T>(before.result));
        const there = earlier.map(([entry]) => store.getKey(entryKey(name, userId, entry)));
        const taken = () => {
          earlier.forEach(([entry, value], at) => there[at].result === undefined && store.put(value, entryKey(name, userId, entry)));
          store.delete(keyOf(name, userId));
          change();
        };
        const last = there.at(-1);
        if (last) last.onsuccess = taken;
        else taken();
      };
    } catch {
      resolve(false);
    }
  });
}

/**
 * What else is kept here, each under its name and a scope of its own — the sign-ins a browser holds on a server
 * (signInsOnDisk.ts) under its storage name, the office's lock names and comparisons waiting for the browser, the
 * first run's presses the server hasn't had yet (web firstRunUnsent.ts) —: read and changed as the writing is, a change
 * answered once it is on the disk; not counted with the writing, nor forgotten with it at a sign-out.
 */
export type KeptName = "leafen-sign-ins" | "leafen-office-lock-names" | "leafen-office-comparisons" | "leafen-first-run-unsent";

export async function readKept<T>(name: KeptName, scope: string): Promise<Written<T>> {
  return (await readKeptAnswered<T>(name, scope)) ?? {};
}

/**
 * What is kept under a name and scope as readKept reads it, but undefined where the disk didn't answer within the wait:
 * what it holds is unknown then, not none, and nothing is to be written over it as if it were. With `whole`, whenever
 * it answers.
 */
export function readKeptAnswered<T>(name: KeptName, scope: string, whole = false): Promise<Written<T> | undefined> {
  const reading = read<T>(`${name}:${scope}`);
  return whole ? reading : within<Written<T> | undefined>(reading, undefined);
}

export function changeKept<T>(name: KeptName, scope: string, changing: (entries: Written<T>) => void): Promise<boolean> {
  return within(change(`${name}:${scope}`, changing), false);
}

// What is written a key at a time is kept a key at a time, never put off: a browser killed the moment after a key has
// it. A change asked while one of the same entries is being written goes in the next write, as soon as that one is
// done, together with the others asked meanwhile — one write for them all, not one each queued behind the other.
type Change = (entries: Written<unknown>) => void;
const writing = new Map<string, Promise<boolean>>();
const following = new Map<string, { changes: Change[]; done: Promise<boolean> }>();

function change<T>(key: string, changing: (entries: Written<T>) => void): Promise<boolean> {
  const waiting = following.get(key);
  if (waiting) {
    waiting.changes.push(changing as Change);
    return waiting.done;
  }
  const before = writing.get(key);
  if (!before) return start(key, [changing as Change]);
  const changes = [changing as Change];
  const done = before.then(() => {
    following.delete(key);
    return start(key, changes);
  });
  following.set(key, { changes, done });
  return done;
}

function start(key: string, changes: Change[]): Promise<boolean> {
  const done: Promise<boolean> = write(key, changes).finally(() => {
    if (writing.get(key) === done) writing.delete(key);
  });
  writing.set(key, done);
  return done;
}

/** Makes the changes, in the order asked, in one transaction: whether it is on the disk now. */
async function write(key: string, changes: Change[]): Promise<boolean> {
  const db = await open();
  if (!db) return false;
  return new Promise((resolve) => {
    try {
      const transaction = db.transaction(STORE, "readwrite", { durability: "strict" });
      const store = transaction.objectStore(STORE);
      const reading = store.get(key);
      reading.onsuccess = () => {
        const entries = entriesOf<unknown>(reading.result);
        for (const changing of changes) changing(entries);
        if (Object.keys(entries).length) store.put(entries, key);
        else store.delete(key);
        // Said to be all, it is written though the page goes before it hears so.
        transaction.commit?.();
      };
      transaction.oncomplete = () => resolve(true);
      transaction.onabort = () => resolve(cutOff(transaction) && write(key, changes));
    } catch {
      resolve(false);
    }
  });
}

/**
 * How many things an account's writing waits here, by what they are: counted by their names, none of them read. It
 * rejects where they couldn't be read within the wait: what waits is unknown then, never none.
 */
export async function writtenWaiting(userId: string): Promise<{ name: WrittenName; waiting: number }[]> {
  const names = (name: WrittenName) => carry(name, userId).then(() => (byEntry.has(name) ? entryNames(name, userId) : read(keyOf(name, userId)).then((all) => all && Object.keys(all))));
  const all = await Promise.all(writtenNames.map((name) => within<string[] | null | undefined>(names(name), null)));
  if (all.some((one) => !one)) throw new Error("What waits on this device to be sent couldn't be read in time.");
  return writtenNames.map((name, at) => ({ name, waiting: all[at]?.length ?? 0 }));
}

/** Forgets all an account's writing kept here, of every service: whether it has gone, or not yet within the wait. */
export async function forgetWritten(userId: string): Promise<boolean> {
  const gone = await Promise.all(writtenNames.map((name) => (byEntry.has(name) ? within(carry(name, userId).then(() => forgetEntries(name, userId)), false) : changeWritten(name, userId, (entries) => {
    for (const entry of Object.keys(entries)) delete entries[entry];
  }))));
  const all = typeof indexedDB === "undefined" || gone.every(Boolean);
  if (all) changesWent("written", userId);
  return all;
}

/** Forgets writing kept an entry a key, none of it read: its keys, and what an earlier version kept as one value. */
async function forgetEntries(name: WrittenName, userId: string): Promise<boolean> {
  const db = await open();
  if (!db) return false;
  return new Promise((resolve) => {
    try {
      const transaction = db.transaction(STORE, "readwrite", { durability: "strict" });
      const store = transaction.objectStore(STORE);
      store.delete(entriesOfKey(name, userId));
      store.delete(keyOf(name, userId));
      transaction.commit?.();
      transaction.oncomplete = () => resolve(true);
      transaction.onabort = () => resolve(false);
    } catch {
      resolve(false);
    }
  });
}
