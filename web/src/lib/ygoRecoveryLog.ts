import {
  NATIVE_OFFLINE_YGO_STORE,
  NATIVE_OFFLINE_YGO_UPDATE_STORE,
  withNativeOfflineLegacyDatabase,
  ygoRecoveryId,
  ygoRecoveryRange,
} from "./nativeOfflineLegacySchema";
import { changesWent } from "../../../shared-web/src/changesLetGo";
import { copiesLetGoElsewhere } from "./dataEpoch";
import {
  isStoredYgoUpdate,
  noteYgoRecoveryInClear,
  openedYgoUpdate,
  storedYgoUpdate,
  ygoRecoveryCustody,
  ygoUpdateInClear,
  type StoredYgoUpdate,
} from "./ygoRecoveryCustody";

export { ygoRecoveryId, ygoRecoveryRange };

// A page copy's updates lie sealed as the account's custody says (ygoRecoveryCustody.ts); compacted in
// ygoRecoveryCompaction.ts.
export const YGO_RECOVERY_FORMAT_VERSION = 3;
const LEGACY_YGO_RECOVERY_FORMAT_VERSION = 2;
const YGO_COMPACTION_WRITE_THRESHOLD = 128;

export type YgoRecoveryMetadata = {
  id: string;
  formatVersion: number;
  nextSequence: number;
  totalBytes: number;
  updatesSinceCompaction: number;
  updatedAt: number;
  /** Whether this device made text edits of its own to the page. */
  localEdits?: boolean;
  /** The sequence of the last update holding this device's own edits. */
  lastLocalSequence?: number;
  /** The copy's next sequence when the server was last seen to hold all of it. */
  serverHasThrough?: number;
  /** Who, by their Yjs clients, wrote this device's own edits the server may lack, in turn; undefined where they aren't known. */
  ownWriters?: number[];
  /** Blocks of the page made here that the server refused, their words in this copy alone (ygoRecoveryRefusedBlocks.ts). */
  refusedBlocks?: string[];
  /** The page was made here and refused, its workspace moved to another server: it is nowhere, its title kept here alone. */
  movedAway?: { title: string };
};

export type LegacyYgoRecovery = {
  id: string;
  update?: Uint8Array;
};

// Accounts that signed out on this device keep no recovery log, even from
// an editor that is still closing; opening a page again lifts this.
const forgottenUsers = new Set<string>();

export function invalidRecoveryState(message: string): DOMException {
  return new DOMException(message, "InvalidStateError");
}

export function parsedYgoRecoveryMetadata(value: unknown, documentId: string): YgoRecoveryMetadata | null {
  if (!value || typeof value !== "object") return null;
  const candidate = value as Partial<YgoRecoveryMetadata>;
  if (
    candidate.formatVersion !== YGO_RECOVERY_FORMAT_VERSION
    && candidate.formatVersion !== LEGACY_YGO_RECOVERY_FORMAT_VERSION
  ) return null;
  if (
    candidate.id !== documentId
    || !Number.isSafeInteger(candidate.nextSequence)
    || (candidate.nextSequence ?? -1) < 0
    || !Number.isSafeInteger(candidate.totalBytes)
    || (candidate.totalBytes ?? -1) < 0
    || (
      candidate.formatVersion === YGO_RECOVERY_FORMAT_VERSION
      && (
        !Number.isSafeInteger(candidate.updatesSinceCompaction)
        || (candidate.updatesSinceCompaction ?? -1) < 0
      )
    )
  ) {
    throw invalidRecoveryState("Ygo recovery metadata is invalid.");
  }
  return {
    ...(candidate as YgoRecoveryMetadata),
    updatesSinceCompaction: candidate.formatVersion === LEGACY_YGO_RECOVERY_FORMAT_VERSION
      ? Math.min(candidate.nextSequence ?? 0, YGO_COMPACTION_WRITE_THRESHOLD)
      : candidate.updatesSinceCompaction ?? 0,
  };
}

// Whether the server may lack edits made here: none was seen held there since.
const mayBeUnsent = (stored: Partial<YgoRecoveryMetadata>) => stored.serverHasThrough === undefined
  || (stored.lastLocalSequence ?? -1) >= stored.serverHasThrough;

// This device's own writers once `writers` wrote too; unknown stays so while the server may lack what they wrote.
function ownWritersWith(metadata: YgoRecoveryMetadata | null, writers: readonly number[]): number[] | undefined {
  if (!metadata?.ownWriters && metadata?.localEdits && mayBeUnsent(metadata)) return undefined;
  return [...new Set([...(metadata?.ownWriters ?? []), ...writers])];
}

/**
 * Appends an update to a page's copy here; `local` for one holding this
 * device's own edits, by `writers`, its own Yjs clients.
 */
export async function appendYgoRecoveryUpdate(
  userId: string,
  pageId: string,
  update: Uint8Array,
  local = false,
  writers?: readonly number[],
): Promise<boolean> {
  // Let go in another tab, its text here is of a history the server no longer has.
  if (forgottenUsers.has(userId) || copiesLetGoElsewhere(userId)) return false;
  const documentId = ygoRecoveryId(userId, pageId);
  const custody = await ygoRecoveryCustody(userId);
  // Online only under the lock: this tab keeps no copy of the page here.
  if (!custody) return false;
  const kept = await storedYgoUpdate(custody, documentId, update);
  if (forgottenUsers.has(userId) || copiesLetGoElsewhere(userId)) return false;
  return withNativeOfflineLegacyDatabase((database) => (
    new Promise<boolean>((resolve, reject) => {
      const transaction = database.transaction(
        [NATIVE_OFFLINE_YGO_STORE, NATIVE_OFFLINE_YGO_UPDATE_STORE],
        "readwrite",
      );
      const metadataStore = transaction.objectStore(NATIVE_OFFLINE_YGO_STORE);
      const updateStore = transaction.objectStore(NATIVE_OFFLINE_YGO_UPDATE_STORE);
      let operationFailure: unknown;
      let compactionReady = false;
      const request = metadataStore.get(documentId);
      request.onsuccess = () => {
        try {
          const stored = request.result as LegacyYgoRecovery | YgoRecoveryMetadata | undefined;
          let metadata = parsedYgoRecoveryMetadata(stored, documentId);
          const legacy = stored as LegacyYgoRecovery | undefined;
          let nextSequence = metadata?.nextSequence ?? 0;
          let totalBytes = metadata?.totalBytes ?? 0;
          let updatesSinceCompaction = metadata?.updatesSinceCompaction ?? 0;
          if (!metadata && stored && "formatVersion" in stored) {
            throw invalidRecoveryState("Ygo recovery format is unsupported.");
          }
          if (!metadata && legacy?.update) {
            const legacyUpdate = new Uint8Array(legacy.update);
            // Carried over as it lay, in the clear, for the walk to seal.
            noteYgoRecoveryInClear(userId);
            updateStore.put({ documentId, sequence: nextSequence, update: legacyUpdate.slice() });
            nextSequence += 1;
            totalBytes += legacyUpdate.byteLength;
            updatesSinceCompaction += 1;
          }
          if (!Number.isSafeInteger(nextSequence + 1)) {
            throw invalidRecoveryState("Ygo recovery sequence is exhausted.");
          }
          updateStore.put({ documentId, sequence: nextSequence, ...kept });
          updatesSinceCompaction += 1;
          const lastLocalSequence = local ? nextSequence : metadata?.lastLocalSequence;
          const ownWriters = local && writers ? ownWritersWith(metadata, writers) : metadata?.ownWriters;
          metadata = {
            id: documentId,
            formatVersion: YGO_RECOVERY_FORMAT_VERSION,
            nextSequence: nextSequence + 1,
            totalBytes: totalBytes + update.byteLength,
            updatesSinceCompaction,
            updatedAt: Date.now(),
            localEdits: (metadata?.localEdits ?? false) || local,
            ...(lastLocalSequence === undefined ? {} : { lastLocalSequence }),
            ...(metadata?.serverHasThrough === undefined ? {} : { serverHasThrough: metadata.serverHasThrough }),
            ...(ownWriters === undefined ? {} : { ownWriters }),
            ...(metadata?.refusedBlocks === undefined ? {} : { refusedBlocks: metadata.refusedBlocks }),
            ...(metadata?.movedAway ? { movedAway: metadata.movedAway } : {}),
          };
          metadataStore.put(metadata);
          compactionReady = updatesSinceCompaction >= YGO_COMPACTION_WRITE_THRESHOLD;
        } catch (error) {
          operationFailure = error;
          transaction.abort();
        }
      };
      request.onerror = () => {
        operationFailure = request.error;
        transaction.abort();
      };
      transaction.oncomplete = () => resolve(compactionReady);
      transaction.onerror = () => reject(
        operationFailure ?? transaction.error ?? invalidRecoveryState("Unable to persist Ygo recovery update."),
      );
      transaction.onabort = () => reject(
        operationFailure ?? transaction.error ?? invalidRecoveryState("Unable to persist Ygo recovery update."),
      );
    })
  ));
}

/**
 * Applies the page's copy here, its updates in order, and says whether
 * compacting it now would change it (ygoRecoveryCompaction.ts): a copy kept
 * the oldest way to carry over, one of an older format, two updates or more
 * to merge, or one kept in the clear to seal. A copy as compact as it gets
 * isn't read again to find that out as its page opens.
 */
export async function replayYgoRecoveryUpdates(
  userId: string,
  pageId: string,
  apply: (update: Uint8Array) => void,
): Promise<boolean> {
  forgottenUsers.delete(userId);
  const documentId = ygoRecoveryId(userId, pageId);
  const custody = await ygoRecoveryCustody(userId);
  if (!custody) return false;
  let compactable = false;
  const kept = await withNativeOfflineLegacyDatabase((database) => (
    new Promise<StoredYgoUpdate[]>((resolve, reject) => {
      const transaction = database.transaction(
        [NATIVE_OFFLINE_YGO_STORE, NATIVE_OFFLINE_YGO_UPDATE_STORE],
      );
      const records: StoredYgoUpdate[] = [];
      let operationFailure: unknown;
      const fail = (error: unknown) => {
        operationFailure = error;
        transaction.abort();
      };
      const metadataRequest = transaction.objectStore(NATIVE_OFFLINE_YGO_STORE).get(documentId);
      metadataRequest.onsuccess = () => {
        try {
          const stored = metadataRequest.result as LegacyYgoRecovery | YgoRecoveryMetadata | undefined;
          const metadata = parsedYgoRecoveryMetadata(stored, documentId);
          const legacy = stored as LegacyYgoRecovery | undefined;
          if (!metadata) {
            if (stored && "formatVersion" in stored) {
              throw invalidRecoveryState("Ygo recovery format is unsupported.");
            }
            if (legacy?.update) records.push({ update: legacy.update });
            compactable = records.length > 0;
            return;
          }
          compactable = metadata.formatVersion !== YGO_RECOVERY_FORMAT_VERSION;
          const cursorRequest = transaction
            .objectStore(NATIVE_OFFLINE_YGO_UPDATE_STORE)
            .openCursor(IDBKeyRange.bound([documentId, 0], [documentId, Number.MAX_SAFE_INTEGER]));
          cursorRequest.onsuccess = () => {
            try {
              const cursor = cursorRequest.result;
              if (!cursor) {
                compactable ||= records.length >= 2
                  || (records.length === 1 && custody.key !== null && ygoUpdateInClear(records[0]));
                return;
              }
              const record = cursor.value as Partial<{ documentId: string; sequence: number }>;
              if (record.documentId !== documentId || !Number.isSafeInteger(record.sequence) || !isStoredYgoUpdate(record)) {
                throw invalidRecoveryState("Ygo recovery update is invalid.");
              }
              records.push(record);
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
      transaction.oncomplete = () => resolve(records);
      transaction.onerror = transaction.onabort = () => reject(
        operationFailure ?? transaction.error ?? invalidRecoveryState("Unable to read Ygo recovery updates."),
      );
    })
  ));
  // Opened after the read, in order: an update sealed under a key this tab hasn't is left as it is.
  for (const record of kept) {
    const update = await openedYgoUpdate(custody, documentId, record);
    if (update) apply(update);
  }
  return compactable;
}

/** An update as it lies in the log, at its place there. */
type NumberedYgoUpdate = StoredYgoUpdate & { sequence: number };

/** A page this device edited: every update kept for it, the copy's next sequence as read, and its own writers where known. */
export type YgoRecoveryLocalEdits = { pageId: string; updates: Uint8Array[]; through: number; writers?: readonly number[] };

/**
 * The pages an account edited on this device, with their updates; with
 * `unsent`, only those the server wasn't seen to hold since their last edit
 * here (noteYgoRecoveryServerHas); with `pageId`, that page alone; with
 * `sinceHeld`, only the updates kept since the server was last seen to hold
 * the copy — compaction never merges them with those before
 * (ygoRecoveryCompaction.ts) — which is what it may lack. An update that
 * can't be opened here is in none of them, and `through` ends before it: the
 * server was asked nothing of it, and it isn't taken for held.
 */
export async function listYgoRecoveryLocalEdits(userId: string, { unsent = false, pageId = "", sinceHeld = false } = {}): Promise<YgoRecoveryLocalEdits[]> {
  if (unsent && forgottenUsers.has(userId)) return [];
  const custody = await ygoRecoveryCustody(userId);
  if (!custody) return [];
  const read = await withNativeOfflineLegacyDatabase((database) => (
    new Promise<Array<{ pageId: string; documentId: string; through: number; writers?: number[]; stored: NumberedYgoUpdate[] }>>((resolve, reject) => {
      const transaction = database.transaction(
        [NATIVE_OFFLINE_YGO_STORE, NATIVE_OFFLINE_YGO_UPDATE_STORE],
      );
      const edited: Array<{ pageId: string; documentId: string; through: number; writers?: number[]; stored: NumberedYgoUpdate[] }> = [];
      const metadataRequest = transaction.objectStore(NATIVE_OFFLINE_YGO_STORE)
        .getAll(pageId ? IDBKeyRange.only(ygoRecoveryId(userId, pageId)) : ygoRecoveryRange(userId));
      metadataRequest.onsuccess = () => {
        for (const stored of metadataRequest.result as Array<Partial<YgoRecoveryMetadata>>) {
          if (!stored.localEdits || typeof stored.id !== "string") continue;
          if (unsent && !mayBeUnsent(stored)) continue;
          const [, editedPage] = JSON.parse(stored.id) as [string, string];
          const pageEdits = { pageId: editedPage, documentId: stored.id, through: stored.nextSequence ?? 0, writers: stored.ownWriters, stored: [] as NumberedYgoUpdate[] };
          edited.push(pageEdits);
          const from = sinceHeld ? stored.serverHasThrough ?? 0 : 0;
          const updatesRequest = transaction.objectStore(NATIVE_OFFLINE_YGO_UPDATE_STORE).getAll(
            IDBKeyRange.bound([stored.id, from], [stored.id, Number.MAX_SAFE_INTEGER]),
          );
          updatesRequest.onsuccess = () => {
            for (const record of updatesRequest.result as unknown[]) {
              if (isStoredYgoUpdate(record)) pageEdits.stored.push(record as NumberedYgoUpdate);
            }
          };
        }
      };
      transaction.oncomplete = () => resolve(edited);
      transaction.onerror = () => reject(transaction.error ?? invalidRecoveryState("Unable to read Ygo recovery updates."));
      transaction.onabort = () => reject(transaction.error ?? invalidRecoveryState("Unable to read Ygo recovery updates."));
    })
  ));
  const edits: YgoRecoveryLocalEdits[] = [];
  for (const page of read) {
    const updates: Uint8Array[] = [];
    let through = page.through;
    for (const record of page.stored) {
      const update = await openedYgoUpdate(custody, page.documentId, record);
      if (update) updates.push(update);
      else through = Math.min(through, record.sequence);
    }
    edits.push({ pageId: page.pageId, updates, through, ...(page.writers ? { writers: page.writers } : {}) });
  }
  return edits;
}

/** A page whose copy here the server may lack some of, up to `through`. */
export type YgoRecoveryUnsentPage = { pageId: string; through: number; refusedBlocks?: readonly string[]; movedAway?: { title: string } };

/**
 * The pages an account edited on this device that the server wasn't seen to
 * hold since their last edit here, or refused blocks of, by their copies'
 * next sequence, without opening their updates (listYgoRecoveryLocalEdits
 * opens them).
 */
export async function listYgoRecoveryUnsentPages(userId: string): Promise<YgoRecoveryUnsentPage[]> {
  if (forgottenUsers.has(userId)) return [];
  return withNativeOfflineLegacyDatabase((database) => (
    new Promise<YgoRecoveryUnsentPage[]>((resolve, reject) => {
      const request = database.transaction(NATIVE_OFFLINE_YGO_STORE).objectStore(NATIVE_OFFLINE_YGO_STORE).getAll(ygoRecoveryRange(userId));
      request.onsuccess = () => resolve((request.result as Array<Partial<YgoRecoveryMetadata>>)
        .filter((stored) => stored.localEdits && typeof stored.id === "string" && (mayBeUnsent(stored) || stored.refusedBlocks?.length))
        .map((stored) => ({ pageId: (JSON.parse(stored.id as string) as [string, string])[1], through: stored.nextSequence ?? 0,
          ...(stored.refusedBlocks?.length ? { refusedBlocks: stored.refusedBlocks } : {}), ...(stored.movedAway ? { movedAway: stored.movedAway } : {}) })));
      request.onerror = () => reject(request.error ?? invalidRecoveryState("Unable to read Ygo recovery state."));
    })
  ));
}

/** Notes that the server holds the page's copy up to `through` (YgoRecoveryLocalEdits); edits after it it may lack. */
export async function noteYgoRecoveryServerHas(userId: string, pageId: string, through: number): Promise<void> {
  if (forgottenUsers.has(userId)) return;
  const documentId = ygoRecoveryId(userId, pageId);
  return withNativeOfflineLegacyDatabase((database) => (
    new Promise<void>((resolve, reject) => {
      const transaction = database.transaction(NATIVE_OFFLINE_YGO_STORE, "readwrite");
      const store = transaction.objectStore(NATIVE_OFFLINE_YGO_STORE);
      const request = store.get(documentId);
      request.onsuccess = () => {
        const stored = request.result as YgoRecoveryMetadata | undefined;
        // A copy let go meanwhile isn't made again.
        if (stored?.formatVersion !== YGO_RECOVERY_FORMAT_VERSION || (stored.serverHasThrough ?? -1) >= through) return;
        // Held whole, it lacks nothing of any writer here.
        store.put({ ...stored, serverHasThrough: through, ...(through >= stored.nextSequence ? { ownWriters: [] } : {}) } satisfies YgoRecoveryMetadata);
      };
      transaction.oncomplete = () => resolve();
      transaction.onerror = transaction.onabort = () => reject(transaction.error ?? invalidRecoveryState("Unable to note Ygo recovery state."));
    })
  ));
}

/**
 * Notes that the server may lack what this device wrote in the pages' copies
 * changed since `since`, whatever it was seen to hold: another server goes on
 * from where it was a moment before (answeredLately.ts).
 */
export async function noteYgoRecoveryServerMayLack(userId: string, since: number): Promise<void> {
  if (forgottenUsers.has(userId)) return;
  return withNativeOfflineLegacyDatabase((database) => (
    new Promise<void>((resolve, reject) => {
      const transaction = database.transaction(NATIVE_OFFLINE_YGO_STORE, "readwrite");
      const request = transaction.objectStore(NATIVE_OFFLINE_YGO_STORE).openCursor(ygoRecoveryRange(userId));
      request.onsuccess = () => {
        const cursor = request.result;
        if (!cursor) return;
        const { serverHasThrough, ...stored } = cursor.value as YgoRecoveryMetadata;
        if (stored.localEdits && serverHasThrough !== undefined && stored.updatedAt >= since) cursor.update(stored);
        cursor.continue();
      };
      transaction.oncomplete = () => resolve();
      transaction.onerror = transaction.onabort = () => reject(transaction.error ?? invalidRecoveryState("Unable to note Ygo recovery state."));
    })
  ));
}

/** Removes an account's page copies from this device, as at sign-out. */
export async function forgetYgoRecovery(userId: string): Promise<void> {
  forgottenUsers.add(userId);
  return withNativeOfflineLegacyDatabase((database) => (
    new Promise<void>((resolve, reject) => {
      const transaction = database.transaction(
        [NATIVE_OFFLINE_YGO_STORE, NATIVE_OFFLINE_YGO_UPDATE_STORE],
        "readwrite",
      );
      const range = ygoRecoveryRange(userId);
      transaction.objectStore(NATIVE_OFFLINE_YGO_STORE).delete(range);
      transaction.objectStore(NATIVE_OFFLINE_YGO_UPDATE_STORE).delete(
        IDBKeyRange.bound([range.lower], [range.upper]),
      );
      transaction.oncomplete = () => {
        changesWent("text", userId);
        resolve();
      };
      transaction.onerror = () => reject(transaction.error ?? invalidRecoveryState("Unable to remove Ygo recovery updates."));
      transaction.onabort = () => reject(transaction.error ?? invalidRecoveryState("Unable to remove Ygo recovery updates."));
    })
  ));
}

/** The pages this device keeps a copy of the words of for the account. */
export async function listYgoRecoveryPages(userId: string): Promise<string[]> {
  if (forgottenUsers.has(userId)) return [];
  return withNativeOfflineLegacyDatabase((database) => (
    new Promise<string[]>((resolve, reject) => {
      const request = database.transaction(NATIVE_OFFLINE_YGO_STORE).objectStore(NATIVE_OFFLINE_YGO_STORE).getAllKeys(ygoRecoveryRange(userId));
      request.onsuccess = () => resolve(request.result.map((id) => (JSON.parse(String(id)) as [string, string])[1]));
      request.onerror = () => reject(request.error ?? invalidRecoveryState("Unable to read Ygo recovery state."));
    })
  ));
}

/**
 * Removes one page's copy from this device, as when the page turned
 * read-only for the account and the edits it kept can't be saved; with
 * `unlessUnsent`, only one the server was seen to hold all of, judged as it
 * goes (listYgoRecoveryUnsentPages).
 */
export async function forgetYgoRecoveryPage(userId: string, pageId: string, { unlessUnsent = false } = {}): Promise<void> {
  const documentId = ygoRecoveryId(userId, pageId);
  return withNativeOfflineLegacyDatabase((database) => (
    new Promise<void>((resolve, reject) => {
      const transaction = database.transaction(
        [NATIVE_OFFLINE_YGO_STORE, NATIVE_OFFLINE_YGO_UPDATE_STORE],
        "readwrite",
      );
      const forget = () => {
        transaction.objectStore(NATIVE_OFFLINE_YGO_STORE).delete(documentId);
        transaction.objectStore(NATIVE_OFFLINE_YGO_UPDATE_STORE).delete(
          IDBKeyRange.bound([documentId, 0], [documentId, Number.MAX_SAFE_INTEGER]),
        );
      };
      if (unlessUnsent) {
        const read = transaction.objectStore(NATIVE_OFFLINE_YGO_STORE).get(documentId);
        read.onsuccess = () => {
          const stored = read.result as Partial<YgoRecoveryMetadata> | undefined;
          if (!stored?.localEdits || !(mayBeUnsent(stored) || stored.refusedBlocks?.length)) forget();
        };
      } else {
        forget();
      }
      transaction.oncomplete = () => resolve();
      transaction.onerror = () => reject(transaction.error ?? invalidRecoveryState("Unable to remove Ygo recovery updates."));
      transaction.onabort = () => reject(transaction.error ?? invalidRecoveryState("Unable to remove Ygo recovery updates."));
    })
  ));
}
