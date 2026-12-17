import { deviceStoreDatabaseFree, deviceStoreDatabaseKept, watchDeviceStoreTransaction } from "./deviceStoreLock";

export interface CursorPage<T> {
  hasMore: boolean;
  values: T[];
}

interface KeptConnection {
  database: IDBDatabase | null;
  opening: Promise<IDBDatabase>;
}

/** The one connection a storage adapter keeps to its database (keptDatabaseConnection). */
export interface KeptDatabaseConnection {
  /** A transaction on the database, opened when first asked for; one on a connection gone fails. */
  begin(stores: string | string[], mode: IDBTransactionMode): Promise<IDBTransaction>;
  close(): void;
}

/**
 * Keeps the one connection `open` makes to a database, opened when first
 * asked for. It gives way at once to another tab's upgrade or deletion of
 * the database, and is opened again when next asked for. One gone under it —
 * the browser closes one itself on a tab long in the back (WebKit:
 * "Connection to Indexed Database server lost"), as the site's data is
 * cleared or for room — is told once (`onLost`) as the browser says so or as
 * a step meets it closed: what it held may be gone with it, the key its
 * values are sealed with too, so its owner opens the store from its start
 * again. Kept on closed, every step of the tab on that store failed till the
 * tab was read again (2026-12-13: each change made on the page after it was
 * turned away, the server there all the while).
 */
export function keptDatabaseConnection(open: () => Promise<IDBDatabase>, onLost?: () => void): KeptDatabaseConnection {
  let kept: KeptConnection | null = null;
  const letGo = (connection: KeptConnection) => {
    if (kept !== connection) return false;
    kept = null;
    return true;
  };
  const current = (): KeptConnection => {
    if (kept) return kept;
    const made: KeptConnection = { database: null, opening: open() };
    kept = made;
    made.opening.then((database) => {
      made.database = database;
      database.onversionchange = () => {
        letGo(made);
        database.close();
      };
      database.onclose = () => { if (letGo(made)) onLost?.(); };
    }, () => { letGo(made); });
    return made;
  };
  return {
    async begin(stores, mode) {
      const used = current();
      const database = await used.opening;
      try {
        return database.transaction(stores, mode);
      } catch (error) {
        if (error instanceof DOMException && error.name === "InvalidStateError" && letGo(used)) onLost?.();
        throw error;
      }
    },
    close() {
      kept?.database?.close();
      kept = null;
    },
  };
}

export function requestResult<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error ?? new Error("Browser storage request failed."));
  });
}

export function transactionDone(transaction: IDBTransaction): Promise<void> {
  return new Promise((resolve, reject) => {
    transaction.oncomplete = () => resolve();
    transaction.onabort = () => reject(
      transaction.error ?? new Error("Browser storage transaction was aborted."),
    );
    transaction.onerror = () => reject(
      transaction.error ?? new Error("Browser storage transaction failed."),
    );
  });
}

export function collectCursorPage<T>(
  request: IDBRequest<IDBCursorWithValue | null>,
  limit: number,
): Promise<CursorPage<T>> {
  return new Promise((resolve, reject) => {
    const values: T[] = [];
    request.onerror = () => reject(request.error ?? new Error("Browser storage cursor failed."));
    request.onsuccess = () => {
      const cursor = request.result;
      if (!cursor) {
        resolve({ hasMore: false, values });
        return;
      }
      if (values.length >= limit) {
        resolve({ hasMore: true, values });
        return;
      }
      values.push(cursor.value as T);
      cursor.continue();
    };
  });
}

/**
 * Up to `limit` values of `source` in `range`, in its order, and whether
 * more follow, read in one request. A cursor read them one at a time, each
 * step waiting for this tab's thread, the database held all the while: a
 * tab drawing a page of 30,000 lines just reloaded read the thirty parts of
 * a thousand lines the outbox kept in twenty seconds to a minute, again
 * and again, as the tab beside, which had sent them, waited for the
 * database to take them off the device (2026-12-08, Chrome for Testing,
 * CPU x4).
 */
export async function collectPage<T>(source: IDBIndex, range: IDBKeyRange, limit: number): Promise<CursorPage<T>> {
  if (typeof source.getAll !== "function") return collectCursorPage<T>(source.openCursor(range), limit);
  const values = await requestResult(source.getAll(range, limit + 1) as IDBRequest<T[]>);
  return { hasMore: values.length > limit, values: values.slice(0, limit) };
}

/** The primary keys of up to `limit` + 1 records `source` holds in `range`, in its order; null where it can't list keys alone. */
export function collectPrimaryKeys(source: IDBIndex, range: IDBKeyRange, limit: number): Promise<IDBValidKey[]> | null {
  if (typeof source.getAllKeys !== "function") return null;
  return requestResult(source.getAllKeys(range, limit + 1));
}

export function collectKeyCursorPage<T extends IDBValidKey>(
  request: IDBRequest<IDBCursor | null>,
  limit: number,
): Promise<CursorPage<T>> {
  return new Promise((resolve, reject) => {
    const values: T[] = [];
    request.onerror = () => reject(request.error ?? new Error("Browser storage key cursor failed."));
    request.onsuccess = () => {
      const cursor = request.result;
      if (!cursor) {
        resolve({ hasMore: false, values });
        return;
      }
      if (values.length >= limit) {
        resolve({ hasMore: true, values });
        return;
      }
      values.push(cursor.key as T);
      cursor.continue();
    };
  });
}

/**
 * Runs `work` in a transaction on the store `storeName`, which is given up
 * when it waited past the store's wait for the database another tab holds
 * (deviceStoreLock.ts watchDeviceStoreTransaction): nothing of it lands
 * later, and the step fails as one that waited past the wait. One that
 * started goes on to its end, however large what it writes.
 */
export async function runIndexedDbTransaction<T>(
  transaction: IDBTransaction,
  work: () => Promise<T>,
  storeName: string,
): Promise<T> {
  const done = transactionDone(transaction);
  let givenUp = false;
  const ended = watchDeviceStoreTransaction(storeName, transaction, () => {
    try {
      transaction.abort();
      givenUp = true;
    } catch {
      // It ended meanwhile.
    }
  });
  try {
    const result = await work();
    await done;
    deviceStoreDatabaseFree(storeName);
    return result;
  } catch (cause) {
    try {
      transaction.abort();
    } catch {
      // The transaction may already have completed or aborted.
    }
    await done.catch(() => undefined);
    if (givenUp) throw deviceStoreDatabaseKept(storeName);
    throw cause;
  } finally {
    ended();
  }
}
