import { requestDeviceStoreLock } from "./deviceStoreLock";
import { createIndexedDbOutboxStorage, type OutboxIndexedDbBounds, type OutboxIndexedDbStorage } from "./outboxIndexedDbStorage";

/**
 * An account's outbox on this device as it lies, for a tab that doesn't open
 * it: one the passphrase lock left online only (localLockGate.ts skip). How
 * many changes it holds is told by their records alone, nothing in them read;
 * a person who lets them go clears them so.
 */
export function unopenedOutbox(options: { bounds: OutboxIndexedDbBounds; factory?: IDBFactory; scope: string; userId: string }) {
  const name = `leafen-outbox:${options.userId}${options.scope}`;
  const withStorage = async <T>(work: (storage: OutboxIndexedDbStorage) => Promise<T>, none: T): Promise<T> => {
    const storage = createIndexedDbOutboxStorage({ bounds: options.bounds, ...(options.factory === undefined ? {} : { factory: options.factory }), name });
    if (!storage) return none;
    try {
      return await work(storage);
    } finally {
      storage.close();
    }
  };
  return {
    count: () => withStorage((storage) => storage.countEntries(), 0),
    // Under the store's lock, as every write of it: another tab may have it open, unlocked.
    clear: () => withStorage((storage) => {
      const locks = globalThis.navigator?.locks;
      return locks ? requestDeviceStoreLock(locks, name, () => storage.clear()) : storage.clear();
    }, undefined),
  };
}
