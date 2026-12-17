// What a person writes that a service keeps on this device until its server has it — the messenger's words in a box
// the server didn't take, the cells of a workbook entered while another is still being typed in, an editor's save too
// large to go on past its page while it goes, what an editor couldn't save in a file the person can no longer reach till
// its copy is made: one value an account and a service, an entry in it
// for each thing not sent yet. In IndexedDB, not localStorage: Chrome writes localStorage
// to the disk a while after it is set — a minute and more once a page has set it a few times — and what was set
// meanwhile went with a browser killed half a minute later; a change here is on the disk once it is told done, as the
// pages' typing is (web/src/lib/typedDrafts.ts). What an earlier version kept in localStorage is taken in once (carry).
// What goes with a sign-out, and what is counted before one, is keptByServices.ts. What else must outlast a browser
// killed the moment after — the sign-ins it holds, the names the office's editors lock files by, the first run's
// presses the server hasn't had — is kept here the same way, beside the writing and apart from it (readKept, changeKept).

const DATABASE = "leafen-written-here";
const STORE = "written";

/** The services' names for what they keep here. */
export const writtenNames = [
  "leafen-messenger-offline-drafts", "leafen-office-entered-cells", "leafen-office-unsent-saves", "leafen-office-unsent-copies",
] as const;
export type WrittenName = (typeof writtenNames)[number];

/** An account's entries of one service, each by its own name (a conversation, a file). */
export type Written<T> = Record<string, T>;

const keyOf = (name: WrittenName, userId: string) => `${name}:${userId}`;

let database: Promise<IDBDatabase | null> | null = null;

/** The database, opened once a page; null where this browser keeps nothing (then nothing is kept, as before). */
function open(): Promise<IDBDatabase | null> {
  database ??= new Promise<IDBDatabase | null>((resolve) => {
    if (typeof indexedDB === "undefined") return resolve(null);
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
      const made = request.result;
      // Another tab's newer version, or the browser closing it: opened again when next needed.
      made.onversionchange = () => {
        made.close();
        database = null;
      };
      made.onclose = () => {
        database = null;
      };
      resolve(made);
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
  return done;
}

/** What an account keeps here of a service, entry by entry; none where nothing could be read. */
export async function readWritten<T>(name: WrittenName, userId: string): Promise<Written<T>> {
  await carry(name, userId);
  return read<T>(keyOf(name, userId));
}

async function read<T>(key: string): Promise<Written<T>> {
  const db = await open();
  if (!db) return {};
  return new Promise((resolve) => {
    try {
      const reading = db.transaction(STORE, "readonly").objectStore(STORE).get(key);
      reading.onsuccess = () => resolve(entriesOf<T>(reading.result));
      reading.onerror = () => resolve({});
    } catch {
      resolve({});
    }
  });
}

/**
 * Changes an account's entries of a service: `changing` changes them in place, as read and written in one go whichever
 * tab changes them (a tab's change never writes over another's made meanwhile), and changes asked one after another are
 * made in that order. Answers once the change is on the disk — false where it couldn't be kept (no room, no storage).
 */
export async function changeWritten<T>(name: WrittenName, userId: string, changing: (entries: Written<T>) => void): Promise<boolean> {
  await carry(name, userId);
  return change(keyOf(name, userId), changing);
}

/**
 * What else is kept here, each under its name and a scope of its own — the sign-ins a browser holds on a server
 * (signInsOnDisk.ts) under its storage name, the office's lock names and comparisons waiting for the browser, the
 * first run's presses the server hasn't had yet (web firstRunUnsent.ts) —: read and changed as the writing is, a change
 * answered once it is on the disk; not counted with the writing, nor forgotten with it at a sign-out.
 */
export type KeptName = "leafen-sign-ins" | "leafen-office-lock-names" | "leafen-office-comparisons" | "leafen-first-run-unsent";

export async function readKept<T>(name: KeptName, scope: string): Promise<Written<T>> {
  return read<T>(`${name}:${scope}`);
}

export function changeKept<T>(name: KeptName, scope: string, changing: (entries: Written<T>) => void): Promise<boolean> {
  return change(`${name}:${scope}`, changing);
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
      };
      transaction.oncomplete = () => resolve(true);
      transaction.onerror = () => resolve(false);
      transaction.onabort = () => resolve(false);
    } catch {
      resolve(false);
    }
  });
}

/** How many things an account's writing waits here, of every service. */
export async function writtenWaiting(userId: string): Promise<number> {
  const all = await Promise.all(writtenNames.map((name) => readWritten(name, userId)));
  return all.reduce((waiting, entries) => waiting + Object.keys(entries).length, 0);
}

/** Forgets all an account's writing kept here, of every service. */
export async function forgetWritten(userId: string): Promise<void> {
  await Promise.all(writtenNames.map((name) => changeWritten(name, userId, (entries) => {
    for (const entry of Object.keys(entries)) delete entries[entry];
  })));
}
