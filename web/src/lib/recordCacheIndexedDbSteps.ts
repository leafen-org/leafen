// The record cache's stepped reading: a table's records a page at a time, and
// what the store keeps a step at a time, under the store's own keys.
import type { RecordCacheStoredStep } from "./recordCacheIndexedDbStorage";
import type { RecordCacheRecord, RecordCacheTablePage } from "./recordCacheStorageModel";

/** A record as the store keeps it, under its table's key. */
export interface StoredRecordCacheRecord extends RecordCacheRecord {
  key: string;
  table: string;
  /** The table write that put it, which writes after it check (recordCacheTableWrites.ts). */
  writer?: string;
}

export function storageKey(table: string, id: string): string {
  return `${encodeURIComponent(table)} ${encodeURIComponent(id)}`;
}

/** Every key of `table`'s records (storageKey): its name, then a space, which no other table's name holds. */
export function tableKeys(keyRange: typeof IDBKeyRange, table: string): IDBKeyRange {
  return keyRange.bound(`${encodeURIComponent(table)} `, `${encodeURIComponent(table)}!`, false, true);
}

function publicRecord(stored: StoredRecordCacheRecord): RecordCacheRecord {
  return { id: stored.id, value: stored.value };
}

export function collectTablePage(
  request: IDBRequest<IDBCursorWithValue | null>,
  table: string,
  afterId: string | null,
  limit: number,
): Promise<RecordCacheTablePage> {
  return new Promise((resolve, reject) => {
    const values: RecordCacheRecord[] = [];
    const afterKey = afterId === null ? null : storageKey(table, afterId);
    let positioned = afterKey === null;
    request.onerror = () => reject(
      request.error ?? new Error("Browser record-cache cursor failed."),
    );
    request.onsuccess = () => {
      const cursor = request.result;
      if (!cursor) {
        resolve({ nextAfterId: null, records: values });
        return;
      }
      if (!positioned && afterKey !== null) {
        positioned = true;
        if (String(cursor.primaryKey) <= afterKey) {
          cursor.continuePrimaryKey(table, `${afterKey}\u0000`);
          return;
        }
      }
      if (values.length >= limit) {
        resolve({
          nextAfterId: values.length > 0 ? values[values.length - 1].id : null,
          records: values,
        });
        return;
      }
      values.push(publicRecord(cursor.value as StoredRecordCacheRecord));
      cursor.continue();
    };
  });
}

// A step walks `limit` keys, whether or not each gives an entry, so the next
// one starts after the last key walked.
export function collectStoredStep<Entry>(
  request: IDBRequest<IDBCursorWithValue | null>,
  limit: number,
  entry: (cursor: IDBCursorWithValue) => Entry | null,
): Promise<RecordCacheStoredStep<Entry>> {
  return new Promise((resolve, reject) => {
    const entries: Entry[] = [];
    let walked = 0;
    let lastKey: string | null = null;
    request.onerror = () => reject(
      request.error ?? new Error("Browser record-cache cursor failed."),
    );
    request.onsuccess = () => {
      const cursor = request.result;
      if (!cursor) {
        resolve({ entries, nextAfterKey: null });
        return;
      }
      if (walked >= limit) {
        resolve({ entries, nextAfterKey: lastKey });
        return;
      }
      walked += 1;
      if (typeof cursor.primaryKey === "string") lastKey = cursor.primaryKey;
      const next = entry(cursor);
      if (next) entries.push(next);
      cursor.continue();
    };
  });
}
