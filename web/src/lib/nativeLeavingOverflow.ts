import { holdLeaving } from "./leavingHeld";
import { EVERY_PIECE, leavingTakenAway, type LeavingTakenAway } from "./nativeLeavingTakenAway";
import { deviceWritesLand, holdGoingFor, pageLeaving } from "./pageLeaving";
import { serverScopedName } from "./serverOrigin";
import { within } from "../../../shared-web/src/withinTime";
import { diskWaitsFor } from "../../../shared-web/src/writtenHere";

// A change written down as its page goes (nativePageMutationLeaving.ts),
// and the page's own text written down so (pageTextLeaving.ts), lies in its
// list in localStorage, which the page opening next reads whatever became of
// the page before; where the browser may finish an IndexedDB write a page
// began as it went, a copy is put here too, in pieces, the list naming it
// (copy). In the list alone, it went with a browser killed in the minute
// after its tab closed: Chrome writes localStorage to the disk a while after
// it is set — a minute and more once the site has set it many times, as a
// page in use has — and what was set meanwhile is gone, while what IndexedDB
// took stays; the name lost so, what lies here is named again a while after
// (nativeLeavingUnnamed.ts) and taken in as a tab gone left it. Here alone,
// named in the list, it went with a page reloaded at once: Chromium didn't
// finish what the page began here as it went (2026-12-18: the words typed in
// 7 of 24 new pages, each reloaded the moment they showed, were named and
// nowhere, and went). What lies here alone (a big change, as below) holds the
// tab from being left without asking till it is written whole (leavingHeld.ts),
// as the Mac or Windows app waits for it (holdGoingFor). The list also holds some five million characters for
// the whole site only (2026-12-06: 30,000 lines pasted and their tab closed
// at once, 18,000 of them were written down and the other 12,000 went with
// the tab): what it has no room for is put here alone. Written as a page
// goes, a value larger than about 64 KiB is handed to the browser as a file
// of its own, which it didn't finish before the page was gone (none of a
// 5.7-million-character change was kept), while the same change in pieces of
// 30,000 characters was kept whole, and 22 million too (Chrome). The
// database is opened as the page's changes start to be kept and as a page's
// text is first heard of (leavingOverflow): as the page goes there is no
// time to open it. WebKit stops a page's writes with the page: there nothing
// is copied here as it goes, and the Mac app waits for what is put here
// before it takes its closed tab's page away (pageLeaving.ts holdGoingFor).
//
// What is kept here is named in one of the two lists, put here in the same
// task that names it, and taken away once the list no longer names it; a page
// going before that ended writes down that it was (nativeLeavingTakenAway.ts).
// A tab killed before it landed left it lying here, named by none, which nothing
// read or took away (2026-12-08: a tab that crashed 8 s after 30,000 lines
// were pasted left 232 pieces, 3.6 million characters; a tab closed with the
// server out of reach left the only copy of 1,000 of its lines and their
// words so). What no list names, then and still a while after (another tab
// may see a piece a moment before the list that names it), is named again
// as a tab gone left it (nativeLeavingUnnamed.ts).

const STORE = "pieces";
// Characters a piece holds: under 64 KiB as two bytes each.
const PIECE = 16_000;
// How long what no list names is looked at again before it counts as named by none.
const UNNAMED_SETTLES_MS = 10_000;

/** The list of a page's changes written down as it went (nativePageMutationLeaving.ts), naming what lies here. */
export const leavingChangesListName = (userId: string) => serverScopedName(`leafen:leaving-page-changes:${userId}`);
/** The list of a page's text written down as it went (pageTextLeaving.ts), naming what lies here. */
export const leavingTextListName = (userId: string) => serverScopedName(`leafen:leaving-page-text:${userId}`);

// Whether a copy of what a page writes down as it goes is put here too: where the browser may finish an IndexedDB write
// a page began as it went — Chromium's (Chrome, Edge, Android's and the Windows app's web views). WebKit (Safari, the
// Mac app, every browser on an iPhone) stops it with the page.
const copiedPastList = () => typeof navigator !== "undefined" && /(Chrome|Chromium)\//u.test(navigator.userAgent);

export interface LeavingOverflow {
  /**
   * Puts `text` under `id` now, in pieces, before anything is awaited, alone: leaving the tab asks first till it is
   * written or dropped; whether it could (the database open here).
   */
  write(id: string, text: string): boolean;
  /**
   * Puts a copy of what a list holds under `id` too, as `write` does but holding nothing: while the page stays, or as
   * it goes where the browser may finish that; whether it did.
   */
  copy(id: string, text: string): boolean;
  /** The text under `id`, or null when it isn't there whole; throws when it can't be read now. */
  read(id: string): Promise<string | null>;
  drop(id: string): void;
  clear(): void;
  /** The ids of what lies here that neither list names, now and a while after. */
  unnamedAWhile(): Promise<string[]>;
  /** Whether a list names `id` now; true when one can't be read. */
  named(id: string): boolean;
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
    overflow = createLeavingOverflow(name, [leavingChangesListName(userId), leavingTextListName(userId)], leavingTakenAway(userId));
    opened.set(name, overflow);
  }
  return overflow;
}

function createLeavingOverflow(name: string, lists: readonly string[], takenAway: LeavingTakenAway): LeavingOverflow {
  let database: IDBDatabase | null = null;
  let opening: Promise<IDBDatabase | null> | null = null;
  const opens = () => opening ??= new Promise<IDBDatabase | null>((resolve) => {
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
      // Closed by the browser (a tab long in the back, the site's data cleared), it is opened again at once: as the page goes there is no time to.
      made.onclose = () => {
        database = null;
        opening = null;
        void opens();
      };
      database = made;
      resolve(made);
    };
    request.onerror = () => {
      opening = null;
      resolve(null);
    };
  });
  void opens();
  // One the browser doesn't open in time is read as one that isn't there now, and is used once it opens.
  const open = () => within(opens(), diskWaitsFor(), "What was written down as a page went couldn't be read in time.").catch(() => null);
  // A piece's key sorts by its place: the text is its pieces in key order.
  const pieceKey = (id: string, at: number) => `${id}|${String(at).padStart(6, "0")}`;
  const pieces = (id: string) => IDBKeyRange.bound(`${id}|`, `${id}|￿`);
  const removeFrom = (store: IDBObjectStore, ids: readonly string[]) => {
    if (ids.includes(EVERY_PIECE)) return void store.clear();
    for (const id of ids) {
      store.delete(pieces(id));
      store.delete(id);
    }
  };
  // Takes these away, in the order asked among what is written here: at once where the database is open, as `put`
  // writes. Till that has ended they are written down as going should the page go first.
  const takeAway = (ids: readonly string[]) => {
    if (!ids.length) return;
    takenAway.begun(ids);
    const remove = (made: IDBDatabase) => {
      const transaction = made.transaction(STORE, "readwrite");
      transaction.addEventListener("complete", () => takenAway.ended(ids), { once: true });
      removeFrom(transaction.objectStore(STORE), ids);
      transaction.commit?.();
    };
    try {
      if (database) return remove(database);
    } catch {
      // Closing just now: opened again.
    }
    void open().then((made) => { if (made) remove(made); }).catch(() => undefined);
  };
  // Looked for as a list writes it (JSON), anywhere in it, which only ever counts more as named.
  const named = (id: string) => {
    try {
      return lists.some((list) => (localStorage.getItem(list) ?? "").includes(JSON.stringify(id).slice(1, -1)));
    } catch {
      return true;
    }
  };
  const unnamedNow = async (): Promise<string[]> => {
    const made = await open();
    if (!made) return [];
    takeAway(takenAway.leftOver());
    const keys = await answer(made.transaction(STORE, "readonly").objectStore(STORE).getAllKeys());
    return [...new Set(keys.map((key) => String(key).replace(/\|\d{6,}$/u, "")))].filter((id) => !named(id) && !takenAway.going(id));
  };
  let looking: Promise<string[]> | null = null;
  // What lies here alone, its write not ended: leaving the tab asks first meanwhile (put), till it ends or is taken away.
  const unended = new Map<string, () => void>();
  const letGo = (id: string) => {
    unended.get(id)?.();
    unended.delete(id);
  };
  const put = (id: string, text: string, alone: boolean): boolean => {
    if (!database || !deviceWritesLand()) return false;
    try {
      // What a page gone was taking away goes before anything is written, this id's older pieces with it.
      takeAway(takenAway.leftOver());
      const transaction = database.transaction(STORE, "readwrite");
      const ended = new Promise((done) => {
        for (const end of ["complete", "abort"]) transaction.addEventListener(end, done, { once: true });
      });
      holdGoingFor(ended);
      if (alone && !pageLeaving()) {
        letGo(id);
        const asking = holdLeaving();
        unended.set(id, asking);
        void ended.then(() => { if (unended.get(id) === asking) letGo(id); });
      }
      const store = transaction.objectStore(STORE);
      // Written again under the same id (a change written ahead of itself, nativeLeavingAtOnce.ts), it is only what is written now.
      store.delete(pieces(id));
      let count = 0;
      for (let at = 0; at < text.length; at += PIECE) store.put(text.slice(at, at + PIECE), pieceKey(id, count++));
      // How many pieces make it whole, written last.
      store.put(count, id);
      transaction.commit?.();
      // Only now: not written after all, what lay under the id before still goes.
      takenAway.writtenAnew(id);
      return true;
    } catch {
      return false;
    }
  };
  return {
    write: (id, text) => put(id, text, true),
    copy: (id, text) => (!pageLeaving() || copiedPastList()) && put(id, text, false),
    async read(id) {
      const made = await open();
      if (!made) throw new Error("The overflow store is not open.");
      const store = made.transaction(STORE, "readonly").objectStore(STORE);
      const [count, parts] = await Promise.all([answer(store.get(id)), answer(store.getAll(pieces(id)))]);
      return typeof count === "number" && parts.length === count && parts.every((part) => typeof part === "string") ? parts.join("") : null;
    },
    drop(id) {
      letGo(id);
      takeAway([id]);
    },
    clear() {
      for (const id of [...unended.keys()]) letGo(id);
      takeAway([EVERY_PIECE]);
    },
    unnamedAWhile() {
      return looking ??= (async () => {
        const first = await unnamedNow();
        if (!first.length) return [];
        await new Promise((done) => { setTimeout(done, UNNAMED_SETTLES_MS); });
        const still = new Set(await unnamedNow());
        return first.filter((id) => still.has(id));
      })().catch(() => []).finally(() => { looking = null; });
    },
    named,
  };
}
