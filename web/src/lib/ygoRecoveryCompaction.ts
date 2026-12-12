import {
  NATIVE_OFFLINE_YGO_STORE,
  NATIVE_OFFLINE_YGO_UPDATE_STORE,
  withNativeOfflineLegacyDatabase,
} from "./nativeOfflineLegacySchema";
import {
  isStoredYgoUpdate,
  noteYgoRecoveryInClear,
  openedYgoUpdate,
  storedYgoUpdate,
  ygoRecoveryCustody,
  ygoUpdateInClear,
  type StoredYgoUpdate,
} from "./ygoRecoveryCustody";
import {
  YGO_RECOVERY_FORMAT_VERSION,
  invalidRecoveryState,
  parsedYgoRecoveryMetadata,
  ygoRecoveryId,
  type LegacyYgoRecovery,
  type YgoRecoveryMetadata,
} from "./ygoRecoveryLog";

const YGO_COMPACTION_MAX_UPDATES = 128;
const YGO_COMPACTION_MAX_DELTA_BYTES = 1 << 20;
const YGO_COMPACTION_WRITE_THRESHOLD = 128;
// What sealing adds to an update's bytes (AES-GCM's tag), taken off a sealed one's size.
const SEALED_TAG_BYTES = 16;

type Captured = { sequence: number; record: StoredYgoUpdate };
type Read = { captured: Captured[]; more: boolean } | null;

const storedBytes = (record: StoredYgoUpdate) => (
  ygoUpdateInClear(record) ? record.update.byteLength : Math.max(0, record.sealed.data.byteLength - SEALED_TAG_BYTES)
);

// The same record as read before: an update in the clear with as many bytes, or sealed with the same nonce.
function sameRecord(now: unknown, before: StoredYgoUpdate): boolean {
  if (!isStoredYgoUpdate(now)) return false;
  if (ygoUpdateInClear(before)) return ygoUpdateInClear(now) && now.update.byteLength === before.update.byteLength;
  if (ygoUpdateInClear(now)) return false;
  const [a, b] = [now.sealed.iv, before.sealed.iv];
  return a.length === b.length && a.every((byte, at) => byte === b[at]);
}

// Whether two updates of a copy lie on either side of where the server was last seen to hold it.
const crossesMark = (held: number | undefined, first: number, last: number) => held !== undefined && first < held && last >= held;

function inTransaction<T>(
  database: IDBDatabase,
  failure: string,
  run: (transaction: IDBTransaction, done: (value: T) => void, fail: (error: unknown) => void) => void,
): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const transaction = database.transaction([NATIVE_OFFLINE_YGO_STORE, NATIVE_OFFLINE_YGO_UPDATE_STORE], "readwrite");
    let outcome: T;
    let operationFailure: unknown;
    const fail = (error: unknown) => {
      operationFailure = error;
      transaction.abort();
    };
    try {
      run(transaction, (value) => { outcome = value; }, fail);
    } catch (error) {
      fail(error);
    }
    transaction.oncomplete = () => resolve(outcome);
    transaction.onerror = transaction.onabort = () => reject(operationFailure ?? transaction.error ?? invalidRecoveryState(failure));
  });
}

/**
 * Merges a page copy's oldest updates into one, a piece at a time: up to 128
 * updates or 1 MiB of them, read, opened and merged outside IndexedDB, and
 * sealed again, then put in their place if they are still as read (another
 * tab's compaction or a lock change may have gone first). An update kept in
 * the clear while the account's copies are sealed is sealed so, alone too.
 * Updates kept before and after the server was last seen to hold the copy
 * (serverHasThrough) are never merged together: what it may lack is read
 * alone, as it is asked whether it holds it (listYgoRecoveryLocalEdits
 * `sinceHeld`), and not the whole copy with it. Whether more wait for a next piece.
 */
export async function compactYgoRecoveryUpdates(
  userId: string,
  pageId: string,
  merge: (updates: Uint8Array[]) => Uint8Array,
): Promise<boolean> {
  const documentId = ygoRecoveryId(userId, pageId);
  const custody = await ygoRecoveryCustody(userId);
  if (!custody) return false;
  const failure = "Unable to compact Ygo recovery updates.";
  const read = await withNativeOfflineLegacyDatabase((database) => inTransaction<Read>(database, failure, (transaction, done, fail) => {
    const metadataStore = transaction.objectStore(NATIVE_OFFLINE_YGO_STORE);
    const updateStore = transaction.objectStore(NATIVE_OFFLINE_YGO_UPDATE_STORE);
    done(null);
    const metadataRequest = metadataStore.get(documentId);
    metadataRequest.onsuccess = () => {
      try {
        const stored = metadataRequest.result as LegacyYgoRecovery | YgoRecoveryMetadata | undefined;
        const metadata = parsedYgoRecoveryMetadata(stored, documentId);
        const legacy = stored as LegacyYgoRecovery | undefined;
        if (!metadata) {
          if (stored && "formatVersion" in stored) throw invalidRecoveryState("Ygo recovery format is unsupported.");
          if (legacy?.update) {
            const legacyUpdate = new Uint8Array(legacy.update);
            // Carried over as it lay, in the clear, for the walk to seal.
            noteYgoRecoveryInClear(userId);
            updateStore.put({ documentId, sequence: 0, update: legacyUpdate.slice() });
            metadataStore.put({
              id: documentId,
              formatVersion: YGO_RECOVERY_FORMAT_VERSION,
              nextSequence: 1,
              totalBytes: legacyUpdate.byteLength,
              updatesSinceCompaction: 0,
              updatedAt: Date.now(),
            } satisfies YgoRecoveryMetadata);
          }
          return;
        }
        let captured: Captured[] = [];
        let deltaBytes = 0;
        const held = metadata.serverHasThrough;
        const finish = (more: boolean) => {
          // One update in the clear is sealed alone; otherwise two or more are merged.
          const toSeal = custody.key !== null && captured.some(({ record }) => ygoUpdateInClear(record));
          if (captured.length >= 2 || (captured.length === 1 && toSeal)) {
            done({ captured, more });
            return;
          }
          if (metadata.formatVersion !== YGO_RECOVERY_FORMAT_VERSION || metadata.updatesSinceCompaction !== 0) {
            metadataStore.put({ ...metadata, formatVersion: YGO_RECOVERY_FORMAT_VERSION, updatesSinceCompaction: 0, updatedAt: Date.now() });
          }
        };
        const cursorRequest = updateStore.openCursor(IDBKeyRange.bound([documentId, 0], [documentId, Number.MAX_SAFE_INTEGER]));
        cursorRequest.onsuccess = () => {
          try {
            const cursor = cursorRequest.result;
            if (!cursor) return finish(false);
            if (captured.length >= YGO_COMPACTION_MAX_UPDATES) return finish(true);
            const record = cursor.value as Partial<{ documentId: string; sequence: number }>;
            if (record.documentId !== documentId || !Number.isSafeInteger(record.sequence) || !isStoredYgoUpdate(record)) {
              throw invalidRecoveryState("Ygo recovery update is invalid.");
            }
            // The first update past the mark: those before it go on their own,
            // one alone only to be sealed; else it starts the piece.
            if (captured.length > 0 && crossesMark(held, captured[0].sequence, record.sequence as number)) {
              if (captured.length >= 2 || (custody.key !== null && ygoUpdateInClear(captured[0].record))) return finish(true);
              captured = [];
              deltaBytes = 0;
            }
            const bytes = storedBytes(record);
            if (captured.length >= 2 && deltaBytes + bytes > YGO_COMPACTION_MAX_DELTA_BYTES) return finish(true);
            captured.push({ sequence: record.sequence as number, record });
            if (captured.length > 1) deltaBytes += bytes;
            cursor.continue();
          } catch (error) {
            fail(error);
          }
        };
        cursorRequest.onerror = () => fail(cursorRequest.error);
      } catch (error) {
        fail(error);
      }
    };
    metadataRequest.onerror = () => fail(metadataRequest.error);
  }));
  if (!read) return false;

  const updates: Uint8Array[] = [];
  let capturedBytes = 0;
  for (const { record } of read.captured) {
    const update = await openedYgoUpdate(custody, documentId, record);
    // Sealed under a key this tab hasn't: left as it is, unmerged.
    if (!update) return false;
    updates.push(update);
    capturedBytes += update.byteLength;
  }
  const merged = merge(updates);
  if (!(merged instanceof Uint8Array)) throw invalidRecoveryState("Ygo recovery compaction result is invalid.");
  const kept = await storedYgoUpdate(custody, documentId, merged);

  return withNativeOfflineLegacyDatabase((database) => inTransaction<boolean>(database, failure, (transaction, done, fail) => {
    const metadataStore = transaction.objectStore(NATIVE_OFFLINE_YGO_STORE);
    const updateStore = transaction.objectStore(NATIVE_OFFLINE_YGO_UPDATE_STORE);
    done(false);
    const metadataRequest = metadataStore.get(documentId);
    metadataRequest.onsuccess = () => {
      try {
        const metadata = parsedYgoRecoveryMetadata(metadataRequest.result, documentId);
        if (!metadata) return;
        // Held through the middle of the piece since it was read: read again.
        const { captured } = read;
        if (crossesMark(metadata.serverHasThrough, captured[0].sequence, captured[captured.length - 1].sequence)) {
          done(true);
          return;
        }
        let checked = 0;
        let unchanged = true;
        for (const { sequence, record } of read.captured) {
          const request = updateStore.get([documentId, sequence]);
          request.onerror = () => fail(request.error);
          request.onsuccess = () => {
            unchanged &&= sameRecord(request.result, record);
            checked += 1;
            if (checked < read.captured.length || !unchanged) return;
            const totalBytes = metadata.totalBytes - capturedBytes + merged.byteLength;
            if (!Number.isSafeInteger(totalBytes) || totalBytes < 0) {
              fail(invalidRecoveryState("Ygo recovery byte total is invalid."));
              return;
            }
            for (const captured of read.captured) updateStore.delete([documentId, captured.sequence]);
            updateStore.put({ documentId, sequence: read.captured[0].sequence, ...kept });
            metadataStore.put({
              ...metadata,
              formatVersion: YGO_RECOVERY_FORMAT_VERSION,
              totalBytes,
              updatesSinceCompaction: read.more ? YGO_COMPACTION_WRITE_THRESHOLD : 0,
              updatedAt: Date.now(),
            } satisfies YgoRecoveryMetadata);
            done(read.more);
          };
        }
      } catch (error) {
        fail(error);
      }
    };
    metadataRequest.onerror = () => fail(metadataRequest.error);
  }));
}
