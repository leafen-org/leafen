import { serverScopedName } from "./serverOrigin";

// A change written down as its page goes (nativePageMutationLeaving.ts),
// and the page's own text written down so (pageTextLeaving.ts), lies in
// localStorage, which the page writes at once and the browser keeps whatever
// becomes of the page, but which holds some five million characters for the
// whole site (2026-12-06: 30,000 lines pasted and their tab closed at once,
// 18,000 of them were written down and the other 12,000 went with the tab).
// What there is no room for is put in IndexedDB instead, in pieces: written
// as a page goes, a value larger than about 64 KiB is handed to the browser
// as a file of its own, which it didn't finish before the page was gone
// (none of a 5.7-million-character change was kept), while the same change
// in pieces of 30,000 characters was kept whole, and 22 million too
// (Chrome). The database is opened as the page's changes start to be kept
// (leavingOverflow): as the page goes there is no time to open it.

const STORE = "pieces";
// Characters a piece holds: under 64 KiB as two bytes each.
const PIECE = 16_000;

export interface LeavingOverflow {
  /** Puts `text` under `id` now, in pieces, before anything is awaited; whether it could (the database open here). */
  write(id: string, text: string): boolean;
  /** The text under `id`, or null when it isn't there whole; throws when it can't be read now. */
  read(id: string): Promise<string | null>;
  drop(id: string): void;
  clear(): void;
}

function answer<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error ?? new Error("The overflow store could not be read."));
  });
}

const opened = new Map<string, LeavingOverflow>();

/** An account's overflow on this device, opened the first time it is asked for. */
export function leavingOverflow(userId: string): LeavingOverflow {
  const name = serverScopedName(`leafen-leaving:${userId}`);
  let overflow = opened.get(name);
  if (!overflow) {
    overflow = createLeavingOverflow(name);
    opened.set(name, overflow);
  }
  return overflow;
}

function createLeavingOverflow(name: string): LeavingOverflow {
  let database: IDBDatabase | null = null;
  let opening: Promise<IDBDatabase | null> | null = null;
  const open = () => opening ??= new Promise<IDBDatabase | null>((resolve) => {
    if (typeof indexedDB === "undefined") return resolve(null);
    let request: IDBOpenDBRequest;
    try {
      request = indexedDB.open(name, 1);
    } catch {
      return resolve(null);
    }
    request.onupgradeneeded = () => {
      if (!request.result.objectStoreNames.contains(STORE)) request.result.createObjectStore(STORE);
    };
    request.onsuccess = () => {
      const made = request.result;
      // A newer version elsewhere, or the database deleted: opened again when next needed.
      made.onversionchange = () => {
        made.close();
        database = null;
        opening = null;
      };
      database = made;
      resolve(made);
    };
    request.onerror = () => {
      opening = null;
      resolve(null);
    };
  });
  void open();
  // A piece's key sorts by its place: the text is its pieces in key order.
  const pieceKey = (id: string, at: number) => `${id}|${String(at).padStart(6, "0")}`;
  const pieces = (id: string) => IDBKeyRange.bound(`${id}|`, `${id}|￿`);
  const change = (work: (store: IDBObjectStore) => void) => {
    void open().then((made) => {
      if (!made) return;
      const transaction = made.transaction(STORE, "readwrite");
      work(transaction.objectStore(STORE));
    }).catch(() => undefined);
  };
  return {
    write(id, text) {
      if (!database) return false;
      try {
        const transaction = database.transaction(STORE, "readwrite");
        const store = transaction.objectStore(STORE);
        let count = 0;
        for (let at = 0; at < text.length; at += PIECE) store.put(text.slice(at, at + PIECE), pieceKey(id, count++));
        // How many pieces make it whole, written last.
        store.put(count, id);
        transaction.commit?.();
        return true;
      } catch {
        return false;
      }
    },
    async read(id) {
      const made = await open();
      if (!made) throw new Error("The overflow store is not open.");
      const store = made.transaction(STORE, "readonly").objectStore(STORE);
      const [count, parts] = await Promise.all([answer(store.get(id)), answer(store.getAll(pieces(id)))]);
      return typeof count === "number" && parts.length === count && parts.every((part) => typeof part === "string") ? parts.join("") : null;
    },
    drop(id) {
      change((store) => {
        store.delete(pieces(id));
        store.delete(id);
      });
    },
    clear() {
      change((store) => store.clear());
    },
  };
}
