import {
  createOutboxCrossTabInvalidation,
  type OutboxCrossTabInvalidationBounds,
  type OutboxCrossTabInvalidationHost,
} from "./outboxCrossTabInvalidation";
import {
  createIndexedDbOutboxStorage,
  type OutboxIndexedDbBounds,
  type OutboxIndexedDbStorage,
} from "./outboxIndexedDbStorage";
import { awaitLocalDurableStoreGate, resolveLocalDurableStoreBox } from "./localDurableStoreBox";
import { onLocalEncryptionModeChange } from "./localLock";
import { changesWent, letGoFirst } from "../../../shared-web/src/changesLetGo";
import {
  createOutboxPendingSignals,
  type OutboxPendingSettlement,
  type OutboxPendingSignalBounds,
  type OutboxSettlementOutcome,
} from "./outboxPendingSignals";
import {
  createOutboxSettlementCoordinator,
  outboxDurabilityError,
  type OutboxDurabilityReceipt,
  type OutboxRecoveryResult,
  type OutboxSettlementCoordinatorBounds,
} from "./outboxSettlementCoordinator";
import { createOutboxSealedStorage } from "./outboxSealedStorage";
import { outboxRememberingEmpty } from "./outboxEmptyMemory";
import type { OutboxStorageModel } from "./outboxStorageModel";
import type { OutboxCausalityBounds } from "./outboxOperationCausality";
import type {
  OutboxEntry,
  OutboxOp,
  RejectedMutationRecoveryOutboxOp,
} from "./outboxOperationTypes";
import { logProductError } from "./safeErrorLog";
import { DEVICE_STORE_FAILED, isDeviceStoreLockWaitExceeded, requestDeviceStoreLane, requestDeviceStoreLock, type DeviceStoreLockManager } from "./deviceStoreLock";
import { tellWriting, watchKeptChanges } from "./deviceStoreLaneWatch";

export type OutboxWebLockManager = DeviceStoreLockManager;

export interface OutboxBrowserRuntimeBounds {
  coordinator: OutboxSettlementCoordinatorBounds;
  database: OutboxIndexedDbBounds;
  invalidation: OutboxCrossTabInvalidationBounds;
  maxUserIdCharacters: number;
  operation: OutboxCausalityBounds;
  pending: OutboxPendingSignalBounds;
}

export interface OutboxBrowserRuntimeOptions {
  bounds: OutboxBrowserRuntimeBounds;
  clock?: () => number;
  factory?: IDBFactory;
  invalidationHost?: OutboxCrossTabInvalidationHost | null;
  locks?: OutboxWebLockManager | null;
  onCustodyInvalidated?: () => void;
  /**
   * Hears that the store went under this runtime (its connection closed by
   * the browser, the site's data cleared — outboxIndexedDbPrimitives.ts
   * keptDatabaseConnection), which is disposed with it: the next step asked
   * for opens the store from its start, its key with it.
   */
  onStoreLost?: () => void;
  /** Kept apart from other servers' outboxes in the same origin. */
  scope?: string;
  tabId: string;
  userId: string;
}

export interface OutboxReplayStepInput {
  afterSeq: number | null;
  limit: number;
  /**
   * The entry a step goes up to, a change just made: the entries kept after
   * it aren't read. Read to the step's limit, each change made while older
   * ones waited for the server read every one kept behind it, and Enters
   * typed faster than the server answered read more at each.
   */
  through?: string;
}

export interface OutboxReplayItem {
  entry: OutboxEntry;
  receipt: OutboxDurabilityReceipt;
}

export interface OutboxReplayStep {
  items: OutboxReplayItem[];
  nextAfterSeq: number | null;
}

export interface OutboxBrowserRuntime {
  advanceRecovery(
    receipt: OutboxDurabilityReceipt,
    recovery?: RejectedMutationRecoveryOutboxOp,
  ): Promise<OutboxRecoveryResult>;
  clearEmptyUnderCustody(): Promise<void>;
  discardAllEntries(): Promise<void>;
  dispose(): Promise<void>;
  durablePendingCount(): Promise<number>;
  hasAnyEntries(): Promise<boolean>;
  listReplayStep(input: OutboxReplayStepInput): Promise<OutboxReplayStep>;
  pendingCount(): number;
  runCustodyExclusive<T>(work: () => Promise<T>): Promise<T>;
  /**
   * The outbox's sending lane, for a change just made or a replay: taken
   * over from a tab that keeps it past the wait, and `taken` tells the work
   * when another tab took it over in turn (deviceStoreLock.ts).
   */
  runReplayExclusive<T>(work: (taken: AbortSignal) => Promise<T>): Promise<T>;
  set(entryKey: string, operation: OutboxOp): Promise<OutboxDurabilityReceipt>;
  settle(
    receipt: OutboxDurabilityReceipt,
    outcome: OutboxSettlementOutcome,
  ): Promise<boolean>;
  settleAsRecovery(
    receipt: OutboxDurabilityReceipt,
    recovery: RejectedMutationRecoveryOutboxOp,
  ): Promise<OutboxRecoveryResult>;
  subscribeChanges(listener: () => void): () => void;
  /** Hears only what another tab changed in the outbox. */
  subscribeChangesElsewhere(listener: () => void): () => void;
  subscribePending(
    listener: (pendingCount: number, settlement?: OutboxPendingSettlement) => void,
  ): () => void;
}

export type OutboxBrowserRuntimeOpenResult =
  | { kind: "network-only" }
  | { kind: "unavailable" }
  | { kind: "ready"; runtime: OutboxBrowserRuntime };

function assertPositiveSafeInteger(value: number, label: string): void {
  if (!Number.isSafeInteger(value) || value <= 0) {
    throw new RangeError(`${label} must be a positive safe integer.`);
  }
}

function assertIdentity(value: string, maximum: number, label: string): void {
  if (typeof value !== "string" || value.length === 0 || value.length > maximum) {
    throw new RangeError(`${label} exceeds its configured character bound.`);
  }
}

function resolveLocks(
  supplied: OutboxWebLockManager | null | undefined,
): OutboxWebLockManager | null {
  if (supplied !== undefined) return supplied;
  try {
    const candidate = globalThis.navigator?.locks;
    return candidate && typeof candidate.request === "function"
      ? candidate as unknown as OutboxWebLockManager
      : null;
  } catch {
    return null;
  }
}

function observeRuntimeError(error: unknown, stage: string): void {
  logProductError("warn", "outbox.persistence", error, { causeStage: stage });
}

/** Runs a read of the store or its opening, whose failure is the store's own (deviceStoreLock.ts isDeviceStoreOut). */
async function storeStep<T>(work: () => Promise<T>, causeStage: string): Promise<T> {
  try {
    return await work();
  } catch (error) {
    throw isDeviceStoreLockWaitExceeded(error) ? error : outboxDurabilityError(error, causeStage);
  }
}

function createReadyRuntime(
  options: OutboxBrowserRuntimeOptions,
  name: string,
  locks: OutboxWebLockManager | null,
  keptStorage: OutboxStorageModel,
  databaseStorage: OutboxIndexedDbStorage,
): OutboxBrowserRuntime {
  // This tab reads an outbox it found empty again only once something was
  // written to it, here or by another tab (outboxEmptyMemory.ts).
  const emptyMemory = outboxRememberingEmpty(keptStorage, options.tabId, options.clock ?? Date.now);
  const storage = emptyMemory.storage;
  const pending = createOutboxPendingSignals(options.bounds.pending, {
    onListenerError: (error) => observeRuntimeError(error, "outbox.pending.listener"),
  });
  const invalidation = createOutboxCrossTabInvalidation(
    options.bounds.invalidation,
    {
      ...(options.invalidationHost === undefined
        ? {}
        : { host: options.invalidationHost }),
      onError: (error) => observeRuntimeError(error, "outbox.invalidation.browser"),
    },
  );
  invalidation.subscribe(emptyMemory.forget);
  // The store's own steps wait for its lock as long as this tab's steps
  // before them hold it, and for another tab's only so long
  // (deviceStoreLock.ts). One that waited out a lock change writes nothing
  // sealed with the key that change let go: it fails as an unavailable
  // store does, as the record cache's steps do (recordCacheBrowserRuntime.ts).
  const runExclusive = <T>(work: () => Promise<T>): Promise<T> => (
    locks
      ? requestDeviceStoreLock(locks, name, () => {
          if (disposed) throw new Error("Browser outbox runtime is disposed.");
          // Said before the store changes, not only after: a tab stopped between the two leaves the tabs beside looking.
          tellWriting(`${name}:replay`);
          return work();
        })
      : work()
  );
  const coordinator = createOutboxSettlementCoordinator({
    bounds: options.bounds.coordinator,
    clock: options.clock ?? Date.now,
    invalidation,
    operationBounds: options.bounds.operation,
    pending,
    runExclusive,
    storage,
    storeKeptElsewhere: isDeviceStoreLockWaitExceeded,
    tabId: options.tabId,
    userId: options.userId,
  });
  const inFlight = new Set<Promise<unknown>>();
  const subscriptions = new Set<() => void>();
  let disposed = false;
  // What another tab left kept as it stopped or went, with no tab at the
  // sending lane, goes in this tab's turn (deviceStoreLaneWatch.ts).
  if (locks) {
    subscriptions.add(watchKeptChanges(`${name}:replay`, {
      changedElsewhere: (listener) => invalidation.subscribeElsewhere(listener),
      keeps: () => runtime.hasAnyEntries(),
    }));
  }
  let disposePromise: Promise<void> | null = null;

  const assertActive = () => {
    if (disposed) throw Object.assign(new Error("Browser outbox runtime is disposed."), { name: DEVICE_STORE_FAILED });
  };
  const track = <T>(operation: Promise<T>): Promise<T> => {
    inFlight.add(operation);
    void operation.then(
      () => inFlight.delete(operation),
      () => inFlight.delete(operation),
    );
    return operation;
  };
  const start = <T>(operation: () => Promise<T>): Promise<T> => {
    try {
      assertActive();
      return track(operation());
    } catch (error) {
      return Promise.reject(error);
    }
  };
  const subscribe = (start: () => () => void): (() => void) => {
    assertActive();
    const stop = start();
    let active = true;
    const unsubscribe = () => {
      if (!active) return;
      active = false;
      subscriptions.delete(unsubscribe);
      stop();
    };
    subscriptions.add(unsubscribe);
    return unsubscribe;
  };

  const runtime: OutboxBrowserRuntime = {
    advanceRecovery(receipt, recovery) {
      return start(() => coordinator.advanceRecovery(receipt, recovery));
    },

    clearEmptyUnderCustody() {
      return start(async () => {
        const page = await storage.listEntries({ afterSeq: null, limit: 1 });
        if (page.entries.length > 0) {
          throw new Error("Durable outbox must be empty before custody changes.");
        }
        // The caller already owns the same user-scoped Web Lock. Clear raw
        // schema metadata without trying to open old ciphertext through the
        // next custody key.
        await databaseStorage.clear();
      });
    },

    discardAllEntries() {
      return start(async () => {
        // Only an explicit sign-out discard reaches here. The clear takes the
        // same user-scoped lock as every durable batch so no write lands
        // halfway through it, and the pending count drops with it.
        await runExclusive(() => storage.clear());
        changesWent("changes", options.userId);
        pending.clearUser(options.userId);
        try {
          invalidation.schedule();
        } catch (error) {
          observeRuntimeError(error, "outbox.invalidation.discard");
        }
      });
    },

    dispose() {
      if (disposePromise) return disposePromise;
      disposed = true;
      for (const unsubscribe of [...subscriptions]) unsubscribe();
      disposePromise = Promise.allSettled([...inFlight]).then(() => {
        try {
          invalidation.dispose();
        } catch (error) {
          observeRuntimeError(error, "outbox.invalidation.dispose");
        }
        try {
          databaseStorage.close();
        } catch (error) {
          observeRuntimeError(error, "outbox.storage.close");
        }
      });
      return disposePromise;
    },

    durablePendingCount() {
      return start(() => storeStep(() => storage.countEntries(), "outbox.read"));
    },

    // Counted, not read: a big change's first part is a file the page reads back on its own thread.
    hasAnyEntries() {
      return start(() => storeStep(async () => (await storage.countEntries()) > 0, "outbox.read"));
    },

    listReplayStep(input) {
      return start(async () => {
        const page = await storeStep(() => storage.listEntries({
          afterSeq: input.afterSeq,
          limit: input.limit,
          tabId: options.tabId,
          ...(input.through === undefined ? {} : { through: input.through }),
        }), "outbox.read");
        return {
          items: page.entries.map((entry) => ({
            entry,
            receipt: {
              entryKey: entry.entryKey,
              generation: pending.generation(options.userId, entry.entryKey),
              tabId: entry.tabId,
              updatedAt: entry.updatedAt,
              userId: options.userId,
            },
          })),
          nextAfterSeq: page.nextAfterSeq,
        };
      });
    },

    pendingCount() {
      assertActive();
      return pending.pendingCount(options.userId);
    },

    runCustodyExclusive(work) {
      return start(() => (
        locks
          ? requestDeviceStoreLock(locks, name, work, 10_000)
          : Promise.reject(new Error(
              "Cross-tab custody exclusion is unavailable.",
            ))
      ));
    },

    // Taken over from a tab that keeps it past the wait (2026-10-17: a tab
    // left holding it held every other tab's sending).
    runReplayExclusive(work) {
      return start(() => (
        locks
          ? requestDeviceStoreLane(locks, `${name}:replay`, work)
          : work(new AbortController().signal)
      ));
    },

    set(entryKey, operation) {
      return start(() => coordinator.set(entryKey, operation));
    },

    settle(receipt, outcome) {
      return start(() => coordinator.settle(receipt, outcome));
    },

    settleAsRecovery(receipt, recovery) {
      return start(() => coordinator.settleAsRecovery(receipt, recovery));
    },

    subscribeChanges(listener) {
      return subscribe(() => invalidation.subscribe(listener));
    },

    subscribeChangesElsewhere(listener) {
      return subscribe(() => invalidation.subscribeElsewhere(listener));
    },

    subscribePending(listener) {
      return subscribe(() => pending.subscribe((event) => {
        if (event.userId !== options.userId) return;
        listener(event.pendingCount, event.settlement);
      }));
    },
  };
  let custodyInvalidated = false;
  const unsubscribeMode = onLocalEncryptionModeChange(() => {
    if (custodyInvalidated || disposed) return;
    custodyInvalidated = true;
    void runtime.dispose().then(() => {
      try {
        options.onCustodyInvalidated?.();
      } catch (error) {
        observeRuntimeError(error, "outbox.custody.rebuild");
      }
    });
  });
  subscriptions.add(unsubscribeMode);
  return runtime;
}

export async function createOutboxBrowserRuntime(
  options: OutboxBrowserRuntimeOptions,
): Promise<OutboxBrowserRuntimeOpenResult> {
  assertPositiveSafeInteger(options.bounds.maxUserIdCharacters, "maxUserIdCharacters");
  assertIdentity(
    options.userId,
    Math.min(
      options.bounds.maxUserIdCharacters,
      options.bounds.pending.maxUserIdCharacters,
    ),
    "userId",
  );
  assertIdentity(
    options.tabId,
    options.bounds.database.storage.maxTabIdCharacters,
    "tabId",
  );
  const name = `leafen-outbox:${options.userId}${options.scope ?? ""}`;
  if (name.length > options.bounds.database.maxDatabaseNameCharacters) {
    throw new RangeError("Browser outbox database name exceeds its configured bound.");
  }
  const locks = resolveLocks(options.locks);
  const openExclusive = <T>(work: () => Promise<T>): Promise<T> => (
    locks
      ? requestDeviceStoreLock(locks, name, work)
      : work()
  );

  // The person's answer to the passphrase lock comes first, outside the
  // store's lock (localDurableStoreBox.ts).
  const gate = await awaitLocalDurableStoreGate(options.userId);
  return storeStep(() => openExclusive(async () => {
    const custody = await resolveLocalDurableStoreBox({
      ...(options.factory === undefined ? {} : { factory: options.factory }),
      gate,
      maxDatabaseNameCharacters: options.bounds.database.maxDatabaseNameCharacters,
      storeName: name,
      userId: options.userId,
    });
    if (custody.kind === "network-only") return { kind: "network-only" };
    if (custody.kind === "unavailable") return { kind: "unavailable" };

    let runtime: OutboxBrowserRuntime | null = null;
    const databaseStorage = createIndexedDbOutboxStorage({
      bounds: options.bounds.database,
      ...(options.factory === undefined ? {} : { factory: options.factory }),
      name,
      onLost() {
        void runtime?.dispose();
        options.onStoreLost?.();
      },
    });
    if (!databaseStorage) return { kind: "unavailable" };
    // What the person let go of while the store didn't answer goes before anything in it is read or sent.
    await letGoFirst("changes", ({ upTo }) => databaseStorage.clear(upTo), options.userId);
    const storage = custody.kind === "sealed"
      ? createOutboxSealedStorage(databaseStorage, {
          box: custody.box,
          maxMutationsPerBatch: options.bounds.database.storage.maxMutationsPerBatch,
          storageName: name,
        })
      : databaseStorage;
    runtime = createReadyRuntime(options, name, locks, storage, databaseStorage);
    return { kind: "ready", runtime };
  }), "outbox.open");
}
