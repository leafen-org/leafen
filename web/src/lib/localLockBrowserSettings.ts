import {
  changeLocalDataPassphrase,
  createLocalDataPassphraseBox,
  localBoxIfSettled,
  primeUnlockedGate,
  removeLocalDataPassphraseBox,
  resetGateToDevice,
  setLocalEncryptionMode,
  unlockLocalData,
} from "./localLock";
import { createLocalLockSettings } from "./localLockSettings";
import type { LocalSecretBox } from "./localSecretBox";
import { localFirstProductCache } from "./localFirstProductCache";
import { logProductError } from "./safeErrorLog";
import { carryFilesToSendUnderCustody } from "./filesToSendStore";
import { carryHtmlKeptUnderCustody } from "./htmlFrameKept";
import { carryYgoRecoveryUnderCustody } from "./ygoRecoveryCarry";

const MAX_FLUSH_TURNS = 32;

export interface LocalLockMutationOutbox {
  clearEmptyUnderCustody(): Promise<void>;
  hasPending(): Promise<boolean>;
  replay(): Promise<{
    committed: number;
    deferred: boolean;
    hasMore: boolean;
  }>;
  resetCustody(): Promise<void>;
  runCustodyExclusive<Result>(work: () => Promise<Result>): Promise<Result>;
}

export function createBrowserLocalLockSettings(options: {
  mutationOutbox: LocalLockMutationOutbox;
  userId: string;
}) {
  const observePassphraseFailure = (stage: string, error: unknown) => {
    logProductError("warn", "local-lock.settings", error, {
      causeStage: stage,
    });
  };
  const settings = createLocalLockSettings<LocalSecretBox>({
    changeBox: (currentPassphrase, nextPassphrase) => (
      changeLocalDataPassphrase(
        options.userId,
        currentPassphrase,
        nextPassphrase,
        { onFailure: observePassphraseFailure },
      )
    ),
    clearCaches: async (userId, change) => {
      await localFirstProductCache.carryUnderCustody(userId, change);
      // The page copies' text goes under the next key too; what can't be is kept as it is.
      await carryYgoRecoveryUnderCustody(userId, change).catch((error: unknown) => observePassphraseFailure("carry-page-copies", error));
      await carryFilesToSendUnderCustody(userId, change).catch((error: unknown) => observePassphraseFailure("carry-files-to-send", error));
      await carryHtmlKeptUnderCustody(userId, change).catch((error: unknown) => observePassphraseFailure("carry-html-kept", error));
      await options.mutationOutbox.clearEmptyUnderCustody();
    },
    createBox: (passphrase) => createLocalDataPassphraseBox(
      options.userId,
      passphrase,
      { onFailure: observePassphraseFailure },
    ),
    async flushPending() {
      for (let turn = 0; turn < MAX_FLUSH_TURNS; turn += 1) {
        if (!(await options.mutationOutbox.hasPending())) return;
        const result = await options.mutationOutbox.replay();
        if (result.deferred || !result.hasMore) return;
      }
    },
    pendingCount: async () => await options.mutationOutbox.hasPending() ? 1 : 0,
    onFailure: observePassphraseFailure,
    prime: primeUnlockedGate,
    removeBox: () => removeLocalDataPassphraseBox(options.userId),
    resetDurableRuntimes: async () => {
      await Promise.all([
        options.mutationOutbox.resetCustody(),
        localFirstProductCache.resetRuntime(),
      ]);
    },
    resetToDevice: resetGateToDevice,
    runCustodyExclusive: (work) => options.mutationOutbox.runCustodyExclusive(work),
    // The account's own lock: another account's on this device is not changed by it.
    setMode: (mode) => setLocalEncryptionMode(options.userId, mode),
    async unlockFirst(passphrase) {
      const settled = localBoxIfSettled(options.userId);
      // Opened here already, or no lock to open.
      if (settled !== "pending" && settled !== null) return "ok";
      const unlocked = await unlockLocalData(options.userId, passphrase);
      // Its box gone meanwhile, there is no lock left to turn off or change.
      const opened = unlocked === "no-lock" ? "unavailable" : unlocked;
      // Online only had opened the stores without their box: they open again with it.
      if (opened === "ok" && settled === null) {
        await Promise.all([options.mutationOutbox.resetCustody(), localFirstProductCache.resetRuntime()]);
      }
      return opened;
    },
    userId: () => options.userId,
  });
  return { ...settings, userId: options.userId };
}

export type BrowserLocalLockSettings = ReturnType<
  typeof createBrowserLocalLockSettings
>;
