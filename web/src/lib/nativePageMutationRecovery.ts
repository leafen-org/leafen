import type {
  NativePageMutationLegacyTurn,
  NativePageMutationReplayTurn,
} from "./nativePageMutationOutbox";
import { metDeviceStoreKept } from "./deviceStoreLock";
import { onKeptChangesLeft } from "./deviceStoreLaneWatch";
import { createRetryPacing, type RetryPacing } from "./retryPacing";

export type NativePageMutationRecoveryStage = "legacy" | "replay" | "refresh";

export interface NativePageMutationRecovery {
  dispose(): void;
  /** A turn, and its end; `now` for a person's press, past the pause after one that waited for the server. */
  flush(now?: boolean): Promise<void>;
  trigger(): void;
  /** How long until a turn set for later goes, in ms; null with none set. */
  dueIn(): number | null;
}

const BUSY_RETRY_MS = 500;
const BUSY_RETRY_MAX_MS = 2_000;

export function createNativePageMutationRecovery(options: {
  isOnline(): boolean;
  migrateLegacy(): Promise<NativePageMutationLegacyTurn>;
  /** A turn ended with nothing waiting here, whoever sent it; `unreadable` with entries left that wait for no server. */
  onCaughtUp?: (unreadable?: boolean) => void;
  onCommitted?: (count: number) => Promise<void> | void;
  onDeferred?: () => void;
  /** What waits, waits only for pages an operation holds for now: it is sent again soon, without a word. */
  onBusy?: () => void;
  onError?: (error: unknown, stage: NativePageMutationRecoveryStage) => void;
  /** When a turn goes after one that waited for the server (retryPacing.ts). */
  pacing?: RetryPacing;
  replay(): Promise<NativePageMutationReplayTurn>;
  schedule?: (work: () => Promise<void>) => void;
}): NativePageMutationRecovery {
  const schedule = options.schedule ?? ((work: () => Promise<void>) => {
    globalThis.setTimeout(() => void work(), 0);
  });
  let committedSincePublication = 0;
  let disposed = false;
  let running = false;
  let scheduled = false;
  let triggerAfterRun = false;
  // While an operation holds a page (a move, a database turned into a page),
  // its writes go again soon after — not half a minute later as for a server
  // away — so the page reads again once it is let go (BUSY_RETRY_MS, doubling).
  // So does a turn that met this device's store kept past the wait elsewhere
  // (deviceStoreLock.ts metDeviceStoreKept), given up as it opened it or
  // ending with what the server took still kept: nothing else asks for one
  // given up again, and what the store keeps stayed there till something did
  // (2026-12-07: a tab reloaded on 30,000 lines just pasted, the tab beside
  // sending them, gave up its turn as the store was kept, and the 30 parts
  // the server had taken stayed kept on the device, waiting for it, minutes
  // on); one that ended so went again at once, and met it again every tenth
  // of a second while the store was kept (2026-12-07, a window shown).
  let busyTimer: ReturnType<typeof globalThis.setTimeout> | undefined;
  let busyTries = 0;
  const retryWhileBusy = () => {
    if (disposed || busyTimer !== undefined) return;
    const delay = Math.min(BUSY_RETRY_MAX_MS, BUSY_RETRY_MS * 2 ** busyTries);
    busyTries += 1;
    busyTimer = globalThis.setTimeout(() => { busyTimer = undefined; queueTurn(); }, delay);
  };
  const waiters = new Set<{
    reject(error: unknown): void;
    resolve(): void;
  }>();

  const settleWaiters = (error?: unknown) => {
    const current = [...waiters];
    waiters.clear();
    for (const waiter of current) {
      if (error === undefined) waiter.resolve();
      else waiter.reject(error);
    }
  };

  const reportError = (error: unknown, stage: NativePageMutationRecoveryStage) => {
    try {
      options.onError?.(error, stage);
    } catch {
      // A presentation callback never replaces the recovery failure.
    }
  };

  const startTurn = () => {
    if (disposed || scheduled) return;
    if (running) {
      triggerAfterRun = true;
      return;
    }
    scheduled = true;
    schedule(async () => {
      scheduled = false;
      await runTurn();
    });
  };
  // Whatever asks for a turn — the server answering again, the browser back
  // online, a change kept, the window shown — gets one only once the pause
  // after a turn that waited for the server has passed (retryPacing.ts), one
  // turn however often it was asked meanwhile: every one of them asked again
  // as a write that failed at once marked the server away and the next read
  // answered marked it back (2026-11-21, ~100 sends in half a second).
  const pacing = options.pacing ?? createRetryPacing();
  const queueTurn = (now = false) => {
    if (disposed || scheduled) return;
    if (running) {
      triggerAfterRun = true;
      return;
    }
    pacing.request(startTurn, now);
  };
  // What another tab left kept as it stopped or went, with no tab sending
  // it, goes in a turn here (deviceStoreLaneWatch.ts): nothing of this tab's
  // own asked for one (2026-12-08: a page stopped after 3 of a paste's 30
  // parts went, and the 27 left waited, two tabs beside it idle).
  const stopLeft = onKeptChangesLeft(() => queueTurn());

  const runTurn = async () => {
    if (disposed) return;
    if (!options.isOnline()) {
      settleWaiters();
      return;
    }
    if (running) {
      triggerAfterRun = true;
      return;
    }
    running = true;
    let shouldContinue = false;
    let failure: unknown;
    try {
      const began = Date.now();
      let legacy: NativePageMutationLegacyTurn;
      try {
        legacy = await options.migrateLegacy();
      } catch (error) {
        reportError(error, "legacy");
        failure = error;
        if (metDeviceStoreKept(began, { error })) retryWhileBusy();
        return;
      }
      let replay: NativePageMutationReplayTurn;
      try {
        replay = await options.replay();
      } catch (error) {
        reportError(error, "replay");
        failure = error;
        if (metDeviceStoreKept(began, { error })) retryWhileBusy();
        return;
      }
      // What the server refused and the outbox dropped is read back from it too.
      committedSincePublication += replay.committed + (replay.refused ?? 0);
      shouldContinue = legacy.hasMore || replay.hasMore;
      const storeKept = metDeviceStoreKept(began, replay);
      // A page held for now has its own pause (retryWhileBusy).
      if (replay.deferred && !replay.busy) pacing.waited();
      else pacing.answered();
      if (replay.deferred && replay.busy) {
        options.onBusy?.();
        retryWhileBusy();
        shouldContinue = false;
      } else if (replay.deferred) {
        options.onDeferred?.();
        shouldContinue = false;
      } else if (storeKept) {
        retryWhileBusy();
        shouldContinue = false;
      }
      if (!replay.busy && !storeKept) busyTries = 0;
      if (!shouldContinue && committedSincePublication > 0) {
        try {
          await options.onCommitted?.(committedSincePublication);
          committedSincePublication = 0;
        } catch (error) {
          reportError(error, "refresh");
          failure = error;
        }
      }
      if (!shouldContinue && !replay.deferred && !storeKept && failure === undefined) options.onCaughtUp?.(replay.unreadable === true);
    } finally {
      running = false;
      const next = shouldContinue || triggerAfterRun;
      triggerAfterRun = false;
      if (next) queueTurn();
      else settleWaiters(failure);
    }
  };

  return {
    dispose() {
      disposed = true;
      stopLeft();
      pacing.dispose();
      if (busyTimer !== undefined) globalThis.clearTimeout(busyTimer);
      settleWaiters(new Error("Page-mutation recovery is disposed."));
    },
    flush(now = false) {
      if (disposed) {
        return Promise.reject(new Error("Page-mutation recovery is disposed."));
      }
      return new Promise<void>((resolve, reject) => {
        waiters.add({ reject, resolve });
        queueTurn(now);
      });
    },
    trigger: () => queueTurn(),
    dueIn: () => pacing.dueIn(),
  };
}
