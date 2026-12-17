import type { LocalSecretBox } from "./localSecretBox";
import type { OutboxEntry } from "./outboxOperationTypes";
import type {
  OutboxEntryPage,
  OutboxStorageModel,
  OutboxStorageMutation,
} from "./outboxStorageModel";

const OUTBOX_VALUE_CONTEXT = "leafen-outbox-value";

// A read of kept entries opens them a part at a time, the main thread given
// back between parts: opened all at once, the browser handed every entry it
// decrypted back in one task and each was read there, and a tab reading
// what a reloaded tab left held a press that long at each step (2026-12-07:
// 30 pieces of a 30,000-line paste, about 230 KB each, held a tab 220–300 ms
// a step at CPU ×4, every second or two while it sent them). A part holds
// entries of this many sealed bytes at most, and one entry however large;
// small entries are opened together as before.
const OPENED_TOGETHER_BYTES = 128 * 1024;

// The main thread given back for a moment, as afterPress.ts yieldToPress does (this module imports nothing at run
// time): the browser's scheduler resumes the read ahead of other tasks for no longer than a long task since those
// waiting last ran (a reply or message from the server, a timer), then, and where there is no such scheduler, the task
// after them.
const AHEAD_MS = 50;
let behindAt = Number.NEGATIVE_INFINITY;
const yieldToPress = (): Promise<void> => {
  const scheduler = (globalThis as { scheduler?: { yield?: () => Promise<void> } }).scheduler;
  const now = performance.now();
  if (typeof scheduler?.yield === "function" && now - behindAt < AHEAD_MS) return scheduler.yield();
  behindAt = now;
  return new Promise((resolve) => {
    const channel = new MessageChannel();
    channel.port1.onmessage = () => {
      channel.port1.close();
      resolve();
    };
    channel.port2.postMessage(null);
  });
};

const sealedBytes = (value: unknown): number => {
  const data = value !== null && typeof value === "object" ? (value as { data?: unknown }).data : undefined;
  return ArrayBuffer.isView(data) ? data.byteLength : 0;
};

export interface OutboxSealedStorageOptions {
  box: LocalSecretBox;
  maxMutationsPerBatch: number;
  storageName: string;
}

function assertOptions(options: OutboxSealedStorageOptions): void {
  if (
    !Number.isSafeInteger(options.maxMutationsPerBatch)
    || options.maxMutationsPerBatch <= 0
  ) {
    throw new RangeError("maxMutationsPerBatch must be a positive safe integer.");
  }
  if (typeof options.storageName !== "string" || options.storageName.length === 0) {
    throw new TypeError("storageName must be a non-empty string.");
  }
}

function valueContext(storageName: string, entryKey: string): string {
  return JSON.stringify([OUTBOX_VALUE_CONTEXT, storageName, entryKey]);
}

export function createOutboxSealedStorage(
  storage: OutboxStorageModel,
  options: OutboxSealedStorageOptions,
): OutboxStorageModel {
  assertOptions(options);

  const sealValue = async (
    entryKey: string,
    value: OutboxEntry["value"],
  ): Promise<OutboxEntry["value"]> => (
    await options.box.seal(value, valueContext(options.storageName, entryKey))
  ) as OutboxEntry["value"];

  const openEntry = async (entry: OutboxEntry): Promise<OutboxEntry> => {
    const value = await options.box.open<OutboxEntry["value"]>(
      entry.value,
      valueContext(options.storageName, entry.entryKey),
    );
    if (value === undefined) {
      throw new Error("Stored outbox value could not be opened.");
    }
    return { ...entry, value };
  };

  const openPage = async (page: OutboxEntryPage): Promise<OutboxEntryPage> => {
    const entries: OutboxEntry[] = [];
    for (let start = 0; start < page.entries.length;) {
      let end = start + 1;
      let bytes = sealedBytes(page.entries[start].value);
      while (end < page.entries.length && bytes + sealedBytes(page.entries[end].value) <= OPENED_TOGETHER_BYTES) {
        bytes += sealedBytes(page.entries[end].value);
        end += 1;
      }
      if (start > 0) await yieldToPress();
      entries.push(...await Promise.all(page.entries.slice(start, end).map(openEntry)));
      start = end;
    }
    return { entries, nextAfterSeq: page.nextAfterSeq };
  };

  const sealMutation = async (
    mutation: OutboxStorageMutation,
  ): Promise<OutboxStorageMutation> => (
    mutation.kind === "put"
      ? {
          ...mutation,
          value: await sealValue(mutation.entryKey, mutation.value),
        }
      : mutation
  );

  // A batch is sealed a part at a time too (a tab keeping the 30 pieces another
  // tab left sealed them in one 285 ms task): each part as many as the last
  // part's sealed size says fit in OPENED_TOGETHER_BYTES, the first alone.
  const sealBatch = async (mutations: readonly OutboxStorageMutation[]) => {
    const sealed: OutboxStorageMutation[] = [];
    for (let together = 1; sealed.length < mutations.length;) {
      const part = await Promise.all(mutations.slice(sealed.length, sealed.length + together).map(sealMutation));
      const puts = part.flatMap((mutation) => (mutation.kind === "put" ? [sealedBytes(mutation.value)] : []));
      const bytes = puts.reduce((sum, size) => sum + size, 0);
      sealed.push(...part);
      if (puts.length) together = Math.max(1, Math.floor(OPENED_TOGETHER_BYTES / Math.max(1, bytes / puts.length)));
      if (bytes >= OPENED_TOGETHER_BYTES && sealed.length < mutations.length) await yieldToPress();
    }
    return sealed;
  };

  return {
    async applyBatch(mutations) {
      if (
        !Array.isArray(mutations)
        || mutations.length > options.maxMutationsPerBatch
      ) {
        throw new RangeError("Outbox mutations exceed their configured batch bound.");
      }
      return storage.applyBatch(await sealBatch(mutations));
    },

    async claimTabStep(input) {
      return openPage(await storage.claimTabStep(input));
    },

    clear() {
      return storage.clear();
    },

    countEntries() {
      return storage.countEntries();
    },

    async listEntries(input) {
      return openPage(await storage.listEntries(input));
    },

    async listEntriesByKey(input) {
      return openPage(await storage.listEntriesByKey(input));
    },

    listTabIds(input) {
      return storage.listTabIds(input);
    },

    async put(entry) {
      return storage.put({
        ...entry,
        value: await sealValue(entry.entryKey, entry.value),
      });
    },

    remove(tabId, entryKey) {
      return storage.remove(tabId, entryKey);
    },
  };
}
