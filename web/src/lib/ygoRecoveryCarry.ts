import type { LocalSecretBox } from "./localSecretBox";
import {
  NATIVE_OFFLINE_YGO_STORE,
  NATIVE_OFFLINE_YGO_UPDATE_STORE,
  withNativeOfflineLegacyDatabase,
} from "./nativeOfflineLegacySchema";
import {
  isStoredYgoUpdate,
  noteYgoRecoveryAllSealed,
  openedYgoUpdate,
  storedYgoUpdate,
  ygoRecoveryAllSealed,
  ygoRecoveryClearKept,
  ygoRecoveryCustody,
  ygoRecoveryCustodyOf,
  ygoUpdateInClear,
  type StoredYgoUpdate,
  type YgoRecoveryCustody,
} from "./ygoRecoveryCustody";
import { ygoRecoveryRange } from "./ygoRecoveryLog";

/*
 * An account's page copies kept again under another key (ygoRecoveryCustody.ts):
 * when the passphrase lock is turned on, changed or off, as its records are
 * (localLockBrowserSettings.ts), and those a device kept in the clear before
 * its copies were sealed, once a page load until a walk finds them all sealed
 * (ygoRecoveryAllSealed). A page at a time; an update kept
 * meanwhile, or one that doesn't open with the key it is taken from, stays as
 * it is: a page's text is never let go here.
 */

type Kept = { key: IDBValidKey; record: StoredYgoUpdate };

const readable = (request: IDBRequest) => new Promise<unknown>((resolve, reject) => {
  request.onsuccess = () => resolve(request.result);
  request.onerror = () => reject(request.error);
});

async function documentsOf(userId: string): Promise<string[]> {
  const keys = await withNativeOfflineLegacyDatabase((database) => readable(
    database.transaction(NATIVE_OFFLINE_YGO_STORE).objectStore(NATIVE_OFFLINE_YGO_STORE).getAllKeys(ygoRecoveryRange(userId)),
  ));
  return (keys as IDBValidKey[]).map(String);
}

async function keptOf(documentId: string): Promise<Kept[]> {
  return withNativeOfflineLegacyDatabase((database) => new Promise<Kept[]>((resolve, reject) => {
    const kept: Kept[] = [];
    const request = database.transaction(NATIVE_OFFLINE_YGO_UPDATE_STORE).objectStore(NATIVE_OFFLINE_YGO_UPDATE_STORE)
      .openCursor(IDBKeyRange.bound([documentId, 0], [documentId, Number.MAX_SAFE_INTEGER]));
    request.onsuccess = () => {
      const cursor = request.result;
      if (!cursor) return resolve(kept);
      if (isStoredYgoUpdate(cursor.value)) kept.push({ key: cursor.primaryKey, record: cursor.value });
      cursor.continue();
    };
    request.onerror = () => reject(request.error);
  }));
}

// Puts each sealed again where it still lies as read.
async function putAgain(documentId: string, again: Array<Kept & { next: StoredYgoUpdate }>): Promise<void> {
  if (!again.length) return;
  await withNativeOfflineLegacyDatabase((database) => new Promise<void>((resolve, reject) => {
    const transaction = database.transaction(NATIVE_OFFLINE_YGO_UPDATE_STORE, "readwrite");
    const store = transaction.objectStore(NATIVE_OFFLINE_YGO_UPDATE_STORE);
    for (const { key, record, next } of again) {
      const request = store.get(key);
      request.onsuccess = () => {
        if (!isStoredYgoUpdate(request.result) || !sameStored(request.result, record)) return;
        const [, sequence] = key as [string, number];
        store.put({ documentId, sequence, ...next });
      };
    }
    transaction.oncomplete = () => resolve();
    transaction.onerror = transaction.onabort = () => reject(transaction.error);
  }));
}

function sameStored(now: StoredYgoUpdate, before: StoredYgoUpdate): boolean {
  if (ygoUpdateInClear(before) || ygoUpdateInClear(now)) {
    return ygoUpdateInClear(before) && ygoUpdateInClear(now) && now.update.byteLength === before.update.byteLength;
  }
  const [a, b] = [now.sealed.iv, before.sealed.iv];
  return a.length === b.length && a.every((byte, at) => byte === b[at]);
}

async function keepAgain(
  userId: string,
  from: YgoRecoveryCustody,
  to: NonNullable<YgoRecoveryCustody>,
  chosen: (record: StoredYgoUpdate) => boolean,
): Promise<void> {
  for (const documentId of await documentsOf(userId)) {
    const again: Array<Kept & { next: StoredYgoUpdate }> = [];
    for (const kept of await keptOf(documentId)) {
      if (!chosen(kept.record)) continue;
      const update = await openedYgoUpdate(from, documentId, kept.record);
      if (update) again.push({ ...kept, next: await storedYgoUpdate(to, documentId, update) });
    }
    await putAgain(documentId, again);
  }
}

/** Keeps an account's page copies again for the key a lock change goes to. */
export async function carryYgoRecoveryUnderCustody(
  userId: string,
  change: { from: LocalSecretBox | "device"; to: LocalSecretBox | "device" },
): Promise<void> {
  const [from, to] = await Promise.all([ygoRecoveryCustodyOf(userId, change.from), ygoRecoveryCustodyOf(userId, change.to)]);
  if (to) await keepAgain(userId, from, to, () => true);
}

const sealedHere = new Set<string>();

/**
 * Seals, once a page load, what the account's page copies keep in the clear
 * while they are sealed, and notes once they all are: a device that has
 * sealed them walks them no more (every load read every page copy this
 * device had opened, one transaction each, to find none).
 */
export function sealYgoRecoveryInClear(userId: string): void {
  if (sealedHere.has(userId) || ygoRecoveryAllSealed(userId)) return;
  sealedHere.add(userId);
  const since = ygoRecoveryClearKept();
  void ygoRecoveryCustody(userId)
    .then(async (custody) => {
      if (!custody?.key) return;
      await keepAgain(userId, custody, custody, ygoUpdateInClear);
      noteYgoRecoveryAllSealed(userId, since);
    })
    .catch(() => sealedHere.delete(userId));
}
