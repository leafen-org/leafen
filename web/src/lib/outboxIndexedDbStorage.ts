import {
  collectCursorPage,
  collectPage,
  collectKeyCursorPage,
  collectPrimaryKeys,
  keptDatabaseConnection,
  requestResult,
  runIndexedDbTransaction,
} from "./outboxIndexedDbPrimitives";
import {
  applyOutboxIndexedDbMigrations,
  OUTBOX_BY_ENTRY_KEY_SEQUENCE_INDEX,
  OUTBOX_BY_SEQUENCE_INDEX,
  OUTBOX_BY_TAB_ID_INDEX,
  OUTBOX_BY_TAB_SEQUENCE_INDEX,
  OUTBOX_ENTRY_STORE,
  OUTBOX_INDEXED_DB_SCHEMA_VERSION,
  OUTBOX_META_LET_GO_KEY,
  OUTBOX_META_SEQUENCE_KEY,
  OUTBOX_META_STORE,
} from "./outboxIndexedDbSchema";
import type { OutboxEntry } from "./outboxOperationTypes";
import {
  assertOutboxEntryKey,
  assertOutboxEntryStep,
  assertOutboxTabId,
  assertOutboxTabStep,
  outboxCompositeKey,
  outboxDestinationSupersedesSource,
  outboxMutationMatches,
  validateOutboxStorageBounds,
  validateOutboxStorageMutationBatch,
  type OutboxEntryPage,
  type OutboxStorageMutation,
  type OutboxStorageMutationResult,
  type OutboxStorageBounds,
  type OutboxStorageModel,
  type OutboxTabIdPage,
} from "./outboxStorageModel";
import { opensInTime } from "./storeOpensInTime";

export interface OutboxIndexedDbBounds {
  maxDatabaseNameCharacters: number;
  storage: OutboxStorageBounds;
}

export interface OutboxIndexedDbStorageOptions {
  beforeSchemaMigration?: (version: number) => void;
  bounds: OutboxIndexedDbBounds;
  factory?: IDBFactory;
  name: string;
  /** Hears once that the connection went under it (keptDatabaseConnection): the store is opened from its start again. */
  onLost?: () => void;
}

export interface OutboxIndexedDbStorage extends OutboxStorageModel {
  close(): void;
}

interface StoredOutboxEntry extends OutboxEntry {
  storageKey: string;
}

function assertDatabaseOptions(options: OutboxIndexedDbStorageOptions): void {
  if (
    !Number.isSafeInteger(options.bounds.maxDatabaseNameCharacters)
    || options.bounds.maxDatabaseNameCharacters <= 0
    || options.name.length > options.bounds.maxDatabaseNameCharacters
  ) {
    throw new RangeError("Browser outbox database name exceeds its configured bound.");
  }
  validateOutboxStorageBounds(options.bounds.storage);
}

function publicEntry(stored: StoredOutboxEntry): OutboxEntry {
  return {
    entryKey: stored.entryKey,
    seq: stored.seq,
    tabId: stored.tabId,
    updatedAt: stored.updatedAt,
    value: stored.value,
  };
}

function entryPage(
  page: { hasMore: boolean; values: StoredOutboxEntry[] },
): OutboxEntryPage {
  const entries = page.values.map(publicEntry);
  return {
    entries,
    nextAfterSeq:
      page.hasMore && entries.length > 0 ? entries[entries.length - 1].seq : null,
  };
}

// The entries read in one transaction of a list (listInParts).
const ENTRIES_PER_READ = 4;

function sequenceRange(keyRange: typeof IDBKeyRange, afterSeq: number | null): IDBKeyRange {
  return keyRange.lowerBound(afterSeq ?? 0, afterSeq !== null);
}

function groupedSequenceRange(
  keyRange: typeof IDBKeyRange,
  group: string,
  afterSeq: number | null,
): IDBKeyRange {
  return keyRange.bound(
    [group, afterSeq ?? 0],
    [group, Number.MAX_SAFE_INTEGER],
    afterSeq !== null,
    false,
  );
}

function resolveFactory(factory?: IDBFactory): IDBFactory | null {
  if (factory) return factory;
  try {
    return globalThis.indexedDB ?? null;
  } catch {
    return null;
  }
}

function resolveKeyRange(): typeof IDBKeyRange | null {
  try {
    return globalThis.IDBKeyRange ?? null;
  } catch {
    return null;
  }
}

export function createIndexedDbOutboxStorage(
  options: OutboxIndexedDbStorageOptions,
): OutboxIndexedDbStorage | null {
  assertDatabaseOptions(options);
  const factory = resolveFactory(options.factory);
  const keyRange = resolveKeyRange();
  if (!factory || !keyRange) return null;
  const bounds = options.bounds.storage;
  // Given up past the store's wait, as another tab may hold the database (deviceStoreLock.ts).
  const inTransaction = <T>(transaction: IDBTransaction, work: () => Promise<T>) => (
    runIndexedDbTransaction(transaction, work, options.name)
  );

  const connection = keptDatabaseConnection(() => (
    opensInTime(new Promise<IDBDatabase>((resolve, reject) => {
      let settled = false;
      let upgradeError: unknown = null;
      const request = factory.open(options.name, OUTBOX_INDEXED_DB_SCHEMA_VERSION);
      request.onupgradeneeded = (event) => {
        if (settled) {
          request.transaction?.abort();
          return;
        }
        if (!request.transaction) {
          upgradeError = new Error("Browser outbox schema upgrade has no transaction.");
          return;
        }
        try {
          applyOutboxIndexedDbMigrations(
            request.result,
            request.transaction,
            event.oldVersion,
            event.newVersion,
            options.beforeSchemaMigration,
          );
        } catch (cause) {
          upgradeError = cause;
        }
      };
      request.onsuccess = () => {
        if (settled) {
          request.result.close();
          return;
        }
        settled = true;
        resolve(request.result);
      };
      request.onerror = () => {
        if (settled) return;
        settled = true;
        reject(upgradeError ?? request.error ?? new Error("Browser outbox database open failed."));
      };
      request.onblocked = () => {
        if (settled) return;
        settled = true;
        reject(new Error("Browser outbox database upgrade was blocked."));
      };
    }))
  ), options.onLost);

  // A list is read its entries' keys first, then a few entries a
  // transaction: a big change's parts are kept as files the browser reads
  // back on the reading page's own thread, one after another, and a page
  // busy drawing 30,000 lines held the database 15 to 30 seconds reading the
  // thirty parts its paste left, every other tab's step on the outbox given
  // up behind it — what the server had taken stayed on the device a minute
  // more (2026-12-10, CPU x4). Between two of its transactions another tab's
  // steps go; an entry gone meanwhile is gone from the list. A list that
  // ends at an entry (`through`, its stored key) reads none after it.
  async function listInParts(indexName: string, range: IDBKeyRange, limit: number, through?: string): Promise<OutboxEntryPage> {
    for (;;) {
      const keysRead = await connection.begin(OUTBOX_ENTRY_STORE, "readonly");
      const index = keysRead.objectStore(OUTBOX_ENTRY_STORE).index(indexName);
      const listing = collectPrimaryKeys(index, range, limit);
      if (!listing) return inTransaction(keysRead, async () => entryPage(await collectPage<StoredOutboxEntry>(index, range, limit)));
      const keys = await inTransaction(keysRead, () => listing);
      const end = through === undefined ? -1 : keys.indexOf(through);
      const wanted = keys.slice(0, end >= 0 && end < limit ? end + 1 : limit);
      const values: StoredOutboxEntry[] = [];
      for (let at = 0; at < wanted.length; at += ENTRIES_PER_READ) {
        const read = await connection.begin(OUTBOX_ENTRY_STORE, "readonly");
        const store = read.objectStore(OUTBOX_ENTRY_STORE);
        const found = await inTransaction(read, () => Promise.all(wanted.slice(at, at + ENTRIES_PER_READ)
          .map((key) => requestResult(store.get(key) as IDBRequest<StoredOutboxEntry | undefined>))));
        for (const value of found) if (value) values.push(value);
      }
      // Every one listed gone meanwhile: the list is read again from where it began.
      if (wanted.length > 0 && values.length === 0) continue;
      return entryPage({ hasMore: keys.length > wanted.length, values });
    }
  }

  async function applyBatch(
    mutations: readonly OutboxStorageMutation[],
  ): Promise<OutboxStorageMutationResult[]> {
    validateOutboxStorageMutationBatch(mutations, bounds);
    if (mutations.length === 0) return [];
    const transaction = await connection.begin(
      [OUTBOX_ENTRY_STORE, OUTBOX_META_STORE],
      "readwrite",
    );
    // What each entry holds and the sequence are asked for at once, then
    // every write in order, the last awaited, the transaction failing with
    // any: one after another, each waited for this tab's thread, and a page
    // of 30,000 lines just reloaded, drawing, kept the device's store 15–40
    // seconds moving in the thirty parts its paste left (2026-12-08, the
    // Windows app). A later change of the batch to the same entry finds it
    // as the earlier one left it.
    return inTransaction(transaction, async () => {
      const store = transaction.objectStore(OUTBOX_ENTRY_STORE);
      const meta = transaction.objectStore(OUTBOX_META_STORE);
      const keys = [...new Set(mutations.map((mutation) => outboxCompositeKey(mutation.tabId, mutation.entryKey)))];
      const [stored, current] = await Promise.all([
        Promise.all(keys.map((key) => requestResult(store.get(key) as IDBRequest<StoredOutboxEntry | undefined>))),
        requestResult(meta.get(OUTBOX_META_SEQUENCE_KEY) as IDBRequest<number | undefined>),
      ]);
      const now = new Map(keys.map((key, at) => [key, stored[at]]));
      let sequence: number | null = null;
      let last: IDBRequest | undefined;
      const results: OutboxStorageMutationResult[] = [];
      for (const mutation of mutations) {
        const storageKey = outboxCompositeKey(mutation.tabId, mutation.entryKey);
        const existing = now.get(storageKey);
        if (!outboxMutationMatches(existing, mutation.ifUpdatedAt)) {
          results.push({ applied: false });
          continue;
        }
        if (mutation.kind === "remove") {
          if (existing) {
            last = store.delete(storageKey);
            now.set(storageKey, undefined);
          }
          results.push({ applied: existing !== undefined });
          continue;
        }
        let seq = existing?.seq;
        if (seq === undefined) {
          if (sequence === null && current !== undefined && (!Number.isSafeInteger(current) || current < 0)) {
            throw new Error("Browser outbox sequence metadata is invalid.");
          }
          sequence ??= current ?? 0;
          if (sequence === Number.MAX_SAFE_INTEGER) {
            throw new RangeError("Browser outbox sequence space is exhausted.");
          }
          seq = sequence += 1;
        }
        const entry: StoredOutboxEntry = {
          entryKey: mutation.entryKey,
          seq,
          storageKey,
          tabId: mutation.tabId,
          updatedAt: mutation.updatedAt,
          value: mutation.value,
        };
        last = store.put(entry);
        now.set(storageKey, entry);
        results.push({ applied: true });
      }
      if (sequence !== null) last = meta.put(sequence, OUTBOX_META_SEQUENCE_KEY);
      if (last) await requestResult(last);
      return results;
    });
  }

  return {
    applyBatch,

    async claimTabStep({ afterSeq, fromTabId, limit, toTabId }) {
      assertOutboxTabId(fromTabId, bounds);
      assertOutboxTabId(toTabId, bounds);
      assertOutboxEntryStep(afterSeq, limit, bounds);
      const transaction = await connection.begin(OUTBOX_ENTRY_STORE, "readwrite");
      return inTransaction(transaction, async () => {
        const store = transaction.objectStore(OUTBOX_ENTRY_STORE);
        const sourcePage = await collectCursorPage<StoredOutboxEntry>(
          store.index(OUTBOX_BY_TAB_SEQUENCE_INDEX).openCursor(
            groupedSequenceRange(keyRange, fromTabId, afterSeq),
          ),
          limit,
        );
        if (fromTabId === toTabId) return entryPage(sourcePage);

        const claimed: OutboxEntry[] = [];
        for (const source of sourcePage.values) {
          const destinationKey = outboxCompositeKey(toTabId, source.entryKey);
          const destination = await requestResult(
            store.get(destinationKey) as IDBRequest<StoredOutboxEntry | undefined>,
          );
          if (destination && outboxDestinationSupersedesSource(destination, source)) {
            await requestResult(store.delete(source.storageKey));
            continue;
          }
          if (destination) await requestResult(store.delete(destination.storageKey));
          await requestResult(store.delete(source.storageKey));
          const moved = { ...source, storageKey: destinationKey, tabId: toTabId };
          await requestResult(store.put(moved));
          claimed.push(publicEntry(moved));
        }
        return {
          entries: claimed,
          nextAfterSeq:
            sourcePage.hasMore && sourcePage.values.length > 0
              ? sourcePage.values[sourcePage.values.length - 1].seq
              : null,
        };
      });
    },

    async clear(letGoAt) {
      const transaction = await connection.begin(
        [OUTBOX_ENTRY_STORE, OUTBOX_META_STORE],
        "readwrite",
      );
      return inTransaction(transaction, async () => {
        const meta = transaction.objectStore(OUTBOX_META_STORE);
        // Another tab took them off, and may have kept others since.
        if (letGoAt !== undefined && (await requestResult(meta.get(OUTBOX_META_LET_GO_KEY)) as number | undefined ?? 0) >= letGoAt) return;
        await requestResult(transaction.objectStore(OUTBOX_ENTRY_STORE).clear());
        await requestResult(meta.clear());
        if (letGoAt !== undefined) await requestResult(meta.put(letGoAt, OUTBOX_META_LET_GO_KEY));
      });
    },

    async countEntries() {
      const transaction = await connection.begin(OUTBOX_ENTRY_STORE, "readonly");
      return inTransaction(transaction, () => requestResult(
        transaction.objectStore(OUTBOX_ENTRY_STORE).count(),
      ));
    },

    close() {
      connection.close();
    },

    async listEntries({ afterSeq, limit, tabId, through }) {
      assertOutboxEntryStep(afterSeq, limit, bounds);
      if (tabId !== undefined) assertOutboxTabId(tabId, bounds);
      const indexName = tabId === undefined ? OUTBOX_BY_SEQUENCE_INDEX : OUTBOX_BY_TAB_SEQUENCE_INDEX;
      const range = tabId === undefined
        ? sequenceRange(keyRange, afterSeq)
        : groupedSequenceRange(keyRange, tabId, afterSeq);
      return listInParts(indexName, range, limit,
        through === undefined || tabId === undefined ? undefined : outboxCompositeKey(tabId, through));
    },

    async listEntriesByKey({ afterSeq, entryKey, limit }) {
      assertOutboxEntryKey(entryKey, bounds);
      assertOutboxEntryStep(afterSeq, limit, bounds);
      const transaction = await connection.begin(OUTBOX_ENTRY_STORE, "readonly");
      return inTransaction(transaction, async () => entryPage(
        await collectPage<StoredOutboxEntry>(
          transaction.objectStore(OUTBOX_ENTRY_STORE).index(OUTBOX_BY_ENTRY_KEY_SEQUENCE_INDEX),
          groupedSequenceRange(keyRange, entryKey, afterSeq),
          limit,
        ),
      ));
    },

    async listTabIds({ afterTabId, limit }): Promise<OutboxTabIdPage> {
      assertOutboxTabStep(afterTabId, limit, bounds);
      const transaction = await connection.begin(OUTBOX_ENTRY_STORE, "readonly");
      return inTransaction(transaction, async () => {
        const range = afterTabId === null ? null : keyRange.lowerBound(afterTabId, true);
        const page = await collectKeyCursorPage<string>(
          transaction.objectStore(OUTBOX_ENTRY_STORE)
            .index(OUTBOX_BY_TAB_ID_INDEX)
            .openKeyCursor(range, "nextunique"),
          limit,
        );
        return {
          nextAfterTabId:
            page.hasMore && page.values.length > 0
              ? page.values[page.values.length - 1]
              : null,
          tabIds: page.values,
        };
      });
    },

    async put({ entryKey, tabId, updatedAt, value }) {
      await applyBatch([{ entryKey, kind: "put", tabId, updatedAt, value }]);
    },

    async remove(tabId, entryKey) {
      await applyBatch([{ entryKey, kind: "remove", tabId }]);
    },
  };
}
