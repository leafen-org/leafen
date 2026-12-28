import { changesLetGo, changesWent } from "./changesLetGo";
import { takeOffLeft } from "./writtenAsLeft";

// When what each account let go of was taken off here last (ms), by its ID.
const LET_GO = "leafen-let-go";

/**
 * Takes off the writing people let go of while the disk didn't answer
 * (changesLetGo.ts), as the database opens, before any of it is read. The
 * entries say no time of theirs, so each moment is taken off once, whichever
 * page comes to it first: what is written after stays. `keysOf` are the keys
 * an account's writing lies under. What a page put beside it as it was left
 * goes first.
 */
export async function takeOffLetGo(db: IDBDatabase, storeName: string, keysOf: (user: string) => (string | IDBKeyRange)[]): Promise<void> {
  const gone = changesLetGo("written");
  if (!gone.length) return;
  await takeOffLeft(gone, (user) => keysOf(user).filter((keys) => keys instanceof IDBKeyRange));
  return new Promise((resolve, reject) => {
    const transaction = db.transaction(storeName, "readwrite", { durability: "strict" });
    const store = transaction.objectStore(storeName);
    const reading = store.get(LET_GO);
    reading.onsuccess = () => {
      const before = (reading.result ?? {}) as Record<string, number>;
      const now = gone.filter(({ user, upTo }) => (before[user] ?? 0) < upTo);
      for (const { user } of now) for (const keys of keysOf(user)) store.delete(keys);
      if (now.length) store.put({ ...before, ...Object.fromEntries(now.map(({ user, upTo }) => [user, upTo])) }, LET_GO);
    };
    transaction.oncomplete = () => {
      for (const { user, upTo } of gone) changesWent("written", user, upTo);
      resolve();
    };
    transaction.onerror = transaction.onabort = () => reject(transaction.error);
  });
}
