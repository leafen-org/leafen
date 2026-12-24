import { within } from "./withinTime";

let writeDatabase: Promise<IDBDatabase> | null = null;

/**
 * The database whose transactions make tabs take turns writing the sign-ins at
 * an HTTP origin, which has no Web Locks. This empty store holds no
 * credentials or second copy of the session. Null where the browser doesn't
 * open it, or not within the wait: the write goes ahead without a turn, as one
 * a frozen tab's lock keeps does (authSessionStore.ts), so that no one is kept
 * from signing in or out.
 */
export function sessionWriteDatabase(): Promise<IDBDatabase | null> {
  writeDatabase ??= new Promise<IDBDatabase>((resolve, reject) => {
    const request = window.indexedDB.open("leafen:session-write-lock", 1);
    request.onupgradeneeded = () => request.result.createObjectStore("write");
    request.onerror = () => { writeDatabase = null; reject(request.error); };
    request.onsuccess = () => {
      const database = request.result;
      database.onversionchange = () => { database.close(); writeDatabase = null; };
      resolve(database);
    };
  });
  return within(writeDatabase, 3_000, "The sign-ins' turn didn't come in time.").catch(() => null);
}
